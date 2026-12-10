package nfe

import (
	"context"
	"net/http"
	"strings"

	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
)

// cOrgaoAN é o Ambiente Nacional, o órgão dos eventos do destinatário.
const cOrgaoAN = 91

// tiposManifestacao liga o tipo do pedido ao tpEvento.
var tiposManifestacao = map[string]string{
	"confirmacao":     "210200",
	"ciencia":         "210210",
	"desconhecimento": "210220",
	"nao_realizada":   "210240",
}

// Manifestar envia a manifestação do destinatário (NT 2012.002).
func (o *Operador) Manifestar(ctx context.Context, p PedidoManifestacao) (RespostaEvento, error) {
	chave := fiscal.SoDigitos(p.Chave)
	if err := conferirChave(chave); err != nil {
		return RespostaEvento{}, err
	}
	tipo := strings.ToLower(strings.TrimSpace(p.Tipo))
	tp, ok := tiposManifestacao[tipo]
	if !ok {
		return RespostaEvento{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"tipo é confirmacao, ciencia, desconhecimento ou nao_realizada")
	}
	dest, err := documentoDoPedido("destinatario", p.Destinatario)
	if err != nil {
		return RespostaEvento{}, err
	}
	var detalhes [][2]string
	switch {
	case tipo == "nao_realizada":
		just, err := textoLivre("justificativa", p.Justificativa, 255)
		if err != nil {
			return RespostaEvento{}, err
		}
		detalhes = [][2]string{{"xJust", just}}
	case strings.TrimSpace(p.Justificativa) != "":
		return RespostaEvento{}, httpx.NovoErro(http.StatusBadRequest, "pedido_invalido",
			"justificativa só existe na manifestação nao_realizada")
	}
	if err := validarCertificado(p.Certificado); err != nil {
		return RespostaEvento{}, err
	}
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, 0, ""); err != nil {
		return RespostaEvento{}, err
	}
	ev := evento{chave: chave, tipo: tp, seq: 1, detalhes: detalhes, orgao: cOrgaoAN, autor: dest}
	return o.enviarEvento(ctx, ev, p.Ambiente, p.Certificado)
}
