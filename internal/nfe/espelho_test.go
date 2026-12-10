package nfe

import (
	"testing"

	"github.com/4devsmart/wrapper-api/internal/platform/espelho"
)

// Espelho da NF-e: do CONTRATO para o INI.
//
// O lockstep compara a biblioteca com o construtor, e nenhum dos dois é o
// contrato: um campo que existe só no modelo Go não aparece em nenhum dos dois
// conjuntos, e as duas comparações passam enquanto o dado morre na tradução.
// Aqui o modelo inteiro é preenchido e cada valor tem de reaparecer no INI.

// gruposNFe são as escolhas do leiaute: o construtor escreve UMA alternativa,
// e cada passada do espelho preenche uma diferente.
var gruposNFe = espelho.Grupos{
	"ICMS": {{
		"ICMS00", "ICMS02", "ICMS10", "ICMS15", "ICMS20", "ICMS30", "ICMS40",
		"ICMS51", "ICMS53", "ICMS60", "ICMS61", "ICMS70", "ICMS90", "ICMSPart",
		"ICMSST", "ICMSSN101", "ICMSSN102", "ICMSSN201", "ICMSSN202",
		"ICMSSN500", "ICMSSN900",
	}},
	"IPI":    {{"IPITrib", "IPINT"}},
	"PIS":    {{"PISAliq", "PISQtde", "PISNT", "PISOutr"}},
	"COFINS": {{"COFINSAliq", "COFINSQtde", "COFINSNT", "COFINSOutr"}},
	// RefNFP aparece duas vezes de propósito. Com seis alternativas, as
	// passadas que caem nele (3, 9, 15) têm todas a mesma paridade, e a escolha
	// interna entre CNPJ e CPF do produtor seria sempre a mesma: o CNPJ nunca
	// seria conferido. Sete entradas misturam a paridade.
	"NFref":        {{"RefNFe", "RefNFeSig", "RefNF", "RefNFP", "RefCTe", "RefECF", "RefNFP"}},
	"Emitente":     {{"CNPJ", "CPF"}},
	"Destinatario": {{"CNPJ", "CPF", "IDEstrangeiro"}},
	"Local":        {{"CNPJ", "CPF"}},
	"AutXML":       {{"CNPJ", "CPF"}},
	"RefNFP":       {{"CNPJ", "CPF"}},
	"Transporta":   {{"CNPJ", "CPF"}},
}

func casoNFe() espelho.Caso {
	return espelho.Caso{
		Nome:       "nfe.ToINI",
		Novo:       func() any { return &PedidoEmissao{} },
		Gerar:      func(a any) string { return ToINI(*a.(*PedidoEmissao)) },
		Grupos:     gruposNFe,
		Permitidas: "testdata/nao_espelhadas.tsv",
	}
}

func TestEspelho_NFe_ToINI(t *testing.T) {
	espelho.Conferir(t, casoNFe())
}
