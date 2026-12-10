package nfe

import (
	"context"
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/4devsmart/wrapper-api/internal/acbr"
)

// libInut grava o pedido de inutilização que chegou à lib.
type libInut struct {
	libFalsa
	inut *acbr.InutilizacaoNFe
}

func (l *libInut) Inutilizar(_ context.Context, t acbr.Sessao, inut acbr.InutilizacaoNFe) (acbr.Result, error) {
	l.inut = &inut
	return l.anota("Inutilizar", t, "")
}

func pedidoInut() PedidoInutilizacao {
	return PedidoInutilizacao{
		UF: "sp", Emitente: "11.222.333/0001-81", Serie: new(1), NumeroInicial: 10, NumeroFinal: 12, Ano: 2026,
		Justificativa: "Numeracao pulada por falha no sistema emissor",
		Ambiente:      "homologacao", Certificado: certTeste,
	}
}

// procInut tem a raiz como a lib a escreve (ProcInutNFe), conferido contra a
// SEFAZ de homologação.
const procInut = `<?xml version="1.0" encoding="UTF-8"?><ProcInutNFe versao="4.00"><inutNFe/><retInutNFe/></ProcInutNFe>`

func respostaInut(cstat int, xml string) string {
	return "[Inutilizacao]\nCStat=" + strconv.Itoa(cstat) + "\nXMotivo=motivo\nNProt=135260000000123\n" +
		"DhRecbto=10/12/2026 10:00:00\nXml=" + xml + "\n"
}

func TestInutilizar_Inutilizada(t *testing.T) {
	lib := &libInut{res: acbr.Result{Resposta: respostaInut(102, procInut)}}
	r, err := NovoOperador(lib).Inutilizar(context.Background(), pedidoInut())
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "inutilizado" || r.CStat != 102 || r.Protocolo != "135260000000123" || r.UF != "SP" ||
		r.NumeroInicial != 10 || r.NumeroFinal != 12 || statusDaInutilizacao(r) != 200 {
		t.Errorf("resposta = %+v", r)
	}
	if x, _ := base64.StdEncoding.DecodeString(r.XMLBase64); string(x) != procInut {
		t.Errorf("o procInutNFe precisa voltar: %q", x)
	}
	quero := acbr.InutilizacaoNFe{
		CNPJCPF: cnpjTeste, Justificativa: "Numeracao pulada por falha no sistema emissor",
		Ano: 2026, Modelo: 55, Serie: 1, NumeroInicial: 10, NumeroFinal: 12,
	}
	if *lib.inut != quero {
		t.Errorf("pedido à lib = %+v, quero %+v", *lib.inut, quero)
	}
	s := lib.sessoes[0]
	if cfg(s, "DFe", "UF") != "SP" || cfg(s, "NFe", "Ambiente") != "1" || s.CNPJ != cnpjTeste {
		t.Errorf("sessão = %+v", s)
	}
}

func TestInutilizar_Rejeitada(t *testing.T) {
	lib := &libInut{res: acbr.Result{Resposta: respostaInut(241, procInut)}}
	r, err := NovoOperador(lib).Inutilizar(context.Background(), pedidoInut())
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "rejeitado" || r.CStat != 241 || r.Protocolo != "" || r.XMLBase64 != "" || statusDaInutilizacao(r) != 422 {
		t.Errorf("resposta = %+v", r)
	}
}

func TestInutilizar_RepetidaNaoDevolveORetornoComoProva(t *testing.T) {
	lib := &libInut{res: acbr.Result{Resposta: respostaInut(563, procInut)}}
	r, err := NovoOperador(lib).Inutilizar(context.Background(), pedidoInut())
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "inutilizado" || r.Protocolo == "" || r.XMLBase64 != "" || statusDaInutilizacao(r) != 200 {
		t.Errorf("resposta = %+v", r)
	}
}

func TestInutilizar_IndeterminadoDizQueRepetirEhSeguro(t *testing.T) {
	_, err := NovoOperador(&libInut{res: acbr.Result{Codigo: -10}}).Inutilizar(context.Background(), pedidoInut())
	if err == nil || !strings.Contains(err.Error(), "volta 563") || strings.Contains(err.Error(), "chave") {
		t.Errorf("err = %v", err)
	}
}

