package fiscal

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// --- ambiente: um valor, dois códigos, nunca em desacordo -------------------

// TestAmbiente_OrdinalETpAmbConcordam cobre o segundo defeito: o ordinal da
// sessão e o tpAmb do XML saíam de funções diferentes, com normalizações
// diferentes. "Producao" abria a sessão em produção e escrevia tpAmb=2 no
// documento: rejeição 252 na melhor hipótese.
func TestAmbiente_OrdinalETpAmbConcordam(t *testing.T) {
	producao := []string{"producao", "Producao", "PRODUCAO", " producao ", "PrOdUcAo"}
	homologacao := []string{"", "homologacao", "Homologacao", "HOMOLOGACAO", " homologacao "}

	for _, amb := range producao {
		if o, tp := AmbienteOrdinal(amb), TpAmb(amb); o != "0" || tp != "1" {
			t.Errorf("%q: sessão=%s tpAmb=%s, esperava produção nos dois (0 e 1)", amb, o, tp)
		}
	}
	for _, amb := range homologacao {
		if o, tp := AmbienteOrdinal(amb), TpAmb(amb); o != "1" || tp != "2" {
			t.Errorf("%q: sessão=%s tpAmb=%s, esperava homologação nos dois (1 e 2)", amb, o, tp)
		}
	}
}

func TestNormalizarAmbiente_RecusaOQueNaoReconhece(t *testing.T) {
	for _, amb := range []string{"prod", "production", "hom", "producao1", "teste"} {
		if _, ok := NormalizarAmbiente(amb); ok {
			t.Errorf("%q foi aceito; valor não reconhecido tem de ser recusado, não virar homologação", amb)
		}
	}
	for _, amb := range []string{"", "producao", "homologacao"} {
		if _, ok := NormalizarAmbiente(amb); !ok {
			t.Errorf("%q deveria ser aceito", amb)
		}
	}
}

func TestAmbienteValido_RespondeErroDoCliente(t *testing.T) {
	w := httptest.NewRecorder()
	if _, err := AmbienteValido("prod"); responder(w, err) {
		t.Fatal(`"prod" não pode passar`)
	}
	if w.Code != http.StatusBadRequest {
		t.Errorf("status %d, esperava 400", w.Code)
	}
	if !strings.Contains(w.Body.String(), "ambiente_invalido") {
		t.Errorf("o código do erro precisa ser acionável: %s", w.Body.String())
	}

	amb, err := AmbienteValido("  PRODUCAO ")
	ok := err == nil
	if !ok || amb != AmbienteProducao {
		t.Errorf("esperava %q normalizado, veio %q (ok=%v)", AmbienteProducao, amb, ok)
	}
}

// AmbienteDoXML vivia copiado em três pacotes. É decisão de SEGURANÇA: é ela
// que impede um documento de homologação de ir para o webservice de produção,
// e não tinha teste em nenhuma das três cópias.
func TestAmbienteDoXML(t *testing.T) {
	casos := map[string]string{
		`<DPS><ide><tpAmb>1</tpAmb></ide></DPS>`: AmbienteProducao,
		`<DPS><ide><tpAmb>2</tpAmb></ide></DPS>`: AmbienteHomologacao,
		"<ide><tpAmb> 1 </tpAmb></ide>":          AmbienteProducao,
		"<ide><tpAmb>\n\t2\n</tpAmb></ide>":      AmbienteHomologacao,
		`<DPS><ide><cUF>35</cUF></ide></DPS>`:    "",
		`<DPS><ide><tpAmb>9</tpAmb></ide></DPS>`: "",
		``:                                       "",
	}
	for xml, quero := range casos {
		if got := AmbienteDoXML(xml); got != quero {
			t.Errorf("AmbienteDoXML(%q) = %q, quero %q", xml, got, quero)
		}
	}
}

// A transmissão usa Primeiro(AmbienteDoXML(xml), pedido): o XML manda, e o
// pedido só vale quando o XML não diz nada. Trocar a ordem faria o cliente
// mandar para produção um documento montado em homologação.
func TestAmbienteDoXML_TemPrecedenciaSobreOPedido(t *testing.T) {
	xml := `<DPS><ide><tpAmb>2</tpAmb></ide></DPS>`
	if got := Primeiro(AmbienteDoXML(xml), AmbienteProducao); got != AmbienteHomologacao {
		t.Errorf("o pedido venceu o XML: %q", got)
	}
	if got := Primeiro(AmbienteDoXML("<sem/>"), AmbienteProducao); got != AmbienteProducao {
		t.Errorf("sem tpAmb no XML deveria valer o pedido: %q", got)
	}
}

func TestAmbienteDoPedido(t *testing.T) {
	casos := []struct {
		nome     string
		ambiente string
		tpAmb    int
		campo    string
		quero    int    // 0 = passa
		normal   string // ambiente já normalizado
	}{
		{"normaliza a grafia", " Producao ", 0, "infDPS.tpAmb", 0, AmbienteProducao},
		{"vazio vira homologação", "", 0, "infDPS.tpAmb", 0, AmbienteHomologacao},
		{"tpAmb coerente", "producao", 1, "infDPS.tpAmb", 0, AmbienteProducao},
		{"tpAmb ausente é tolerado", "producao", 0, "infDPS.tpAmb", 0, AmbienteProducao},
		{"tpAmb contradiz", "producao", 2, "infDPS.tpAmb", http.StatusBadRequest, ""},
		{"ambiente que não existe", "prod", 0, "infDPS.tpAmb", http.StatusBadRequest, ""},
		// Documento sem tpAmb no contrato (NFS-e): não há o que conferir, e um
		// valor solto não pode virar recusa.
		{"sem campo de tpAmb", "producao", 2, "", 0, AmbienteProducao},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			w := httptest.NewRecorder()
			amb := c.ambiente
			ok := responder(w, AmbienteDoPedido(&amb, c.tpAmb, c.campo))
			if c.quero == 0 {
				if !ok {
					t.Fatalf("recusado: %s", w.Body)
				}
				if amb != c.normal {
					t.Errorf("ambiente = %q, quero %q: a sessão e o documento precisam ler o mesmo", amb, c.normal)
				}
				return
			}
			if ok {
				t.Fatal("passou")
			}
			if w.Code != c.quero {
				t.Errorf("status %d, quero %d", w.Code, c.quero)
			}
		})
	}
}

// A mensagem precisa dizer ONDE está a contradição: é o caminho no payload que
// o cliente vai corrigir, e ele muda por documento.
func TestAmbienteDoPedido_MensagemNomeiaOCampo(t *testing.T) {
	w := httptest.NewRecorder()
	amb := "producao"
	responder(w, AmbienteDoPedido(&amb, 2, "infDPS.tpAmb"))
	if !strings.Contains(w.Body.String(), "infDPS.tpAmb") {
		t.Errorf("a mensagem não nomeia o campo: %s", w.Body)
	}
}
