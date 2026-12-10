package nfse

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
)

// maxRejeicoesNoLog limita a linha: o que importa é o motivo, não a lista toda.
const maxRejeicoesNoLog = 5

var (
	// O teto de 10 é o que mantém CNPJ e CPF fora: código de rejeição vem do
	// provedor, e um campo fora do padrão não pode virar dado pessoal no log.
	reCodigoRejeicao = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,10}$`)
	// O {tipo} da rota vem do cliente, e ainda não foi validado quando é lido.
	reTipoOperacao = regexp.MustCompile(`^[a-z-]{1,20}$`)
	// Os códigos de recusa são constantes do código; o filtro garante que siga
	// assim se um dia algum vier de fora.
	reCodigoRecusa = regexp.MustCompile(`^[a-z_]{1,40}$`)
)

// trilha junta o que a linha de log da operação precisa: por onde a nota saiu
// e como terminou. Viaja no contexto da requisição, que é o dado por requisição
// por excelência, e quem decide a rota ou o desfecho a anota ali.
type trilha struct {
	rota      Rota
	ambiente  string
	desfecho  string
	rejeicoes []string
}

type chaveTrilha struct{}

// trilhaDe devolve a trilha da operação, ou nil fora de uma (nos testes que
// chamam o handler direto, por exemplo).
func trilhaDe(ctx context.Context) *trilha {
	tr, _ := ctx.Value(chaveTrilha{}).(*trilha)
	return tr
}

// statusWriter guarda o status que o handler respondeu.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (o *statusWriter) WriteHeader(status int) {
	o.status = status
	o.ResponseWriter.WriteHeader(status)
}

// operacao registra uma linha por chamada: por onde a nota saiu, por que e como
// terminou. É o que responde "essa nota foi para onde?" sem reproduzir o pedido.
//
// NUNCA acrescente aqui CNPJ, CPF, chave, número da nota, XML ou a descrição da
// rejeição: a chave carrega o documento do emitente, e a descrição pode repetir
// dados do pedido. Rejeição é só o código.
func operacao(nome string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()
		o := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		tr := &trilha{}
		h(o, r.WithContext(context.WithValue(r.Context(), chaveTrilha{}, tr)))
		attrs := []any{"operacao", nome, "http", o.status, "ms", time.Since(inicio).Milliseconds()}
		adicionar := func(chave, valor string) {
			if valor != "" {
				attrs = append(attrs, chave, valor)
			}
		}
		if tipo := r.PathValue("tipo"); reTipoOperacao.MatchString(tipo) {
			adicionar("tipo", tipo)
		}
		// Sem sessão, a rota nem chegou a ser decidida.
		if tr.rota.Sessao != "" {
			// A distribuição chega aqui com o município do pedido sem validar.
			if len(tr.rota.Municipio) == 7 {
				adicionar("municipio", tr.rota.Municipio)
			}
			adicionar("sessao", tr.rota.Sessao)
			adicionar("provedor", tr.rota.Provedor())
			adicionar("layout", string(tr.rota.Layout))
			adicionar("motivo", string(tr.rota.Motivo))
		}
		adicionar("ambiente", tr.ambiente)
		if tr.rota.Sessao != "" {
			adicionar("nota_tecnica", NotaTecnicaDe(tr.rota.Provedor(), tr.ambiente))
		}
		adicionar("desfecho", tr.desfecho)
		if len(tr.rejeicoes) > 0 {
			attrs = append(attrs, "rejeicoes", tr.rejeicoes)
		}
		slog.Info("nfse", attrs...)
	}
}

// registrarRota anota a rota mais recente: a última chamada é a que valeu.
func registrarRota(ctx context.Context, rota Rota, ambiente string) {
	if tr := trilhaDe(ctx); tr != nil {
		tr.rota, tr.ambiente = rota, fiscal.Primeiro(ambiente, tr.ambiente)
	}
}

// registrarDesfecho anota como a operação terminou. Só os códigos das mensagens
// vão adiante, e só os que têm cara de código.
func registrarDesfecho(ctx context.Context, desfecho string, erros []Mensagem) {
	tr := trilhaDe(ctx)
	if tr == nil {
		return
	}
	tr.desfecho = desfecho
	for _, e := range erros {
		if len(tr.rejeicoes) < maxRejeicoesNoLog && reCodigoRejeicao.MatchString(e.Codigo) {
			tr.rejeicoes = append(tr.rejeicoes, e.Codigo)
		}
	}
}

// registrarRecusa anota o código da recusa como desfecho, se ninguém anotou um
// antes: quem anotou estava mais perto da causa (o código da lib, por exemplo).
func registrarRecusa(ctx context.Context, err error) {
	tr := trilhaDe(ctx)
	if tr == nil || tr.desfecho != "" {
		return
	}
	codigo := "erro_interno"
	if e, ok := errors.AsType[*httpx.Erro](err); ok {
		codigo = e.Codigo
	}
	if reCodigoRecusa.MatchString(codigo) {
		tr.desfecho = codigo
	}
}
