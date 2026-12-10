package nfse

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
	"github.com/4devsmart/wrapper-api/internal/tabelas"
)

// Consultar busca a NFS-e pela chave.
func (o *Operador) Consultar(ctx context.Context, p PedidoConsulta) (RespostaConsulta, error) {
	t, err := o.abrirConsulta(ctx, &p)
	if err != nil {
		return RespostaConsulta{}, err
	}
	if strings.TrimSpace(p.Chave) == "" {
		return RespostaConsulta{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio", "chave é obrigatória")
	}
	res, err := o.lib.Consultar(ctx, t, p.Chave)
	return o.respostaDaConsulta(ctx, t, p.Municipio, res, err)
}

// ConsultarDPS é a recuperação de uma transmissão de desfecho desconhecido.
//
// Depois de um timeout na transmissão, é ISTO que se chama: nunca reenviar a DPS.
// Aceita o id_dps como a geração devolveu (com o prefixo "DPS") ou a chave nua: o
// webservice quer a chave sem prefixo, e essa diferença não é problema do cliente.
func (o *Operador) ConsultarDPS(ctx context.Context, p PedidoConsulta) (RespostaConsulta, error) {
	t, err := o.abrirConsulta(ctx, &p)
	if err != nil {
		return RespostaConsulta{}, err
	}
	chave := ChaveDPS(p.Chave)
	if chave == "" {
		return RespostaConsulta{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"chave (o id_dps devolvido ao gerar) é obrigatória")
	}
	// Só a NFS-e encontrada encerra a busca. Não achar, ou falhar, passa para a
	// sessão seguinte, onde a nota também pode estar, e a última responde o que
	// tiver.
	rota, _ := RotaDoMunicipio(p.Municipio)
	rotas := rota.RotasDaConsultaDPS()
	for _, rt := range rotas[:len(rotas)-1] {
		tn := o.sessaoDoEmitente(p.Emitente, rt.Sessao, p.Ambiente, p.Certificado, p.Credenciais)
		if res, err := o.lib.ConsultarDPSPorChave(ctx, tn, chave); err == nil && reChaveNaResposta.MatchString(res.Resposta) {
			registrarRota(ctx, rt, p.Ambiente)
			return o.respostaDaConsulta(ctx, tn, rt.Sessao, res, nil)
		}
	}
	res, err := o.lib.ConsultarDPSPorChave(ctx, t, chave)
	return o.respostaDaConsulta(ctx, t, p.Municipio, res, err)
}

// ConsultarPorTipo atende POST /consultas/{tipo}: por número, faixa, RPS,
// situação ou lote.
func (o *Operador) ConsultarPorTipo(ctx context.Context, tipo string, p PedidoConsulta) (RespostaConsulta, error) {
	t, err := o.abrirConsulta(ctx, &p)
	if err != nil {
		return RespostaConsulta{}, err
	}
	pagina := max(p.Pagina, 1)
	obrigatorio := func(msg string) error {
		return httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio", msg)
	}
	var res acbr.Result
	switch tipo {
	case "numero":
		if p.Numero == "" {
			return RespostaConsulta{}, obrigatorio("numero é obrigatório")
		}
		res, err = o.lib.ConsultarPorNumero(ctx, t, p.Numero, pagina)
	case "faixa":
		if p.Numero == "" || p.NumeroFinal == "" {
			return RespostaConsulta{}, obrigatorio("numero e numero_final são obrigatórios")
		}
		res, err = o.lib.ConsultarPorFaixa(ctx, t, p.Numero, p.NumeroFinal, pagina)
	case "rps":
		if p.Numero == "" {
			return RespostaConsulta{}, obrigatorio("numero (do RPS) é obrigatório")
		}
		res, err = o.lib.ConsultarPorRps(ctx, t, p.Numero, p.Serie, p.Tipo, p.CodigoVerificacao)
	case "situacao":
		res, err = o.lib.ConsultarSituacao(ctx, t, p.Protocolo, p.NumeroLote)
	case "lote-rps":
		res, err = o.lib.ConsultarLoteRps(ctx, t, p.Protocolo, p.NumeroLote)
	default:
		return RespostaConsulta{}, httpx.NovoErro(http.StatusNotFound, "consulta_desconhecida",
			"consulta '"+tipo+"' não existe; use numero, faixa, rps, situacao ou lote-rps")
	}
	return o.respostaDaConsulta(ctx, t, p.Municipio, res, err)
}

// Distribuicao consulta a Distribuição DF-e do ADN por NSU.
//
// O cursor (NSU) vai e volta no payload: sem estado no servidor, é o cliente que
// guarda onde parou. Não paralelize a distribuição do mesmo CNPJ, sem o lock
// que existia com banco, chamadas simultâneas embaralham o cursor.
//
// O município é opcional. Informado e conhecido, a distribuição sai pela classe
// do provedor dele, como sempre saiu: em alguns a fila é a do sefin da
// prefeitura, e trocar de fila em silêncio quebraria o cursor de quem já a lê.
// Só quando essa classe não implementa a distribuição, ou sem município, a
// sessão sai por SessaoNacional, sem credenciais de prefeitura: o ADN autentica
// pelo certificado. Erro de outra natureza não cai para o ADN, porque o NSU do
// cliente é da fila do município.
func (o *Operador) Distribuicao(ctx context.Context, p PedidoConsulta) (RespostaConsulta, error) {
	if err := validarCertificado(p.Certificado); err != nil {
		return RespostaConsulta{}, err
	}
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, 0, ""); err != nil {
		return RespostaConsulta{}, err
	}
	rota, ok := RotaDoMunicipio(p.Municipio)
	if ok {
		registrarRota(ctx, rota, p.Ambiente)
		t := o.sessaoDoEmitente(p.Emitente, rota.Sessao, p.Ambiente, p.Certificado, p.Credenciais)
		res, err := o.lib.ConsultarDFe(ctx, t, cnpjConsulta(p.Emitente, rota.Sessao), p.NSU)
		if err != nil || !OperacaoNaoSuportada(res.Resposta) {
			return o.respostaDaDistribuicao(ctx, t, rota.Sessao, res, err)
		}
	}
	registrarRota(ctx, rota.nacional(motivoDistribuicao), p.Ambiente)
	t := o.sessaoDoEmitente(p.Emitente, SessaoNacional, p.Ambiente, p.Certificado, Credenciais{})
	res, err := o.lib.ConsultarDFe(ctx, t, cnpjConsulta(p.Emitente, SessaoNacional), p.NSU)
	return o.respostaDaDistribuicao(ctx, t, SessaoNacional, res, err)
}

