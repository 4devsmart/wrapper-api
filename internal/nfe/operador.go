package nfe

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
	"github.com/4devsmart/wrapper-api/internal/platform/inifmt"
)

// secaoACBr é a seção de configuração da NF-e na ACBrLib. Modelo (55), versão
// (4.00) e formato da resposta (INI) ficam no padrão da lib.
const secaoACBr = "NFe"

// modelo55 é o único modelo deste módulo.
const modelo55 = "55"

// Operador executa as operações da NF-e: monta a sessão, chama a lib e traduz
// a resposta. Não lê nem escreve HTTP; cada recusa é um *httpx.Erro com o
// status que ela pede.
type Operador struct{ lib acbr.NFeServico }

// NovoOperador liga as operações ao binding.
func NovoOperador(lib acbr.NFeServico) *Operador { return &Operador{lib: lib} }

// --- gerar o XML -----------------------------------------------------------

// GerarXML monta o XML da NF-e e roda as regras de negócio da lib. Sem
// certificado, sem rede.
func (o *Operador) GerarXML(ctx context.Context, p PedidoEmissao) (RespostaXML, error) {
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, 0, ""); err != nil {
		return RespostaXML{}, err
	}
	if err := Validar(p); err != nil {
		if ev, ok := errors.AsType[*ValidacaoError](err); ok {
			return RespostaXML{}, httpx.ErroComDetalhes(http.StatusBadRequest, "pedido_invalido",
				"o pedido não forma uma NF-e válida no leiaute 4.00",
				map[string]any{"problemas": ev.Problemas})
		}
		return RespostaXML{}, err
	}
	emit := p.InfNFe.Emit
	uf := strings.ToUpper(strings.TrimSpace(emit.EnderEmit.UF))
	registrar(ctx, uf, p.Ambiente)
	t := o.sessao(fiscal.SoDigitos(fiscal.Primeiro(emit.CNPJ, emit.CPF)), uf, p.Ambiente, fiscal.Certificado{})

	xml, val, res, err := fiscal.Montar(ctx, o.lib, t, ToINI(p))
	if err != nil {
		return RespostaXML{}, o.erroDaLib(res, err)
	}
	chave := chaveDoXML(xml)
	if chave == "" {
		return RespostaXML{}, httpx.ErroComDetalhes(http.StatusUnprocessableEntity, "xml_nao_montado",
			"a lib não produziu a NF-e a partir do pedido", map[string]any{"resposta": fiscal.SemCaminhos(res.Resposta)})
	}
	// O que sai daqui é transmitido como está: um XML de outro modelo ou de
	// outro ambiente que o pedido seria emitido sem ninguém notar.
	if modeloDaChave(chave) != modelo55 || fiscal.AmbienteDoXML(xml) != p.Ambiente {
		return RespostaXML{}, httpx.NovoErro(http.StatusInternalServerError, "xml_divergente",
			"o XML gerado não é uma NF-e 55 do ambiente pedido; nada foi devolvido para não ser transmitido")
	}
	return RespostaXML{
		Chave:      chave,
		Referencia: p.Referencia,
		XMLBase64:  fiscal.Base64(xml),
		Validacao:  val,
	}, nil
}

// --- transmitir ------------------------------------------------------------

// Transmitir assina, valida no XSD e envia a NF-e da geração, de forma
// síncrona. O certificado entra aqui.
func (o *Operador) Transmitir(ctx context.Context, p PedidoTransmissao) (Desfecho, error) {
	xml, chave, err := xmlDaGeracao(p.XMLBase64)
	if err != nil {
		return Desfecho{}, err
	}
	if err := validarCertificado(p.Certificado); err != nil {
		return Desfecho{}, err
	}
	ambiente, err := ambienteDoXML(xml, p.Ambiente)
	if err != nil {
		return Desfecho{}, err
	}
	uf := inifmt.UFDoCodigo(cufDaChave(chave))
	registrar(ctx, uf, ambiente)
	t := o.sessao(documentoDaChave(chave), uf, ambiente, p.Certificado)

	res, err := o.lib.Transmitir(ctx, t, xml)
	if err != nil {
		return Desfecho{}, o.erroDaLib(res, err)
	}
	switch {
	case res.Codigo == retornoValidacao:
		registrarDesfecho(ctx, "schema_invalido", 0)
		return Desfecho{}, httpx.ErroComDetalhes(http.StatusUnprocessableEntity, "schema_invalido",
			"a NF-e assinada não passou no XSD; nada foi enviado à SEFAZ",
			map[string]any{"resposta": fiscal.SemCaminhos(res.Resposta)})
	case res.Codigo != 0:
		// A lib assina, valida e envia na mesma chamada, e a exceção não diz em
		// qual etapa caiu. Pode ter sido no meio do envio: tratar como
		// indeterminado é o lado seguro, porque a consulta resolve os dois casos.
		return Desfecho{}, o.erroDaLib(res, fmt.Errorf("NFE_Enviar retornou %d: %w", res.Codigo, acbr.ErrIndeterminado))
	}
	d, ok := desfechoDoEnvio(res.Resposta)
	if !ok {
		return Desfecho{}, o.erroDaLib(res, fmt.Errorf("resposta do envio ilegível: %w", acbr.ErrIndeterminado))
	}
	d.Chave = fiscal.Primeiro(d.Chave, chave)
	anexarProc(&d, res.XML)
	registrarDesfecho(ctx, d.Status, d.CStat)
	return d, nil
}