func TestInutilizar_AnoPadraoEhOCorrenteNaUF(t *testing.T) {
	p := pedidoInut()
	p.Ano = 0
	p.UF = "AC"
	lib := &libInut{res: acbr.Result{Resposta: respostaInut(102, "")}}
	if _, err := NovoOperador(lib).Inutilizar(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	acre := time.FixedZone("AC", -5*3600)
	if lib.inut.Ano != time.Now().In(acre).Year() {
		t.Errorf("ano = %d", lib.inut.Ano)
	}
}

func TestInutilizar_FalhasDaLib(t *testing.T) {
	casos := []struct {
		res    acbr.Result
		status int
		codigo string
	}{
		{acbr.Result{Codigo: -15, Resposta: "CNPJ inválido"}, 400, "pedido_invalido"},
		{acbr.Result{Codigo: -10, Resposta: "timeout"}, 502, "desfecho_indeterminado"},
		{acbr.Result{Resposta: "lixo"}, 502, "desfecho_indeterminado"},
	}
	for _, c := range casos {
		_, err := NovoOperador(&libInut{res: c.res}).Inutilizar(context.Background(), pedidoInut())
		if st, cod := codigoDoErro(t, err); st != c.status || cod != c.codigo {
			t.Errorf("%+v: = %d %s, quero %d %s", c.res, st, cod, c.status, c.codigo)
		}
	}
}

func TestInutilizar_Recusas(t *testing.T) {
	com := func(f func(*PedidoInutilizacao)) PedidoInutilizacao {
		p := pedidoInut()
		f(&p)
		return p
	}
	casos := map[string]PedidoInutilizacao{
		"sem UF":            com(func(p *PedidoInutilizacao) { p.UF = "" }),
		"UF inexistente":    com(func(p *PedidoInutilizacao) { p.UF = "XX" }),
		"emitente curto":    com(func(p *PedidoInutilizacao) { p.Emitente = "1122233300" }),
		"faixa invertida":   com(func(p *PedidoInutilizacao) { p.NumeroInicial, p.NumeroFinal = 12, 10 }),
		"número zero":       com(func(p *PedidoInutilizacao) { p.NumeroInicial = 0 }),
		"número grande":     com(func(p *PedidoInutilizacao) { p.NumeroFinal = 1_000_000_000 }),
		"série 1000":        com(func(p *PedidoInutilizacao) { p.Serie = new(1000) }),
		"sem série":         com(func(p *PedidoInutilizacao) { p.Serie = nil }),
		"ano com 2 dígitos": com(func(p *PedidoInutilizacao) { p.Ano = 26 }),
		"ano de 1 dígito":   com(func(p *PedidoInutilizacao) { p.Ano = 2009 }),
		"justificativa":     com(func(p *PedidoInutilizacao) { p.Justificativa = "pulei" }),
		"sem certificado":   com(func(p *PedidoInutilizacao) { p.Certificado.PFXBase64 = "" }),
	}
	for nome, p := range casos {
		t.Run(nome, func(t *testing.T) {
			lib := &libInut{}
			_, err := NovoOperador(lib).Inutilizar(context.Background(), p)
			if st, _ := codigoDoErro(t, err); st != 400 {
				t.Errorf("= %d, quero 400", st)
			}
			if lib.inut != nil {
				t.Error("pedido recusado chegou à lib")
			}
		})
	}
}

func TestInutilizar_AceitaCNPJAlfanumericoECPF(t *testing.T) {
	for _, doc := range []string{"12.ABC.345/01DE-35", "123.456.789-09"} {
		p := pedidoInut()
		p.Emitente = doc
		lib := &libInut{res: acbr.Result{Resposta: respostaInut(102, "")}}
		if _, err := NovoOperador(lib).Inutilizar(context.Background(), p); err != nil {
			t.Errorf("%s: %v", doc, err)
		}
	}
}

// --- DANFE -------------------------------------------------------------------

func (l *libFalsa) RenderizarPDF(_ context.Context, t acbr.Sessao, xml string) (acbr.Result, error) {
	return l.anota("RenderizarPDF", t, xml)
}

func TestPDF_SemCertificadoNaUFDaChave(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{PDF: []byte("%PDF-1.4")}}
	r, err := NovoOperador(lib).PDF(context.Background(), PedidoPDF{XMLBase64: b64(nfeProc(chaveSP, "d", "d"))})
	if err != nil {
		t.Fatal(err)
	}
	if pdf, _ := base64.StdEncoding.DecodeString(r.PDFBase64); string(pdf) != "%PDF-1.4" || !r.Protocolado {
		t.Errorf("resposta = %+v", r)
	}
	s := lib.sessoes[0]
	if s.PFXBase64 != "" || cfg(s, "DFe", "UF") != "SP" || cfg(s, "NFe", "Ambiente") != "1" {
		t.Errorf("sessão = %+v", s)
	}
}

func TestPDF_XMLDaGeracaoNaoEhProtocolado(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{PDF: []byte("%PDF")}}
	r, err := NovoOperador(lib).PDF(context.Background(), PedidoPDF{XMLBase64: b64(xmlNFe(chaveSP, "2"))})
	if err != nil || r.Protocolado {
		t.Errorf("= %+v, %v", r, err)
	}
}

func TestPDF_Recusas(t *testing.T) {
	for nome, c := range map[string]struct {
		p      PedidoPDF
		res    acbr.Result
		status int
		codigo string
	}{
		"sem XML":     {PedidoPDF{}, acbr.Result{}, 400, "xml_invalido"},
		"não é NF-e":  {PedidoPDF{XMLBase64: b64("<x/>")}, acbr.Result{}, 400, "xml_invalido"},
		"lib sem PDF": {PedidoPDF{XMLBase64: b64(xmlNFe(chaveSP, "2"))}, acbr.Result{}, 422, "pdf_nao_gerado"},
	} {
		t.Run(nome, func(t *testing.T) {
			_, err := NovoOperador(&libFalsa{res: c.res}).PDF(context.Background(), c.p)
			if st, cod := codigoDoErro(t, err); st != c.status || cod != c.codigo {
				t.Errorf("= %d %s, quero %d %s", st, cod, c.status, c.codigo)
			}
		})
	}
}
