package fiscal

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
)

// responder escreve err como a borda HTTP escreveria, e diz se não houve erro.
func responder(w http.ResponseWriter, err error) bool {
	if err != nil {
		httpx.ResponderErro(w, err)
	}
	return err == nil
}

// --- XML que entra e sai em base64 ------------------------------------------

func TestXMLdeBase64(t *testing.T) {
	xml := `<DPS><infDPS Id="DPS35"/></DPS>`

	w := httptest.NewRecorder()
	got, err := XMLdeBase64("xml_b64", "  "+Base64(xml)+"  ")
	ok := responder(w, err)
	if !ok {
		t.Fatalf("base64 válido recusado: %s", w.Body)
	}
	if got != xml {
		t.Errorf("decodificou %q", got)
	}
}

func TestXMLdeBase64_ErrosNomeiamOCampo(t *testing.T) {
	casos := map[string]string{
		"não é base64": "isto não é base64!!",
		"vazio":        "",
		"só espaço":    Base64("   \n  "),
	}
	for nome, entrada := range casos {
		t.Run(nome, func(t *testing.T) {
			w := httptest.NewRecorder()
			if _, err := XMLdeBase64("xml_proc_b64", entrada); responder(w, err) {
				t.Fatal("passou")
			}
			if w.Code != http.StatusBadRequest {
				t.Errorf("status %d, esperava 400", w.Code)
			}
			// O nome do campo vem por parâmetro justamente porque há mais de um
			// campo base64 no contrato: dizer qual deles falhou é metade da ajuda.
			if !strings.Contains(w.Body.String(), "xml_proc_b64") {
				t.Errorf("a resposta não nomeia o campo: %s", w.Body)
			}
		})
	}
}

func TestBase64_VazioContinuaVazio(t *testing.T) {
	if Base64("") != "" {
		t.Error(`Base64("") deveria ser "", para o campo omitempty sumir da resposta`)
	}
	if _, err := base64.StdEncoding.DecodeString(Base64("x")); err != nil {
		t.Errorf("Base64 não produziu base64 válido: %v", err)
	}
}

// --- bloco aninhado ---------------------------------------------------------

type eventoDeTeste struct {
	Justificativa string `json:"justificativa"`
	Protocolo     string `json:"protocolo,omitempty"`
}

// O bloco "evento" é decodificado à parte, e precisa recusar campo desconhecido
// como o nível de cima: é assim que o cliente descobre que errou um nome, em vez
// de transmitir um evento sem o dado.
func TestDecodarAninhado(t *testing.T) {
	var e eventoDeTeste
	if msg := DecodarAninhado("evento", json.RawMessage(`{"justificativa":"erro de digitacao"}`), &e); msg != "" {
		t.Fatalf("bloco válido recusado: %s", msg)
	}
	if e.Justificativa != "erro de digitacao" {
		t.Errorf("decodificou errado: %+v", e)
	}
}

func TestDecodarAninhado_BlocoAusenteEhBlocoVazio(t *testing.T) {
	var e eventoDeTeste
	if msg := DecodarAninhado("evento", nil, &e); msg != "" {
		t.Errorf("bloco ausente deveria ser tolerado (vira {}), veio: %s", msg)
	}
}

func TestDecodarAninhado_CampoDesconhecido(t *testing.T) {
	var e eventoDeTeste
	msg := DecodarAninhado("evento", json.RawMessage(`{"justificativaa":"typo"}`), &e)
	if msg == "" {
		t.Fatal("campo desconhecido passou")
	}
	for _, quero := range []string{"evento", "justificativaa"} {
		if !strings.Contains(msg, quero) {
			t.Errorf("a mensagem não menciona %q: %s", quero, msg)
		}
	}
	if strings.Contains(msg, "json: unknown field") {
		t.Errorf("a mensagem da stdlib vazou sem tradução: %s", msg)
	}
}

func TestDecodarAninhado_JSONQuebrado(t *testing.T) {
	var e eventoDeTeste
	if msg := DecodarAninhado("evento", json.RawMessage(`{"justificativa":`), &e); msg == "" {
		t.Fatal("JSON quebrado passou")
	} else if !strings.HasPrefix(msg, "evento: ") {
		t.Errorf("a mensagem precisa dizer QUAL bloco falhou: %s", msg)
	}
}

func TestSoDigitos(t *testing.T) {
	casos := map[string]string{
		"12.345.678/0001-90": "12345678000190",
		"  55 11 9 8888 ":    "551198888",
		"sem dígito":         "",
		"":                   "",
	}
	for entrada, quero := range casos {
		if got := SoDigitos(entrada); got != quero {
			t.Errorf("SoDigitos(%q) = %q, quero %q", entrada, got, quero)
		}
	}
}

// --- desfecho para status HTTP ----------------------------------------------

// Rejeitado é 422 e não 200: o documento do cliente não passou. O corpo vai
// completo mesmo assim, porque é com o cStat e o motivo que ele corrige.
func TestStatusDoDesfecho(t *testing.T) {
	casos := map[string]int{
		"autorizado":  http.StatusOK,
		"processando": http.StatusAccepted,
		"rejeitado":   http.StatusUnprocessableEntity,
		"erro":        http.StatusBadGateway,
		"":            http.StatusBadGateway,
		"desconúnico": http.StatusBadGateway,
	}
	for status, quero := range casos {
		if got := StatusDoDesfecho(status); got != quero {
			t.Errorf("StatusDoDesfecho(%q) = %d, quero %d", status, got, quero)
		}
	}
}

