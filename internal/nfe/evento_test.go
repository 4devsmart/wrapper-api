package nfe

import (
	"context"
	"encoding/base64"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/4devsmart/wrapper-api/internal/acbr"
)

func (l *libFalsa) Cancelar(_ context.Context, t acbr.Sessao, ini string) (acbr.Result, error) {
	return l.anota("Cancelar", t, ini)
}

const protAutorizacao = "135260000000001"

func pedidoCancelamento() PedidoCancelamento {
	return PedidoCancelamento{
		Chave:         chaveSP,
		Protocolo:     protAutorizacao,
		Justificativa: "Pedido cancelado pelo cliente antes do envio",
		Ambiente:      "homologacao",
		Certificado:   certTeste,
	}
}

func respostaEvento(cstatLote int, item string) string {
	return "[Evento]\nCStat=" + strconv.Itoa(cstatLote) + "\nXMotivo=Lote de evento processado\nidLote=1\n" + item
}

func itemEvento(cstat int, xml string) string {
	return "\n[Evento001]\ncStat=" + strconv.Itoa(cstat) + "\nXMotivo=motivo " + strconv.Itoa(cstat) +
		"\nchNFe=" + chaveSP + "\nnProt=135260000000099\ndhRegEvento=10/12/2026 09:00:00\nXML=" + xml + "\n"
}

const procEvento = `<procEventoNFe versao="1.00"><evento/><retEvento/></procEventoNFe>`

func TestCancelar_Registrado(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{Resposta: respostaEvento(128, itemEvento(135, procEvento))}}
	r, err := NovoOperador(lib).Cancelar(context.Background(), pedidoCancelamento())
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "registrado" || r.CStat != 135 || r.Protocolo != "135260000000099" ||
		r.Chave != chaveSP || r.Evento != "110111" || r.Sequencia != 1 || r.DataRegistro == "" {
		t.Errorf("resposta = %+v", r)
	}
	if xml, _ := base64.StdEncoding.DecodeString(r.XMLBase64); string(xml) != procEvento {
		t.Errorf("o procEventoNFe precisa voltar para ser guardado: %q", xml)
	}
	if statusDoEvento(r) != 200 {
		t.Errorf("registrado é 200, veio %d", statusDoEvento(r))
	}
	s := lib.sessoes[0]
	if cfg(s, "DFe", "UF") != "SP" || cfg(s, "NFe", "Ambiente") != "1" || s.PFXBase64 == "" {
		t.Errorf("sessão sem UF da chave, fora de homologação ou sem certificado: %+v", s.Config)
	}
	for _, linha := range []string{
		"[EVENTO]", "[EVENTO001]", "chNFe=" + chaveSP, "cOrgao=35", "CNPJ=" + cnpjTeste,
		"tpEvento=110111", "nSeqEvento=1", "nProt=" + protAutorizacao,
		"xJust=Pedido cancelado pelo cliente antes do envio",
	} {
		if !strings.Contains(lib.arg, linha+"\n") {
			t.Errorf("INI do evento sem %q:\n%s", linha, lib.arg)
		}
	}
	if !regexp.MustCompile(`(?m)^dhEvento=\d{2}/\d{2}/\d{4} \d{2}:\d{2}:\d{2}$`).MatchString(lib.arg) {
		t.Errorf("dhEvento fora do formato que a lib lê:\n%s", lib.arg)
	}
}

func TestCancelar_Rejeitado(t *testing.T) {
	casos := []struct {
		nome  string
		resp  string
		cstat int
	}{
		// 573: duplicidade de evento. A nota já pode estar cancelada; a
		// consulta diz.
		{"item", respostaEvento(128, itemEvento(573, "")), 573},
		// Lote recusado inteiro: não há item.
		{"lote", respostaEvento(215, ""), 215},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			lib := &libFalsa{res: acbr.Result{Resposta: c.resp}}
			r, err := NovoOperador(lib).Cancelar(context.Background(), pedidoCancelamento())
			if err != nil {
				t.Fatal(err)
			}
			if r.Status != "rejeitado" || r.CStat != c.cstat || r.XMLBase64 != "" || r.Protocolo != "" {
				t.Errorf("resposta = %+v", r)
			}
			if statusDoEvento(r) != 422 {
				t.Errorf("rejeitado é 422, veio %d", statusDoEvento(r))
			}
		})
	}
}

