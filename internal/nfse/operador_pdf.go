package nfse

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
)

// PDF gera o DANFSE: por XML é render local, por chave o provedor devolve.
func (o *Operador) PDF(ctx context.Context, p PedidoPDF) (RespostaPDF, error) {
	// A sessão e o município usados sobrevivem à escolha do caminho: são eles
	// que dizem QUAL provedor recusou, quando a lib recusa.
	var (
		t    acbr.Sessao
		cmun string
		res  acbr.Result
		err  error
	)
	switch {
	case strings.TrimSpace(p.XMLBase64) != "":
		t, cmun, res, err = o.pdfDoXML(ctx, p)
	case strings.TrimSpace(p.Chave) != "":
		t, cmun, res, err = o.pdfDaChave(ctx, p)
	default:
		return RespostaPDF{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio", "informe chave ou xml_b64")
	}
	if err != nil {
		return RespostaPDF{}, err
	}
	if err := o.naoSuportada(ctx, t, cmun, res.Resposta, "geração do DANFSE"); err != nil {
		return RespostaPDF{}, err
	}
	if len(res.PDF) == 0 {
		return RespostaPDF{}, httpx.NovoErro(http.StatusUnprocessableEntity, "pdf_nao_gerado", "a lib não devolveu PDF")
	}
	return RespostaPDF{PDFBase64: base64.StdEncoding.EncodeToString(res.PDF)}, nil
}

// pdfDoXML renderiza o DANFSE localmente. Não fala com o provedor, então não
// pede certificado.
func (o *Operador) pdfDoXML(ctx context.Context, p PedidoPDF) (acbr.Sessao, string, acbr.Result, error) {
	xml, err := fiscal.XMLdeBase64("xml_b64", p.XMLBase64)
	if err != nil {
		return acbr.Sessao{}, "", acbr.Result{}, err
	}
	// O provedor precisa estar selecionado ANTES do CarregarXML: quem LÊ o
	// XML é a classe do provedor, e ela só é escolhida pelo município. Sem
	// isso a lib recusa o documento sem olhá-lo ("Nenhum provedor
	// selecionado"). O município vem do pedido; na falta dele, do próprio
	// XML, que já o carrega.
	rota, err := o.rota(ctx, fiscal.Primeiro(fiscal.SoDigitos(p.Municipio), MunicipioDoXML(xml)))
	if err != nil {
		return acbr.Sessao{}, "", acbr.Result{}, err
	}
	rota = rota.DaNota(ChaveDoXML(xml))
	registrarRota(ctx, rota, "")
	cmun := rota.Sessao
	t := fiscal.Sessao("", secaoACBr, "", fiscal.Certificado{})
	t.Config = append(t.Config, acbr.ConfigKV{Section: secaoACBr, Key: "CodigoMunicipio", Value: cmun})
	res, err := o.lib.RenderizarPDF(ctx, t, xml)
	if err != nil {
		return t, cmun, res, o.erroDaLib(ctx, res, err)
	}
	return t, cmun, res, nil
}

// pdfDaChave pede o DANFSE ao provedor (ObterDANFSE): perder o XML não é
// definitivo.
func (o *Operador) pdfDaChave(ctx context.Context, p PedidoPDF) (acbr.Sessao, string, acbr.Result, error) {
	if err := validarCertificado(p.Certificado); err != nil {
		return acbr.Sessao{}, "", acbr.Result{}, err
	}
	rota, err := o.rota(ctx, p.Municipio)
	if err != nil {
		return acbr.Sessao{}, "", acbr.Result{}, err
	}
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, 0, ""); err != nil {
		return acbr.Sessao{}, "", acbr.Result{}, err
	}
	rota = rota.DaNota(p.Chave)
	registrarRota(ctx, rota, p.Ambiente)
	cmun := rota.Sessao
	t := o.sessaoDoEmitente(p.Emitente, cmun, p.Ambiente, p.Certificado, p.Credenciais)
	res, err := o.lib.ObterPDF(ctx, t, p.Chave)
	if err != nil {
		return t, cmun, res, o.erroDaLib(ctx, res, err)
	}
	return t, cmun, res, nil
}

// Municipio diz se o município é atendido, por qual provedor e em qual layout.
// Com capacidades, pergunta à lib o que o provedor expõe e quais eventos desta
// API funcionam ali.
func (o *Operador) Municipio(ctx context.Context, codigo string, capacidades bool) map[string]any {
	codigo = fiscal.SoDigitos(codigo)
	layout, ok := LayoutDoMunicipio(codigo)
	corpo := map[string]any{
		"codigo":    codigo,
		"provedor":  provedorDoMunicipio(codigo),
		"layout":    string(layout),
		"suportado": ok,
	}
	if ok && capacidades {
		t := o.sessaoDoEmitente(Emitente{}, codigo, "", fiscal.Certificado{}, Credenciais{})
		if c, lido := o.capacidades(ctx, t); lido {
			corpo["capacidades"] = c
			corpo["operacoes"] = Operacoes(layout, c)
		}
	}
	return corpo
}
