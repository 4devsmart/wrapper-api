package nfe

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
)

// libFalsa responde o que cada teste programa e anota as sessões recebidas.
// Embute a interface para que método não programado entre em pânico, em vez
// de responder algo plausível.
type libFalsa struct {
	acbr.NFeServico
	res     acbr.Result
	err     error
	resVal  acbr.Result
	metodo  string
	sessoes []acbr.Sessao
	arg     string
}

func (l *libFalsa) anota(m string, t acbr.Sessao, arg string) (acbr.Result, error) {
	l.metodo, l.arg = m, arg
	l.sessoes = append(l.sessoes, t)
	return l.res, l.err
}

func (l *libFalsa) MontarXML(_ context.Context, t acbr.Sessao, ini string) (acbr.Result, error) {
	return l.anota("MontarXML", t, ini)
}

func (l *libFalsa) ValidarRegras(_ context.Context, t acbr.Sessao, _ string) (acbr.Result, error) {
	l.sessoes = append(l.sessoes, t)
	return l.resVal, nil
}

func (l *libFalsa) Transmitir(_ context.Context, t acbr.Sessao, xml string) (acbr.Result, error) {
	return l.anota("Transmitir", t, xml)
}

func (l *libFalsa) Consultar(_ context.Context, t acbr.Sessao, chave string) (acbr.Result, error) {
	return l.anota("Consultar", t, chave)
}

func (l *libFalsa) ConsultarXML(_ context.Context, t acbr.Sessao, xml string) (acbr.Result, error) {
	return l.anota("ConsultarXML", t, xml)
}

func (l *libFalsa) StatusServico(_ context.Context, t acbr.Sessao) (acbr.Result, error) {
	return l.anota("StatusServico", t, "")
}

func cfg(t acbr.Sessao, secao, chave string) string {
	for _, kv := range t.Config {
		if kv.Section == secao && kv.Key == chave {
			return kv.Value
		}
	}
	return ""
}

// chaveCom monta uma chave válida (com DV) para a UF, o documento e o modelo.
func chaveCom(cuf, doc, mod string) string {
	base := cuf + "2612" + doc + mod + "001" + "000000001" + "1" + "12345678"
	for dv := range 10 {
		if c := base + strconv.Itoa(dv); chaveValida(c) {
			return c
		}
	}
	panic("sem DV")
}

const cnpjTeste = "11222333000181"

var chaveSP = chaveCom("35", cnpjTeste, "55")

func xmlNFe(chave, tpAmb string) string {
	return `<NFe xmlns="http://www.portalfiscal.inf.br/nfe"><infNFe Id="NFe` + chave +
		`" versao="4.00"><ide><tpAmb>` + tpAmb + `</tpAmb></ide></infNFe></NFe>`
}

