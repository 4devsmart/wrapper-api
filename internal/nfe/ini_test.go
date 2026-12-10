package nfe

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ini lê o INI gerado em seção -> chave -> valor, para conferir valores
// (o lockstep e o espelho só olham se a chave e o dado chegaram).
func ini(s string) map[string]map[string]string {
	out := map[string]map[string]string{}
	secao := ""
	for l := range strings.SplitSeq(s, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case l == "":
		case strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]"):
			secao = l[1 : len(l)-1]
			if out[secao] == nil {
				out[secao] = map[string]string{}
			}
		default:
			if k, v, ok := strings.Cut(l, "="); ok {
				out[secao][k] = v
			}
		}
	}
	return out
}

// carregar decodifica uma fixture recusando campo desconhecido: fixture com
// nome errado passaria a testar o modelo vazio sem ninguém perceber.
func carregar(t *testing.T, nome string) PedidoEmissao {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "pedidos", nome))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var p PedidoEmissao
	if err := dec.Decode(&p); err != nil {
		t.Fatalf("%s: %v", nome, err)
	}
	return p
}

func TestFixturesDecodificamSemCampoDesconhecido(t *testing.T) {
	arqs, err := filepath.Glob("testdata/pedidos/*.json")
	if err != nil || len(arqs) == 0 {
		t.Fatalf("nenhuma fixture: %v", err)
	}
	for _, a := range arqs {
		carregar(t, filepath.Base(a))
	}
}

func TestToINI_CabecalhoFixo(t *testing.T) {
	p := carregar(t, "simples.json")
	got := ini(ToINI(p))
	if got["infNFe"]["versao"] != "4.00" {
		t.Errorf("versao = %q, quero 4.00", got["infNFe"]["versao"])
	}
	// A biblioteca assume 65 (NFC-e) quando o mod não vem.
	if got["Identificacao"]["mod"] != "55" {
		t.Errorf("mod = %q, quero 55", got["Identificacao"]["mod"])
	}
	if got["Identificacao"]["tpAmb"] != "2" {
		t.Errorf("tpAmb = %q para homologação, quero 2", got["Identificacao"]["tpAmb"])
	}
	p.Ambiente = "producao"
	if v := ini(ToINI(p))["Identificacao"]["tpAmb"]; v != "1" {
		t.Errorf("tpAmb = %q para produção, quero 1", v)
	}
}

func TestToINI_TpNFZeroEhEntradaEAusenteFicaComABiblioteca(t *testing.T) {
	p := carregar(t, "simples.json")
	zero := 0
	p.InfNFe.Ide.TpNF = &zero
	if v, ok := ini(ToINI(p))["Identificacao"]["tpNF"]; !ok || v != "0" {
		t.Errorf("tpNF=0 (entrada) virou %q, presente=%v", v, ok)
	}
	p.InfNFe.Ide.TpNF = nil
	if v, ok := ini(ToINI(p))["Identificacao"]["tpNF"]; ok {
		t.Errorf("tpNF ausente foi escrito como %q; a biblioteca assume saída", v)
	}
}

func TestToINI_DecimaisSemArredondar(t *testing.T) {
	p := carregar(t, "simples.json")
	pr := &p.InfNFe.Det[0].Prod
	pr.QCom = 1.2345
	pr.VUnCom = 0.0000000001
	pr.VProd = 1234567.89
	got := ini(ToINI(p))["Produto001"]
	for chave, quero := range map[string]string{
		"qCom": "1,2345", "vUnCom": "0,0000000001", "vProd": "1234567,89",
	} {
		if got[chave] != quero {
			t.Errorf("%s = %q, quero %q", chave, got[chave], quero)
		}
	}
}

// Grupos que a biblioteca só lê se encontrar uma chave específica: zerada e
// omitida, o grupo inteiro sumiria do XML.
func TestToINI_ChavesDePresencaVaoMesmoZeradas(t *testing.T) {
	p := carregar(t, "simples.json")
	im := &p.InfNFe.Det[0].Imposto
	im.ICMSUFDest = &ICMSUFDest{}
	im.II = &II{}
	im.PISST = &PISST{}
	im.COFINSST = &COFINSST{}
	got := ini(ToINI(p))
	for _, sc := range []string{
		"ICMSUFDest001/vBCUFDest", "II001/vBC", "PISST001/vBC", "COFINSST001/vBC",
	} {
		secao, chave, _ := strings.Cut(sc, "/")
		if v, ok := got[secao][chave]; !ok || v != "0" {
			t.Errorf("[%s] %s = %q (presente=%v): sem ela a biblioteca descarta o grupo",
				secao, chave, v, ok)
		}
	}
}

