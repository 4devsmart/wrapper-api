package nfe

import (
	"fmt"
	"strings"

	"github.com/4devsmart/wrapper-api/internal/platform/inifmt"
)

// Limites de ocorrência do leiaute 4.00 que o JSON não tem como expressar.
const (
	maxItens   = 990
	maxDetPag  = 100
	maxNFref   = 500
	maxAutXML  = 10
	minDetPags = 1
)

// ValidacaoError reúne os problemas de forma do pedido que o leiaute recusaria.
// Vêm todos de uma vez: numa nota de 300 itens, devolver um problema por
// tentativa custaria 300 idas e voltas.
type ValidacaoError struct {
	Problemas []string
}

func (e *ValidacaoError) Error() string {
	return "pedido de NF-e inválido: " + strings.Join(e.Problemas, "; ")
}

// Validar confere as escolhas que o modelo JSON permite e o leiaute não: dois
// grupos de ICMS no mesmo item, CNPJ e CPF juntos, uma referência sem tipo. O
// construtor não tem como recusar sozinho, e escreveria só a primeira
// alternativa, emitindo um documento diferente do pedido sem avisar.
//
// Não valida conteúdo (CST, alíquotas, totais): isso é das regras de negócio
// da SEFAZ, que a biblioteca confere com o documento montado.
func Validar(p PedidoEmissao) error {
	v := &validador{}
	inf := p.InfNFe
	v.umDe("infNFe.emit", "CNPJ ou CPF", inf.Emit.CNPJ != "", inf.Emit.CPF != "")
	// A UF do emitente vira o cUF da chave e escolhe o webservice da SEFAZ.
	if inifmt.CodigoDaUF(inf.Emit.EnderEmit.UF) == 0 {
		v.add("infNFe.emit.enderEmit.UF: informe a sigla de uma UF (veio %q)", inf.Emit.EnderEmit.UF)
	}
	if d := inf.Dest; d != nil {
		// idEstrangeiro pode ir vazio (estrangeiro sem documento), então aqui
		// só se recusa o excesso.
		v.noMaximoUm("infNFe.dest", "CNPJ, CPF ou idEstrangeiro", d.CNPJ != "", d.CPF != "", d.IDEstrangeiro != "")
	}
	v.local("infNFe.retirada", inf.Retirada)
	v.local("infNFe.entrega", inf.Entrega)
	v.limite("infNFe.autXML", len(inf.AutXML), 0, maxAutXML)
	for i, a := range inf.AutXML {
		v.umDe(fmt.Sprintf("infNFe.autXML[%d]", i), "CNPJ ou CPF", a.CNPJ != "", a.CPF != "")
	}
	v.limite("infNFe.ide.NFref", len(inf.Ide.NFref), 0, maxNFref)
	for i, r := range inf.Ide.NFref {
		v.nfRef(fmt.Sprintf("infNFe.ide.NFref[%d]", i), r)
	}
	v.limite("infNFe.det", len(inf.Det), 1, maxItens)
	for i, d := range inf.Det {
		v.imposto(fmt.Sprintf("infNFe.det[%d].imposto", i), d.Imposto)
	}
	if t := inf.Transp.Transporta; t != nil {
		v.noMaximoUm("infNFe.transp.transporta", "CNPJ ou CPF", t.CNPJ != "", t.CPF != "")
	}
	v.limite("infNFe.pag.detPag", len(inf.Pag.DetPag), minDetPags, maxDetPag)
	if len(v.problemas) > 0 {
		return &ValidacaoError{Problemas: v.problemas}
	}
	return nil
}

type validador struct {
	problemas []string
}

func (v *validador) add(format string, args ...any) {
	v.problemas = append(v.problemas, fmt.Sprintf(format, args...))
}

func contar(presentes ...bool) int {
	n := 0
	for _, p := range presentes {
		if p {
			n++
		}
	}
	return n
}

// umDe exige exatamente uma das alternativas.
func (v *validador) umDe(caminho, quais string, presentes ...bool) {
	if n := contar(presentes...); n != 1 {
		v.add("%s: informe exatamente um de %s (vieram %d)", caminho, quais, n)
	}
}

// noMaximoUm aceita nenhuma alternativa, mas não duas.
func (v *validador) noMaximoUm(caminho, quais string, presentes ...bool) {
	if n := contar(presentes...); n > 1 {
		v.add("%s: informe só um de %s (vieram %d)", caminho, quais, n)
	}
}

func (v *validador) limite(caminho string, n, minimo, maximo int) {
	switch {
	case n < minimo:
		v.add("%s: informe ao menos %d", caminho, minimo)
	case n > maximo:
		v.add("%s: no máximo %d ocorrências (vieram %d)", caminho, maximo, n)
	}
}

func (v *validador) local(caminho string, l *Local) {
	if l != nil {
		v.umDe(caminho, "CNPJ ou CPF", l.CNPJ != "", l.CPF != "")
	}
}

func (v *validador) nfRef(caminho string, r NFref) {
	v.umDe(caminho, "refNFe, refNFeSig, refNF, refNFP, refCTe ou refECF",
		r.RefNFe != "", r.RefNFeSig != "", r.RefNF != nil, r.RefNFP != nil, r.RefCTe != "", r.RefECF != nil)
	if p := r.RefNFP; p != nil {
		v.umDe(caminho+".refNFP", "CNPJ ou CPF", p.CNPJ != "", p.CPF != "")
	}
}

func (v *validador) imposto(caminho string, im Imposto) {
	n := 0
	if im.ICMS != nil {
		_, n = im.ICMS.escolhido()
	}
	if n != 1 {
		v.add("%s.ICMS: informe exatamente um grupo de ICMS (vieram %d)", caminho, n)
	}
	if ipi := im.IPI; ipi != nil {
		v.umDe(caminho+".IPI", "IPITrib ou IPINT", ipi.IPITrib != nil, ipi.IPINT != nil)
	}
	if p := im.PIS; p != nil {
		v.umDe(caminho+".PIS", "PISAliq, PISQtde, PISNT ou PISOutr",
			p.PISAliq != nil, p.PISQtde != nil, p.PISNT != nil, p.PISOutr != nil)
	}
	if c := im.COFINS; c != nil {
		v.umDe(caminho+".COFINS", "COFINSAliq, COFINSQtde, COFINSNT ou COFINSOutr",
			c.COFINSAliq != nil, c.COFINSQtde != nil, c.COFINSNT != nil, c.COFINSOutr != nil)
	}
}
