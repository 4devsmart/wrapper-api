package nfse

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
	"github.com/4devsmart/wrapper-api/internal/tabelas"
)

// Operador executa as operações da NFS-e: decide o provedor, monta a sessão,
// chama a lib e traduz a resposta. Não lê nem escreve HTTP.
//
// Cada operação devolve a resposta ou um *httpx.Erro. O status HTTP viaja no
// erro porque ele é parte do contrato de cada recusa (400 é "corrija o pedido",
// 422 é "o provedor não faz isso", 502 é "consulte antes de repetir"), e
// traduzi-lo num tipo próprio só para desfazer a tradução na borda seria
// manter dois mapas iguais.
type Operador struct{ lib acbr.NFSeServico }

// NovoOperador liga as operações ao binding.
func NovoOperador(lib acbr.NFSeServico) *Operador { return &Operador{lib: lib} }

// --- gerar o XML -----------------------------------------------------------

// GerarXML monta o XML da DPS. Sem certificado, sem rede.
func (o *Operador) GerarXML(ctx context.Context, p DPSPedido) (RespostaXML, error) {
	cnpj := fiscal.SoDigitos(fiscal.Primeiro(p.InfDPS.Prest.CNPJ, p.InfDPS.Prest.CPF))
	if cnpj == "" {
		return RespostaXML{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"infDPS.prest.CNPJ é obrigatório")
	}
	cmun := MunicipioDoPedido(p)
	rota, err := o.rota(ctx, cmun)
	if err != nil {
		return RespostaXML{}, err
	}
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, 0, ""); err != nil {
		return RespostaXML{}, err
	}
	if msg := ValidarDPSDoMunicipio(cmun, p); msg != "" {
		return RespostaXML{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio", msg)
	}
	rota = rota.DaEmissao(p)
	registrarRota(ctx, rota, p.Ambiente)
	layout := rota.Layout

	t := o.sessao(cnpj, rota.Sessao, p.InfDPS.Prest.Pessoa, p.Ambiente, fiscal.Certificado{}, Credenciais{})
	xml, val, res, err := fiscal.Montar(ctx, o.lib, t, ToINIDoLayout(layout, p))
	if err != nil {
		return RespostaXML{}, o.erroDaLib(res, err)
	}
	if strings.TrimSpace(xml) == "" {
		return RespostaXML{}, httpx.ErroComDetalhes(http.StatusUnprocessableEntity, "xml_nao_montado",
			"a lib não produziu XML a partir do pedido", map[string]any{"resposta": fiscal.SemCaminhos(res.Resposta)})
	}
	if raiz, _ := RaizDoXML(xml); !LayoutConfere(layout, raiz) {
		slog.Error("nfse: XML gerado fora do layout do município",
			"municipio", cmun, "provedor", rota.Provedor(),
			"layout", layout, "raiz", raiz.Nome, "namespace", raiz.Namespace)
		return RespostaXML{}, httpx.ErroComDetalhes(http.StatusInternalServerError, "layout_divergente",
			"o XML gerado não é do layout do município; nada foi devolvido para não ser transmitido",
			map[string]any{"municipio": cmun, "provedor": rota.Provedor(), "layout": layout, "raiz": raiz})
	}
	return RespostaXML{
		IDdps:     IDdoXML(xml),
		XMLBase64: fiscal.Base64(xml),
		// O provedor assina a DPS dentro do envio: a NFS-e não expõe assinatura
		// separada. Dizer a verdade aqui evita que o cliente arquive isto achando
		// que é documento assinado.
		Assinado: false,
		Layout:   string(layout),
		Provedor: rota.Provedor(),
		// Validacao.Suportada virá false: o ACBrNFSeX não exporta validação de
		// regras de negócio. Fingir "ok" seria mentir sobre a garantia que o
		// cliente tem em mãos.
		Validacao: val,
	}, nil
}

// --- transmitir ------------------------------------------------------------