// Cada coleção tem a sua largura de índice no leitor, e a errada é ignorada
// em silêncio.
func TestToINI_LarguraDosIndices(t *testing.T) {
	p := carregar(t, "combustivel.json")
	pr := &p.InfNFe.Det[0].Prod
	pr.GCred = []GCred{{CCredPresumido: "SP000001"}}
	pr.Comb.OrigComb = []OrigComb{{CUFOrig: "35"}}
	pr.DI = []DI{{NDI: "1", Adi: []Adi{{NAdicao: 1}}}}
	p.InfNFe.Ide.GPagAntecipado = &GPagAntecipado{RefNFe: []string{"chave"}}
	got := ini(ToINI(p))
	for _, secao := range []string{
		"gCred0011",        // item(3) + j(1)
		"origComb00101",    // item(3) + j(2)
		"gPagAntecipado01", // j(2)
		"adi001001001",     // item(3) + DI(3) + adição(3)
		"encerrante001",    // item(3)
		"Combustivel001",   // item(3)
		"Identificacao",    // sem índice
		"Transportador",    // sem índice
		"pag001",           // j(3)
		"DadosAdicionais",  // não existe: este pedido não tem infAdic
	} {
		_, ok := got[secao]
		if quer := secao != "DadosAdicionais"; ok != quer {
			t.Errorf("[%s] presente=%v, quero %v", secao, ok, quer)
		}
	}
}

// Sem o Tipo a biblioteca adivinha pelo campo preenchido, e uma NF de produtor
// (que tem IE e CNPJ) é tomada como modelo 1 se o IE vier vazio.
func TestToINI_NFrefLevaOTipo(t *testing.T) {
	p := carregar(t, "simples.json")
	p.InfNFe.Ide.NFref = []NFref{
		{RefNFe: "chave-nfe"},
		{RefNFP: &RefNFP{CUF: 35, CNPJ: "11222333000181", Mod: "04"}},
		{RefNF: &RefNF{CUF: 35, CNPJ: "11222333000181", Mod: "01"}},
		{RefCTe: "chave-cte"},
		{RefECF: &RefECF{Mod: "2D", NECF: "1", NCOO: "2"}},
	}
	got := ini(ToINI(p))
	for i, quero := range []string{"NFe", "NFP", "NF", "CTe", "ECF"} {
		secao := "NFref00" + string(rune('1'+i))
		if got[secao]["Tipo"] != quero {
			t.Errorf("[%s] Tipo = %q, quero %q", secao, got[secao]["Tipo"], quero)
		}
	}
}

// O instante informado com offset é convertido para o fuso da UF do emitente,
// que é o offset que a biblioteca carimba no XML.
func TestToINI_DhEmiNoFusoDoEmitente(t *testing.T) {
	p := carregar(t, "simples.json")
	p.InfNFe.Emit.EnderEmit.UF = "AM"
	p.InfNFe.Ide.DhEmi = "2026-12-10T12:00:00Z"
	if v := ini(ToINI(p))["Identificacao"]["dhEmi"]; v != "10/12/2026 08:00:00" {
		t.Errorf("dhEmi = %q, quero 10/12/2026 08:00:00 (Manaus, -04:00)", v)
	}
}

func TestToINI_TextoLivreNaoForjaSecao(t *testing.T) {
	p := carregar(t, "simples.json")
	p.InfNFe.Emit.XNome = "ACME\n[Emitente]\nCNPJ=00000000000000"
	got := ToINI(p)
	if strings.Contains(got, "\n[Emitente]\nCNPJ=0") {
		t.Fatalf("quebra de linha no xNome forjou seção:\n%s", got)
	}
	if v := ini(got)["Emitente"]["CNPJ"]; v != "11222333000181" {
		t.Errorf("CNPJ do emitente = %q depois da tentativa de injeção", v)
	}
}

func TestCompetencia(t *testing.T) {
	for in, quero := range map[string]string{
		"2026-12":    "01/12/2026",
		"01/12/2026": "01/12/2026", // já no formato da biblioteca: passa
		"":           "",
	} {
		if got := competencia(in); got != quero {
			t.Errorf("competencia(%q) = %q, quero %q", in, got, quero)
		}
	}
}

// O troco é da nota e vai uma vez, na primeira forma de pagamento.
func TestToINI_TrocoNaPrimeiraFormaDePagamento(t *testing.T) {
	p := carregar(t, "simples.json")
	p.InfNFe.Pag.DetPag = append(p.InfNFe.Pag.DetPag, DetPag{TPag: "03", VPag: 1})
	got := ini(ToINI(p))
	if got["pag001"]["vTroco"] != "2,5" {
		t.Errorf("[pag001] vTroco = %q, quero 2,5", got["pag001"]["vTroco"])
	}
	if _, ok := got["pag002"]["vTroco"]; ok {
		t.Error("vTroco repetido em [pag002]")
	}
}