// respostaDaDistribuicao é a respostaDaConsulta, menos a rejeição muda do ADN.
//
// O ADN pode responder REJEICAO sem nenhum erro listado: é o que faz quando
// falta o cnpjConsulta. A lib só monta [ErroN] a partir da lista, e a resposta
// chegava com código 0, sem erro e sem documento, igual à de uma fila em dia.
// O cliente seguia achando que não havia nada a baixar.
func (o *Operador) respostaDaDistribuicao(ctx context.Context, t acbr.Sessao,
	cmun string, res acbr.Result, err error) (RespostaConsulta, error) {

	if err == nil && rejeicaoSemErro(res.Resposta) {
		return RespostaConsulta{}, httpx.ErroComDetalhes(http.StatusBadGateway, "distribuicao_rejeitada",
			"o ADN rejeitou a distribuição sem informar o motivo",
			map[string]any{"resposta": fiscal.SemCaminhos(res.Resposta)})
	}
	return o.respostaDaConsulta(ctx, t, cmun, res, err)
}

// respostaDaConsulta traduz o retorno da lib: a falha, a operação que o
// provedor não implementa, ou o texto cru com o XML.
func (o *Operador) respostaDaConsulta(ctx context.Context, t acbr.Sessao,
	cmun string, res acbr.Result, err error) (RespostaConsulta, error) {

	if err != nil {
		return RespostaConsulta{}, o.erroDaLib(res, err)
	}
	if err := o.naoSuportada(ctx, t, cmun, res.Resposta, "esta consulta"); err != nil {
		return RespostaConsulta{}, err
	}
	return RespostaConsulta{Codigo: res.Codigo, Resposta: res.Resposta, XMLBase64: fiscal.Base64(res.XML)}, nil
}

// rejeicaoSemErro diz se o retorno do ADN, que a lib devolve cru em XmlRetorno,
// é uma REJEICAO com a lista de erros vazia. Retorno que não é JSON (o sefin da
// prefeitura, por exemplo) nunca é.
func rejeicaoSemErro(resposta string) bool {
	for linha := range strings.Lines(resposta) {
		corpo, ok := strings.CutPrefix(strings.TrimRight(linha, "\r\n"), "XmlRetorno=")
		if !ok {
			continue
		}
		var r struct {
			StatusProcessamento string
			Erros               []json.RawMessage
		}
		if json.Unmarshal([]byte(corpo), &r) != nil {
			return false
		}
		return r.StatusProcessamento == "REJEICAO" && len(r.Erros) == 0
	}
	return false
}

// cnpjConsulta é o CNPJ que a distribuição leva no cnpjConsulta, que o ADN
// exige: sem o parâmetro, a consulta volta REJEICAO sem erro listado, mesmo com
// o certificado do próprio CNPJ.
//
// A fila é a do ADN em toda classe que implementa a distribuição: o Padrão
// Nacional e as de API própria que herdam dele (Betha, ISSNet, Fiorilli e
// outras) reaproveitam a URL dele (ServicosPadraoNacional no
// ACBrNFSeXServicos.ini). A exceção é o município com URL própria, o sefin da
// prefeitura nos do Infisc no RS, onde o parâmetro não foi testado: ali a
// consulta continua saindo sem ele, como sempre saiu.
//
// Vazio também quando o emitente não tem 14 dígitos: a lib recusa outro tamanho
// antes de enviar.
func cnpjConsulta(e Emitente, cmun string) string {
	if tabelas.DistribuicaoPropriaNFSe(fiscal.SoDigitos(cmun)) {
		return ""
	}
	if c := fiscal.SoDigitos(e.CNPJ); len(c) == 14 {
		return c
	}
	return ""
}