// --- consultar -------------------------------------------------------------

// Consultar pergunta à SEFAZ a situação da NF-e, pela chave ou pelo XML da
// geração. Com o XML, a nota autorizada volta com o nfeProc: é como se recupera
// uma transmissão cujo desfecho se perdeu.
func (o *Operador) Consultar(ctx context.Context, p PedidoConsulta) (Desfecho, error) {
	if err := validarCertificado(p.Certificado); err != nil {
		return Desfecho{}, err
	}
	temXML, temChave := strings.TrimSpace(p.XMLBase64) != "", strings.TrimSpace(p.Chave) != ""
	if temXML == temChave {
		return Desfecho{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"informe a chave ou o xml_b64 da geração, um dos dois")
	}
	if temXML {
		return o.consultarXML(ctx, p)
	}
	chave := fiscal.SoDigitos(p.Chave)
	if err := conferirChave(chave); err != nil {
		return Desfecho{}, err
	}
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, 0, ""); err != nil {
		return Desfecho{}, err
	}
	uf := inifmt.UFDoCodigo(cufDaChave(chave))
	registrar(ctx, uf, p.Ambiente)
	res, err := o.lib.Consultar(ctx, o.sessao(documentoDaChave(chave), uf, p.Ambiente, p.Certificado), chave)
	return o.desfechoDaConsulta(ctx, res, err, chave)
}

func (o *Operador) consultarXML(ctx context.Context, p PedidoConsulta) (Desfecho, error) {
	xml, chave, err := xmlDaGeracao(p.XMLBase64)
	if err != nil {
		return Desfecho{}, err
	}
	ambiente, err := ambienteDoXML(xml, p.Ambiente)
	if err != nil {
		return Desfecho{}, err
	}
	uf := inifmt.UFDoCodigo(cufDaChave(chave))
	registrar(ctx, uf, ambiente)
	res, err := o.lib.ConsultarXML(ctx, o.sessao(documentoDaChave(chave), uf, ambiente, p.Certificado), xml)
	d, err := o.desfechoDaConsulta(ctx, res, err, chave)
	if err == nil {
		anexarProc(&d, res.XML)
	}
	return d, err
}

func (o *Operador) desfechoDaConsulta(ctx context.Context, res acbr.Result, err error, chave string) (Desfecho, error) {
	if err != nil {
		return Desfecho{}, o.erroDaLib(res, err)
	}
	if res.Codigo != 0 {
		return Desfecho{}, o.erroDaLib(res, fmt.Errorf("NFE_Consultar retornou %d", res.Codigo))
	}
	d, ok := desfechoDaConsulta(res.Resposta)
	if !ok {
		return Desfecho{}, o.erroDaLib(res, errors.New("resposta da consulta ilegível"))
	}
	d.Chave = fiscal.Primeiro(d.Chave, chave)
	registrarDesfecho(ctx, d.Status, d.CStat)
	return d, nil
}

// --- status do serviço -----------------------------------------------------

// Status consulta se o webservice de autorização da UF está em operação.
func (o *Operador) Status(ctx context.Context, p PedidoStatus) (RespostaStatus, error) {
	uf := strings.ToUpper(strings.TrimSpace(p.UF))
	if inifmt.CodigoDaUF(uf) == 0 {
		return RespostaStatus{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"uf é obrigatória: a sigla da UF cujo webservice se quer consultar")
	}
	if err := validarCertificado(p.Certificado); err != nil {
		return RespostaStatus{}, err
	}
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, 0, ""); err != nil {
		return RespostaStatus{}, err
	}
	registrar(ctx, uf, p.Ambiente)
	res, err := o.lib.StatusServico(ctx, o.sessao("", uf, p.Ambiente, p.Certificado))
	if err != nil {
		return RespostaStatus{}, o.erroDaLib(res, err)
	}
	if res.Codigo != 0 {
		return RespostaStatus{}, o.erroDaLib(res, fmt.Errorf("NFE_StatusServico retornou %d", res.Codigo))
	}
	s, ok := statusDoServico(res.Resposta)
	if !ok {
		return RespostaStatus{}, o.erroDaLib(res, errors.New("resposta do status ilegível"))
	}
	s.UF, s.Ambiente = uf, p.Ambiente
	registrarDesfecho(ctx, "", s.CStat)
	return s, nil
}

