package nfe

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidar_FixturesSaoValidas(t *testing.T) {
	arqs, _ := filepath.Glob("testdata/pedidos/*.json")
	for _, a := range arqs {
		if err := Validar(carregar(t, filepath.Base(a))); err != nil {
			t.Errorf("%s: %v", filepath.Base(a), err)
		}
	}
}

func TestValidar_RecusaEscolhasContraditorias(t *testing.T) {
	casos := []struct {
		nome   string
		mexer  func(p *PedidoEmissao)
		trecho string
	}{
		{"dois ICMS no item", func(p *PedidoEmissao) {
			p.InfNFe.Det[0].Imposto.ICMS.ICMS00 = &ICMS00{CST: "00"}
		}, "infNFe.det[0].imposto.ICMS: informe exatamente um grupo de ICMS (vieram 2)"},
		{"item sem ICMS", func(p *PedidoEmissao) {
			p.InfNFe.Det[0].Imposto.ICMS = nil
		}, "infNFe.det[0].imposto.ICMS: informe exatamente um grupo de ICMS (vieram 0)"},
		{"ICMS vazio", func(p *PedidoEmissao) {
			p.InfNFe.Det[0].Imposto.ICMS = &ICMS{}
		}, "infNFe.det[0].imposto.ICMS: informe exatamente um grupo de ICMS (vieram 0)"},
		{"dois PIS", func(p *PedidoEmissao) {
			p.InfNFe.Det[0].Imposto.PIS.PISNT = &PISNT{CST: "04"}
		}, "infNFe.det[0].imposto.PIS:"},
		{"COFINS vazio", func(p *PedidoEmissao) {
			p.InfNFe.Det[0].Imposto.COFINS = &COFINS{}
		}, "infNFe.det[0].imposto.COFINS:"},
		{"IPI sem grupo", func(p *PedidoEmissao) {
			p.InfNFe.Det[0].Imposto.IPI = &IPI{CEnq: "999"}
		}, "infNFe.det[0].imposto.IPI:"},
		{"emitente com CNPJ e CPF", func(p *PedidoEmissao) {
			p.InfNFe.Emit.CPF = "52998224725"
		}, "infNFe.emit: informe exatamente um de CNPJ ou CPF (vieram 2)"},
		{"destinatário com CPF e idEstrangeiro", func(p *PedidoEmissao) {
			p.InfNFe.Dest.IDEstrangeiro = "X1"
		}, "infNFe.dest: informe só um"},
		{"referência sem tipo", func(p *PedidoEmissao) {
			p.InfNFe.Ide.NFref = []NFref{{}}
		}, "infNFe.ide.NFref[0]: informe exatamente um"},
		{"produtor rural sem documento", func(p *PedidoEmissao) {
			p.InfNFe.Ide.NFref = []NFref{{RefNFP: &RefNFP{}}}
		}, "infNFe.ide.NFref[0].refNFP: informe exatamente um de CNPJ ou CPF"},
		{"sem itens", func(p *PedidoEmissao) {
			p.InfNFe.Det = nil
		}, "infNFe.det: informe ao menos 1"},
		{"sem pagamento", func(p *PedidoEmissao) {
			p.InfNFe.Pag.DetPag = nil
		}, "infNFe.pag.detPag: informe ao menos 1"},
		{"itens demais", func(p *PedidoEmissao) {
			for len(p.InfNFe.Det) <= maxItens {
				p.InfNFe.Det = append(p.InfNFe.Det, p.InfNFe.Det[0])
			}
		}, "infNFe.det: no máximo 990 ocorrências (vieram 991)"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			p := carregar(t, "simples.json")
			c.mexer(&p)
			err := Validar(p)
			if _, ok := errors.AsType[*ValidacaoError](err); !ok {
				t.Fatalf("quero *ValidacaoError, veio %v", err)
			}
			if !strings.Contains(err.Error(), c.trecho) {
				t.Errorf("erro não cita %q:\n%v", c.trecho, err)
			}
		})
	}
}

// Todos os problemas de uma vez: numa nota grande, um por tentativa custaria
// uma ida e volta por item.
func TestValidar_JuntaTodosOsProblemas(t *testing.T) {
	p := carregar(t, "simples.json")
	p.InfNFe.Det = append(p.InfNFe.Det, p.InfNFe.Det[0], p.InfNFe.Det[0])
	for i := range p.InfNFe.Det {
		p.InfNFe.Det[i].Imposto.ICMS = nil
	}
	p.InfNFe.Emit.CPF = "52998224725"
	ev, ok := errors.AsType[*ValidacaoError](Validar(p))
	if !ok || len(ev.Problemas) != 4 {
		t.Fatalf("quero 4 problemas (3 itens + emitente), veio %+v", ev)
	}
}
