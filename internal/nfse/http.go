package nfse

import (
	"context"
	"net/http"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/modulo"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
)

// secaoACBr é a seção de configuração deste documento na ACBrLib.
const secaoACBr = "NFSe"

// Modulo expõe a NFS-e sob /v1/nfse.
//
// É um documento multi-provedor (o município decide o layout), sem validação
// de regras de negócio na lib, e com PDF recuperável pela chave.
//
// O módulo é só a borda HTTP: lê o pedido, chama o Operador e escreve a
// resposta. A decisão mora no Operador.
type Modulo struct{ svc *Operador }

// NovoModulo liga o módulo ao binding.
func NovoModulo(lib acbr.NFSeServico) *Modulo { return &Modulo{svc: NovoOperador(lib)} }

// Nome é o prefixo das rotas do módulo: /v1/nfse.
func (m *Modulo) Nome() string { return "nfse" }

// Capacidades lista as operações que o módulo atende, como o /readyz as anuncia.
func (m *Modulo) Capacidades() []string {
	return []string{
		"xml", "transmissao", "eventos",
		"consulta", "consulta-dps", "consultas", "distribuicao", "pdf", "municipios",
	}
}

// Registrar monta as rotas do módulo no roteador do servidor.
func (m *Modulo) Registrar(r modulo.Router) {
	// Gerar: monta o XML da DPS. Sem certificado, sem rede.
	r.HandleFunc("POST /xml", operacao("xml", atender(m.svc.GerarXML, statusOK)))
	// Transmitir: assina e envia. É aqui que o certificado entra.
	r.HandleFunc("POST /transmissao", operacao("transmissao", atender(m.svc.Transmitir, statusDaTransmissao)))
	// Desfecho de um lote assíncrono, pelo protocolo que a transmissão devolveu.
	r.HandleFunc("POST /transmissao/lote", operacao("lote", atender(m.svc.ConsultarLote, statusDaTransmissao)))
	// Eventos (cancelamento e substituição): chamada única.
	r.HandleFunc("POST /eventos/{tipo}", operacao("evento", m.handleEvento))
	// Consultas ao provedor: POST porque levam o certificado no corpo.
	r.HandleFunc("POST /consulta", operacao("consulta", atender(m.svc.Consultar, statusOK)))
	r.HandleFunc("POST /consulta-dps", operacao("consulta-dps", atender(m.svc.ConsultarDPS, statusOK)))
	r.HandleFunc("POST /consultas/{tipo}", operacao("consultas", m.handleConsultas))
	r.HandleFunc("POST /distribuicao", operacao("distribuicao", atender(m.svc.Distribuicao, statusOK)))
	// PDF: a NFS-e recupera o DANFSE pela CHAVE (ObterDANFSE): perder o XML
	// aqui não é definitivo. Também aceita XML.
	r.HandleFunc("POST /pdf", operacao("pdf", atender(m.svc.PDF, statusOK)))
	// Tabela de municípios: pública quanto a segredo (não leva certificado) e é
	// como o cliente descobre, ANTES de emitir, se o município é atendido.
	r.HandleFunc("GET /municipios/{codigo}", m.handleMunicipio)
}

// atender liga uma operação do Operador a um handler: lê o pedido, chama e
// responde com o status que a resposta pede.
func atender[P, R any](op func(context.Context, P) (R, error), status func(R) int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { atenderCom(w, r, op, status) }
}

// recusar responde o erro e deixa o código dele na linha de log da operação.
func recusar(w http.ResponseWriter, r *http.Request, err error) {
	registrarRecusa(r.Context(), err)
	httpx.ResponderErro(w, err)
}

// atenderCom é o corpo de atender, para o handler que precisa ler a rota antes.
func atenderCom[P, R any](w http.ResponseWriter, r *http.Request,
	op func(context.Context, P) (R, error), status func(R) int) {

	var p P
	if err := httpx.LerJSON(r, &p); err != nil {
		recusar(w, r, err)
		return
	}
	// WithoutCancel: o cliente que desconecta não interrompe a operação. Uma
	// transmissão cortada no meio pode ter saído, e o desfecho ficaria
	// indeterminado por escolha nossa.
	resp, err := op(context.WithoutCancel(r.Context()), p)
	if err != nil {
		recusar(w, r, err)
		return
	}
	httpx.JSON(w, status(resp), resp)
}

// statusOK é o status das operações que só falham por erro.
func statusOK[R any](R) int { return http.StatusOK }

// statusDaTransmissao é o status do desfecho: rejeitado é 422, processando 202.
func statusDaTransmissao(r RespostaTransmissao) int { return fiscal.StatusDoDesfecho(r.Status) }

// --- eventos ----------------------------------------------------------------

// handleEvento recusa o tipo desconhecido antes de ler o corpo: um 404 pela
// rota vale mais que um 400 pelo JSON de um evento que não existe.
func (m *Modulo) handleEvento(w http.ResponseWriter, r *http.Request) {
	tipo := r.PathValue("tipo")
	if err := eventoConhecido(tipo); err != nil {
		recusar(w, r, err)
		return
	}
	atenderCom(w, r, func(ctx context.Context, p PedidoEvento) (RespostaEvento, error) {
		return m.svc.Evento(ctx, tipo, p)
	}, statusDoEvento)
}

// statusDoEvento: a substituição é uma emissão e responde como ela; o
// cancelamento responde como evento.
func statusDoEvento(r RespostaEvento) int {
	if r.Tipo == "substituicao" {
		return fiscal.StatusDoDesfecho(r.Status)
	}
	return fiscal.StatusDoEvento(r.Status)
}

// --- consultas --------------------------------------------------------------

// handleConsultas passa o {tipo} da rota adiante. Ao contrário do evento, o tipo
// é conferido depois do pedido, como sempre foi.
func (m *Modulo) handleConsultas(w http.ResponseWriter, r *http.Request) {
	tipo := r.PathValue("tipo")
	atenderCom(w, r, func(ctx context.Context, p PedidoConsulta) (RespostaConsulta, error) {
		return m.svc.ConsultarPorTipo(ctx, tipo, p)
	}, statusOK)
}

// --- tabela de municípios ---------------------------------------------------

// handleMunicipio diz se um município é atendido e por qual provedor. É como o
// cliente descobre isso ANTES de montar um documento que seria recusado.
//
// Com ?capacidades=1 a resposta ganha o que o provedor DE FATO expõe, lido da
// lib, e quais eventos desta API funcionam ali. É opcional porque a leitura
// abre uma sessão nativa (sem rede, mas nada barata), e o resto do endpoint é
// consulta de tabela.
func (m *Modulo) handleMunicipio(w http.ResponseWriter, r *http.Request) {
	codigo := r.PathValue("codigo")
	httpx.JSON(w, http.StatusOK, m.svc.Municipio(context.WithoutCancel(r.Context()), codigo, r.URL.Query().Get("capacidades") == "1"))
}
