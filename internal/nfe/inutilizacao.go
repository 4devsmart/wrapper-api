package nfe

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
	"github.com/4devsmart/wrapper-api/internal/platform/inifmt"
)

const (
	// retornoDocumentoInvalido é o ErrCNPJ da lib: o CNPJ/CPF não passou no
	// dígito verificador, e nada foi enviado.
	retornoDocumentoInvalido = -15
	maxNumeroNFe             = 999_999_999
	maxSerieNFe              = 999
)

const (
	cStatInutilizacaoHomologada = 102
	// cStatInutilizacaoRepetida é o pedido de uma faixa já inutilizada. A
	// faixa está inutilizada, mas o XML que a lib monta junta o pedido com ESTA
	// rejeição: não é o procInutNFe da homologação, e não volta como se fosse.
	cStatInutilizacaoRepetida = 563
	anoMinimoInutilizacao     = 2010 // a lib escreve o ano com os dois últimos dígitos
	dicaInutilizacao          = "repetir é seguro: se a faixa já foi inutilizada, volta 563"
)

// reDocumento aceita o CPF e o CNPJ, inclusive o alfanumérico (NT 2025.001),
// que a lib já reconhece.
var reDocumento = regexp.MustCompile(`^(\d{11}|[0-9A-Z]{12}\d{2})$`)

// documentoDoPedido limpa a máscara do CNPJ/CPF do campo e confere o formato.
// O dígito verificador fica com a lib, que recusa antes de enviar.
func documentoDoPedido(campo, v string) (string, error) {
	doc := strings.ToUpper(strings.NewReplacer(".", "", "/", "", "-", "", " ", "").Replace(v))
	if !reDocumento.MatchString(doc) {
		return "", httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			campo+" é um CNPJ (14 posições) ou um CPF (11 dígitos)")
	}
	return doc, nil
}

// Inutilizar pede à SEFAZ a inutilização de uma faixa de numeração da NF-e 55.
func (o *Operador) Inutilizar(ctx context.Context, p PedidoInutilizacao) (RespostaInutilizacao, error) {
	inut, uf, err := conferirInutilizacao(p)
	if err != nil {
		return RespostaInutilizacao{}, err
	}
	if err := validarCertificado(p.Certificado); err != nil {
		return RespostaInutilizacao{}, err
	}
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, 0, ""); err != nil {
		return RespostaInutilizacao{}, err
	}
	registrar(ctx, uf, p.Ambiente)
	res, err := o.lib.Inutilizar(ctx, o.sessao(inut.CNPJCPF, uf, p.Ambiente, p.Certificado), inut)
	if err != nil {
		return RespostaInutilizacao{}, o.erroDaLibComDica(res, err, dicaInutilizacao)
	}
	switch {
	case res.Codigo == retornoDocumentoInvalido:
		return RespostaInutilizacao{}, httpx.NovoErro(http.StatusBadRequest, "pedido_invalido",
			"emitente não é um CNPJ ou CPF válido; nada foi enviado")
	case res.Codigo != 0:
		// A lib monta, assina e envia na mesma chamada.
		return RespostaInutilizacao{}, o.erroDaLibComDica(res,
			fmt.Errorf("NFE_Inutilizar retornou %d: %w", res.Codigo, acbr.ErrIndeterminado), dicaInutilizacao)
	}
	r, ok := respostaDaInutilizacao(res.Resposta)
	if !ok {
		return RespostaInutilizacao{}, o.erroDaLibComDica(res,
			fmt.Errorf("resposta da inutilização ilegível: %w", acbr.ErrIndeterminado), dicaInutilizacao)
	}
	r.UF, r.Serie, r.NumeroInicial, r.NumeroFinal, r.Ano = uf, inut.Serie, inut.NumeroInicial, inut.NumeroFinal, inut.Ano
	registrarDesfecho(ctx, r.Status, r.CStat)
	return r, nil
}

// conferirInutilizacao valida a faixa e monta o pedido da lib.
func conferirInutilizacao(p PedidoInutilizacao) (acbr.InutilizacaoNFe, string, error) {
	uf := strings.ToUpper(strings.TrimSpace(p.UF))
	cuf := inifmt.CodigoDaUF(uf)
	if cuf == 0 {
		return acbr.InutilizacaoNFe{}, "", httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"uf é obrigatória: a sigla da UF do emitente, que escolhe a SEFAZ")
	}
	doc, err := documentoDoPedido("emitente", p.Emitente)
	if err != nil {
		return acbr.InutilizacaoNFe{}, "", err
	}
	faixaValida := p.NumeroInicial >= 1 && p.NumeroInicial <= p.NumeroFinal && p.NumeroFinal <= maxNumeroNFe
	if !faixaValida {
		return acbr.InutilizacaoNFe{}, "", httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"numero_inicial e numero_final fecham a faixa: de 1 a 999999999, o inicial até o final")
	}
	// Série ausente não vira série 0: inutilizaria a faixa errada.
	if p.Serie == nil || *p.Serie < 0 || *p.Serie > maxSerieNFe {
		return acbr.InutilizacaoNFe{}, "", httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"serie é obrigatória, de 0 a 999")
	}
	ano := p.Ano
	if ano == 0 {
		ano = time.Now().In(inifmt.LocalDoCodigoUF(cuf)).Year()
	}
	if ano < anoMinimoInutilizacao || ano > 2099 {
		return acbr.InutilizacaoNFe{}, "", httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"ano é o da numeração, com 4 dígitos")
	}
	just, err := textoLivre("justificativa", p.Justificativa, 255)
	if err != nil {
		return acbr.InutilizacaoNFe{}, "", err
	}
	return acbr.InutilizacaoNFe{
		CNPJCPF:       doc,
		Justificativa: just,
		Ano:           ano,
		Modelo:        55,
		Serie:         *p.Serie,
		NumeroInicial: p.NumeroInicial,
		NumeroFinal:   p.NumeroFinal,
	}, uf, nil
}

// respostaDaInutilizacao lê a resposta de NFE_Inutilizar ([Inutilizacao]).
func respostaDaInutilizacao(resp string) (RespostaInutilizacao, bool) {
	s, ok := lerINI(resp)
	if !ok || s["inutilizacao"] == nil {
		return RespostaInutilizacao{}, false
	}
	i := s["inutilizacao"]
	r := RespostaInutilizacao{
		CStat:           inteiro(i["cstat"]),
		Motivo:          i["xmotivo"],
		DataRecebimento: i["dhrecbto"],
		Status:          "rejeitado",
	}
	switch r.CStat {
	case cStatInutilizacaoHomologada:
		r.Status = "inutilizado"
		r.Protocolo = i["nprot"]
		// A lib escreve a raiz como ProcInutNFe, com maiúscula, ao contrário
		// do leiaute: a comparação ignora a caixa.
		if x := i["xml"]; strings.Contains(strings.ToLower(x), "<procinutnfe") {
			r.XMLBase64 = fiscal.Base64(x)
		}
	case cStatInutilizacaoRepetida:
		r.Status = "inutilizado"
		r.Protocolo = i["nprot"]
	}
	return r, true
}

// statusDaInutilizacao: inutilizado 200; rejeitado 422, com o corpo completo.
func statusDaInutilizacao(r RespostaInutilizacao) int {
	if r.Status == "inutilizado" {
		return http.StatusOK
	}
	return http.StatusUnprocessableEntity
}
