package nfe

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
	"github.com/4devsmart/wrapper-api/internal/platform/inifmt"
)

const (
	cStatDistNenhum     = 137
	cStatDistLocalizado = 138
)

var reNSU = regexp.MustCompile(`^\d{1,15}$`)

// maxNSULib é o maior NSU que a lib passa adiante: ela o lê como inteiro de 32
// bits, e acima disso troca por 0 em silêncio (recomeçaria do início).
const maxNSULib = math.MaxInt32

func nsuValido(s string) bool {
	if !reNSU.MatchString(s) {
		return false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return err == nil && n <= maxNSULib
}

// prefixosDistribuicao são as seções de documento da resposta
// (TDistribuicaoDFeResposta): resumo de NF-e ou NF-e completa, resumo de
// evento, evento completo e o retorno dele. O mesmo documento pode sair em
// duas (ProEve e InfEve): o NSU o identifica.
var prefixosDistribuicao = []string{"resdfe", "reseve", "proeve", "infeve"}

// Distribuir consulta a distribuição DF-e do Ambiente Nacional. É leitura:
// não muda nada na SEFAZ, e repetir é seguro.
func (o *Operador) Distribuir(ctx context.Context, p PedidoDistribuicao) (RespostaDistribuicao, error) {
	dist, uf, err := conferirDistribuicao(p)
	if err != nil {
		return RespostaDistribuicao{}, err
	}
	if err := validarCertificado(p.Certificado); err != nil {
		return RespostaDistribuicao{}, err
	}
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, 0, ""); err != nil {
		return RespostaDistribuicao{}, err
	}
	registrar(ctx, uf, p.Ambiente)
	res, err := o.lib.DistribuirDFe(ctx, o.sessao(dist.CNPJCPF, uf, p.Ambiente, p.Certificado), dist)
	if err != nil {
		// Leitura: a queda do worker no meio não deixa nada pela metade.
		return RespostaDistribuicao{}, o.erroDaLibComDica(res, err, "a distribuição é leitura: repetir é seguro")
	}
	switch {
	case res.Codigo == retornoDocumentoInvalido:
		return RespostaDistribuicao{}, httpx.NovoErro(http.StatusBadRequest, "pedido_invalido",
			"interessado não é um CNPJ ou CPF válido; nada foi enviado")
	case res.Codigo != 0:
		return RespostaDistribuicao{}, o.erroDaLib(res,
			fmt.Errorf("NFE_DistribuicaoDFe retornou %d", res.Codigo))
	}
	r, ok := respostaDaDistribuicao(res.Resposta)
	if !ok {
		return RespostaDistribuicao{}, o.erroDaLib(res, errors.New("resposta da distribuição ilegível"))
	}
	registrarDesfecho(ctx, r.Status, r.CStat)
	return r, nil
}

func conferirDistribuicao(p PedidoDistribuicao) (acbr.DistribuicaoNFe, string, error) {
	uf := strings.ToUpper(strings.TrimSpace(p.UF))
	cuf := inifmt.CodigoDaUF(uf)
	if cuf == 0 {
		return acbr.DistribuicaoNFe{}, "", httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"uf é obrigatória: a sigla da UF do interessado")
	}
	doc, err := documentoDoPedido("interessado", p.Interessado)
	if err != nil {
		return acbr.DistribuicaoNFe{}, "", err
	}
	d := acbr.DistribuicaoNFe{CUFAutor: cuf, CNPJCPF: doc}
	ult, nsu, chaveInformada := strings.TrimSpace(p.UltNSU), strings.TrimSpace(p.NSU), strings.TrimSpace(p.Chave)
	informados := 0
	for _, v := range []string{ult, nsu, chaveInformada} {
		if v != "" {
			informados++
		}
	}
	if informados > 1 {
		return acbr.DistribuicaoNFe{}, "", httpx.NovoErro(http.StatusBadRequest, "pedido_invalido",
			"informe só um entre ult_nsu, nsu e chave")
	}
	switch {
	case chaveInformada != "":
		chave := fiscal.SoDigitos(chaveInformada)
		if err := conferirChave(chave); err != nil {
			return acbr.DistribuicaoNFe{}, "", err
		}
		d.Chave = chave
	case nsu != "":
		if !nsuValido(nsu) {
			return acbr.DistribuicaoNFe{}, "", httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
				"nsu é numérico, até 2147483647")
		}
		d.NSU = nsu
	default:
		d.UltNSU = fiscal.Primeiro(ult, "0")
		if !nsuValido(d.UltNSU) {
			return acbr.DistribuicaoNFe{}, "", httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
				"ult_nsu é numérico, até 2147483647")
		}
	}
	return d, uf, nil
}

// respostaDaDistribuicao lê a resposta da distribuição ([DistribuicaoDFe] e as
// seções de documento), um documento por NSU, em ordem de NSU.
func respostaDaDistribuicao(resp string) (RespostaDistribuicao, bool) {
	s, ok := lerINI(resp)
	if !ok || s["distribuicaodfe"] == nil {
		return RespostaDistribuicao{}, false
	}
	d := s["distribuicaodfe"]
	r := RespostaDistribuicao{
		CStat:      inteiro(d["cstat"]),
		Motivo:     d["xmotivo"],
		UltNSU:     d["ultnsu"],
		MaxNSU:     d["maxnsu"],
		Status:     "rejeitado",
		Documentos: []DocumentoDistribuido{},
	}
	switch r.CStat {
	case cStatDistNenhum:
		r.Status = "nenhum"
	case cStatDistLocalizado:
		r.Status = "localizado"
	}
	vistos := map[string]bool{}
	nomes := make([]string, 0, len(s))
	for nome := range s {
		nomes = append(nomes, nome)
	}
	slices.Sort(nomes)
	for _, prefixo := range prefixosDistribuicao {
		for _, nome := range nomes {
			sec := s[nome]
			if !strings.HasPrefix(nome, prefixo) || sec["nsu"] == "" || vistos[sec["nsu"]] {
				continue
			}
			vistos[sec["nsu"]] = true
			r.Documentos = append(r.Documentos, DocumentoDistribuido{
				NSU:       sec["nsu"],
				Tipo:      sec["schema"],
				Chave:     sec["chdfe"],
				XMLBase64: fiscal.Base64(sec["xml"]),
			})
		}
	}
	// NSU é numérico e a lib o devolve com 15 dígitos; o comprimento primeiro
	// cobre o que vier sem os zeros.
	slices.SortFunc(r.Documentos, func(a, b DocumentoDistribuido) int {
		return cmp.Or(cmp.Compare(len(a.NSU), len(b.NSU)), strings.Compare(a.NSU, b.NSU))
	})
	return r, true
}

// statusDaDistribuicao: localizado e nenhum são 200; rejeitado é 422.
func statusDaDistribuicao(r RespostaDistribuicao) int {
	if r.Status == "rejeitado" {
		return http.StatusUnprocessableEntity
	}
	return http.StatusOK
}