// Transmitir assina e envia a DPS já montada. É aqui que o certificado entra.
func (o *Operador) Transmitir(ctx context.Context, p PedidoTransmissao) (RespostaTransmissao, error) {
	xml, err := fiscal.XMLdeBase64("xml_b64", p.XMLBase64)
	if err != nil {
		return RespostaTransmissao{}, err
	}
	if err := validarCertificado(p.Certificado); err != nil {
		return RespostaTransmissao{}, err
	}
	rota, err := o.rota(ctx, p.Municipio)
	if err != nil {
		return RespostaTransmissao{}, err
	}
	// O XML diz em que ambiente foi montado e é ele que manda. O campo
	// ambiente só vale quando o XML não diz; vindo explícito e contradizendo o
	// XML, é recusa: eleger um vencedor em silêncio mandaria para produção quem
	// pediu homologação. Omitido, não contradiz nada (o padrão homologação é
	// só o fallback).
	tpAmb := 0
	if strings.TrimSpace(p.Ambiente) != "" {
		tpAmb = fiscal.TpAmbDoXML(xml)
	}
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, tpAmb, "o tpAmb do XML (xml_b64)"); err != nil {
		return RespostaTransmissao{}, err
	}
	ambiente := fiscal.Primeiro(fiscal.AmbienteDoXML(xml), p.Ambiente)
	rota = rota.DaDPSPronta(xml)
	registrarRota(ctx, rota, ambiente)
	t := o.sessaoDoEmitente(p.Emitente, rota.Sessao, ambiente, p.Certificado, p.Credenciais)

	res, err := o.lib.Transmitir(ctx, t, xml)
	if err != nil {
		return RespostaTransmissao{}, o.erroDaLib(res, err)
	}
	if err := o.naoSuportada(ctx, t, rota.Sessao, res.Resposta, "emissão"); err != nil {
		return RespostaTransmissao{}, err
	}

	e := ParseEnvio(res.Resposta)
	resp := RespostaTransmissao{
		Numero: e.Numero, Chave: chaveDaEmissao(e, res.XML), CodigoVerificacao: e.CodigoVerificacao,
		Protocolo: e.Protocolo, Situacao: e.Situacao,
		Status:    statusEmissao(e),
		XMLBase64: fiscal.Base64(res.XML),
		Erros:     e.Erros, Alertas: e.Alertas,
	}
	registrarDesfecho(ctx, resp.Status, e.Erros)
	return resp, nil
}

// ConsultarLote devolve o desfecho de um lote assíncrono no mesmo formato da
// transmissão: é a segunda metade dela. O cliente que recebeu "processando"
// chama isto com o protocolo até ter autorizado ou rejeitado.
//
// Na autorização o XML é o da NFS-e que o provedor devolveu na consulta, e não
// o do RPS enviado: é o documento que se guarda e de onde sai o DANFSE.
func (o *Operador) ConsultarLote(ctx context.Context, p PedidoConsulta) (RespostaTransmissao, error) {
	t, err := o.abrirConsulta(ctx, &p)
	if err != nil {
		return RespostaTransmissao{}, err
	}
	if strings.TrimSpace(p.Protocolo) == "" && strings.TrimSpace(p.NumeroLote) == "" {
		return RespostaTransmissao{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"protocolo (devolvido pela transmissão) é obrigatório")
	}
	res, err := o.lib.ConsultarLoteRps(ctx, t, p.Protocolo, p.NumeroLote)
	if err != nil {
		return RespostaTransmissao{}, o.erroDaLib(res, err)
	}
	if err := o.naoSuportada(ctx, t, p.Municipio, res.Resposta, "consulta de lote"); err != nil {
		return RespostaTransmissao{}, err
	}
	l := ParseLoteRps(res.Resposta)
	resp := RespostaTransmissao{
		Numero: l.Numero, CodigoVerificacao: l.CodigoVerificacao,
		Protocolo: fiscal.Primeiro(l.Protocolo, p.Protocolo),
		Situacao:  l.DescSituacao,
		Status:    l.Status(),
		Erros:     l.Erros, Alertas: l.Alertas,
	}
	if resp.Status == "autorizado" {
		resp.XMLBase64 = fiscal.Base64(res.XML)
		resp.Chave = ChaveDoXML(res.XML)
	}
	registrarDesfecho(ctx, resp.Status, l.Erros)
	return resp, nil
}

// --- apoio -----------------------------------------------------------------

// validarCertificado é a triagem barata do certificado, como recusa 400.
func validarCertificado(c fiscal.Certificado) error {
	if err := c.Validar(); err != nil {
		return httpx.NovoErro(http.StatusBadRequest, "certificado_invalido", err.Error())
	}
	return nil
}

// abrirConsulta confere o certificado e abre a sessão no município informado,
// que é quem decide o provedor consultado. Normaliza o ambiente e troca o
// município do pedido pelo da sessão.
func (o *Operador) abrirConsulta(ctx context.Context, p *PedidoConsulta) (acbr.Sessao, error) {
	if err := validarCertificado(p.Certificado); err != nil {
		return acbr.Sessao{}, err
	}
	rota, err := o.rota(ctx, p.Municipio)
	if err != nil {
		return acbr.Sessao{}, err
	}
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, 0, ""); err != nil {
		return acbr.Sessao{}, err
	}
	rota = rota.DaNota(p.Chave)
	registrarRota(ctx, rota, p.Ambiente)
	p.Municipio = rota.Sessao
	return o.sessaoDoEmitente(p.Emitente, p.Municipio, p.Ambiente, p.Certificado, p.Credenciais), nil
}

// rota resolve o município ou devolve a recusa. Recusar aqui é melhor do que
// mandar um XML que a prefeitura rejeitaria com mensagem obscura.
func (o *Operador) rota(ctx context.Context, cmun string) (Rota, error) {
	c := fiscal.SoDigitos(cmun)
	if c == "" {
		return Rota{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"município (código IBGE) é obrigatório: é ele que decide o provedor de NFS-e")
	}
	r, ok := RotaDoMunicipio(c)
	if !ok {
		return Rota{}, httpx.ErroComDetalhes(http.StatusUnprocessableEntity, "provedor_nao_suportado",
			"o município "+c+" não tem provedor de NFS-e conhecido nesta versão da tabela",
			map[string]any{"municipio": c})
	}
	registrarRota(ctx, r, "")
	return r, nil
}

