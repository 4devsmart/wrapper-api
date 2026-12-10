package acbr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/4devsmart/wrapper-api/internal/platform/config"
)

// remoto implementa as interfaces de serviço delegando a um processo
// fiscal-worker (ver rpc.go). Um único tipo atende todas elas, como o stub
// indisponivel, o que muda é o campo servico, que endereça o binding do outro
// lado.
type remoto struct {
	servico string
	pool    *poolWorkers
}

// remoto satisfaz a interface de serviço.
var (
	_ NFSeServico = remoto{}
	_ NFeServico  = remoto{}
)

// newRemotos cria os bindings que delegam ao(s) fiscal-worker(s).
func newRemotos(cfg config.ACBr) *Servicos {
	p := novoPool(cfg)
	return &Servicos{
		NFSe: remoto{servico: ServicoNFSe, pool: p},
		NFe:  remoto{servico: ServicoNFe, pool: p},
	}
}

// --- pool de workers --------------------------------------------------------

// poolWorkers distribui as chamadas entre os workers configurados. O canal de
// destinos livres é, ao mesmo tempo, o roteador e o semáforo de concorrência: a
// capacidade é len(workers)*slots, e é ela que limita quantas chamadas nativas
// correm em paralelo: limite que NÃO existia com a lib no processo da API.
type poolWorkers struct {
	livres chan *destino
	// destinos são todos os workers, livres ou não.
	destinos []*destino
	timeout  time.Duration
	// quarentena é quanto tempo um worker que falhou o DIAL fica fora do rodízio.
	// Sem isso ele devolve a vaga na hora, é reescolhido em microssegundos e passa
	// a absorver a fila inteira servindo erro: enquanto um worker vivo está
	// ocupado. Vale só para falha de conexão (worker morto/reiniciando).
	quarentena time.Duration
}

type destino struct {
	rotulo string
	url    string
	cli    *http.Client
}

func novoPool(cfg config.ACBr) *poolWorkers {
	slots := cfg.WorkerSlots
	if slots <= 0 {
		slots = 1
	}
	timeout := cfg.WorkerTimeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}

	p := &poolWorkers{
		livres:     make(chan *destino, len(cfg.Workers)*slots),
		timeout:    timeout,
		quarentena: 3 * time.Second,
	}
	for _, addr := range cfg.Workers {
		d := novoDestino(addr)
		p.destinos = append(p.destinos, d)
		for range slots {
			p.livres <- d // o mesmo destino ocupa `slots` vagas
		}
	}
	return p
}

// novoDestino monta o cliente HTTP de um endereço de worker. Aceita caminho de
// socket unix ("/run/wrapper/fiscal.sock", "unix:///run/..."), usado em produção, e
// URL http:// (útil em teste).
func novoDestino(addr string) *destino {
	tr := &http.Transport{
		// SEM keep-alive, de propósito: com conexões reaproveitadas o
		// net/http reenvia automaticamente o pedido quando encontra uma
		// conexão ociosa que morreu, e um reenvio silencioso de Emitir é
		// como se duplica um documento fiscal. Uma conexão nova por chamada
		// custa microssegundos num socket unix.
		DisableKeepAlives: true,
	}

	socket := strings.TrimPrefix(addr, "unix://")
	if strings.HasPrefix(socket, "/") {
		tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		}
		// O host da URL é irrelevante no socket unix, mas precisa ser válido.
		return &destino{rotulo: socket, url: "http://worker" + RotaRPC, cli: &http.Client{Transport: tr}}
	}
	return &destino{rotulo: addr, url: strings.TrimSuffix(addr, "/") + RotaRPC, cli: &http.Client{Transport: tr}}
}

// saudavel diz se algum worker responde ao /healthz. Pergunta a todos, sem passar
// pelas vagas: worker ocupado com uma emissão está pronto, e disputar a vaga faria
// o /readyz acusar indisponível justo quando ele trabalha.
func (p *poolWorkers) saudavel(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	falha := fmt.Errorf("nenhum worker fiscal configurado: %w", ErrUnavailable)
	for _, d := range p.destinos {
		if falha = d.saudavel(ctx); falha == nil {
			return nil
		}
	}
	return falha
}