func nfeProc(chave, digest, digVal string) string {
	return `<nfeProc><NFe><infNFe Id="NFe` + chave + `"><ide><tpAmb>2</tpAmb></ide></infNFe>` +
		`<Signature><SignedInfo><Reference><DigestValue>` + digest + `</DigestValue></Reference></SignedInfo></Signature></NFe>` +
		`<protNFe><infProt><tpAmb>2</tpAmb><chNFe>` + chave + `</chNFe><nProt>135260000000001</nProt>` +
		`<digVal>` + digVal + `</digVal><cStat>100</cStat></infProt></protNFe></nfeProc>`
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

var certTeste = fiscal.Certificado{PFXBase64: b64("pfx"), Senha: "segredo"}

func codigoDoErro(t *testing.T, err error) (int, string) {
	t.Helper()
	e, ok := errors.AsType[*httpx.Erro](err)
	if !ok {
		t.Fatalf("quero *httpx.Erro, veio %v", err)
	}
	return e.Status, e.Codigo
}

// --- gerar -------------------------------------------------------------------

func TestGerarXML_DevolveChaveSemCertificadoNaSessao(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{XML: xmlNFe(chaveSP, "2")}}
	r, err := NovoOperador(lib).GerarXML(context.Background(), carregar(t, "simples.json"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Chave != chaveSP || r.Assinado || r.Referencia != "pedido-simples-1" {
		t.Errorf("resposta = %+v", r)
	}
	if !r.Validacao.OK || !r.Validacao.Suportada {
		t.Errorf("validação vazia da lib é aprovação: %+v", r.Validacao)
	}
	for _, s := range lib.sessoes {
		if s.PFXBase64 != "" {
			t.Error("a geração abriu sessão com certificado")
		}
		if cfg(s, "DFe", "UF") != "SP" || cfg(s, "NFe", "Ambiente") != "1" {
			t.Errorf("sessão sem UF do emitente ou fora de homologação: %+v", s.Config)
		}
	}
	if !strings.Contains(lib.arg, "mod=55") {
		t.Error("o INI enviado à lib não é o do pedido")
	}
}

func TestGerarXML_RegrasDaLibVoltamNaValidacao(t *testing.T) {
	lib := &libFalsa{
		res:    acbr.Result{XML: xmlNFe(chaveSP, "2")},
		resVal: acbr.Result{Resposta: "Erro(s) nas Regras de negócios da NF-e: 1\n209-Rejeição: IE do emitente inválida\n"},
	}
	r, err := NovoOperador(lib).GerarXML(context.Background(), carregar(t, "simples.json"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Validacao.OK || len(r.Validacao.Mensagens) != 2 {
		t.Errorf("validação = %+v", r.Validacao)
	}
}

func TestGerarXML_PedidoInvalidoEh400ComTodosOsProblemas(t *testing.T) {
	p := carregar(t, "simples.json")
	p.InfNFe.Emit.CPF = "52998224725"
	p.InfNFe.Det[0].Imposto.ICMS = nil
	lib := &libFalsa{}
	_, err := NovoOperador(lib).GerarXML(context.Background(), p)
	if st, cod := codigoDoErro(t, err); st != http.StatusBadRequest || cod != "pedido_invalido" {
		t.Errorf("= %d %s", st, cod)
	}
	if lib.metodo != "" {
		t.Error("pedido inválido chegou à lib")
	}
}

// O XML que sai da geração é transmitido como está: de outro ambiente que o
// pedido, não pode sair.
func TestGerarXML_RecusaXMLDeOutroAmbiente(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{XML: xmlNFe(chaveSP, "1")}}
	_, err := NovoOperador(lib).GerarXML(context.Background(), carregar(t, "simples.json"))
	if st, cod := codigoDoErro(t, err); st != http.StatusInternalServerError || cod != "xml_divergente" {
		t.Errorf("= %d %s", st, cod)
	}
}

// --- transmitir --------------------------------------------------------------

func transmitir(t *testing.T, lib *libFalsa, xml string) (Desfecho, error) {
	t.Helper()
	return NovoOperador(lib).Transmitir(context.Background(), PedidoTransmissao{XMLBase64: b64(xml), Certificado: certTeste})
}

func respostaEnvio(cstat int, item string) string {
	return fmt.Sprintf("[Envio]\nVersao=4.00\ntpAmb=2\nCStat=%d\nXMotivo=motivo %d\nCUF=35\n%s", cstat, cstat, item)
}

func itemAutorizado(cstat int) string {
	return fmt.Sprintf("\n[NFe1]\nchDFe=%s\nnProt=135260000000001\ncStat=%d\nxMotivo=Autorizado o uso da NF-e\ndhRecbto=10/12/2026 10:00:01\n",
		chaveSP, cstat)
}

func TestTransmitir_Autorizada(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{
		Resposta: respostaEnvio(100, itemAutorizado(100)),
		XML:      nfeProc(chaveSP, "abc=", "abc="),
	}}
	d, err := transmitir(t, lib, xmlNFe(chaveSP, "2"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "autorizado" || d.Protocolo != "135260000000001" || d.Chave != chaveSP || d.XMLBase64 == "" {
		t.Errorf("desfecho = %+v", d)
	}
	s := lib.sessoes[0]
	if s.PFXBase64 == "" || cfg(s, "DFe", "UF") != "SP" || s.CNPJ != cnpjTeste {
		t.Errorf("sessão da transmissão: cert=%v UF=%q CNPJ=%q", s.PFXBase64 != "", cfg(s, "DFe", "UF"), s.CNPJ)
	}
	if fiscal.StatusDoDesfecho(d.Status) != http.StatusOK {
		t.Error("autorizada não responde 200")
	}
}

// Rejeição da nota volta com código 0 e o cStat do protNFe em [Envio], sem a
// seção da nota.
func TestTransmitir_RejeitadaSemXML(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{Resposta: respostaEnvio(539, ""), XML: xmlNFe(chaveSP, "2")}}
	d, err := transmitir(t, lib, xmlNFe(chaveSP, "2"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "rejeitado" || d.CStat != 539 || d.XMLBase64 != "" || d.Chave != chaveSP {
		t.Errorf("desfecho = %+v", d)
	}
	if fiscal.StatusDoDesfecho(d.Status) != http.StatusUnprocessableEntity {
		t.Error("rejeitada não responde 422")
	}
}

// Denegada consumiu o número: o XML vem, para ser guardado, e a resposta é 422.
func TestTransmitir_DenegadaTrazOXML(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{Resposta: respostaEnvio(301, itemAutorizado(301)), XML: nfeProc(chaveSP, "d=", "d=")}}
	d, err := transmitir(t, lib, xmlNFe(chaveSP, "2"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "denegado" || d.XMLBase64 == "" || fiscal.StatusDoDesfecho(d.Status) != http.StatusUnprocessableEntity {
		t.Errorf("desfecho = %+v", d)
	}
}

// Assinatura que não confere com o protocolo: o documento não é o
// autorizado, e não se entrega como se fosse.
func TestTransmitir_DigestDivergenteNaoEntregaXML(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{Resposta: respostaEnvio(100, itemAutorizado(100)), XML: nfeProc(chaveSP, "a=", "b=")}}
	d, err := transmitir(t, lib, xmlNFe(chaveSP, "2"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "autorizado" || d.XMLBase64 != "" || !d.XMLPendente {
		t.Errorf("desfecho = %+v", d)
	}
}

func TestTransmitir_FalhasDaLib(t *testing.T) {
	casos := []struct {
		nome   string
		res    acbr.Result
		status int
		codigo string
	}{
		// -11: o XSD recusou antes do envio. Nada saiu, e é seguro corrigir e repetir.
		{"schema", acbr.Result{Codigo: -11, Resposta: "Falha na validação"}, 422, "schema_invalido"},
		// Exceção na chamada que assina e envia: pode ter saído.
		{"excecao", acbr.Result{Codigo: -10, Resposta: "timeout"}, 502, "desfecho_indeterminado"},
		{"ilegivel", acbr.Result{Resposta: "lixo"}, 502, "desfecho_indeterminado"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			_, err := transmitir(t, &libFalsa{res: c.res}, xmlNFe(chaveSP, "2"))
			if st, cod := codigoDoErro(t, err); st != c.status || cod != c.codigo {
				t.Errorf("= %d %s, quero %d %s", st, cod, c.status, c.codigo)
			}
		})
	}
}

func TestTransmitir_Recusas(t *testing.T) {
	chave65 := chaveCom("35", cnpjTeste, "65")
	chaveDVErrado := chaveSP[:43] + strconv.Itoa((int(chaveSP[43]-'0')+1)%10)
	casos := []struct {
		nome   string
		p      PedidoTransmissao
		status int
		codigo string
	}{
		{"sem certificado", PedidoTransmissao{XMLBase64: b64(xmlNFe(chaveSP, "2"))}, 400, "certificado_invalido"},
		{"não é NF-e", PedidoTransmissao{XMLBase64: b64("<x/>"), Certificado: certTeste}, 400, "xml_invalido"},
		{"DV errado", PedidoTransmissao{XMLBase64: b64(xmlNFe(chaveDVErrado, "2")), Certificado: certTeste}, 400, "chave_invalida"},
		{"NFC-e", PedidoTransmissao{XMLBase64: b64(xmlNFe(chave65, "2")), Certificado: certTeste}, 422, "modelo_nao_suportado"},
		{"ambiente contradiz o XML", PedidoTransmissao{
			XMLBase64: b64(xmlNFe(chaveSP, "2")), Ambiente: "producao", Certificado: certTeste,
		}, 400, "ambiente_divergente"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			lib := &libFalsa{}
			_, err := NovoOperador(lib).Transmitir(context.Background(), c.p)
			if st, cod := codigoDoErro(t, err); st != c.status || cod != c.codigo {
				t.Errorf("= %d %s, quero %d %s", st, cod, c.status, c.codigo)
			}
			if lib.metodo != "" {
				t.Error("pedido recusado chegou à lib")
			}
		})
	}
}

// --- consultar ---------------------------------------------------------------

func respostaConsulta(cstat int) string {
	return fmt.Sprintf("[Consulta]\nCStat=%d\nXMotivo=m\nChNFe=%s\nNProt=135260000000001\nDhRecbto=10/12/2026 10:00:01\n", cstat, chaveSP)
}

func TestConsultar_PelaChave(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{Resposta: respostaConsulta(217)}}
	d, err := NovoOperador(lib).Consultar(context.Background(), PedidoConsulta{Chave: chaveSP, Certificado: certTeste})
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "inexistente" || lib.metodo != "Consultar" || lib.arg != chaveSP {
		t.Errorf("desfecho = %+v, método %s", d, lib.metodo)
	}
	if cfg(lib.sessoes[0], "DFe", "UF") != "SP" {
		t.Error("a UF da consulta não saiu do cUF da chave")
	}
}

// Pelo XML da geração, a autorizada volta com o nfeProc: é a recuperação de
// uma transmissão perdida.
func TestConsultar_PeloXMLRecuperaONfeProc(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{Resposta: respostaConsulta(100), XML: nfeProc(chaveSP, "z=", "z=")}}
	d, err := NovoOperador(lib).Consultar(context.Background(),
		PedidoConsulta{XMLBase64: b64(xmlNFe(chaveSP, "2")), Certificado: certTeste})
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "autorizado" || d.XMLBase64 == "" || lib.metodo != "ConsultarXML" {
		t.Errorf("desfecho = %+v, método %s", d, lib.metodo)
	}
}

func TestConsultar_ChaveOuXMLUmDosDois(t *testing.T) {
	for _, p := range []PedidoConsulta{
		{Certificado: certTeste},
		{Chave: chaveSP, XMLBase64: b64(xmlNFe(chaveSP, "2")), Certificado: certTeste},
	} {
		_, err := NovoOperador(&libFalsa{}).Consultar(context.Background(), p)
		if st, _ := codigoDoErro(t, err); st != http.StatusBadRequest {
			t.Errorf("= %d", st)
		}
	}
}

// --- status ------------------------------------------------------------------

func TestStatus(t *testing.T) {
	lib := &libFalsa{res: acbr.Result{Resposta: "[Status]\nCStat=107\nXMotivo=Servico em Operacao\nTMed=1\n"}}
	s, err := NovoOperador(lib).Status(context.Background(), PedidoStatus{UF: "mg", Certificado: certTeste})
	if err != nil {
		t.Fatal(err)
	}
	if !s.EmOperacao || s.UF != "MG" || s.Ambiente != "homologacao" || s.TempoMedio != 1 {
		t.Errorf("status = %+v", s)
	}
	if cfg(lib.sessoes[0], "DFe", "UF") != "MG" {
		t.Error("a UF do pedido não chegou à sessão")
	}
	_, err = NovoOperador(lib).Status(context.Background(), PedidoStatus{UF: "XX", Certificado: certTeste})
	if st, _ := codigoDoErro(t, err); st != http.StatusBadRequest {
		t.Errorf("UF inexistente = %d", st)
	}
}

// --- borda HTTP ----------------------------------------------------------------

// A linha de log da operação não pode levar a chave nem o CNPJ: a chave
// carrega o documento do emitente.
func TestLogDaOperacaoSemDadoDoDocumento(t *testing.T) {
	var buf bytes.Buffer
	antes := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(antes) })

	lib := &libFalsa{res: acbr.Result{Resposta: respostaEnvio(539, "")}}
	mux := &muxRouter{http.NewServeMux()}
	NovoModulo(lib).Registrar(mux)
	corpo, _ := json.Marshal(PedidoTransmissao{XMLBase64: b64(xmlNFe(chaveSP, "2")), Certificado: certTeste})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/transmissao", bytes.NewReader(corpo)))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("HTTP %d: %s", rec.Code, rec.Body)
	}
	linha := buf.String()
	for _, proibido := range []string{chaveSP, cnpjTeste, "motivo 539"} {
		if strings.Contains(linha, proibido) {
			t.Errorf("o log da operação vazou %q: %s", proibido, linha)
		}
	}
	for _, quero := range []string{`"uf":"SP"`, `"cstat":539`, `"desfecho":"rejeitado"`} {
		if !strings.Contains(linha, quero) {
			t.Errorf("o log da operação não tem %s: %s", quero, linha)
		}
	}
}

// Rota registrada e ausente da spec é rota que o cliente não descobre.
func TestRotasEstaoNaSpec(t *testing.T) {
	spec, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	r := &rotasAnotadas{}
	NovoModulo(&libFalsa{}).Registrar(r)
	if len(r.padroes) == 0 {
		t.Fatal("o módulo não registrou rota nenhuma")
	}
	for _, p := range r.padroes {
		metodo, caminho, _ := strings.Cut(p, " ")
		if !strings.Contains(string(spec), "\n  /v1/nfe"+caminho+":") {
			t.Errorf("%s /v1/nfe%s não está em api/openapi.yaml", metodo, caminho)
		}
	}
}

type rotasAnotadas struct{ padroes []string }

func (r *rotasAnotadas) Handle(p string, _ http.Handler)         { r.padroes = append(r.padroes, p) }
func (r *rotasAnotadas) HandleFunc(p string, _ http.HandlerFunc) { r.padroes = append(r.padroes, p) }

// muxRouter adapta o ServeMux ao modulo.Router (HandleFunc recebe o tipo
// nomeado http.HandlerFunc).
type muxRouter struct{ *http.ServeMux }

func (m *muxRouter) HandleFunc(p string, h http.HandlerFunc) { m.Handle(p, h) }
