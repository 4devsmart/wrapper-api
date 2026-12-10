package nfse

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
)

// tiposDeEvento são os eventos de POST /eventos/{tipo}.
var tiposDeEvento = []string{"cancelamento", "substituicao"}

// eventoConhecido recusa com 404 o tipo de evento que a NFS-e não tem.
func eventoConhecido(tipo string) error {
	if !slices.Contains(tiposDeEvento, tipo) {
		return httpx.NovoErro(http.StatusNotFound, "evento_desconhecido",
			"evento '"+tipo+"' não existe para NFS-e; consulte GET /v1/capacidades")
	}
	return nil
}

// Evento registra o cancelamento ou a substituição de uma NFS-e. O tipo vem da
// rota, e o corpo do evento, aninhado no pedido, é lido conforme ele.
func (o *Operador) Evento(ctx context.Context, tipo string, p PedidoEvento) (RespostaEvento, error) {
	if err := eventoConhecido(tipo); err != nil {
		return RespostaEvento{}, err
	}
	if err := validarCertificado(p.Certificado); err != nil {
		return RespostaEvento{}, err
	}
	rota, err := o.rota(ctx, p.Municipio)
	if err != nil {
		return RespostaEvento{}, err
	}
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, 0, ""); err != nil {
		return RespostaEvento{}, err
	}
	rota = rota.DoEvento(tipo, p)
	registrarRota(ctx, rota, p.Ambiente)
	layout := rota.Layout
	p.Municipio = rota.Sessao
	t := o.sessaoDoEmitente(p.Emitente, p.Municipio, p.Ambiente, p.Certificado, p.Credenciais)

	if tipo == "substituicao" {
		return o.substituir(ctx, t, layout, p)
	}
	return o.cancelar(ctx, t, layout, p)
}

