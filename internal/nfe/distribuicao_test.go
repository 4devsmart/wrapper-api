package nfe

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/4devsmart/wrapper-api/internal/acbr"
)

// --- manifestação ------------------------------------------------------------

const cnpjDestinatario = "40030122000145"

func pedidoManifestacao(tipo string) PedidoManifestacao {
	return PedidoManifestacao{
		Chave: chaveSP, Tipo: tipo, Destinatario: "40.030.122/0001-45",
		Ambiente: "homologacao", Certificado: certTeste,
	}
}

func TestManifestar_VaiAoANComODestinatario(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{Resposta: respostaEvento(128, itemEvento(135, procEvento))}}
	r, err := NovoOperador(lib).Manifestar(context.Background(), pedidoManifestacao("ciencia"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "registrado" || r.Evento != "210210" || r.Sequencia != 1 || statusDoEvento(r) != 200 {
		t.Errorf("resposta = %+v", r)
	}
	for _, linha := range []string{"chNFe=" + chaveSP, "cOrgao=91", "CNPJ=" + cnpjDestinatario, "tpEvento=210210", "nSeqEvento=1"} {
		if !strings.Contains(lib.arg, linha+"\n") {
			t.Errorf("INI sem %q:\n%s", linha, lib.arg)
		}
	}
	if strings.Contains(lib.arg, "xJust") {
		t.Errorf("ciência não leva justificativa:\n%s", lib.arg)
	}
	if lib.sessoes[0].CNPJ != cnpjDestinatario {
		t.Errorf("sessão do emitente, não do destinatário: %q", lib.sessoes[0].CNPJ)
	}
}

func TestManifestar_Tipos(t *testing.T) {
	for tipo, tp := range tiposManifestacao {
		p := pedidoManifestacao(strings.ToUpper(tipo))
		if tipo == "nao_realizada" {
			p.Justificativa = "Mercadoria devolvida sem entrada"
		}
		lib := &libFalsa{res: acbr.Result{Resposta: respostaEvento(128, itemEvento(135, ""))}}
		if _, err := NovoOperador(lib).Manifestar(context.Background(), p); err != nil {
			t.Fatalf("%s: %v", tipo, err)
		}
		if !strings.Contains(lib.arg, "tpEvento="+tp+"\n") {
			t.Errorf("%s: INI sem tpEvento %s", tipo, tp)
		}
		if tem := strings.Contains(lib.arg, "xJust=Mercadoria devolvida sem entrada\n"); tem != (tipo == "nao_realizada") {
			t.Errorf("%s: xJust presente = %v", tipo, tem)
		}
	}
}

func TestManifestar_Recusas(t *testing.T) {
	com := func(tipo string, f func(*PedidoManifestacao)) PedidoManifestacao {
		p := pedidoManifestacao(tipo)
		f(&p)
		return p
	}
	casos := map[string]PedidoManifestacao{
		"tipo desconhecido":           com("recusa", func(*PedidoManifestacao) {}),
		"sem destinatário":            com("ciencia", func(p *PedidoManifestacao) { p.Destinatario = "" }),
		"não realizada sem motivo":    com("nao_realizada", func(*PedidoManifestacao) {}),
		"justificativa fora de lugar": com("confirmacao", func(p *PedidoManifestacao) { p.Justificativa = "Mercadoria devolvida" }),
		"chave inválida":              com("ciencia", func(p *PedidoManifestacao) { p.Chave = "123" }),
	}
	for nome, p := range casos {
		t.Run(nome, func(t *testing.T) {
			lib := &libFalsa{}
			_, err := NovoOperador(lib).Manifestar(context.Background(), p)
			if st, _ := codigoDoErro(t, err); st != 400 {
				t.Errorf("= %d, quero 400", st)
			}
			if lib.metodo != "" {
				t.Error("pedido recusado chegou à lib")
			}
		})
	}
}

// --- distribuição ------------------------------------------------------------

type libDist struct {
	libFalsa
	dist *acbr.DistribuicaoNFe
}

func (l *libDist) DistribuirDFe(_ context.Context, t acbr.Sessao, d acbr.DistribuicaoNFe) (acbr.Result, error) {
	l.dist = &d
	return l.anota("DistribuirDFe", t, "")
}

func pedidoDist() PedidoDistribuicao {
	return PedidoDistribuicao{
		UF: "df", Interessado: cnpjDestinatario, Ambiente: "homologacao", Certificado: certTeste,
	}
}

const respostaDist = `[DistribuicaoDFe]
CStat=138
XMotivo=Documento localizado
ultNSU=000000000000012
maxNSU=000000000000020

[ResDFe001]
NSU=000000000000011
chDFe=35261211222333000181550010000000011482719361
schema=resNFe
XML=<resNFe>r</resNFe>

[ResDFe002]
NSU=000000000000010
chDFe=35261211222333000181550010000000021482719361
schema=procNFe
XML=<nfeProc>p</nfeProc>

[ProEve001]
NSU=000000000000012
chDFe=35261211222333000181550010000000011482719361
schema=procEventoNFe
XML=<procEventoNFe>e</procEventoNFe>

[InfEve001]
NSU=000000000000012
schema=procEventoNFe
XML=<procEventoNFe>e</procEventoNFe>
`

func TestDistribuir_Pagina(t *testing.T) {
	lib := &libDist{res: acbr.Result{Resposta: respostaDist}}
	r, err := NovoOperador(lib).Distribuir(context.Background(), pedidoDist())
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "localizado" || r.CStat != 138 || r.UltNSU != "000000000000012" || r.MaxNSU != "000000000000020" ||
		statusDaDistribuicao(r) != 200 {
		t.Errorf("resposta = %+v", r)
	}
	var nsus, tipos []string
	for _, d := range r.Documentos {
		nsus = append(nsus, d.NSU[12:])
		tipos = append(tipos, d.Tipo)
	}
	if strings.Join(nsus, ",") != "010,011,012" || strings.Join(tipos, ",") != "procNFe,resNFe,procEventoNFe" {
		t.Errorf("documentos fora de ordem ou repetidos: %v %v", nsus, tipos)
	}
	if x, _ := base64.StdEncoding.DecodeString(r.Documentos[0].XMLBase64); string(x) != "<nfeProc>p</nfeProc>" {
		t.Errorf("xml = %q", x)
	}
	quero := acbr.DistribuicaoNFe{CUFAutor: 53, CNPJCPF: cnpjDestinatario, UltNSU: "0"}
	if *lib.dist != quero {
		t.Errorf("pedido à lib = %+v, quero %+v", *lib.dist, quero)
	}
	if s := lib.sessoes[0]; s.CNPJ != cnpjDestinatario || cfg(s, "DFe", "UF") != "DF" {
		t.Errorf("sessão = %+v", s)
	}
}

func TestDistribuir_NenhumERejeitado(t *testing.T) {
	for cstat, quero := range map[string]struct {
		status string
		http   int
	}{"137": {"nenhum", 200}, "656": {"rejeitado", 422}} {
		lib := &libDist{res: acbr.Result{Resposta: "[DistribuicaoDFe]\nCStat=" + cstat + "\nultNSU=0\n"}}
		r, err := NovoOperador(lib).Distribuir(context.Background(), pedidoDist())
		if err != nil {
			t.Fatal(err)
		}
		if r.Status != quero.status || statusDaDistribuicao(r) != quero.http || r.Documentos == nil {
			t.Errorf("%s: %+v", cstat, r)
		}
	}
}

func TestDistribuir_PorNSUEPorChave(t *testing.T) {
	p := pedidoDist()
	p.NSU = "42"
	lib := &libDist{res: acbr.Result{Resposta: respostaDist}}
	if _, err := NovoOperador(lib).Distribuir(context.Background(), p); err != nil || lib.dist.NSU != "42" || lib.dist.UltNSU != "" {
		t.Errorf("por NSU: %+v, %v", lib.dist, err)
	}
	p = pedidoDist()
	p.Chave = chaveSP
	if _, err := NovoOperador(lib).Distribuir(context.Background(), p); err != nil || lib.dist.Chave != chaveSP || lib.dist.UltNSU != "" {
		t.Errorf("por chave: %+v, %v", lib.dist, err)
	}
}

func TestDistribuir_Recusas(t *testing.T) {
	com := func(f func(*PedidoDistribuicao)) PedidoDistribuicao {
		p := pedidoDist()
		f(&p)
		return p
	}
	casos := map[string]PedidoDistribuicao{
		"sem UF":               com(func(p *PedidoDistribuicao) { p.UF = "" }),
		"sem interessado":      com(func(p *PedidoDistribuicao) { p.Interessado = "" }),
		"dois critérios":       com(func(p *PedidoDistribuicao) { p.UltNSU, p.Chave = "5", chaveSP }),
		"NSU não numérico":     com(func(p *PedidoDistribuicao) { p.NSU = "abc" }),
		"ult_nsu longo":        com(func(p *PedidoDistribuicao) { p.UltNSU = "1234567890123456" }),
		"NSU acima de 32 bits": com(func(p *PedidoDistribuicao) { p.UltNSU = "3000000000" }),
		"chave curta":          com(func(p *PedidoDistribuicao) { p.Chave = "3526" }),
		"sem certificado":      com(func(p *PedidoDistribuicao) { p.Certificado.PFXBase64 = "" }),
	}
	for nome, p := range casos {
		t.Run(nome, func(t *testing.T) {
			lib := &libDist{}
			_, err := NovoOperador(lib).Distribuir(context.Background(), p)
			if st, _ := codigoDoErro(t, err); st != 400 {
				t.Errorf("= %d, quero 400", st)
			}
			if lib.dist != nil {
				t.Error("pedido recusado chegou à lib")
			}
		})
	}
}

func TestDistribuir_ChaveEmBrancoEhInicio(t *testing.T) {
	p := pedidoDist()
	p.Chave = "  "
	lib := &libDist{res: acbr.Result{Resposta: respostaDist}}
	if _, err := NovoOperador(lib).Distribuir(context.Background(), p); err != nil || lib.dist.UltNSU != "0" {
		t.Errorf("%+v, %v", lib.dist, err)
	}
}

func TestDistribuir_FalhaDaLibNaoEhIndeterminada(t *testing.T) {
	_, err := NovoOperador(&libDist{res: acbr.Result{Codigo: -10}}).Distribuir(context.Background(), pedidoDist())
	if _, cod := codigoDoErro(t, err); cod != "falha_na_lib" {
		t.Errorf("leitura não tem desfecho indeterminado: %s", cod)
	}
}

func TestDistribuir_FalhasDaLib(t *testing.T) {
	for _, c := range []struct {
		res    acbr.Result
		status int
	}{
		{acbr.Result{Codigo: -15}, 400},
		{acbr.Result{Codigo: -10, Resposta: "timeout"}, 502},
		{acbr.Result{Resposta: "[Outra]\nx=1"}, 502},
	} {
		_, err := NovoOperador(&libDist{res: c.res}).Distribuir(context.Background(), pedidoDist())
		if st, _ := codigoDoErro(t, err); st != c.status {
			t.Errorf("%+v: = %d, quero %d", c.res, st, c.status)
		}
	}
}