// O XSD do evento roda antes do envio: nada saiu, e a resposta diz isso em vez
// de mandar consultar. O texto é o da lib, com o acento em UTF-8 lido como
// Latin-1, como ela devolveu no teste contra a SEFAZ de homologação.
func TestCancelar_FalhaDeSchemaNaoEhIndeterminada(t *testing.T) {
	for _, resp := range []string{
		"Falha na validaÃ§Ã£o da Mensagem do Evento: Erro: Schema inválido --> 1761",
		"Falha na validação dos dados do Evento: 1824 - Element 'xJust'",
	} {
		lib := &libFalsa{res: acbr.Result{Codigo: -10, Resposta: resp}}
		_, err := NovoOperador(lib).Cancelar(context.Background(), pedidoCancelamento())
		if st, cod := codigoDoErro(t, err); st != 422 || cod != "schema_invalido" {
			t.Errorf("%q: = %d %s, quero 422 schema_invalido", resp, st, cod)
		}
	}
}

func TestCancelar_FalhaDaLibEhIndeterminada(t *testing.T) {
	for _, res := range []acbr.Result{{Codigo: -10, Resposta: "timeout"}, {Resposta: "lixo"}} {
		_, err := NovoOperador(&libFalsa{res: res}).Cancelar(context.Background(), pedidoCancelamento())
		if st, cod := codigoDoErro(t, err); st != 502 || cod != "desfecho_indeterminado" {
			t.Errorf("%+v: = %d %s, quero 502 desfecho_indeterminado", res, st, cod)
		}
	}
}

func TestCancelar_Recusas(t *testing.T) {
	com := func(f func(*PedidoCancelamento)) PedidoCancelamento {
		p := pedidoCancelamento()
		f(&p)
		return p
	}
	casos := []struct {
		nome   string
		p      PedidoCancelamento
		status int
		codigo string
	}{
		{"protocolo curto", com(func(p *PedidoCancelamento) { p.Protocolo = "1352600" }), 400, "campo_obrigatorio"},
		{"justificativa curta", com(func(p *PedidoCancelamento) { p.Justificativa = "  erro   " }), 400, "campo_obrigatorio"},
		{"justificativa longa", com(func(p *PedidoCancelamento) { p.Justificativa = strings.Repeat("a", 256) }), 400, "campo_obrigatorio"},
		{"fora do Latin-1", com(func(p *PedidoCancelamento) { p.Justificativa = "Erro de digitação — valor" }), 400, "pedido_invalido"},
		{"sem certificado", com(func(p *PedidoCancelamento) { p.Certificado.PFXBase64 = "" }), 400, "certificado_invalido"},
		{"NFC-e", com(func(p *PedidoCancelamento) { p.Chave = chaveCom("35", cnpjTeste, "65") }), 422, "modelo_nao_suportado"},
		{"chave curta", com(func(p *PedidoCancelamento) { p.Chave = chaveSP[:40] }), 400, "chave_invalida"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			lib := &libFalsa{}
			_, err := NovoOperador(lib).Cancelar(context.Background(), c.p)
			if st, cod := codigoDoErro(t, err); st != c.status || cod != c.codigo {
				t.Errorf("= %d %s, quero %d %s", st, cod, c.status, c.codigo)
			}
			if lib.metodo != "" {
				t.Error("pedido recusado chegou à lib")
			}
		})
	}
}

func TestJustificativa_NormalizaEspacos(t *testing.T) {
	got, err := textoLivre("justificativa", "  Nota emitida\n\tem   duplicidade  ", 255)
	if err != nil || got != "Nota emitida em duplicidade" {
		t.Errorf("= %q, %v", got, err)
	}
	// 255 caracteres de Latin-1 com acento: o limite é em caracteres, não bytes.
	if _, err := textoLivre("justificativa", strings.Repeat("ç", 255), 255); err != nil {
		t.Errorf("255 caracteres é o limite do XSD, não passa dele: %v", err)
	}
}