func TestStatusDoEvento(t *testing.T) {
	casos := map[string]int{
		"concluido": http.StatusOK,
		"rejeitado": http.StatusUnprocessableEntity,
		"erro":      http.StatusBadGateway,
		"pendente":  http.StatusBadGateway,
	}
	for status, quero := range casos {
		if got := StatusDoEvento(status); got != quero {
			t.Errorf("StatusDoEvento(%q) = %d, quero %d", status, got, quero)
		}
	}
}

// O evento usa "concluido" e a emissão usa "autorizado": trocar um pelo outro
// devolveria 502 num caso de sucesso.
func TestStatusDoEvento_NaoConfundeComEmissao(t *testing.T) {
	if StatusDoEvento("autorizado") == http.StatusOK {
		t.Error(`"autorizado" não é desfecho de evento`)
	}
	if StatusDoDesfecho("concluido") == http.StatusOK {
		t.Error(`"concluido" não é desfecho de emissão`)
	}
}

// --- utilidades -------------------------------------------------------------

func TestPrimeiro(t *testing.T) {
	if got := Primeiro("", "  ", "a", "b"); got != "a" {
		t.Errorf("Primeiro = %q", got)
	}
	if got := Primeiro("", "   "); got != "" {
		t.Errorf("tudo em branco deveria dar vazio, veio %q", got)
	}
	if got := Primeiro(); got != "" {
		t.Errorf("sem argumento deveria dar vazio, veio %q", got)
	}
}

func TestLinhas_DescartaVaziasENormalizaCRLF(t *testing.T) {
	got := Linhas("252 - Ambiente diverge\r\n\r\n  703 - Data de emissão   \n")
	if len(got) != 2 {
		t.Fatalf("esperava 2 linhas, veio %q", got)
	}
	if got[0] != "252 - Ambiente diverge" || got[1] != "703 - Data de emissão" {
		t.Errorf("linhas = %q", got)
	}
	if Linhas("") != nil || Linhas("  \n \r\n ") != nil {
		t.Error("texto em branco deveria dar lista vazia")
	}
}

// detalhesDaLib só aparece quando a lib devolveu algo: um bloco com
// codigo:0 e resposta vazia é ruído no envelope de erro.
func TestDetalhesDaLib_OmiteQuandoNaoHaNada(t *testing.T) {
	w := httptest.NewRecorder()
	httpx.ResponderErro(w, ErroDaLib("NFS-e", acbr.Result{}, errors.New("falhou")))
	if strings.Contains(w.Body.String(), "detalhes") {
		t.Errorf("resultado vazio não deveria produzir detalhes: %s", w.Body)
	}

	w = httptest.NewRecorder()
	httpx.ResponderErro(w, ErroDaLib("NFS-e", acbr.Result{Codigo: -10, Resposta: "NFSE_CarregarINI falhou"}, errors.New("falhou")))
	for _, quero := range []string{"detalhes", "-10", "NFSE_CarregarINI"} {
		if !strings.Contains(w.Body.String(), quero) {
			t.Errorf("a resposta da lib precisa chegar ao cliente (%q): %s", quero, w.Body)
		}
	}
}

func TestXMLdeBase64_RecusaDTD(t *testing.T) {
	for _, x := range []string{
		`<!DOCTYPE x [<!ENTITY e SYSTEM "file:///etc/passwd">]><nfeProc>&e;</nfeProc>`,
		`<?xml version="1.0"?><!doctype x><x/>`,
		`<x><!ENTITY e "a"></x>`,
	} {
		if _, err := XMLdeBase64("xml_b64", Base64(x)); err == nil {
			t.Errorf("%q passou", x)
		}
	}
}

func TestSemCaminhos(t *testing.T) {
	casos := map[string]string{
		"Falha ao ler /tmp/wrapper-acbr/nfe-11222333000181-123/cert.pfx: senha": "Falha ao ler <caminho>: senha",
		"NomeArquivo=/tmp/wrapper-acbr/x/53264003-procInutNFe.xml":              "NomeArquivo=<caminho>",
		"Schema nao encontrado: /opt/acbr/Schemas/NFe/envEvento_v1.00.xsd.":     "Schema nao encontrado: <caminho>",
		`<NFe xmlns="http://www.portalfiscal.inf.br/nfe"><x/></NFe>`:            `<NFe xmlns="http://www.portalfiscal.inf.br/nfe"><x/></NFe>`,
		"cStat=215 Rejeicao: Falha no schema XML":                               "cStat=215 Rejeicao: Falha no schema XML",
		"/var/log/acbr.log": "<caminho>",
	}
	for entrada, quero := range casos {
		if got := SemCaminhos(entrada); got != quero {
			t.Errorf("SemCaminhos(%q) = %q, quero %q", entrada, got, quero)
		}
	}
}
