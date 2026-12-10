// Command fiscal-worker é o ÚNICO processo que carrega a lib fiscal nativa.
//
// A API (cmd/api) compila sem cgo e fala com ele por RPC sobre socket unix (ver
// internal/acbr/rpc.go). O motivo é confiabilidade: um SIGSEGV dentro da lib
// derruba o processo que a hospeda: aqui isso mata o worker e a requisição em
// curso, não o servidor HTTP inteiro. O supervisor (Docker) reinicia o worker.
//
// Compile com CGO_ENABLED=1 -tags acbrlib; sem a tag ele sobe com o stub e
// responde "lib indisponível" a tudo (útil em dev/CI).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/platform/config"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	if err := run(); err != nil {
		slog.Error("worker fiscal não subiu", "err", err)
		os.Exit(1)
	}
}

// run sobe o worker e só volta no encerramento. Fica fora de main para que os
// defer (o Close da lib, sobretudo) rodem antes do os.Exit.
func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("carregando a configuração: %w", err)
	}

	// NewLocal (e não New): este processo É o dono da lib nativa.
	svc := acbr.NewLocal(cfg.ACBr)
	defer func() { _ = svc.Close() }()

	// Round-trip nativo por serviço (Inicializar → Versao → Finalizar): confirma
	// no boot que cada binding carrega, em vez de descobrir na primeira emissão.
	for _, b := range []struct {
		nome string
		sv   interface {
			Backend() string
			Version(ctx context.Context) (string, error)
		}
	}{{"NFSe", svc.NFSe}, {"NFe", svc.NFe}} {
		if v, err := b.sv.Version(context.Background()); err != nil {
			slog.Warn("lib fiscal indisponível", "servico", b.nome, "backend", b.sv.Backend(), "err", err)
		} else {
			slog.Info("binding carregado", "servico", b.nome, "backend", b.sv.Backend(), "versao", v)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	lis, err := escutar(ctx, cfg.ACBr.WorkerListen)
	if err != nil {
		return fmt.Errorf("abrindo o socket %s: %w", cfg.ACBr.WorkerListen, err)
	}

	handler, reciclar := acbr.RPCHandler(svc, cfg.ACBr.WorkerSlots, cfg.ACBr.WorkerMaxCalls)
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		// Sem WriteTimeout: quem limita a duração de uma chamada é o cliente
		// (ACBR_WORKER_TIMEOUT_SECONDS). Cortar aqui deixaria a sessão nativa
		// órfã, ainda em execução, sem ninguém para ler o resultado.
	}

	// Reciclagem: atingido o teto de chamadas, o worker sai de forma limpa e o
	// supervisor sobe um processo novo: memória corrompida por uma chamada não
	// sobrevive indefinidamente. Não é sobre crash (isso o isolamento cobre), é
	// sobre dado errado sem sintoma.
	go func() {
		select {
		case <-reciclar:
			slog.Info("teto de chamadas atingido; reciclando o worker", "max_calls", cfg.ACBr.WorkerMaxCalls)
			stop()
		case <-ctx.Done():
		}
	}()

	go func() {
		slog.Info("worker fiscal escutando", "socket", cfg.ACBr.WorkerListen, "slots", cfg.ACBr.WorkerSlots, "max_calls", cfg.ACBr.WorkerMaxCalls)
		if err := srv.Serve(lis); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("servidor do worker encerrou com erro", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	slog.Info("sinal recebido, encerrando o worker…")

	// Prazo generoso: uma transmissão em curso está falando com a SEFAZ e não
	// pode ser interrompida no meio: seria um documento em limbo.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ACBr.PrazoDeEncerramento())
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("erro no shutdown do worker", "err", err)
	}
	slog.Info("worker encerrado")
	return nil
}

// escutar abre o socket unix, removendo um arquivo órfão de um processo que
// morreu sem limpar (é o caso normal quando o worker crasha e é reiniciado).
func escutar(ctx context.Context, socket string) (net.Listener, error) {
	// O kernel limita sun_path a 108 bytes e devolve "bind: invalid argument"
	// quando estoura: mensagem que não diz nada sobre o tamanho do caminho.
	// Falhar aqui, nomeando o motivo, economiza a hora de depuração.
	const maxSunPath = 108
	if len(socket) >= maxSunPath {
		return nil, fmt.Errorf("caminho do socket tem %d bytes e o limite do kernel é %d: use um diretório mais curto em ACBR_WORKER_LISTEN (%s)",
			len(socket), maxSunPath-1, socket)
	}
	// 0755 e 0660 de propósito: a API acessa o socket pelo grupo quando os dois
	// processos não rodam com o mesmo uid (fsGroup no Kubernetes, por exemplo).
	if err := os.MkdirAll(filepath.Dir(socket), 0o755); err != nil { //nolint:gosec // o grupo precisa atravessar o diretório
		return nil, err
	}
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var lc net.ListenConfig
	lis, err := lc.Listen(ctx, "unix", socket)
	if err != nil {
		return nil, err
	}
	// 0660 mantém o socket fora do alcance de outros usuários do container.
	if err := os.Chmod(socket, 0o660); err != nil { //nolint:gosec // a API conecta pelo grupo
		_ = lis.Close()
		return nil, err
	}
	return lis, nil
}