// cancelar escolhe o caminho do cancelamento pelo layout do município.
//
// São dois webservices distintos, não duas variações do mesmo. O Padrão
// Nacional cancela por EVENTO (pedido de registro de evento, tpEvento e101101);
// os demais provedores cancelam pelo webservice CancelaNFSe. Chamar o segundo
// num município do Padrão Nacional é o que devolvia "não implementado para este
// provedor" em 300 ms, sem nada sair para o ADN.
//
// A identificação da nota também muda com o layout. O evento do Padrão Nacional
// aponta a chave de acesso. O ABRASF não tem chave: o que a wrapper devolve
// nesse campo é o link da nota, quando o provedor manda um, e o CancelaNFSe
// localiza a nota pelo número. Exigir a chave ali recusava o cancelamento de
// nota GISS autorizada sem link, com o número em mãos.
func (o *Operador) cancelar(ctx context.Context, t acbr.Sessao, layout Layout, p PedidoEvento) (RespostaEvento, error) {
	if layout == LayoutPadraoNacional && strings.TrimSpace(p.Chave) == "" {
		return RespostaEvento{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio", "chave da NFS-e é obrigatória")
	}
	var e CancelamentoPedido
	if msg := fiscal.DecodarAninhado("evento", p.Evento, &e); msg != "" {
		return RespostaEvento{}, httpx.NovoErro(http.StatusBadRequest, "pedido_invalido", msg)
	}

	if layout == LayoutPadraoNacional {
		return o.cancelarPorEvento(ctx, t, p, e)
	}

	if strings.TrimSpace(p.Chave) == "" && strings.TrimSpace(e.Numero) == "" {
		return RespostaEvento{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"evento.numero (NFS-e a cancelar) é obrigatório fora do Padrão Nacional")
	}

	res, err := o.lib.Cancelar(ctx, t, ToINICancelamento(p.Chave, p.Municipio, e))
	if err != nil {
		return RespostaEvento{}, o.erroDaLib(ctx, res, err)
	}
	if err := o.naoSuportada(ctx, t, p.Municipio, res.Resposta, "cancelamento"); err != nil {
		return RespostaEvento{}, err
	}
	c := ParseCancelamento(res.Resposta)
	// O XML que o worker pega depois do cancelamento é o da lista de notas, e a
	// sessão começa vazia: o que volta ali é a mensagem de índice inválido. O
	// documento do evento ABRASF é a resposta do provedor, que só vale guardar
	// quando o cancelamento foi confirmado.
	xmlDoEvento := res.XML
	if c.Sucesso && strings.HasPrefix(c.XMLRetorno, "<") {
		xmlDoEvento = c.XMLRetorno
	}
	status := StatusCancelamento(c)
	registrarDesfecho(ctx, status, c.Erros)
	return RespostaEvento{
		Tipo: "cancelamento", Chave: p.Chave, Status: status,
		Protocolo: c.Protocolo, DataHora: c.DataHora,
		XMLBase64: fiscal.Base64(xmlDoEvento),
		Erros:     c.Erros, Alertas: c.Alertas,
		NFSe:            notaCancelada(p.Chave, e),
		NFSeJaCancelada: status == "rejeitado" && JaCancelada(c.Erros),
	}, nil
}

// cancelarPorEvento cancela no Padrão Nacional, que é o evento e101101.
//
// A validação do motivo é local de propósito: xMotivo é obrigatório e tem
// mínimo de 15 caracteres no schema do evento, e o ADN recusa por schema sem
// dizer qual campo faltou.
func (o *Operador) cancelarPorEvento(ctx context.Context, t acbr.Sessao,
	p PedidoEvento, e CancelamentoPedido) (RespostaEvento, error) {

	if msg := ValidarCancelamentoPN(e); msg != "" {
		return RespostaEvento{}, httpx.NovoErro(http.StatusBadRequest, "pedido_invalido", msg)
	}
	res, err := o.lib.EnviarEvento(ctx, t, ToINIEvento(EventoPN{
		Chave:     p.Chave,
		TpEvento:  TpEventoCancelamento,
		TpAmb:     fiscal.TpAmb(p.Ambiente),
		CodMotivo: cmp.Or(e.Codigo, "1"),
		Motivo:    strings.TrimSpace(e.Motivo),
	}))
	if err != nil {
		return RespostaEvento{}, o.erroDaLib(ctx, res, err)
	}
	if err := o.naoSuportada(ctx, t, p.Municipio, res.Resposta, "cancelamento"); err != nil {
		return RespostaEvento{}, err
	}
	ev := ParseEvento(res.Resposta)
	status := StatusEvento(ev)
	registrarDesfecho(ctx, status, ev.Erros)
	return RespostaEvento{
		Tipo: "cancelamento", Chave: p.Chave, Status: status,
		Situacao:  ev.Situacao,
		XMLBase64: fiscal.Base64(fiscal.Primeiro(res.XML, ev.XML)),
		Erros:     ev.Erros, Alertas: ev.Alertas,
		NFSe:            notaCancelada(p.Chave, e),
		NFSeJaCancelada: status == "rejeitado" && JaCancelada(ev.Erros),
	}, nil
}

// substituir emite a DPS substituta identificando a NFS-e antiga.
//
// Como no cancelamento, são dois caminhos. O Padrão Nacional NÃO tem webservice
// de substituição: a nota nova carrega o grupo subst apontando a chave da
// antiga, e é a emissão dela que substitui. Os demais provedores usam o
// SubstituiNFSe, que identifica a antiga por número.
func (o *Operador) substituir(ctx context.Context, t acbr.Sessao, layout Layout, p PedidoEvento) (RespostaEvento, error) {
	var e SubstituicaoPedido
	if msg := fiscal.DecodarAninhado("evento", p.Evento, &e); msg != "" {
		return RespostaEvento{}, httpx.NovoErro(http.StatusBadRequest, "pedido_invalido", msg)
	}

	if layout == LayoutPadraoNacional {
		return o.substituirPorDPS(ctx, t, p.Municipio, e)
	}

	if strings.TrimSpace(e.Substituida.Numero) == "" {
		return RespostaEvento{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"evento.substituida.numero (NFS-e a substituir) é obrigatório")
	}
	sub := acbr.SubstituicaoNFSe{
		NumeroNFSe:         e.Substituida.Numero,
		SerieNFSe:          e.Substituida.Serie,
		CodigoVerificacao:  e.Substituida.CodigoVerificacao,
		NumeroLote:         e.Substituida.NumeroLote,
		CodigoCancelamento: fiscal.Primeiro(e.Codigo, "1"),
		MotivoCancelamento: e.Motivo,
	}
	res, err := o.lib.SubstituirNFSe(ctx, t, ToINIDoLayout(layout, e.DPS), sub)
	if err != nil {
		return RespostaEvento{}, o.erroDaLib(ctx, res, err)
	}
	if err := o.naoSuportada(ctx, t, p.Municipio, res.Resposta, "substituição"); err != nil {
		return RespostaEvento{}, err
	}
	return respostaDaSubstituicao(ctx, res, e), nil
}

// substituirPorDPS é a substituição do Padrão Nacional: emitir a DPS nova com o
// grupo subst. A chamada é a MESMA da emissão, e a resposta também: o que
// identifica a substituição é o grupo dentro do documento.
func (o *Operador) substituirPorDPS(ctx context.Context, t acbr.Sessao,
	cmun string, e SubstituicaoPedido) (RespostaEvento, error) {

	if msg := ValidarSubstituicaoPN(e); msg != "" {
		return RespostaEvento{}, httpx.NovoErro(http.StatusBadRequest, "pedido_invalido", msg)
	}
	// cmun é o da sessão, que pode ser o do Ambiente Nacional. A validação olha o
	// município da nota nova, que é quem tem regra.
	if msg := ValidarDPSDoMunicipio(fiscal.Primeiro(MunicipioDoPedido(e.DPS), cmun), e.DPS); msg != "" {
		return RespostaEvento{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio", msg)
	}
	res, err := o.lib.Emitir(ctx, t, ToINISubstituicaoPN(e))
	if err != nil {
		return RespostaEvento{}, o.erroDaLib(ctx, res, err)
	}
	if err := o.naoSuportada(ctx, t, cmun, res.Resposta, "substituição"); err != nil {
		return RespostaEvento{}, err
	}
	return respostaDaSubstituicao(ctx, res, e), nil
}

// respostaDaSubstituicao lê a emissão da nota substituta.
func respostaDaSubstituicao(ctx context.Context, res acbr.Result, e SubstituicaoPedido) RespostaEvento {
	em := ParseEnvio(res.Resposta)
	registrarDesfecho(ctx, statusEmissao(em), em.Erros)
	return RespostaEvento{
		Tipo: "substituicao", Chave: chaveDaEmissao(em, res.XML), Status: statusEmissao(em),
		Situacao:  em.Situacao,
		Protocolo: em.Protocolo, XMLBase64: fiscal.Base64(res.XML),
		Erros: em.Erros, Alertas: em.Alertas,
		NFSe:       notaSubstituida(e.Substituida),
		Substituta: notaSubstituta(em, res.XML, e.DPS),
	}
}