// --- apoio -----------------------------------------------------------------

// sessao monta a sessão nativa. A UF escolhe o webservice da SEFAZ; o
// ambiente, o endereço de produção ou de homologação.
func (o *Operador) sessao(documento, uf, ambiente string, cert fiscal.Certificado) acbr.Sessao {
	t := fiscal.Sessao(documento, secaoACBr, ambiente, cert)
	t.Config = append(t.Config, acbr.ConfigKV{Section: "DFe", Key: "UF", Value: uf})
	return t
}

// xmlDaGeracao decodifica o XML do pedido e confere que é uma NF-e 55.
func xmlDaGeracao(b64 string) (xml, chave string, err error) {
	xml, err = fiscal.XMLdeBase64("xml_b64", b64)
	if err != nil {
		return "", "", err
	}
	chave = chaveDoXML(xml)
	if chave == "" {
		return "", "", httpx.NovoErro(http.StatusBadRequest, "xml_invalido",
			"xml_b64 não é uma NF-e: falta o Id do infNFe com a chave de acesso")
	}
	if err := conferirChave(chave); err != nil {
		return "", "", err
	}
	return xml, chave, nil
}

// conferirChave recusa a chave malformada e a de outro modelo.
func conferirChave(chave string) error {
	if !chaveValida(chave) {
		return httpx.NovoErro(http.StatusBadRequest, "chave_invalida",
			"a chave de acesso precisa ter 44 dígitos e o dígito verificador correto")
	}
	if inifmt.UFDoCodigo(cufDaChave(chave)) == "" {
		return httpx.NovoErro(http.StatusBadRequest, "chave_invalida",
			"a chave de acesso começa com um código de UF que não existe")
	}
	if m := modeloDaChave(chave); m != modelo55 {
		return httpx.ErroComDetalhes(http.StatusUnprocessableEntity, "modelo_nao_suportado",
			"este módulo atende só a NF-e modelo 55", map[string]any{"modelo": m})
	}
	return nil
}

// ambienteDoXML decide o ambiente pelo tpAmb do XML, com o do pedido como
// fallback. Explícito e contradizendo o XML é recusa: eleger um vencedor em
// silêncio mandaria para produção quem pediu homologação.
func ambienteDoXML(xml, pedido string) (string, error) {
	tpAmb := 0
	if strings.TrimSpace(pedido) != "" {
		tpAmb = fiscal.TpAmbDoXML(xml)
	}
	if err := fiscal.AmbienteDoPedido(&pedido, tpAmb, "o tpAmb do XML (xml_b64)"); err != nil {
		return "", err
	}
	return fiscal.Primeiro(fiscal.AmbienteDoXML(xml), pedido), nil
}

// anexarProc põe o nfeProc no desfecho quando há o que guardar e a assinatura
// confere com o protocolo. Sem isso, a nota com protocolo volta marcada como
// pendente, e o cliente recupera o nfeProc pela consulta com o XML.
func anexarProc(d *Desfecho, xml string) {
	if !temProtocolo(d.Status) {
		return
	}
	if procConfere(xml) {
		d.XMLBase64 = fiscal.Base64(xml)
		return
	}
	d.XMLPendente = true
}

// validarCertificado é a triagem barata do certificado, como recusa 400.
func validarCertificado(c fiscal.Certificado) error {
	if err := c.Validar(); err != nil {
		return httpx.NovoErro(http.StatusBadRequest, "certificado_invalido", err.Error())
	}
	return nil
}

// erroDaLib traduz a falha do binding na recusa.
func (o *Operador) erroDaLib(res acbr.Result, err error) error {
	return fiscal.ErroDaLib("NF-e", res, err)
}

// erroDaLibComDica é erroDaLib com o que fazer se o desfecho ficar
// indeterminado, para a operação que não se resolve pela consulta da chave.
func (o *Operador) erroDaLibComDica(res acbr.Result, err error, dica string) error {
	return fiscal.ErroDaLibComDica("NF-e", res, err, dica)
}
