package nfe

import (
	"sort"
	"strings"
	"testing"

	"github.com/4devsmart/wrapper-api/internal/platform/espelho"
	"github.com/4devsmart/wrapper-api/internal/platform/lockstep"
)

// Lockstep da NF-e: o INI que o construtor escreve contra as chaves que o
// leitor da biblioteca lê (testdata/lerini_chaves.tsv, gerado do fonte pinado
// por scripts/gerar-chaves-lerini.py). As duas direções:
//
//  1. chave que ESCREVEMOS e a biblioteca não lê: o dado é aceito e descartado
//     em silêncio. Não há lista de exceções para esta: chave morta se corrige;
//  2. chave que a biblioteca lê e NÃO escrevemos: campo que o cliente não tem
//     como declarar. O que já se sabe está em testdata/nao_enviadas.tsv, com o
//     motivo; o teste cobra o que aparecer depois de um bump da biblioteca.

// secoesAlias são os nomes alternativos que o leitor aceita para a mesma seção
// ([ide] para [Identificacao], [det001] para [Produto001]). Escrevemos o
// primeiro nome, e as chaves do segundo não são lacuna.
var secoesAlias = map[string]string{
	"ide":      "Identificacao",
	"emit":     "Emitente",
	"dest":     "Destinatario",
	"det":      "Produto",
	"veicProd": "Veiculo",
	"med":      "Medicamento",
	"comb":     "Combustivel",
	"LADI":     "adi",
	"Lacre":    "lacres",
	"transp":   "Transportador",
	"vol":      "Volume",
	"fat":      "Fatura",
	"dup":      "Duplicata",
	"infAdic":  "DadosAdicionais",
	"InfAdic":  "obsCont",
}

// gruposNaoSuportados são seções inteiras fora do escopo da NF-e modelo 55
// deste contrato, com o motivo.
var gruposNaoSuportados = map[string]string{
	"Avulsa":       "nota avulsa, emitida pelo fisco, não pelo contribuinte",
	"ISSQN":        "ISSQN do item (NF-e conjugada com serviço): fora do escopo da fase 1",
	"ISSQNtot":     "total do ISSQN da NF-e conjugada: fora do escopo da fase 1",
	"cana":         "aquisição de cana-de-açúcar: fora do escopo da fase 1",
	"forDia":       "aquisição de cana-de-açúcar: fora do escopo da fase 1",
	"deduc":        "aquisição de cana-de-açúcar: fora do escopo da fase 1",
	"defensivo":    "grupo agropecuário: fora do escopo da fase 1",
	"guiaTransito": "grupo agropecuário: fora do escopo da fase 1",
	"infNFeSupl":   "QR Code da NFC-e (modelo 65); a NF-e 55 não tem",
	"pgtoVinc":     "pagamento vinculado da Reforma: fora do escopo da fase 1",
}

// semIndiceComGemeaIndexada responde se a entrada é a forma SEM índice de uma
// seção da Reforma que enviamos COM índice. O gerador registra as duas formas
// porque a classe base (ACBrDFe.RTC.IniReader.pas) monta o nome com ou sem
// índice conforme quem chama; o leitor da NF-e sempre chama com o índice do
// item, e a forma sem índice é de outros documentos.
func semIndiceComGemeaIndexada(e lockstep.Entrada, nossas lockstep.Escritas) bool {
	if e.Indexada {
		return false
	}
	gemea := e
	gemea.Indexada = true
	return nossas.Enviamos(gemea)
}

func escritasNFe() lockstep.Escritas {
	return espelho.SecoesEChaves(casoNFe())
}

func snapshotNFe(t *testing.T) *lockstep.Snapshot {
	t.Helper()
	s, err := lockstep.Carregar("testdata/lerini_chaves.tsv")
	if err != nil {
		t.Fatalf("%v (rode 'make acbr-chaves')", err)
	}
	return s
}

func TestLockstep_NFe_ChavesQueEnviamosEALibIgnora(t *testing.T) {
	mortas := escritasNFe().Mortas(snapshotNFe(t))
	if len(mortas) > 0 {
		t.Errorf(`%d chave(s) que ESCREVEMOS e a biblioteca não lê: o dado é aceito e
descartado em silêncio, e a emissão parece ter funcionado. Corrija o construtor
(nome da chave ou da seção):

  %s`, len(mortas), strings.Join(mortas, "\n  "))
	}
}

func TestLockstep_NFe_ChavesDaLibQueNaoEnviamos(t *testing.T) {
	snap, nossas := snapshotNFe(t), escritasNFe()
	baseline, err := lockstep.CarregarBaseline("testdata/nao_enviadas.tsv")
	if err != nil {
		t.Fatal(err)
	}
	var novas []string
	for _, e := range snap.Entradas() {
		if nossas.Enviamos(e) || baseline[e.IDLower()] || secoesAlias[e.Secao] != "" ||
			gruposNaoSuportados[e.Secao] != "" || semIndiceComGemeaIndexada(e, nossas) {
			continue
		}
		novas = append(novas, e.ID())
	}
	sort.Strings(novas)
	if len(novas) > 0 {
		t.Errorf(`%d chave(s) que a biblioteca aceita e não enviamos, fora do baseline.

Decida cada uma: emitir no construtor (e pôr no contrato), ou acrescentar a
testdata/nao_enviadas.tsv com o motivo.

  %s`, len(novas), strings.Join(novas, "\n  "))
	}
}

// O baseline só vale enquanto cada linha descreve uma lacuna real. Linha de
// chave que passamos a enviar, ou que o leitor da biblioteca deixou de ter,
// fica desculpando nada, e a lista vira depósito sem ninguém notar.
func TestLockstep_NFe_BaselineSemSobras(t *testing.T) {
	snap, nossas := snapshotNFe(t), escritasNFe()
	baseline, err := lockstep.CarregarBaseline("testdata/nao_enviadas.tsv")
	if err != nil {
		t.Fatal(err)
	}
	vivas := map[string]bool{}
	for _, e := range snap.Entradas() {
		if !nossas.Enviamos(e) {
			vivas[e.IDLower()] = true
		}
	}
	var sobras []string
	for id := range baseline {
		if !vivas[id] {
			sobras = append(sobras, id)
		}
	}
	sort.Strings(sobras)
	if len(sobras) > 0 {
		t.Errorf("%d linha(s) de testdata/nao_enviadas.tsv que não desculpam mais nada "+
			"(a chave passou a ser enviada, ou a biblioteca não a lê mais). Remova:\n  %s",
			len(sobras), strings.Join(sobras, "\n  "))
	}
}
