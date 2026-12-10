package nfe

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
	"github.com/4devsmart/wrapper-api/internal/platform/inifmt"
)

// PDF gera o DANFE a partir do XML. A lib renderiza localmente: não fala com a
// SEFAZ, então não pede certificado nem ambiente.
func (o *Operador) PDF(ctx context.Context, p PedidoPDF) (RespostaPDF, error) {
	xml, chave, err := xmlDaGeracao(p.XMLBase64)
	if err != nil {
		return RespostaPDF{}, err
	}
	uf, ambiente := inifmt.UFDoCodigo(cufDaChave(chave)), fiscal.AmbienteDoXML(xml)
	registrar(ctx, uf, ambiente)
	res, err := o.lib.RenderizarPDF(ctx, o.sessao(documentoDaChave(chave), uf, ambiente, fiscal.Certificado{}), xml)
	if err != nil {
		return RespostaPDF{}, o.erroDaLib(res, err)
	}
	if len(res.PDF) == 0 {
		return RespostaPDF{}, httpx.NovoErro(http.StatusUnprocessableEntity, "pdf_nao_gerado", "a lib não devolveu o DANFE")
	}
	return RespostaPDF{
		PDFBase64:   base64.StdEncoding.EncodeToString(res.PDF),
		Protocolado: strings.Contains(xml, "<protNFe"),
	}, nil
}