func (d *destino) saudavel(ctx context.Context) error {
	url := strings.TrimSuffix(d.url, RotaRPC) + RotaHealth
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := d.cli.Do(req)
	if err != nil {
		return fmt.Errorf("worker fiscal %s inacessível: %w", d.rotulo, ErrUnavailable)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("worker fiscal %s respondeu HTTP %d: %w", d.rotulo, res.StatusCode, ErrUnavailable)
	}
	return nil
}

// chamar adquire um worker livre, faz a chamada e devolve a vaga.
//
// A fila e a chamada têm prazos separados. Com um só, quem esperou 85s na fila
// transmitia com 5s de sobra: o documento saía, o prazo estourava no meio, e a
// resposta virava indeterminada por culpa da fila. Desistir na fila é seguro, nada
// saiu, então o prazo da chamada só começa com a vaga na mão.
//
// O ctx corta a espera na fila e a chamada. Cancelado na fila, nada saiu, e o
// erro é ErrUnavailable; cancelado durante a chamada, vale o mesmo que o prazo
// estourado: indeterminado, a não ser nos métodos locais.
func (p *poolWorkers) chamar(ctx context.Context, pedido Pedido) (Resposta, error) {
	fila := time.NewTimer(p.timeout)
	defer fila.Stop()

	var d *destino
	var mortoNoDial bool
	select {
	case d = <-p.livres:
		defer func() {
			if mortoNoDial {
				// Devolve depois da quarentena, sem segurar o chamador.
				go func(d *destino) {
					time.Sleep(p.quarentena)
					p.livres <- d
				}(d)
				return
			}
			p.livres <- d
		}()
	case <-fila.C:
		return Resposta{}, fmt.Errorf("nenhum worker fiscal livre em %s: %w", p.timeout, ErrUnavailable)
	case <-ctx.Done():
		return Resposta{}, fmt.Errorf("pedido cancelado na fila do worker fiscal (%w): %w", ctx.Err(), ErrUnavailable)
	}

	// O select escolhe ao acaso entre casos prontos: com a vaga livre e o
	// pedido já cancelado, pode ter ficado com a vaga. Nada saiu ainda, então
	// é ErrUnavailable — deixar seguir faria a falha de envio parecer
	// "indeterminada" (502, "confira antes de repetir") sem ter transmitido.
	if err := ctx.Err(); err != nil {
		return Resposta{}, fmt.Errorf("pedido cancelado antes de ir ao worker fiscal (%w): %w", err, ErrUnavailable)
	}
	chamador := ctx
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	corpo, err := json.Marshal(pedido)
	if err != nil {
		return Resposta{}, fmt.Errorf("serializar pedido: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.url, bytes.NewReader(corpo))
	if err != nil {
		return Resposta{}, fmt.Errorf("montar pedido: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := d.cli.Do(req)
	if err != nil {
		var falha error
		mortoNoDial, falha = erroDeTransporte(d, pedido, err)
		// Discagem interrompida porque o chamador desistiu não diz nada sobre
		// a saúde do worker: não vale quarentena.
		mortoNoDial = mortoNoDial && chamador.Err() == nil
		return Resposta{}, falha
	}
	defer func() { _ = res.Body.Close() }()

	var resp Resposta
	if err := json.NewDecoder(res.Body).Decode(&resp); err != nil {
		return Resposta{}, fmt.Errorf("resposta ilegível do worker %s (HTTP %d): %w", d.rotulo, res.StatusCode, err)
	}
	if res.StatusCode != http.StatusOK && resp.Erro == "" {
		resp.Erro = fmt.Sprintf("worker devolveu HTTP %d", res.StatusCode)
	}
	if resp.Erro != "" {
		return resp, erroDaResposta(resp)
	}
	return resp, nil
}

// erroDaResposta reconstrói, do lado do cliente, a sentinela que o worker
// marcou. É o inverso de marcarErro (rpcserver.go): sem isto o errors.Is do
// chamador nunca casaria, porque a sentinela não atravessa JSON.
func erroDaResposta(resp Resposta) error {
	switch {
	case resp.Indisponivel:
		return fmt.Errorf("%s: %w", resp.Erro, ErrUnavailable)
	case resp.NaoSuportado:
		return fmt.Errorf("%s: %w", resp.Erro, ErrNaoSuportado)
	default:
		return errors.New(resp.Erro)
	}
}

// erroDeTransporte classifica a falha de comunicação com o worker e diz se ela
// foi ao DISCAR (o que põe o destino de quarentena). A distinção importa e é
// fiscal, não cosmética:
//
//   - falha ao CONECTAR → a chamada nunca saiu; é ErrUnavailable (503), e repetir
//     é seguro;
//   - queda ou prazo estourado DEPOIS de enviada, num método que TRANSMITE → o
//     worker pode ter crashado já com o documento na SEFAZ. Nunca é
//     ErrUnavailable (vira 502), e a mensagem avisa que repetir pode duplicar;
//   - queda depois de enviada num método LOCAL (gerar, validar, renderizar) →
//     nada saiu do host, então não há desfecho a descobrir: é ErrUnavailable de
//     novo, e repetir é seguro. Ver metodosLocais em rpc.go.
func erroDeTransporte(d *destino, p Pedido, err error) (falhouNoDial bool, falha error) {
	if opErr, ok := errors.AsType[*net.OpError](err); ok && opErr.Op == "dial" {
		return true, fmt.Errorf("worker fiscal %s inacessível (%w): %w", d.rotulo, err, ErrUnavailable)
	}
	if metodosLocais[p.Metodo] {
		return false, fmt.Errorf("worker fiscal %s caiu durante %s/%s (%w): a operação não transmite nada, repetir é seguro: %w",
			d.rotulo, p.Servico, p.Metodo, err, ErrUnavailable)
	}
	return false, fmt.Errorf("worker fiscal %s falhou durante %s/%s (%w): confira antes de repetir: %w",
		d.rotulo, p.Servico, p.Metodo, err, ErrIndeterminado)
}

// --- implementação das interfaces -------------------------------------------

// rpc executa um método no worker.
func (r remoto) rpc(ctx context.Context, metodo string, t Sessao, a Args) (Resposta, error) {
	return r.pool.chamar(ctx, Pedido{Servico: r.servico, Metodo: metodo, Sessao: t, Args: a})
}

// chamar é o atalho para os métodos que devolvem (Result, error).
func (r remoto) chamar(ctx context.Context, metodo string, t Sessao, a Args) (Result, error) {
	resp, err := r.rpc(ctx, metodo, t, a)
	return resp.Result(), err
}

func (remoto) Backend() string { return "worker" }

// Saudavel confirma que existe worker atendendo. Usa o /healthz do worker (não
// uma chamada nativa): responde a pergunta "dá para emitir?" sem custo de sessão
// e sem depender de a lib estar carregada. Alimenta o /readyz da API.
func (r remoto) Saudavel(ctx context.Context) error { return r.pool.saudavel(ctx) }
func (remoto) Close() error                         { return nil } // a conexão é por chamada; nada a liberar

func (r remoto) Version(ctx context.Context) (string, error) {
	resp, err := r.rpc(ctx, "Version", Sessao{}, Args{})
	return resp.Versao, err
}

// Servico.

func (r remoto) Emitir(ctx context.Context, t Sessao, ini string) (Result, error) {
	return r.chamar(ctx, "Emitir", t, Args{INI: ini})
}

func (r remoto) MontarXML(ctx context.Context, t Sessao, ini string) (Result, error) {
	return r.chamar(ctx, "MontarXML", t, Args{INI: ini})
}

func (r remoto) ValidarRegras(ctx context.Context, t Sessao, ini string) (Result, error) {
	return r.chamar(ctx, "ValidarRegras", t, Args{INI: ini})
}

func (r remoto) Transmitir(ctx context.Context, t Sessao, xml string) (Result, error) {
	return r.chamar(ctx, "Transmitir", t, Args{XML: xml})
}

func (r remoto) Consultar(ctx context.Context, t Sessao, chave string) (Result, error) {
	return r.chamar(ctx, "Consultar", t, Args{Chave: chave})
}

func (r remoto) Cancelar(ctx context.Context, t Sessao, ini string) (Result, error) {
	return r.chamar(ctx, "Cancelar", t, Args{INI: ini})
}

func (r remoto) ObterPDF(ctx context.Context, t Sessao, chave string) (Result, error) {
	return r.chamar(ctx, "ObterPDF", t, Args{Chave: chave})
}

func (r remoto) RenderizarPDF(ctx context.Context, t Sessao, xml string) (Result, error) {
	return r.chamar(ctx, "RenderizarPDF", t, Args{XML: xml})
}

// NFS-e.

func (r remoto) SubstituirNFSe(ctx context.Context, t Sessao, iniNovaDPS string, sub SubstituicaoNFSe) (Result, error) {
	return r.chamar(ctx, "SubstituirNFSe", t, Args{INI: iniNovaDPS, Sub: &sub})
}

// InformacoesProvedor não leva argumento: o provedor sai do CodigoMunicipio que
// já viaja na sessão.
func (r remoto) InformacoesProvedor(ctx context.Context, t Sessao) (Result, error) {
	return r.chamar(ctx, "InformacoesProvedor", t, Args{})
}

func (r remoto) ConsultarDFe(ctx context.Context, t Sessao, cnpj string, nsu int) (Result, error) {
	return r.chamar(ctx, "ConsultarDFe", t, Args{CNPJ: cnpj, NSU: nsu})
}

func (r remoto) ConsultarDPSPorChave(ctx context.Context, t Sessao, chaveDPS string) (Result, error) {
	return r.chamar(ctx, "ConsultarDPSPorChave", t, Args{Chave: chaveDPS})
}

func (r remoto) ConsultarPorNumero(ctx context.Context, t Sessao, numero string, pagina int) (Result, error) {
	return r.chamar(ctx, "ConsultarPorNumero", t, Args{Numero: numero, Pagina: pagina})
}

func (r remoto) ConsultarPorFaixa(ctx context.Context, t Sessao, inicial, final string, pagina int) (Result, error) {
	return r.chamar(ctx, "ConsultarPorFaixa", t, Args{Numero: inicial, NumeroFinal: final, Pagina: pagina})
}

func (r remoto) ConsultarPorRps(ctx context.Context, t Sessao, numeroRps, serie, tipo, codVerificacao string) (Result, error) {
	return r.chamar(ctx, "ConsultarPorRps", t, Args{
		Numero: numeroRps, Serie: serie, Tipo: tipo, CodVerificacao: codVerificacao,
	})
}

func (r remoto) ConsultarSituacao(ctx context.Context, t Sessao, protocolo, numLote string) (Result, error) {
	return r.chamar(ctx, "ConsultarSituacao", t, Args{Protocolo: protocolo, NumLote: numLote})
}

func (r remoto) ConsultarLoteRps(ctx context.Context, t Sessao, protocolo, numLote string) (Result, error) {
	return r.chamar(ctx, "ConsultarLoteRps", t, Args{Protocolo: protocolo, NumLote: numLote})
}

func (r remoto) EnviarEvento(ctx context.Context, t Sessao, ini string) (Result, error) {
	return r.chamar(ctx, "EnviarEvento", t, Args{INI: ini})
}

// NF-e.

// StatusServico não leva argumento: UF e ambiente viajam na sessão.
func (r remoto) StatusServico(ctx context.Context, t Sessao) (Result, error) {
	return r.chamar(ctx, "StatusServico", t, Args{})
}

func (r remoto) ConsultarXML(ctx context.Context, t Sessao, xml string) (Result, error) {
	return r.chamar(ctx, "ConsultarXML", t, Args{XML: xml})
}

func (r remoto) Inutilizar(ctx context.Context, t Sessao, inut InutilizacaoNFe) (Result, error) {
	return r.chamar(ctx, "Inutilizar", t, Args{Inut: &inut})
}

func (r remoto) DistribuirDFe(ctx context.Context, t Sessao, dist DistribuicaoNFe) (Result, error) {
	return r.chamar(ctx, "DistribuirDFe", t, Args{Dist: &dist})
}