func pedidoCCe() PedidoCartaCorrecao {
	return PedidoCartaCorrecao{
		Chave:       chaveSP,
		Correcao:    "Endereco de entrega: Rua das Flores, 120, fundos",
		Sequencia:   3,
		Ambiente:    "homologacao",
		Certificado: certTeste,
	}
}

func TestCartaCorrecao_Registrada(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{Resposta: respostaEvento(128, itemEvento(135, procEvento))}}
	r, err := NovoOperador(lib).CartaCorrecao(context.Background(), pedidoCCe())
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "registrado" || r.Evento != "110110" || r.Sequencia != 3 || r.XMLBase64 == "" {
		t.Errorf("resposta = %+v", r)
	}
	for _, linha := range []string{
		"tpEvento=110110", "nSeqEvento=3", "cOrgao=35", "CNPJ=" + cnpjTeste,
		"xCorrecao=Endereco de entrega: Rua das Flores, 120, fundos",
		// O texto tem de ser um dos dois que o XSD admite, letra por letra.
		"xCondUso=" + condUsoCCe,
	} {
		if !strings.Contains(lib.arg, linha+"\n") {
			t.Errorf("INI da CC-e sem %q:\n%s", linha, lib.arg)
		}
	}
	if strings.Contains(lib.arg, "nProt=") || strings.Contains(lib.arg, "xJust=") {
		t.Errorf("a CC-e não leva protocolo nem justificativa:\n%s", lib.arg)
	}
}

func TestCartaCorrecao_Recusas(t *testing.T) {
	com := func(f func(*PedidoCartaCorrecao)) PedidoCartaCorrecao {
		p := pedidoCCe()
		f(&p)
		return p
	}
	casos := []struct {
		nome   string
		p      PedidoCartaCorrecao
		codigo string
	}{
		{"sem sequência", com(func(p *PedidoCartaCorrecao) { p.Sequencia = 0 }), "campo_obrigatorio"},
		{"21ª carta", com(func(p *PedidoCartaCorrecao) { p.Sequencia = 21 }), "campo_obrigatorio"},
		{"correção curta", com(func(p *PedidoCartaCorrecao) { p.Correcao = "rua errada" }), "campo_obrigatorio"},
		{"correção longa", com(func(p *PedidoCartaCorrecao) { p.Correcao = strings.Repeat("a", 1001) }), "campo_obrigatorio"},
		{"fora do Latin-1", com(func(p *PedidoCartaCorrecao) { p.Correcao = "Endereço “correto” de entrega" }), "pedido_invalido"},
		{"sem certificado", com(func(p *PedidoCartaCorrecao) { p.Certificado.Senha = "" }), "certificado_invalido"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			lib := &libFalsa{}
			_, err := NovoOperador(lib).CartaCorrecao(context.Background(), c.p)
			if st, cod := codigoDoErro(t, err); st != 400 || cod != c.codigo {
				t.Errorf("= %d %s, quero 400 %s", st, cod, c.codigo)
			}
			if lib.metodo != "" {
				t.Error("pedido recusado chegou à lib")
			}
		})
	}
	// 1000 caracteres é o limite do XSD, não passa dele.
	if _, err := textoLivre("correcao", strings.Repeat("a", 1000), 1000); err != nil {
		t.Error(err)
	}
}

func TestTextoLivre_RecusaControle(t *testing.T) {
	for _, s := range []string{"Nota emitida em\x00 duplicidade", "Nota emitida em\x1b duplicidade", "Nota emitida em\u0080 duplicidade"} {
		if _, err := textoLivre("justificativa", s, 255); err == nil {
			t.Errorf("%q passou", s)
		}
	}
}

func TestLerINI_LinhaAcimaDoTetoNaoEhResposta(t *testing.T) {
	resp := "[DistribuicaoDFe]\nultNSU=5\n[ResDFe001]\nXML=" + strings.Repeat("x", 17*1024*1024) + "\n"
	if _, ok := lerINI(resp); ok {
		t.Error("meia resposta foi aceita")
	}
}
