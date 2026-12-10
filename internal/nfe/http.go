package nfe

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/modulo"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
)

// Modulo expõe a NF-e modelo 55 sob /v1/nfe.
//
// O módulo é só a borda HTTP: lê o pedido, chama o Operador e escreve a
// resposta.
type Modulo struct{ svc *Operador }

// NovoModulo liga o módulo ao binding.
func NovoModulo(lib acbr.NFeServico) *Modulo { return &Modulo{svc: NovoOperador(lib)} }

// Nome é o prefixo das rotas do módulo: /v1/nfe.
func (m *Modulo) Nome() string { return "nfe" }

// Capacidades lista as operações que o módulo atende.
func (m *Modulo) Capacidades() []string {
	return []string{"xml", "transmissao", "consulta", "status", "eventos/cancelamento", "eventos/carta-correcao", "inutilizacao", "pdf", "eventos/manifestacao", "distribuicao"}
}

// Registrar monta as rotas do módulo no roteador do servidor.
func (m *Modulo) Registrar(r modulo.Router) {
	// Gerar: monta o XML e roda as regras de negócio. Sem certificado, sem rede.
	r.HandleFunc("POST /xml", operacao("xml", atender(m.svc.GerarXML, statusOK)))
	// Transmitir: assina, valida no XSD e envia. É aqui que o certificado entra.
	r.HandleFunc("POST /transmissao", operacao("transmissao", atender(m.svc.Transmitir, statusDaTransmissao)))
	// Consultas à SEFAZ: POST porque levam o certificado no corpo.
	r.HandleFunc("POST /consulta", operacao("consulta", atender(m.svc.Consultar, statusOK)))
	r.HandleFunc("POST /status", operacao("status", atender(m.svc.Status, statusOK)))
	// Eventos: o certificado assina o evento, que vai à SEFAZ da UF da chave.
	r.HandleFunc("POST /eventos/cancelamento",
		operacao("cancelamento", atender(m.svc.Cancelar, statusDoEvento)))
	r.HandleFunc("POST /eventos/carta-correcao",
		operacao("carta_correcao", atender(m.svc.CartaCorrecao, statusDoEvento)))
	r.HandleFunc("POST /inutilizacao", operacao("inutilizacao", atender(m.svc.Inutilizar, statusDaInutilizacao)))
	r.HandleFunc("POST /eventos/manifestacao", operacao("manifestacao", atender(m.svc.Manifestar, statusDoEvento)))
	r.HandleFunc("POST /distribuicao", operacao("distribuicao", atender(m.svc.Distribuir, statusDaDistribuicao)))
	// DANFE: render local a partir do XML, sem certificado.
	r.HandleFunc("POST /pdf", operacao("pdf", atender(m.svc.PDF, statusOK)))
}

// atender liga uma operação do Operador a um handler: lê o pedido, chama e
// responde com o status que a resposta pede.
func atender[P, R any](op func(context.Context, P) (R, error), status func(R) int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
}

func recusar(w http.ResponseWriter, r *http.Request, err error) {
	registrarRecusa(r.Context(), err)
	httpx.ResponderErro(w, err)
}

func statusOK[R any](R) int { return http.StatusOK }

// statusDaTransmissao: autorizado 200, processando 202, rejeitado e denegado
// 422 (o corpo vai completo, com cStat e motivo), o resto 502.
func statusDaTransmissao(d Desfecho) int { return fiscal.StatusDoDesfecho(d.Status) }

// --- linha de log da operação ------------------------------------------------

var (
	reCodigoRecusa = regexp.MustCompile(`^[a-z_]{1,40}$`)
	reUF           = regexp.MustCompile(`^[A-Z]{2}$`)
)

// trilha é o que a linha de log da operação precisa, anotado por quem decide.
type trilha struct {
	uf, ambiente, desfecho string
	cstat                  int
}

type chaveTrilha struct{}

func trilhaDe(ctx context.Context) *trilha {
	tr, _ := ctx.Value(chaveTrilha{}).(*trilha)
	return tr
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (o *statusWriter) WriteHeader(status int) {
	o.status = status
	o.ResponseWriter.WriteHeader(status)
}

// operacao registra uma linha por chamada: UF, ambiente e como terminou.
//
// NUNCA acrescente aqui CNPJ, CPF, chave, número da nota, XML ou o motivo da
// rejeição: a chave carrega o documento do emitente, e o motivo pode repetir
// dados do pedido. Rejeição é só o cStat.
func operacao(nome string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()
		o := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		tr := &trilha{}
		h(o, r.WithContext(context.WithValue(r.Context(), chaveTrilha{}, tr)))
		attrs := []any{"operacao", nome, "http", o.status, "ms", time.Since(inicio).Milliseconds()}
		for _, kv := range [][2]string{{"uf", tr.uf}, {"ambiente", tr.ambiente}, {"desfecho", tr.desfecho}} {
			if kv[1] != "" {
				attrs = append(attrs, kv[0], kv[1])
			}
		}
		if tr.cstat != 0 {
			attrs = append(attrs, "cstat", tr.cstat)
		}
		slog.Info("nfe", attrs...)
	}
}

// registrar anota a UF e o ambiente da operação. A UF só entra se tiver cara
// de UF: ela pode vir do pedido sem validação.
func registrar(ctx context.Context, uf, ambiente string) {
	if tr := trilhaDe(ctx); tr != nil {
		if reUF.MatchString(uf) {
			tr.uf = uf
		}
		tr.ambiente = ambiente
	}
}

// registrarDesfecho anota como a operação terminou e o cStat da SEFAZ.
func registrarDesfecho(ctx context.Context, desfecho string, cstat int) {
	if tr := trilhaDe(ctx); tr != nil {
		tr.desfecho, tr.cstat = desfecho, cstat
	}
}

// registrarRecusa anota o código da recusa, se ninguém anotou um desfecho antes.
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