// sessao monta a sessão a partir do prestador do próprio pedido (ao gerar).
func (o *Operador) sessao(cnpj, cmun string, prest Pessoa, ambiente string,
	cert fiscal.Certificado, cred Credenciais) acbr.Sessao {
	return o.sessaoDoEmitente(Emitente{
		CNPJ: cnpj, InscMun: prest.IM, RazaoSocial: prest.XNome,
	}, cmun, ambiente, cert, cred)
}

// sessaoDoEmitente monta a sessão nativa. O emitente vem do pedido porque não há
// cadastro no servidor: é a consequência direta de não persistir nada.
func (o *Operador) sessaoDoEmitente(e Emitente, cmun, ambiente string,
	cert fiscal.Certificado, cred Credenciais) acbr.Sessao {

	cnpj := fiscal.SoDigitos(e.CNPJ)
	t := fiscal.Sessao(cnpj, secaoACBr, ambiente, cert)
	t.Config = append(t.Config,
		acbr.ConfigKV{Section: secaoACBr, Key: "CodigoMunicipio", Value: fiscal.SoDigitos(cmun)},
		acbr.ConfigKV{Section: secaoACBr, Key: "Emitente.CNPJ", Value: cnpj},
	)
	if e.InscMun != "" {
		t.Config = append(t.Config, acbr.ConfigKV{Section: secaoACBr, Key: "Emitente.InscMun", Value: e.InscMun})
	}
	if e.RazaoSocial != "" {
		t.Config = append(t.Config, acbr.ConfigKV{Section: secaoACBr, Key: "Emitente.RazSocial", Value: e.RazaoSocial})
	}
	// Só provedores não-Padrão Nacional usam login/token de prefeitura. Decide o
	// provedor, não o layout: ABase e EL (WSChaveAcesso) e ModernizacaoPublica
	// (WSUser, WSSenha) autenticam na API própria, onde o layout é o nacional.
	if tabelas.FamiliaPorMunicipio(fiscal.SoDigitos(cmun)) != tabelas.FamiliaPadraoNacional {
		for _, kv := range []struct{ k, v string }{
			{"Emitente.WSUser", cred.Usuario},
			{"Emitente.WSSenha", cred.Senha},
			{"Emitente.WSChaveAcesso", cred.Token},
		} {
			if kv.v != "" {
				t.Config = append(t.Config, acbr.ConfigKV{Section: secaoACBr, Key: kv.k, Value: kv.v})
			}
		}
	}
	return t
}

// naoSuportada traduz o erro nativo de "provedor não implementa" num 422 claro,
// ou devolve nil quando a resposta não é esse erro.
//
// A frase importa. A anterior dizia que "o provedor deste município não oferece
// a operação por webservice", e isso é um diagnóstico ERRADO: o que a lib
// levanta é ERR_NAO_IMP ("Serviço %s não implementado para este provedor"), uma
// decisão da CLASSE do provedor dentro da biblioteca fiscal, tomada antes de
// qualquer byte sair. A prefeitura pode muito bem oferecer o serviço. Quem
// mandava o cliente ligar para a prefeitura estava sendo mandado ao lugar
// errado por nós.
//
// Os detalhes trazem o que aquele provedor DE FATO expõe, perguntado à lib
// (ObterInformacoesProvedor). É o que transforma "não dá" em "não dá, e o que
// dá é isto".
func (o *Operador) naoSuportada(ctx context.Context, t acbr.Sessao, cmun, resposta, operacao string) error {
	if !OperacaoNaoSuportada(resposta) {
		return nil
	}
	det := map[string]any{"municipio": cmun, "resposta": fiscal.SemCaminhos(resposta)}
	provedor := provedorDoMunicipio(cmun)
	alvo := "este provedor"
	if provedor != "" {
		det["provedor"] = provedor
		alvo = "o provedor " + provedor
	}
	if c, ok := o.capacidades(ctx, t); ok {
		det["servicos_do_provedor"] = c.Servicos
	}
	return httpx.ErroComDetalhes(http.StatusUnprocessableEntity, "operacao_nao_suportada",
		"a biblioteca fiscal não implementa "+operacao+" para "+alvo+
			": o limite é desta integração, não do município", det)
}

// capacidades pergunta à lib o que o provedor da sessão expõe. Best-effort: a
// resposta só enriquece um erro que já vai ser devolvido, e falhar aqui não
// pode trocar o erro real por outro.
func (o *Operador) capacidades(ctx context.Context, t acbr.Sessao) (Capacidades, bool) {
	res, err := o.lib.InformacoesProvedor(ctx, t)
	if err != nil || strings.TrimSpace(res.Resposta) == "" {
		return Capacidades{}, false
	}
	c := ParseCapacidades(res.Resposta)
	return c, len(c.Servicos) > 0
}

// erroDaLib traduz a falha do binding na recusa.
func (o *Operador) erroDaLib(res acbr.Result, err error) error {
	return fiscal.ErroDaLib("NFS-e", res, err)
}
