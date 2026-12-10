package nfse

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/modulo"
	"github.com/4devsmart/wrapper-api/internal/tabelas"
)

// Municípios REAIS da tabela embutida, um por família: testar com código
// inventado esconderia justamente o roteamento, que é o que a NFS-e tem de
// diferente.
const (
	munPadraoNacional = "3304557" // Rio de Janeiro  → PadraoNacional
	munAbrasf         = "1100015" // Alta Floresta d'Oeste → WebISS (abrasf_v1_v2)
	munProprio        = "3550308" // São Paulo → ISSSaoPaulo (próprio)
	munAPIPropria     = "5300108" // Brasília → ISSNet pela API própria, que gera DPS
	munAPIPropriaCred = "4302204" // Boa Vista do Buricá → ABase pela API própria, com WSChaveAcesso
	munInfiscSefin    = "4305108" // Caxias do Sul → Infisc pela API própria, distribuição no sefin da prefeitura
	munDesconhecido   = "9999999"
)

// --- duplo do binding -------------------------------------------------------

type libFake struct {
	acbr.NFSeServico // nil: método não sobrescrito estoura, o que é bom num teste

	iniMontar, iniCancelar, iniSubstituir             string
	iniEvento, iniEmitir                              string
	xmlTransmitido, chaveDPS, chaveConsulta, chavePDF string
	sessao                                            acbr.Sessao
	sub                                               acbr.SubstituicaoNFSe

	resMontar, resTransmitir, resCancelar, resConsulta acbr.Result
	resEvento, resProvedor                             acbr.Result
	resLote                                            acbr.Result
	protocoloLote                                      string
	nsu                                                int
	municipiosDFe                                      []string
	cnpjsDFe                                           []string
	dfeNaoImplementado                                 map[string]bool
	errTransmitir, errDFe                              error
}

// ConsultarDFe responde como a lib responde por classe: no município marcado
// em dfeNaoImplementado, o ERR_NAO_IMP que sai antes de qualquer byte.
func (f *libFake) ConsultarDFe(_ context.Context, t acbr.Sessao, cnpj string, nsu int) (acbr.Result, error) {
	f.nsu, f.sessao = nsu, t
	f.cnpjsDFe = append(f.cnpjsDFe, cnpj)
	cmun := cfgDaSessao(t, "CodigoMunicipio")
	f.municipiosDFe = append(f.municipiosDFe, cmun)
	if f.dfeNaoImplementado[cmun] {
		return acbr.Result{Resposta: "Serviço Consultar DFe não implementado para este provedor"}, nil
	}
	return f.resConsulta, f.errDFe
}

func (f *libFake) ConsultarLoteRps(_ context.Context, t acbr.Sessao, protocolo, _ string) (acbr.Result, error) {
	f.protocoloLote, f.sessao = protocolo, t
	return f.resLote, nil
}

func (f *libFake) Emitir(_ context.Context, t acbr.Sessao, ini string) (acbr.Result, error) {
	f.iniEmitir, f.sessao = ini, t
	return f.resTransmitir, nil
}

func (f *libFake) EnviarEvento(_ context.Context, t acbr.Sessao, ini string) (acbr.Result, error) {
	f.iniEvento, f.sessao = ini, t
	return f.resEvento, nil
}

// InformacoesProvedor NÃO registra o sessao: ela é chamada DEPOIS da operação,
// para enriquecer um erro, e sobrescrever f.sessao aqui apagaria a sessão que os
// testes da operação conferem.
func (f *libFake) InformacoesProvedor(context.Context, acbr.Sessao) (acbr.Result, error) {
	return f.resProvedor, nil
}

func (f *libFake) MontarXML(_ context.Context, t acbr.Sessao, ini string) (acbr.Result, error) {
	f.iniMontar, f.sessao = ini, t
	return f.resMontar, nil
}

// A lib NÃO expõe validação de regras para NFS-e. O fake reproduz isso: é a
// diferença que a resposta precisa comunicar em vez de esconder.
func (f *libFake) ValidarRegras(context.Context, acbr.Sessao, string) (acbr.Result, error) {
	return acbr.Result{}, acbr.ErrNaoSuportado
}

func (f *libFake) Transmitir(_ context.Context, t acbr.Sessao, xml string) (acbr.Result, error) {
	f.xmlTransmitido, f.sessao = xml, t
	return f.resTransmitir, f.errTransmitir
}

func (f *libFake) Cancelar(_ context.Context, t acbr.Sessao, ini string) (acbr.Result, error) {
	f.iniCancelar, f.sessao = ini, t
	return f.resCancelar, nil
}

func (f *libFake) SubstituirNFSe(_ context.Context, t acbr.Sessao, ini string, s acbr.SubstituicaoNFSe) (acbr.Result, error) {
	f.iniSubstituir, f.sub, f.sessao = ini, s, t
	return f.resTransmitir, nil
}

func (f *libFake) ConsultarDPSPorChave(_ context.Context, t acbr.Sessao, chave string) (acbr.Result, error) {
	f.chaveDPS, f.sessao = chave, t
	return f.resConsulta, nil
}

func (f *libFake) Consultar(_ context.Context, t acbr.Sessao, chave string) (acbr.Result, error) {
	f.chaveConsulta, f.sessao = chave, t
	return f.resConsulta, nil
}

func (f *libFake) ObterPDF(_ context.Context, t acbr.Sessao, chave string) (acbr.Result, error) {
	f.chavePDF, f.sessao = chave, t
	return acbr.Result{PDF: []byte("%PDF-1.4")}, nil
}

func (f *libFake) RenderizarPDF(_ context.Context, t acbr.Sessao, _ string) (acbr.Result, error) {
	f.sessao = t
	return acbr.Result{PDF: []byte("%PDF-1.4 local")}, nil
}

func (f *libFake) ConsultarPorNumero(_ context.Context, t acbr.Sessao, n string, pg int) (acbr.Result, error) {
	f.sessao = t
	return acbr.Result{Resposta: "numero=" + n + ";pagina=" + itoa(pg)}, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for n > 0 {
		d = append([]byte{byte('0' + n%10)}, d...)
		n /= 10
	}
	return string(d)
}

// --- apoio ------------------------------------------------------------------

const idDPSFixture = "DPS330455721234567800019000001000000000000001"

func xmlFixture(tpAmb string) string {
	return `<?xml version="1.0"?><DPS xmlns="http://www.sped.fazenda.gov.br/nfse">` +
		`<infDPS versao="1.00" Id="` + idDPSFixture + `">` +
		`<tpAmb>` + tpAmb + `</tpAmb>` +
		`<cLocEmi>` + munPadraoNacional + `</cLocEmi></infDPS></DPS>`
}

// xmlRpsFixture é um RPS ABRASF: raiz fora do namespace nacional.
const xmlRpsFixture = `<?xml version="1.0"?><Rps xmlns="http://www.giss.com.br/tipos-v2_04.xsd">` +
	`<InfDeclaracaoPrestacaoServico Id="R1"></InfDeclaracaoPrestacaoServico></Rps>`

func muxDe(f *libFake) *http.ServeMux {
	mux := http.NewServeMux()
	NovoModulo(f).Registrar(rotasEm{mux})
	return mux
}

type rotasEm struct{ mux *http.ServeMux }

func (r rotasEm) Handle(p string, h http.Handler)         { r.mux.Handle(comPrefixo(p), h) }
func (r rotasEm) HandleFunc(p string, h http.HandlerFunc) { r.mux.HandleFunc(comPrefixo(p), h) }

func comPrefixo(padrao string) string {
	metodo, caminho, _ := strings.Cut(padrao, " ")
	return metodo + " /nfse" + caminho
}

var _ modulo.Modulo = (*Modulo)(nil)

func chamar(t *testing.T, mux *http.ServeMux, metodo, caminho string, corpo any) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if corpo == nil {
		r = httptest.NewRequest(metodo, caminho, nil)
	} else {
		b, err := json.Marshal(corpo)
		if err != nil {
			t.Fatal(err)
		}
		r = httptest.NewRequest(metodo, caminho, strings.NewReader(string(b)))
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	return rec
}

func post(t *testing.T, mux *http.ServeMux, caminho string, corpo any) *httptest.ResponseRecorder {
	t.Helper()
	return chamar(t, mux, http.MethodPost, caminho, corpo)
}

func certValido() map[string]string {
	return map[string]string{"pfx_b64": base64.StdEncoding.EncodeToString([]byte("pfx-falso")), "senha": "s3nh4"}
}

func pedidoMinimo(cmun string) map[string]any {
	return map[string]any{
		"ambiente": "homologacao",
		"infDPS": map[string]any{
			"serie": "1", "nDPS": "1", "dCompet": "2026-08-01",
			"prest": map[string]any{
				"CNPJ": "12345678000190", "xNome": "ACME", "cMun": cmun, "IM": "9876",
			},
			"serv":    map[string]any{"cTribMun": "101"},
			"valores": map[string]any{},
		},
	}
}

func envelope(cmun string, extra map[string]any) map[string]any {
	c := map[string]any{
		"municipio":   cmun,
		"certificado": certValido(),
		"emitente":    map[string]any{"cnpj": "12345678000190", "inscricao_municipal": "9876", "razao_social": "ACME"},
	}
	maps.Copy(c, extra)
	return c
}

func cfgDaSessao(t acbr.Sessao, chave string) string {
	for _, kv := range t.Config {
		if kv.Key == chave {
			return kv.Value
		}
	}
	return ""
}

// --- roteamento por município -----------------------------------------------

// O município do XML é o que seleciona o provedor no render do DANFSE. A ordem
// importa: no ABRASF o documento traz vários CodigoMunicipio (prestador,
// prestação, órgão gerador) e só o do OrgaoGerador diz quem emitiu.
func TestMunicipioDoXML(t *testing.T) {
	casos := []struct {
		nome, xml, quero string
	}{
		{"padrão nacional: cLocEmi", `<DPS><infDPS><cLocEmi>4314902</cLocEmi>` +
			`<prest><cMun>3550308</cMun></prest></infDPS></DPS>`, "4314902"},
		{"abrasf: o município do OrgaoGerador, não o do prestador", `<Nfse><InfNfse>` +
			`<PrestadorServico><Endereco><CodigoMunicipio>3550308</CodigoMunicipio></Endereco></PrestadorServico>` +
			`<OrgaoGerador><CodigoMunicipio>3304557</CodigoMunicipio><Uf>RJ</Uf></OrgaoGerador>` +
			`</InfNfse></Nfse>`, "3304557"},
		{"abrasf com prefixo de namespace", `<ns2:Nfse><ns2:OrgaoGerador>` +
			`<ns2:CodigoMunicipio>1100015</ns2:CodigoMunicipio></ns2:OrgaoGerador></ns2:Nfse>`, "1100015"},
		{"sem emissor: cai na incidência do ISS", `<NFSe><infNFSe><cLocIncid>4314902</cLocIncid></infNFSe></NFSe>`, "4314902"},
		{"nada identificável", `<NFSe><infNFSe><nNFSe>18</nNFSe></infNFSe></NFSe>`, ""},
		{"código truncado não passa por município", `<DPS><cLocEmi>431490</cLocEmi></DPS>`, ""},
	}
	for _, c := range casos {
		if got := MunicipioDoXML(c.xml); got != c.quero {
			t.Errorf("%s: MunicipioDoXML = %q, quero %q", c.nome, got, c.quero)
		}
	}
}

// O roteamento é o que a NFS-e tem de diferente: o município decide o provedor,
// o provedor decide a família, e a família decide o construtor de INI.
func TestLayoutPorMunicipio(t *testing.T) {
	casos := map[string]struct {
		cmun   string
		layout Layout
		ok     bool
	}{
		"padrão nacional": {munPadraoNacional, LayoutPadraoNacional, true},
		"abrasf":          {munAbrasf, LayoutAbrasf, true},
		"próprio":         {munProprio, LayoutProprio, true},
		"api própria":     {munAPIPropria, LayoutPadraoNacional, true},
		"desconhecido":    {munDesconhecido, "", false},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			l, ok := LayoutDoMunicipio(c.cmun)
			if ok != c.ok || l != c.layout {
				t.Errorf("LayoutDoMunicipio(%s) = %q,%v; quero %q,%v", c.cmun, l, ok, c.layout, c.ok)
			}
		})
	}
}

// Município sem provedor conhecido é recusado ANTES de qualquer coisa sair:
// mandar XML que a prefeitura rejeitaria só troca um erro claro por um obscuro.
func TestMunicipioSemProvedorEhRecusadoAntesDeMontar(t *testing.T) {
	f := &libFake{}
	rec := post(t, muxDe(f), "/nfse/xml", pedidoMinimo(munDesconhecido))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, quero 422: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "provedor_nao_suportado") {
		t.Errorf("código do erro inesperado: %s", rec.Body)
	}
	if f.iniMontar != "" {
		t.Error("montou o INI de um município sem provedor")
	}
}

// O construtor de INI muda com a família: Padrão Nacional gera DPS, os demais
// geram o RPS genérico. Trocá-los produz XML que a prefeitura recusa.
func TestConstrutorDeINIMudaComAFamilia(t *testing.T) {
	pn := &libFake{resMontar: acbr.Result{XML: xmlFixture("2")}}
	post(t, muxDe(pn), "/nfse/xml", pedidoMinimo(munPadraoNacional))

	ab := &libFake{resMontar: acbr.Result{XML: xmlRpsFixture}}
	post(t, muxDe(ab), "/nfse/xml", pedidoMinimo(munAbrasf))

	if pn.iniMontar == "" || ab.iniMontar == "" {
		t.Fatal("algum INI não foi montado")
	}
	if pn.iniMontar == ab.iniMontar {
		t.Error("Padrão Nacional e ABRASF geraram o MESMO INI; o roteamento não está sendo aplicado")
	}
}

// --- gerar -----------------------------------------------------------------

func TestGerarNaoRecebeCertificadoEDevolveOIDdaDPS(t *testing.T) {
	f := &libFake{resMontar: acbr.Result{XML: xmlFixture("2")}}
	rec := post(t, muxDe(f), "/nfse/xml", pedidoMinimo(munPadraoNacional))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if f.sessao.PFXBase64 != "" {
		t.Errorf("a geração montou sessao com certificado: %+v", f.sessao)
	}
	if got := cfgDaSessao(f.sessao, "CodigoMunicipio"); got != munPadraoNacional {
		t.Errorf("CodigoMunicipio = %q, quero %q", got, munPadraoNacional)
	}

	var resp RespostaXML
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.IDdps != idDPSFixture {
		t.Errorf("id_dps = %q, quero %q, sem ele não há como recuperar transmissão perdida", resp.IDdps, idDPSFixture)
	}
	if resp.Assinado {
		t.Error("assinado = true; na NFS-e quem assina é o provedor, dentro do envio")
	}
	if resp.Layout != string(LayoutPadraoNacional) || resp.Provedor == "" {
		t.Errorf("layout/provedor não informados: %+v", resp)
	}
}

// A lib não expõe validação de regras para NFS-e. Dizer "ok" sem ressalva seria
// mentir sobre a garantia que o cliente tem em mãos.
func TestValidacaoDeclaraQueNaoRodou(t *testing.T) {
	f := &libFake{resMontar: acbr.Result{XML: xmlFixture("2")}}
	rec := post(t, muxDe(f), "/nfse/xml", pedidoMinimo(munPadraoNacional))
	var resp RespostaXML
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Validacao.Suportada {
		t.Error("validacao.suportada = true, mas o ACBrNFSeX não exporta validação de regras")
	}
}

func TestGerarExigeCNPJDoPrestador(t *testing.T) {
	p := pedidoMinimo(munPadraoNacional)
	p["infDPS"].(map[string]any)["prest"] = map[string]any{"cMun": munPadraoNacional}
	rec := post(t, muxDe(&libFake{}), "/nfse/xml", p)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, quero 400: %s", rec.Code, rec.Body)
	}
}

// --- transmitir -----------------------------------------------------------------

func TestTransmiteComCertificadoEEmitente(t *testing.T) {
	f := &libFake{resTransmitir: acbr.Result{
		Resposta: "[Envio]\nSucesso=1\nNumeroNota=123\nLink=chave-da-nfse\nCodigoVerificacao=ABC\nProtocolo=P1\n",
		XML:      "<NFSe/>",
	}}
	xml := xmlFixture("2")
	rec := post(t, muxDe(f), "/nfse/transmissao", envelope(munPadraoNacional, map[string]any{
		"xml_b64": base64.StdEncoding.EncodeToString([]byte(xml)),
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if f.xmlTransmitido != xml {
		t.Error("a lib recebeu XML diferente do enviado")
	}
	if f.sessao.PFXBase64 == "" {
		t.Error("o certificado não chegou ao binding")
	}
	if got := cfgDaSessao(f.sessao, "Emitente.InscMun"); got != "9876" {
		t.Errorf("Emitente.InscMun = %q; sem cadastro no servidor ele vem do pedido", got)
	}
	var resp RespostaTransmissao
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Status != "autorizado" || resp.Numero != "123" || resp.CodigoVerificacao != "ABC" {
		t.Errorf("resposta = %+v", resp)
	}
}

// O tpAmb do XML decide o ambiente; o campo ambiente só vale quando o XML não
// diz. Explícito e contraditório é recusa: antes o XML vencia em silêncio, e
// quem pediu homologação com uma DPS de produção transmitia em produção.
func TestAmbienteVemDoXMLEContradicaoEhRecusada(t *testing.T) {
	casos := []struct {
		nome, tpAmb, ambiente string
		status                int
		ordinal               string
	}{
		{"omitido segue o XML de produção", "1", "", http.StatusOK, "0"},
		{"omitido segue o XML de homologação", "2", "", http.StatusOK, "1"},
		{"explícito e igual ao XML", "1", "producao", http.StatusOK, "0"},
		{"homologação pedida, XML de produção", "1", "homologacao", http.StatusBadRequest, ""},
		{"produção pedida, XML de homologação", "2", "producao", http.StatusBadRequest, ""},
		{"XML sem tpAmb usa o pedido", "", "producao", http.StatusOK, "0"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			xml := `<DPS><infDPS><serie>1</serie></infDPS></DPS>`
			if c.tpAmb != "" {
				xml = xmlFixture(c.tpAmb)
			}
			extra := map[string]any{"xml_b64": base64.StdEncoding.EncodeToString([]byte(xml))}
			if c.ambiente != "" {
				extra["ambiente"] = c.ambiente
			}
			f := &libFake{resTransmitir: acbr.Result{Resposta: "[Envio]\nSucesso=1\n"}}
			rec := post(t, muxDe(f), "/nfse/transmissao", envelope(munPadraoNacional, extra))

			if rec.Code != c.status {
				t.Fatalf("status = %d, quero %d: %s", rec.Code, c.status, rec.Body)
			}
			if c.status != http.StatusOK {
				if !strings.Contains(rec.Body.String(), "ambiente_divergente") {
					t.Errorf("quero ambiente_divergente: %s", rec.Body)
				}
				if f.xmlTransmitido != "" {
					t.Error("a recusa não pode deixar o XML chegar à lib")
				}
				return
			}
			if got := cfgDaSessao(f.sessao, "Ambiente"); got != c.ordinal {
				t.Errorf("ordinal = %q, quero %q", got, c.ordinal)
			}
		})
	}
}

// O GISS 2.04 recebe por lote assíncrono: Sucesso=1 com protocolo e sem número
// quer dizer "lote aceito". Chamar isso de autorizado gravou como emitida, no
// cliente, uma nota que o provedor recusou minutos depois com E202.
func TestTransmissaoAssincronaSemNumeroFicaProcessando(t *testing.T) {
	f := &libFake{resTransmitir: acbr.Result{
		Resposta: "[Envio]\nSucesso=1\nProtocolo=9000001\nModoEnvio=Enviar Lote Assíncrono\nNumeroNota=\n",
	}}
	rec := post(t, muxDe(f), "/nfse/transmissao", envelope(munAbrasf, map[string]any{
		"xml_b64": base64.StdEncoding.EncodeToString([]byte(xmlFixture("2"))),
	}))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, quero 202: %s", rec.Code, rec.Body)
	}
	var resp RespostaTransmissao
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Status != "processando" || resp.Protocolo != "9000001" {
		t.Errorf("resposta = %+v", resp)
	}
}

// A regra acima é do envio assíncrono, e só dele. O Padrão Nacional é unitário e
// síncrono, e o lote síncrono também decide na hora: nenhum dos dois pode virar
// "processando" por não trazer número.
func TestTransmissaoSincronaContinuaAutorizada(t *testing.T) {
	for nome, modo := range map[string]string{
		"Padrão Nacional": "Gerar NFSe",
		"lote síncrono":   "Enviar Lote Síncrono",
		"sem modo":        "",
	} {
		t.Run(nome, func(t *testing.T) {
			f := &libFake{resTransmitir: acbr.Result{
				Resposta: "[Envio]\nSucesso=1\nProtocolo=P1\nModoEnvio=" + modo + "\n",
			}}
			rec := post(t, muxDe(f), "/nfse/transmissao", envelope(munPadraoNacional, map[string]any{
				"xml_b64": base64.StdEncoding.EncodeToString([]byte(xmlFixture("2"))),
			}))
			var resp RespostaTransmissao
			_ = json.Unmarshal(rec.Body.Bytes(), &resp)
			if rec.Code != http.StatusOK || resp.Status != "autorizado" {
				t.Errorf("status = %d, resposta = %+v", rec.Code, resp)
			}
		})
	}
}

// Resposta real do GISS 2.04 a um lote recusado: processado com erro, E202 do
// provedor e o X202 da lib por não ter vindo nota.
const loteGissRecusado = "[ConsultaLoteRps]\nCodVerificacao=\nDescSituacao=\nProtocolo=9000001\nSituacao=3\n" +
	"[Erro1]\nCodigo=E202\nCorrecao=Informe o código de tributação referente aos serviços prestados\n" +
	"Descricao=Código de tributação não informado\n" +
	"[Erro2]\nCodigo=X202\nCorrecao=\nDescricao=Lista de NFSe não encontrada! (ListaNfse)\n"

func TestLoteRecusadoVoltaRejeitadoComOMotivo(t *testing.T) {
	f := &libFake{resLote: acbr.Result{Resposta: loteGissRecusado, XML: "<Rps/>"}}
	rec := post(t, muxDe(f), "/nfse/transmissao/lote", envelope(munAbrasf, map[string]any{"protocolo": "9000001"}))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, quero 422: %s", rec.Code, rec.Body)
	}
	if f.protocoloLote != "9000001" {
		t.Errorf("protocolo que chegou à lib = %q", f.protocoloLote)
	}
	var resp RespostaTransmissao
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Status != "rejeitado" || len(resp.Erros) == 0 || resp.Erros[0].Codigo != "E202" {
		t.Errorf("resposta = %+v", resp)
	}
	// Recusado não tem documento: o XML que a lib tiver carregado não é NFS-e.
	if resp.XMLBase64 != "" {
		t.Errorf("devolveu XML num lote recusado: %s", resp.XMLBase64)
	}
}

func TestLoteComNotaVoltaAutorizadoComOXml(t *testing.T) {
	f := &libFake{resLote: acbr.Result{
		Resposta: "[ConsultaLoteRps]\nSituacao=4\nProtocolo=9000001\n" +
			"[Arquivo1]\nNumeroNota=202600000123\nCodigoVerificacao=ABC123\nNumeroRPS=1\nSerieRPS=1\n",
		XML: "<CompNfse/>",
	}}
	rec := post(t, muxDe(f), "/nfse/transmissao/lote", envelope(munAbrasf, map[string]any{"protocolo": "9000001"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var resp RespostaTransmissao
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Status != "autorizado" || resp.Numero != "202600000123" || resp.CodigoVerificacao != "ABC123" {
		t.Errorf("resposta = %+v", resp)
	}
	if xml, _ := base64.StdEncoding.DecodeString(resp.XMLBase64); string(xml) != "<CompNfse/>" {
		t.Errorf("xml = %q", xml)
	}
}

func TestLoteSemDesfechoNaoConclui(t *testing.T) {
	for nome, caso := range map[string]struct {
		resposta string
		quero    int
		status   string
	}{
		"não processado":        {"[ConsultaLoteRps]\nSituacao=2\nProtocolo=P\n", http.StatusAccepted, "processando"},
		"não recebido":          {"[ConsultaLoteRps]\nSituacao=1\nProtocolo=P\n", http.StatusAccepted, "processando"},
		"sucesso sem nota":      {"[ConsultaLoteRps]\nSituacao=4\nProtocolo=P\n", http.StatusBadGateway, "erro"},
		"provedor sem situação": {"[ConsultaLoteRps]\nProtocolo=P\n", http.StatusBadGateway, "erro"},
	} {
		t.Run(nome, func(t *testing.T) {
			f := &libFake{resLote: acbr.Result{Resposta: caso.resposta}}
			rec := post(t, muxDe(f), "/nfse/transmissao/lote", envelope(munAbrasf, map[string]any{"protocolo": "P"}))
			var resp RespostaTransmissao
			_ = json.Unmarshal(rec.Body.Bytes(), &resp)
			if rec.Code != caso.quero || resp.Status != caso.status {
				t.Errorf("status = %d, resposta = %+v; quero %d %s", rec.Code, resp, caso.quero, caso.status)
			}
		})
	}
}

func TestLoteSemProtocoloRecusaSemIrAoProvedor(t *testing.T) {
	f := &libFake{}
	rec := post(t, muxDe(f), "/nfse/transmissao/lote", envelope(munAbrasf, nil))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "protocolo") {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if f.protocoloLote != "" {
		t.Error("foi ao provedor sem protocolo")
	}
}

// Brasília está no ISSNet, que é ABRASF, mas a lib usa ali a API própria do
// ISSNet, que gera DPS. O INI tem de ser o do Padrão Nacional: com o do ABRASF
// a DPS saía com cTribNac "01.05", cTribMun 0 e vTotTrib no lugar de pTotTribSN.
func TestAPIPropriaMontaComOINIDoPadraoNacional(t *testing.T) {
	pedido := func(cmun string) map[string]any {
		p := pedidoMinimo(cmun)
		p["infDPS"].(map[string]any)["dhEmi"] = "2026-08-01T10:00:00-03:00"
		return p
	}
	pn := &libFake{resMontar: acbr.Result{XML: xmlFixture("2")}}
	post(t, muxDe(pn), "/nfse/xml", pedido(munPadraoNacional))
	ap := &libFake{resMontar: acbr.Result{XML: xmlFixture("2")}}
	rec := post(t, muxDe(ap), "/nfse/xml", pedido(munAPIPropria))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, quero 200: %s", rec.Code, rec.Body)
	}
	if got, want := ap.iniMontar, strings.ReplaceAll(pn.iniMontar, munPadraoNacional, munAPIPropria); got != want {
		t.Errorf("INI de Brasília difere do INI do Padrão Nacional:\n%s\n---\n%s", got, want)
	}
	if !strings.Contains(rec.Body.String(), `"layout":"padrao_nacional"`) ||
		!strings.Contains(rec.Body.String(), `"provedor":"ISSNet"`) {
		t.Errorf("resposta deveria dizer padrao_nacional e manter o provedor: %s", rec.Body)
	}
}

// O gravador do ISSNet pela API própria emite cTribMun obrigatório como inteiro:
// ausente ou com texto, sai 0, sem alerta da lib, e Brasília recusa com EM020,
// E244 e EM076. A API recusa antes de montar. Nos outros provedores da API
// própria e no Padrão Nacional o campo segue opcional.
func TestCTribMunObrigatorioNoISSNetPelaAPIPropria(t *testing.T) {
	casos := []struct {
		nome, cmun, cTribMun string
		status               int
	}{
		{"brasília sem código", munAPIPropria, "", http.StatusBadRequest},
		{"brasília com texto", munAPIPropria, "06.01", http.StatusBadRequest},
		{"brasília com zero", munAPIPropria, "000", http.StatusBadRequest},
		{"brasília acima do inteiro de 32 bits", munAPIPropria, "2147483648", http.StatusBadRequest},
		{"brasília com zeros à esquerda", munAPIPropria, "0601", http.StatusOK},
		{"brasília com código", munAPIPropria, "601", http.StatusOK},
		{"abase pela API própria sem código", munAPIPropriaCred, "", http.StatusOK},
		{"padrão nacional sem código", munPadraoNacional, "", http.StatusOK},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			p := pedidoMinimo(c.cmun)
			p["infDPS"].(map[string]any)["serv"] = map[string]any{"cTribMun": c.cTribMun}
			f := &libFake{resMontar: acbr.Result{XML: xmlFixture("2")}}
			rec := post(t, muxDe(f), "/nfse/xml", p)
			if rec.Code != c.status {
				t.Fatalf("status = %d, quero %d: %s", rec.Code, c.status, rec.Body)
			}
			if c.status == http.StatusBadRequest {
				if !strings.Contains(rec.Body.String(), "serv.cTribMun") {
					t.Errorf("a mensagem não aponta o campo: %s", rec.Body)
				}
				if f.iniMontar != "" {
					t.Error("montou a DPS mesmo recusando")
				}
			}
		})
	}
}

// pedidoBrasiliaSN é a DPS de uma NFS-e real de Brasília (ISSNet pela API
// própria, leiaute nacional 1.01): ME/EPP do Simples com ISS no DAS, tomador
// pessoa física e o grupo da Reforma Tributária. Os dados da pessoa são
// fictícios; os códigos (cTribNac, cTribMun, NBS, cIndOp, cClassTrib) são os da
// nota.
const pedidoBrasiliaSN = `{
  "ambiente": "homologacao",
  "infDPS": {
    "serie": "3", "nDPS": "18096", "dCompet": "2026-10-19",
    "dhEmi": "2026-10-19T13:22:07-03:00", "tpEmit": 1, "cLocEmi": "5300108",
    "prest": {
      "CNPJ": "11111111000191", "IM": "0802061500140", "xNome": "Barbearia Teste LTDA",
      "cMun": "5300108", "UF": "DF",
      "regTrib": {"opSimpNac": 3, "regApTribSN": 1, "regEspTrib": 0}
    },
    "toma": {
      "CPF": "12345678909", "xNome": "Cliente Teste",
      "cMun": "5300108", "CEP": "70673006",
      "logradouro": "CLSW 300A Bloco 2 loja 82", "numero": "82", "bairro": "Sudoeste",
      "telefone": "61900000000", "email": "cliente@exemplo.com"
    },
    "serv": {
      "cMunPrestacao": "5300108", "cServ": "060101", "cTribMun": "601",
      "cNBS": "126021000", "xDescServ": "Barba"
    },
    "valores": {
      "vServ": 70.00,
      "tribMun": {"tribISSQN": 1, "tpRetISSQN": 1, "pAliq": 0},
      "totTrib": {"pTotTribSN": 0}
    },
    "ibscbs": {
      "finNFSe": "0", "cIndOp": "030101", "indDest": "0",
      "gIBSCBS": {"CST": "000", "cClassTrib": "000001"}
    }
  }
}`

// A nota de Brasília sai pelo INI do Padrão Nacional com cada campo da DPS na
// seção que a lib lê. Dois zeros da nota não chegam ao INI, e não há como
// chegarem: o gravador nacional só escreve pAliq maior que zero e, para ME/EPP,
// só escreve pTotTribSN maior que zero; com zero ele cai em vTotTrib zerado
// (PadraoNacional.GravarXml.pas, GerarXMLTotalTributos).
//
// Sem tomador a DPS também se monta, sem a seção: toma é opcional no XSD
// nacional e no do ISSNet.
func TestNotaDeBrasiliaDoSimplesNacional(t *testing.T) {
	casos := map[string]struct {
		semTomador bool
		secoes     map[string]map[string]string
	}{
		"com tomador pessoa física": {secoes: map[string]map[string]string{
			"Prestador": {"CNPJCPF": "11111111000191", "InscricaoMunicipal": "0802061500140",
				"opSimpNac": "3", "RegimeApuracaoSN": "1", "Regime": "0"},
			"Tomador": {"CNPJCPF": "12345678909", "CPF": "12345678909", "RazaoSocial": "Cliente Teste",
				"CodigoMunicipio": "5300108", "CEP": "70673006", "CodigoPais": "1058",
				"Telefone": "61900000000", "Email": "cliente@exemplo.com"},
			"Servico": {"CodigoMunicipio": "5300108", "ItemListaServico": "060101",
				"CodigoTributacaoMunicipio": "601", "CodigoNBS": "126021000"},
			"Valores":   {"ValorServicos": "70,00"},
			"tribMun":   {"tribISSQN": "1", "tpRetISSQN": "1", "pAliq": ""},
			"totTrib":   {"pTotTribSN": ""},
			"IBSCBSDPS": {"finNFSe": "0", "cIndOp": "030101", "indDest": "0"},
			"gIBSCBS":   {"CST": "000", "cClassTrib": "000001"},
		}},
		"sem tomador": {semTomador: true},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			var p map[string]any
			if err := json.Unmarshal([]byte(pedidoBrasiliaSN), &p); err != nil {
				t.Fatal(err)
			}
			if c.semTomador {
				delete(p["infDPS"].(map[string]any), "toma")
			}
			f := &libFake{resMontar: acbr.Result{XML: xmlFixture("2")}}
			rec := post(t, muxDe(f), "/nfse/xml", p)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, quero 200: %s", rec.Code, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), `"layout":"padrao_nacional"`) ||
				!strings.Contains(rec.Body.String(), `"provedor":"ISSNet"`) {
				t.Errorf("Brasília deveria sair no padrao_nacional pelo ISSNet: %s", rec.Body)
			}
			if c.semTomador && strings.Contains(f.iniMontar, "[Tomador]") {
				t.Errorf("sem tomador no pedido, o INI não deveria ter a seção:\n%s", f.iniMontar)
			}
			for secao, chaves := range c.secoes {
				// Seção vazia conta: a do totTrib só com o zero sai assim, e é a
				// existência dela que faz a lib ler o grupo.
				if !strings.Contains(f.iniMontar, "["+secao+"]\n") {
					t.Errorf("INI sem a seção [%s]:\n%s", secao, f.iniMontar)
					continue
				}
				s := secaoINI(f.iniMontar, secao)
				for chave, want := range chaves {
					if got := valorINI(s, chave); got != want {
						t.Errorf("[%s] %s = %q, quero %q", secao, chave, got, want)
					}
				}
			}
		})
	}
}

// No Padrão Nacional, toma sem documento sairia como <cNaoNIF>0</cNaoNIF>, que
// o ISSNet de Brasília recusa, e toma sem nome sumiria do XML. A API recusa
// antes de montar e aponta o caminho do consumidor não identificado: omitir
// toma. No ABRASF o tomador sem documento continua aceito.
func TestTomadorSemDocumentoNoPadraoNacional(t *testing.T) {
	casos := []struct {
		nome, cmun string
		toma       map[string]any
		status     int
	}{
		{"brasília sem documento", munAPIPropria, map[string]any{"xNome": "Cliente"}, http.StatusBadRequest},
		{"padrão nacional sem documento", munPadraoNacional, map[string]any{"xNome": "Cliente"}, http.StatusBadRequest},
		{"brasília só com CPF, sem nome", munAPIPropria, map[string]any{"CPF": "12345678909"}, http.StatusBadRequest},
		{"brasília com cNaoNIF 0", munAPIPropria, map[string]any{"xNome": "Cliente", "cNaoNIF": "0"}, http.StatusBadRequest},
		{"padrão nacional com cNaoNIF 0", munPadraoNacional, map[string]any{"xNome": "Cliente", "cNaoNIF": "0"}, http.StatusOK},
		{"brasília com cNaoNIF 2", munAPIPropria, map[string]any{"xNome": "Cliente", "cNaoNIF": "2"}, http.StatusOK},
		{"brasília com CPF", munAPIPropria, map[string]any{"xNome": "Cliente", "CPF": "12345678909"}, http.StatusOK},
		{"brasília com NIF", munAPIPropria, map[string]any{"xNome": "Client", "NIF": "AB123"}, http.StatusOK},
		{"abrasf sem documento", munAbrasf, map[string]any{"xNome": "Cliente"}, http.StatusOK},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			p := pedidoMinimo(c.cmun)
			p["infDPS"].(map[string]any)["toma"] = c.toma
			xml := xmlFixture("2")
			if c.cmun == munAbrasf {
				xml = xmlRpsFixture
			}
			f := &libFake{resMontar: acbr.Result{XML: xml}}
			rec := post(t, muxDe(f), "/nfse/xml", p)
			if rec.Code != c.status {
				t.Fatalf("status = %d, quero %d: %s", rec.Code, c.status, rec.Body)
			}
			if c.status == http.StatusBadRequest {
				if !strings.Contains(rec.Body.String(), "omita toma") {
					t.Errorf("a mensagem não aponta o caminho sem tomador: %s", rec.Body)
				}
				if f.iniMontar != "" {
					t.Error("montou a DPS mesmo recusando")
				}
			}
		})
	}
}

// O XML que a lib devolve tem de ser do layout resolvido. Se não for, a tabela
// e a lib discordam, e o XML não serve a nenhum dos dois leiautes: a API recusa
// em vez de devolvê-lo com validacao.ok.
func TestXMLForaDoLayoutNaoEhDevolvido(t *testing.T) {
	casos := map[string]struct {
		cmun, xml string
		status    int
	}{
		"DPS no padrão nacional":          {munPadraoNacional, xmlFixture("2"), http.StatusOK},
		"DPS na API própria":              {munAPIPropria, xmlFixture("2"), http.StatusOK},
		"RPS no ABRASF":                   {munAbrasf, xmlRpsFixture, http.StatusOK},
		"DPS no ABRASF":                   {munAbrasf, xmlFixture("2"), http.StatusInternalServerError},
		"DPS no próprio":                  {munProprio, xmlFixture("2"), http.StatusInternalServerError},
		"RPS no padrão nacional":          {munPadraoNacional, xmlRpsFixture, http.StatusInternalServerError},
		"RPS na API própria":              {munAPIPropria, xmlRpsFixture, http.StatusInternalServerError},
		"sem elemento no padrão nacional": {munPadraoNacional, "<?xml version=\"1.0\"?>", http.StatusInternalServerError},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			f := &libFake{resMontar: acbr.Result{XML: c.xml}}
			rec := post(t, muxDe(f), "/nfse/xml", pedidoMinimo(c.cmun))
			if rec.Code != c.status {
				t.Fatalf("status = %d, quero %d: %s", rec.Code, c.status, rec.Body)
			}
			if c.status != http.StatusOK && !strings.Contains(rec.Body.String(), "layout_divergente") {
				t.Errorf("código do erro inesperado: %s", rec.Body)
			}
			if c.status != http.StatusOK && strings.Contains(rec.Body.String(), "xml_b64") {
				t.Errorf("devolveu o XML junto com o erro: %s", rec.Body)
			}
		})
	}
}

func TestRaizDoXML(t *testing.T) {
	casos := map[string]struct {
		xml  string
		raiz RaizXML
		ok   bool
	}{
		"dps":           {xmlFixture("2"), RaizXML{"DPS", nsNFSeNacional}, true},
		"prefixo":       {`<ns4:Rps xmlns:ns4="http://www.ginfes.com.br/tipos_v03.xsd"><x/></ns4:Rps>`, RaizXML{"Rps", "http://www.ginfes.com.br/tipos_v03.xsd"}, true},
		"sem namespace": {`<Rps><x/></Rps>`, RaizXML{"Rps", ""}, true},
		"vazio":         {"", RaizXML{}, false},
		"só declaração": {`<?xml version="1.0"?>`, RaizXML{}, false},
		"iso-8859-1":    {`<?xml version="1.0" encoding="ISO-8859-1"?><Rps/>`, RaizXML{"Rps", ""}, true},
	}
	for nome, c := range casos {
		r, ok := RaizDoXML(c.xml)
		if r != c.raiz || ok != c.ok {
			t.Errorf("%s: RaizDoXML = %+v,%v; quero %+v,%v", nome, r, ok, c.raiz, c.ok)
		}
	}
}

// Credenciais de prefeitura só valem para provedores não-Padrão Nacional. Mandar
// login/senha para o ADN seria configurar lixo numa sessão que não os usa.
func TestCredenciaisSoValemForaDoPadraoNacional(t *testing.T) {
	corpo := func(cmun string) map[string]any {
		return envelope(cmun, map[string]any{
			"xml_b64":     base64.StdEncoding.EncodeToString([]byte(xmlFixture("2"))),
			"credenciais": map[string]string{"usuario": "u", "senha": "p", "token": "tk"},
		})
	}
	pn := &libFake{resTransmitir: acbr.Result{Resposta: "[Envio]\nSucesso=1\n"}}
	post(t, muxDe(pn), "/nfse/transmissao", corpo(munPadraoNacional))
	if cfgDaSessao(pn.sessao, "Emitente.WSUser") != "" {
		t.Error("credenciais de prefeitura foram enviadas ao Padrão Nacional")
	}

	ab := &libFake{resTransmitir: acbr.Result{Resposta: "[Envio]\nSucesso=1\n"}}
	post(t, muxDe(ab), "/nfse/transmissao", corpo(munAbrasf))
	if cfgDaSessao(ab.sessao, "Emitente.WSUser") != "u" || cfgDaSessao(ab.sessao, "Emitente.WSChaveAcesso") != "tk" {
		t.Errorf("credenciais não chegaram ao provedor ABRASF: %+v", ab.sessao.Config)
	}

	// Na API própria o layout é o nacional, mas quem autentica é o provedor: o
	// ABase lê WSChaveAcesso. Decidir pelo layout descartava a chave.
	ap := &libFake{resTransmitir: acbr.Result{Resposta: "[Envio]\nSucesso=1\n"}}
	post(t, muxDe(ap), "/nfse/transmissao", corpo(munAPIPropriaCred))
	if cfgDaSessao(ap.sessao, "Emitente.WSChaveAcesso") != "tk" {
		t.Errorf("credenciais não chegaram ao provedor com API própria: %+v", ap.sessao.Config)
	}
}

// --- distribuição DF-e -------------------------------------------------------

// A classe do provedor é escolhida pelo município, e só algumas implementam a
// Distribuição DF-e. Quem emite num município ABRASF ou próprio recebia "não
// implementado" para a fila do ADN, que é nacional. O município do pedido tem
// preferência, porque em alguns (Infisc no RS) a fila é a do sefin da
// prefeitura, com NSU próprio; o ADN entra no lugar do ERR_NAO_IMP e quando não
// há município. Credenciais de prefeitura nunca vão para o ADN.
func TestDistribuicaoTentaOMunicipioECaiParaOADN(t *testing.T) {
	casos := []struct {
		nome          string
		cmun          string
		naoImplementa bool
		quero         []string
	}{
		{"sem município", "", false, []string{SessaoNacional}},
		{"desconhecido", munDesconhecido, false, []string{SessaoNacional}},
		{"padrão nacional", munPadraoNacional, false, []string{munPadraoNacional}},
		{"infisc com sefin da prefeitura", munInfiscSefin, false, []string{munInfiscSefin}},
		{"abrasf", munAbrasf, true, []string{munAbrasf, SessaoNacional}},
		{"próprio", munProprio, true, []string{munProprio, SessaoNacional}},
		{"api própria sem distribuição", munAPIPropriaCred, true, []string{munAPIPropriaCred, SessaoNacional}},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			f := &libFake{
				resConsulta:        acbr.Result{Resposta: "[ConsultarDFe]\nSucesso=1\nUltimoNSU=7\n"},
				dfeNaoImplementado: map[string]bool{c.cmun: c.naoImplementa},
			}
			corpo := envelope(c.cmun, map[string]any{
				"nsu":         5,
				"credenciais": map[string]string{"usuario": "u", "senha": "p", "token": "tk"},
			})
			if c.cmun == "" {
				delete(corpo, "municipio")
			}
			rec := post(t, muxDe(f), "/nfse/distribuicao", corpo)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, quero 200: %s", rec.Code, rec.Body)
			}
			if strings.Join(f.municipiosDFe, ",") != strings.Join(c.quero, ",") {
				t.Errorf("sessões abertas em %v, quero %v", f.municipiosDFe, c.quero)
			}
			// O ADN exige o cnpjConsulta. Só o sefin da prefeitura (URL própria
			// de distribuição) segue sem ele, como sempre saiu.
			for i, cmun := range f.municipiosDFe {
				quero := "12345678000190"
				if cmun == munInfiscSefin {
					quero = ""
				}
				if f.cnpjsDFe[i] != quero {
					t.Errorf("cnpjConsulta na sessão %s = %q, quero %q", cmun, f.cnpjsDFe[i], quero)
				}
			}
			if got := cfgDaSessao(f.sessao, "Emitente.CNPJ"); got != "12345678000190" {
				t.Errorf("Emitente.CNPJ = %q: a fila é do CNPJ do emitente", got)
			}
			if f.nsu != 5 {
				t.Errorf("nsu = %d, quero 5", f.nsu)
			}
			if c.quero[len(c.quero)-1] == SessaoNacional &&
				(cfgDaSessao(f.sessao, "Emitente.WSUser") != "" || cfgDaSessao(f.sessao, "Emitente.WSChaveAcesso") != "") {
				t.Errorf("credenciais de prefeitura foram para o ADN: %+v", f.sessao.Config)
			}
			if !strings.Contains(rec.Body.String(), "UltimoNSU=7") {
				t.Errorf("a resposta crua não voltou: %s", rec.Body)
			}
		})
	}
}

// Falha que não é ERR_NAO_IMP não cai para o ADN: o NSU do pedido é da fila do
// município, e no ADN ele aponta para outros documentos.
func TestDistribuicaoNaoTrocaDeFilaNoErro(t *testing.T) {
	f := &libFake{errDFe: acbr.ErrIndeterminado}
	rec := post(t, muxDe(f), "/nfse/distribuicao", envelope(munInfiscSefin, map[string]any{"nsu": 1200}))
	if rec.Code == http.StatusOK {
		t.Fatalf("status = 200 com a lib falhando: %s", rec.Body)
	}
	if len(f.municipiosDFe) != 1 || f.municipiosDFe[0] != munInfiscSefin {
		t.Errorf("sessões abertas em %v, quero só %s", f.municipiosDFe, munInfiscSefin)
	}
}

// Sem município não quer dizer sem nada: o certificado continua obrigatório,
// porque é por ele que o ADN autentica.
func TestDistribuicaoExigeCertificado(t *testing.T) {
	f := &libFake{}
	rec := post(t, muxDe(f), "/nfse/distribuicao", map[string]any{
		"emitente": map[string]any{"cnpj": "12345678000190"}, "nsu": 0,
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "certificado_invalido") {
		t.Fatalf("status = %d, quero 400 certificado_invalido: %s", rec.Code, rec.Body)
	}
}

// O município fixo da distribuição só serve enquanto a tabela o classificar
// como Padrão Nacional PURO. Na API própria o gravador é nacional, mas a classe
// é a do provedor, e não há garantia de que ela fale com o ADN. Também não pode
// ter URL própria de distribuição no .ini, como os Infisc do RS: aí a fila seria
// a da prefeitura. Se uma atualização da tabela mover o Rio, este teste é o
// aviso para trocar o código.
func TestSessaoNacionalContinuaPadraoNacionalPuro(t *testing.T) {
	if l, ok := LayoutDoMunicipio(SessaoNacional); !ok || l != LayoutPadraoNacional {
		t.Fatalf("layout de %s = %q (ok=%v), quero padrao_nacional", SessaoNacional, l, ok)
	}
	if p := provedorDoMunicipio(SessaoNacional); !strings.EqualFold(p, "PadraoNacional") {
		t.Errorf("provedor de %s = %q, quero PadraoNacional", SessaoNacional, p)
	}
	if tabelas.APIPropriaNFSe(SessaoNacional) {
		t.Errorf("%s passou a usar API própria do provedor: escolha outro município para o ADN", SessaoNacional)
	}
	if tabelas.DistribuicaoPropriaNFSe(SessaoNacional) {
		t.Errorf("%s ganhou URL própria de distribuição no .ini: escolha outro município para o ADN", SessaoNacional)
	}
}

func TestDesfechoIndeterminadoMandaConsultar(t *testing.T) {
	f := &libFake{errTransmitir: acbr.ErrIndeterminado}
	rec := post(t, muxDe(f), "/nfse/transmissao", envelope(munPadraoNacional, map[string]any{
		"xml_b64": base64.StdEncoding.EncodeToString([]byte(xmlFixture("2"))),
	}))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, quero 502: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "consulte pela chave") {
		t.Errorf("a mensagem precisa dizer o que fazer em vez de repetir: %s", rec.Body)
	}
}

// --- recuperação ------------------------------------------------------------

// É o fecho do modelo sem estado para a NFS-e: a geração devolve o id_dps, e é
// com ele que se descobre se a DPS virou nota. O ADN atende GET /dps/{chave}
// com a chave SEM o prefixo "DPS": o cliente não precisa saber disso.
func TestConsultaDPSAceitaOIDComOuSemPrefixo(t *testing.T) {
	chaveNua := strings.TrimPrefix(idDPSFixture, "DPS")
	for _, entrada := range []string{idDPSFixture, chaveNua} {
		t.Run(entrada[:6], func(t *testing.T) {
			f := &libFake{resConsulta: acbr.Result{Resposta: "[Envio]\nSucesso=1\n"}}
			rec := post(t, muxDe(f), "/nfse/consulta-dps", envelope(munPadraoNacional, map[string]any{
				"chave": entrada,
			}))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body)
			}
			if f.chaveDPS != chaveNua {
				t.Errorf("a lib recebeu %q, quero a chave sem prefixo %q", f.chaveDPS, chaveNua)
			}
		})
	}
}

func TestConsultaDPSExigeChave(t *testing.T) {
	rec := post(t, muxDe(&libFake{}), "/nfse/consulta-dps", envelope(munPadraoNacional, nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, quero 400: %s", rec.Code, rec.Body)
	}
}

// --- capacidade por provedor ------------------------------------------------

// A capacidade de cada provedor é descoberta em RUNTIME, não há tabela dizendo
// o que cada município aceita. O erro nativo vira 422 tipado em vez de 502.
//
// E a FRASE importa tanto quanto o código. A anterior dizia que o provedor do
// município não oferecia a operação por webservice, e isso é falso: quem não
// implementa é a biblioteca fiscal, que decide antes de qualquer byte sair. Um
// cliente que lesse aquilo ligava para a prefeitura errada.
func TestOperacaoNaoImplementadaViraErroTipado(t *testing.T) {
	f := &libFake{
		resCancelar: acbr.Result{
			Resposta: "[Erro1]\nCodigo=E999\nDescricao=Metodo nao implementado para este provedor\n",
		},
		resProvedor: acbr.Result{
			Resposta: "[ObterInformacoesProvedor]\n" +
				"IdentificacaoProvedor=Nome:WebISS|Versao:2.02\n" +
				"ServicosDisponibilizados=EnviarLoteSincrono|ConsultarNfse|\n",
		},
	}
	rec := post(t, muxDe(f), "/nfse/eventos/cancelamento", envelope(munAbrasf, map[string]any{
		"chave":  "chave-da-nfse",
		"evento": map[string]any{"motivo": "erro na emissao", "numero": "100"},
	}))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, quero 422: %s", rec.Code, rec.Body)
	}
	corpo := rec.Body.String()
	if !strings.Contains(corpo, "operacao_nao_suportada") {
		t.Errorf("código do erro inesperado: %s", corpo)
	}
	if !strings.Contains(corpo, "biblioteca fiscal") {
		t.Errorf("a mensagem não diz de quem é o limite: %s", corpo)
	}
	if strings.Contains(corpo, "não oferece") {
		t.Errorf("a mensagem voltou a culpar o município: %s", corpo)
	}
	// O que o provedor DE FATO expõe vem junto: é o que transforma "não dá" em
	// "não dá, e o que dá é isto".
	if !strings.Contains(corpo, "ConsultarNfse") {
		t.Errorf("os serviços do provedor não vieram nos detalhes: %s", corpo)
	}
}

// --- eventos ----------------------------------------------------------------

// O cancelamento tem DOIS webservices, e o município escolhe qual. Estes dois
// testes são a rede contra a regressão que existiu: chamar o CancelaNFSe num
// município do Padrão Nacional devolvia "não implementado para este provedor"
// em 300 ms, sem nada sair para o ADN, e o cliente lia que a prefeitura dele
// não oferecia cancelamento.
func TestCancelamentoAbrasfVaiPeloCancelaNFSe(t *testing.T) {
	f := &libFake{resCancelar: acbr.Result{
		Resposta: "[Cancelamento]\nSucesso=1\nProtocolo=P9\n", XML: "<evento/>",
	}}
	rec := post(t, muxDe(f), "/nfse/eventos/cancelamento", envelope(munAbrasf, map[string]any{
		"chave": "chave-da-nfse",
		"evento": map[string]any{
			"codigo": "2", "motivo": "servico nao prestado",
			"numero": "100", "serie": "A", "codigo_verificacao": "XYZ",
		},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	// NumeroNFSe não é detalhe: o ABRASF v2 recusa de saída sem ele, antes de
	// ir ao webservice, e era a segunda forma de o cancelamento nunca funcionar.
	for _, quero := range []string{
		"[CancelarNFSe]", "ChaveNFSe=chave-da-nfse", "CodCancelamento=2",
		"MotCancelamento=servico nao prestado", "NumeroNFSe=100", "SerieNFSe=A",
		"CodVerificacao=XYZ",
	} {
		if !strings.Contains(f.iniCancelar, quero) {
			t.Errorf("INI não tem %q:\n%s", quero, f.iniCancelar)
		}
	}
	if f.iniEvento != "" {
		t.Errorf("mandou evento num município ABRASF:\n%s", f.iniEvento)
	}
	var resp RespostaEvento
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Status != "concluido" || resp.Protocolo != "P9" {
		t.Errorf("resposta = %+v", resp)
	}
}

func TestCancelamentoPadraoNacionalVaiPorEvento(t *testing.T) {
	f := &libFake{resEvento: acbr.Result{
		Resposta: "[EnviarEvento]\nSucessoCanc=1\nDescSituacao=Nota Cancelada\nXmlRetorno=<procEveNFSe/>\n",
	}}
	rec := post(t, muxDe(f), "/nfse/eventos/cancelamento", envelope(munPadraoNacional, map[string]any{
		"chave":  "chave-da-nfse",
		"evento": map[string]any{"codigo": "2", "motivo": "servico nao prestado"},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if f.iniCancelar != "" {
		t.Errorf("chamou o CancelaNFSe no Padrão Nacional:\n%s", f.iniCancelar)
	}
	for _, quero := range []string{
		"[Evento]", "tpEvento=e101101", "chNFSe=chave-da-nfse",
		"cMotivo=2", "xMotivo=servico nao prestado", "tpAmb=2",
	} {
		if !strings.Contains(f.iniEvento, quero) {
			t.Errorf("INI do evento não tem %q:\n%s", quero, f.iniEvento)
		}
	}
	var resp RespostaEvento
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Status != "concluido" || resp.Situacao != "Nota Cancelada" {
		t.Errorf("resposta = %+v", resp)
	}
}

// O cliente pode mandar número e código de verificação sempre, sem saber o
// layout do município. No Padrão Nacional os dois não têm onde entrar, e o
// evento precisa sair idêntico ao de quem não os manda.
func TestCancelamentoPadraoNacionalIgnoraOsCamposDoAbrasf(t *testing.T) {
	iniDoEvento := func(evento map[string]any) string {
		t.Helper()
		f := &libFake{resEvento: acbr.Result{
			Resposta: "[EnviarEvento]\nSucessoCanc=1\nDescSituacao=Nota Cancelada\nXmlRetorno=<procEveNFSe/>\n",
		}}
		rec := post(t, muxDe(f), "/nfse/eventos/cancelamento", envelope(munPadraoNacional, map[string]any{
			"chave": "chave-da-nfse", "evento": evento,
		}))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body)
		}
		if f.iniCancelar != "" {
			t.Errorf("chamou o CancelaNFSe no Padrão Nacional:\n%s", f.iniCancelar)
		}
		return f.iniEvento
	}

	sem := iniDoEvento(map[string]any{"codigo": "2", "motivo": "servico nao prestado"})
	com := iniDoEvento(map[string]any{
		"codigo": "2", "motivo": "servico nao prestado", "numero": "100", "codigo_verificacao": "XYZ",
	})
	// O dhEvento é o relógio: some da comparação para não falhar na virada do segundo.
	semRelogio := func(ini string) string {
		var linhas []string
		for l := range strings.SplitSeq(ini, "\n") {
			if !strings.HasPrefix(l, "dhEvento=") {
				linhas = append(linhas, l)
			}
		}
		return strings.Join(linhas, "\n")
	}
	if semRelogio(sem) != semRelogio(com) {
		t.Errorf("o evento mudou com os campos do ABRASF:\nsem:\n%s\ncom:\n%s", sem, com)
	}
}

// O formato que a ACBrLib de fato devolve, e não o que os testes acima simulam:
// Sucesso=Sim dentro de [RetCancelamento]. Foi assim que o GISS 2.04 respondeu a
// um cancelamento real, e a wrapper, lendo só [Cancelamento], chamou de erro 502
// um cancelamento registrado.
func TestCancelamentoAbrasfLeOSucessoDaRespostaRealDaLib(t *testing.T) {
	f := &libFake{resCancelar: acbr.Result{XML: "Índice informado não encontrado", Resposta: "[CancelarNFSe]\nCodVerificacao=\n" +
		"XmlRetorno=<CancelarNfseResposta><RetCancelamento><NfseCancelamento/></RetCancelamento></CancelarNfseResposta>\n" +
		"[InfCancelamento]\nCodCancelamento=1\nNumeroNFSe=86\n" +
		"[RetCancelamento]\nDataHora=16/09/2026 10:57:25\nMSgCanc=\nNumeroLote=\nNumeroNota=\n" +
		"Situacao=Cancelado\nSucesso=Sim\n"}}
	rec := post(t, muxDe(f), "/nfse/eventos/cancelamento", envelope(munAbrasf, map[string]any{
		"evento": map[string]any{"codigo": "1", "motivo": "erro na emissao da nota", "numero": "86"},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, quero 200: %s", rec.Code, rec.Body)
	}
	var resp RespostaEvento
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Status != "concluido" || resp.DataHora != "16/09/2026 10:57:25" {
		t.Errorf("resposta = %+v", resp)
	}
	// O documento do evento é a resposta do provedor, e não a frase de índice
	// inválido que o worker lê da lista de notas vazia.
	if xml, _ := base64.StdEncoding.DecodeString(resp.XMLBase64); !strings.HasPrefix(string(xml), "<CancelarNfseResposta>") {
		t.Errorf("xml do evento = %q", xml)
	}
}

// O outro lado: sem confirmação, [RetCancelamento] vem com Sucesso vazio e a
// data zerada, e a recusa do provedor tem que continuar recusa.
func TestCancelamentoAbrasfRecusadoContinuaRejeitado(t *testing.T) {
	f := &libFake{resCancelar: acbr.Result{Resposta: "[CancelarNFSe]\nCodVerificacao=\n" +
		"[Erro1]\nCodigo=E79\nCorrecao=\nDescricao=Nota fiscal já cancelada\n" +
		"[RetCancelamento]\nDataHora=30/12/1899\nSituacao=\nSucesso=\n"}}
	rec := post(t, muxDe(f), "/nfse/eventos/cancelamento", envelope(munAbrasf, map[string]any{
		"evento": map[string]any{"codigo": "1", "motivo": "erro na emissao da nota", "numero": "86"},
	}))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, quero 422: %s", rec.Code, rec.Body)
	}
	var resp RespostaEvento
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Status != "rejeitado" || resp.DataHora != "" {
		t.Errorf("resposta = %+v", resp)
	}
}

// O ABRASF não tem chave de acesso: o que volta nesse campo é o link da nota,
// quando o provedor manda um. Nota GISS autorizada sem link tinha o número em
// mãos e era recusada aqui, antes de chegar ao CancelaNFSe, que é justamente
// quem localiza a nota pelo número.
func TestCancelamentoAbrasfSemChaveVaiPeloNumero(t *testing.T) {
	f := &libFake{resCancelar: acbr.Result{
		Resposta: "[Cancelamento]\nSucesso=1\nProtocolo=P9\n", XML: "<evento/>",
	}}
	rec := post(t, muxDe(f), "/nfse/eventos/cancelamento", envelope(munAbrasf, map[string]any{
		"evento": map[string]any{"codigo": "1", "motivo": "erro na emissao da nota", "numero": "100"},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	for _, quero := range []string{"[CancelarNFSe]", "NumeroNFSe=100", "CodCancelamento=1"} {
		if !strings.Contains(f.iniCancelar, quero) {
			t.Errorf("INI não tem %q:\n%s", quero, f.iniCancelar)
		}
	}
}

// Sem chave e sem número não há o que localizar. A recusa é local e diz o campo,
// em vez do erro 108 da biblioteca.
func TestCancelamentoAbrasfSemChaveNemNumeroRecusaSemIrAoProvedor(t *testing.T) {
	f := &libFake{}
	rec := post(t, muxDe(f), "/nfse/eventos/cancelamento", envelope(munAbrasf, map[string]any{
		"evento": map[string]any{"codigo": "1", "motivo": "erro na emissao da nota"},
	}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, quero 400: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "evento.numero") {
		t.Errorf("a recusa não diz qual campo falta: %s", rec.Body)
	}
	if f.iniCancelar != "" {
		t.Errorf("foi ao provedor sem identificar a nota:\n%s", f.iniCancelar)
	}
}

// A mudança acima é só do ABRASF. O evento do Padrão Nacional aponta a chave, e
// número nenhum a substitui.
func TestCancelamentoPadraoNacionalContinuaExigindoAChave(t *testing.T) {
	f := &libFake{}
	rec := post(t, muxDe(f), "/nfse/eventos/cancelamento", envelope(munPadraoNacional, map[string]any{
		"evento": map[string]any{"codigo": "1", "motivo": "erro na emissao da nota", "numero": "100"},
	}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, quero 400: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "chave da NFS-e é obrigatória") {
		t.Errorf("a recusa mudou: %s", rec.Body)
	}
	if f.iniEvento != "" || f.iniCancelar != "" {
		t.Error("foi ao provedor sem a chave")
	}
}

// xMotivo é obrigatório e tem mínimo de 15 caracteres no schema do evento. Sem
// esta recusa o ADN devolve erro de schema, que não diz qual campo faltou.
func TestCancelamentoPadraoNacionalExigeMotivoDeQuinzeCaracteres(t *testing.T) {
	for _, caso := range []struct{ nome, motivo, codigo string }{
		{"sem motivo", "", "1"},
		{"motivo curto", "erro", "1"},
		{"código fora da lista", "servico nao prestado", "3"},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			f := &libFake{}
			rec := post(t, muxDe(f), "/nfse/eventos/cancelamento", envelope(munPadraoNacional, map[string]any{
				"chave":  "chave-da-nfse",
				"evento": map[string]any{"codigo": caso.codigo, "motivo": caso.motivo},
			}))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, quero 400: %s", rec.Code, rec.Body)
			}
			if f.iniEvento != "" {
				t.Error("transmitiu um evento que o schema recusaria")
			}
		})
	}
}

func TestSubstituicaoExigeNumeroDaSubstituida(t *testing.T) {
	f := &libFake{}
	rec := post(t, muxDe(f), "/nfse/eventos/substituicao", envelope(munAbrasf, map[string]any{
		"evento": map[string]any{"dps": pedidoMinimo(munAbrasf), "substituida": map[string]any{}},
	}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, quero 400: %s", rec.Code, rec.Body)
	}
	if f.iniSubstituir != "" {
		t.Error("substituiu sem identificar a nota antiga")
	}
}

func TestSubstituicaoPassaOsIdentificadoresDaNotaAntiga(t *testing.T) {
	f := &libFake{resTransmitir: acbr.Result{Resposta: "[Envio]\nSucesso=1\nNumeroNota=999\n"}}
	rec := post(t, muxDe(f), "/nfse/eventos/substituicao", envelope(munAbrasf, map[string]any{
		"evento": map[string]any{
			"dps":         pedidoMinimo(munAbrasf),
			"substituida": map[string]any{"numero": "100", "serie": "A", "codigo_verificacao": "XYZ"},
			"motivo":      "erro de valor",
		},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if f.sub.NumeroNFSe != "100" || f.sub.SerieNFSe != "A" || f.sub.CodigoVerificacao != "XYZ" {
		t.Errorf("identificadores da substituída = %+v", f.sub)
	}
	if f.sub.CodigoCancelamento != "1" {
		t.Errorf("código de cancelamento default = %q, quero 1", f.sub.CodigoCancelamento)
	}
	if f.iniSubstituir == "" {
		t.Error("a DPS substituta não foi montada")
	}
}

// O Padrão Nacional não tem webservice de substituição: a nota nova carrega o
// grupo subst apontando a chave da antiga, e emiti-la É a substituição. Chamar
// o SubstituiNFSe aqui era a mesma recusa local do cancelamento.
func TestSubstituicaoPadraoNacionalEmiteDPSComGrupoSubst(t *testing.T) {
	f := &libFake{resTransmitir: acbr.Result{Resposta: "[Envio]\nSucesso=1\nNumeroNota=999\n"}}
	rec := post(t, muxDe(f), "/nfse/eventos/substituicao", envelope(munPadraoNacional, map[string]any{
		"evento": map[string]any{
			"dps":         pedidoMinimo(munPadraoNacional),
			"substituida": map[string]any{"chave": "chave-da-antiga"},
			"codigo":      "05",
			"motivo":      "rejeitada pelo tomador",
		},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if f.iniSubstituir != "" {
		t.Errorf("chamou o SubstituiNFSe no Padrão Nacional:\n%s", f.iniSubstituir)
	}
	for _, quero := range []string{
		"[NFSeSubstituicao]", "chSubstda=chave-da-antiga", "cMotivo=05",
		"xMotivo=rejeitada pelo tomador",
	} {
		if !strings.Contains(f.iniEmitir, quero) {
			t.Errorf("INI da DPS substituta não tem %q:\n%s", quero, f.iniEmitir)
		}
	}
	// A DPS inteira continua ali: o grupo subst é um acréscimo à nota, não um
	// documento separado.
	if !strings.Contains(f.iniEmitir, "[IdentificacaoRps]") {
		t.Errorf("a DPS substituta não foi montada:\n%s", f.iniEmitir)
	}
}

// O cMotivo da substituição tem lista PRÓPRIA (dois dígitos) e a lib converte o
// que não reconhece no primeiro da enumeração. Escolher um default seria emitir
// uma nota com justificativa que ninguém pediu.
func TestSubstituicaoPadraoNacionalExigeChaveECodigoDaLista(t *testing.T) {
	for _, caso := range []struct {
		nome   string
		evento map[string]any
	}{
		{"sem chave da substituída", map[string]any{"codigo": "05"}},
		{"sem código", map[string]any{"chave": "chave-da-antiga"}},
		{"código do cancelamento, não da substituição", map[string]any{"chave": "chave-da-antiga", "codigo": "1"}},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			f := &libFake{}
			ev := map[string]any{"dps": pedidoMinimo(munPadraoNacional)}
			if c, ok := caso.evento["codigo"]; ok {
				ev["codigo"] = c
			}
			ev["substituida"] = map[string]any{"chave": caso.evento["chave"]}
			rec := post(t, muxDe(f), "/nfse/eventos/substituicao", envelope(munPadraoNacional, map[string]any{"evento": ev}))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, quero 400: %s", rec.Code, rec.Body)
			}
			if f.iniEmitir != "" {
				t.Error("emitiu a substituta sem a justificativa certa")
			}
		})
	}
}

// A resposta de capacidades tem que dizer o que ESTA API faz no município, não
// repassar a lista crua do provedor: o Padrão Nacional declara CancelarNfse
// falso e mesmo assim cancela, por evento.
func TestCapacidadesDoMunicipioRespondemPeloCaminhoQueUsamos(t *testing.T) {
	f := &libFake{resProvedor: acbr.Result{
		Resposta: "[ObterInformacoesProvedor]\n" +
			"IdentificacaoProvedor=Nome:PadraoNacional|Versao:1.01\n" +
			"ServicosDisponibilizados=EnviarUnitario|EnviarEvento|ConsultarEvento|\n",
	}}
	rec := chamar(t, muxDe(f), http.MethodGet, "/nfse/municipios/"+munPadraoNacional+"?capacidades=1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var resp struct {
		Operacoes   map[string]bool `json:"operacoes"`
		Capacidades Capacidades     `json:"capacidades"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("resposta ilegível: %v", err)
	}
	if !resp.Operacoes["cancelamento"] {
		t.Error("disse que o Padrão Nacional não cancela; cancela por evento")
	}
	if !resp.Operacoes["substituicao"] {
		t.Error("disse que o Padrão Nacional não substitui; substitui pelo grupo subst da DPS")
	}
	if resp.Capacidades.Provedor != "PadraoNacional" {
		t.Errorf("provedor lido da lib = %q", resp.Capacidades.Provedor)
	}
}

// Sem o parâmetro, o endpoint continua sendo consulta de tabela: nada de sessão
// nativa numa rota que hoje responde na hora.
func TestCapacidadesSoQuandoPedidas(t *testing.T) {
	f := &libFake{}
	rec := chamar(t, muxDe(f), http.MethodGet, "/nfse/municipios/"+munPadraoNacional, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "operacoes") {
		t.Errorf("consultou a lib sem ninguém pedir: %s", rec.Body)
	}
}

func TestEventoDesconhecidoEh404(t *testing.T) {
	rec := post(t, muxDe(&libFake{}), "/nfse/eventos/inventado", envelope(munPadraoNacional, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, quero 404", rec.Code)
	}
}

// --- DANFSE -----------------------------------------------------------------

// A NFS-e recupera o PDF pela CHAVE: perder o XML
// não é definitivo. Por chave fala com o provedor (pede certificado); por XML é
// render local (não pede).
func TestPDFPorChaveEPorXML(t *testing.T) {
	f := &libFake{}
	rec := post(t, muxDe(f), "/nfse/pdf", envelope(munPadraoNacional, map[string]any{"chave": "chave-da-nfse"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("por chave: status = %d: %s", rec.Code, rec.Body)
	}
	if f.chavePDF != "chave-da-nfse" {
		t.Errorf("a lib recebeu chave %q", f.chavePDF)
	}

	f2 := &libFake{}
	rec = post(t, muxDe(f2), "/nfse/pdf", map[string]any{
		"xml_b64": base64.StdEncoding.EncodeToString([]byte(xmlFixture("2"))),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("por XML: status = %d: %s", rec.Code, rec.Body)
	}
	if f2.sessao.PFXBase64 != "" {
		t.Error("render local pediu certificado")
	}
	if !strings.Contains(rec.Body.String(), "pdf_b64") {
		t.Errorf("resposta sem pdf_b64: %s", rec.Body)
	}
	// Sem CodigoMunicipio a lib nem lê o XML: quem lê é a classe do provedor, e
	// ela é escolhida pelo município. O pedido não trouxe nenhum, então tem de
	// sair do próprio XML.
	if got := cfgDaSessao(f2.sessao, "CodigoMunicipio"); got != munPadraoNacional {
		t.Errorf("CodigoMunicipio = %q, quero %q: sem ele a lib responde "+
			"\"Nenhum provedor selecionado\"", got, munPadraoNacional)
	}
}

// O município do pedido vence o do XML: é o escape para documento cujo emissor
// a tabela embutida atribui a outro provedor.
func TestPDFPorXMLPrefereOMunicipioDoPedido(t *testing.T) {
	f := &libFake{}
	rec := post(t, muxDe(f), "/nfse/pdf", map[string]any{
		"xml_b64":   base64.StdEncoding.EncodeToString([]byte(xmlFixture("2"))),
		"municipio": munAbrasf,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if got := cfgDaSessao(f.sessao, "CodigoMunicipio"); got != munAbrasf {
		t.Errorf("CodigoMunicipio = %q, quero %q", got, munAbrasf)
	}
}

// XML sem município identificável para ANTES da lib: recusar aqui diz o que
// falta, enquanto a lib só devolveria "Nenhum provedor selecionado".
func TestPDFPorXMLSemMunicipioRecusaAntesDaLib(t *testing.T) {
	f := &libFake{}
	rec := post(t, muxDe(f), "/nfse/pdf", map[string]any{
		"xml_b64": base64.StdEncoding.EncodeToString([]byte(`<NFSe><infNFSe/></NFSe>`)),
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, quero 400: %s", rec.Code, rec.Body)
	}
	if f.sessao.Config != nil {
		t.Error("o pedido chegou à lib mesmo sem município")
	}
}

func TestPDFExigeChaveOuXML(t *testing.T) {
	rec := post(t, muxDe(&libFake{}), "/nfse/pdf", map[string]any{})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, quero 400: %s", rec.Code, rec.Body)
	}
}

// --- consultas e municípios -------------------------------------------------

func TestConsultaPorNumeroUsaPaginaUmPorPadrao(t *testing.T) {
	f := &libFake{}
	rec := post(t, muxDe(f), "/nfse/consultas/numero", envelope(munPadraoNacional, map[string]any{"numero": "42"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "pagina=1") {
		t.Errorf("página default deveria ser 1: %s", rec.Body)
	}
}

func TestConsultaDesconhecidaEh404(t *testing.T) {
	rec := post(t, muxDe(&libFake{}), "/nfse/consultas/inventada", envelope(munPadraoNacional, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, quero 404", rec.Code)
	}
}

// A tabela de municípios é como o cliente descobre, antes de montar qualquer
// coisa, se vale a pena tentar. Não leva certificado.
func TestConsultaDeMunicipioNaoPedeCertificado(t *testing.T) {
	rec := chamar(t, muxDe(&libFake{}), http.MethodGet, "/nfse/municipios/"+munPadraoNacional, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var corpo struct {
		Provedor  string `json:"provedor"`
		Layout    string `json:"layout"`
		Suportado bool   `json:"suportado"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &corpo)
	if !corpo.Suportado || corpo.Layout != string(LayoutPadraoNacional) || corpo.Provedor == "" {
		t.Errorf("corpo = %+v", corpo)
	}

	rec = chamar(t, muxDe(&libFake{}), http.MethodGet, "/nfse/municipios/"+munDesconhecido, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &corpo)
	if corpo.Suportado {
		t.Error("município inexistente marcado como suportado")
	}
}

func TestNomeECapacidades(t *testing.T) {
	m := NovoModulo(&libFake{})
	if m.Nome() != "nfse" {
		t.Errorf("nome = %q", m.Nome())
	}
	caps := strings.Join(m.Capacidades(), ",")
	for _, quero := range []string{"xml", "transmissao", "eventos", "consulta-dps", "pdf"} {
		if !strings.Contains(caps, quero) {
			t.Errorf("capacidade %q não anunciada", quero)
		}
	}
}

// Nota autorizada não pode voltar como recusa: quem lê 422 entende que nada saiu,
// e emite de novo. As palavras vêm da descrição do serviço, no XML da resposta.
func TestTransmissao_NotaAutorizadaQueCitaOProvedorNaoViraRecusa(t *testing.T) {
	f := &libFake{resTransmitir: acbr.Result{
		Resposta: "[Envio]\nSucesso=1\nNumeroNota=123\n" +
			"XmlEnvio=<xDescServ>Sistema implementado para provedor de internet</xDescServ>\n",
		XML: "<NFSe/>",
	}}
	xml := base64.StdEncoding.EncodeToString([]byte(xmlFixture("2")))

	rec := post(t, muxDe(f), "/nfse/transmissao", envelope(munPadraoNacional, map[string]any{"xml_b64": xml}))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, quero 200: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"status":"autorizado"`) {
		t.Errorf("a nota autorizada se perdeu: %s", rec.Body)
	}
}

// O cnpjConsulta só leva CNPJ: a lib recusa outro tamanho antes de enviar.
func TestCnpjConsultaSoComCatorzeDigitos(t *testing.T) {
	for in, quero := range map[string]string{
		"12.345.678/0001-90": "12345678000190",
		"12345678000190":     "12345678000190",
		"123.456.789-09":     "",
		"":                   "",
	} {
		if got := cnpjConsulta(Emitente{CNPJ: in}, SessaoNacional); got != quero {
			t.Errorf("cnpjConsulta(%q) = %q, quero %q", in, got, quero)
		}
	}
}

// Respostas da lib na r49010 com o patch 0005, contra o ADN de homologação
// (2026-11-10), sem e com o cnpjConsulta.
const (
	dfeRejeicaoMuda = "[ConsultarDFe]\nChaveNFSe=\nNSU=600\nXmlEnvio=/DFe/600\n" +
		`XmlRetorno={"TipoConsulta":"InscricaoCertificado","StatusProcessamento":"REJEICAO","LoteDFe":[],"Alertas":[],"Erros":[],"TipoAmbiente":"HOMOLOGACAO","VersaoAplicativo":"1.0.0.0","DataHoraProcessamento":"2026-11-10T20:56:59.9474435-03:00"}` + "\n"
	dfeNenhumDocumento = "[ConsultarDFe]\nChaveNFSe=\nNSU=600\nXmlEnvio=/DFe/600?cnpjConsulta=12345678000190\n" +
		`XmlRetorno={"TipoConsulta":"CnpjBase","StatusProcessamento":"NENHUM_DOCUMENTO_LOCALIZADO","LoteDFe":[],"Alertas":[],"Erros":[{"Codigo":"E2220","Descricao":"Nenhum documento localizado"}],"TipoAmbiente":"HOMOLOGACAO","VersaoAplicativo":"1.0.0.0","DataHoraProcessamento":"2026-11-10T20:56:57.7863138-03:00"}` +
		"\n\n[Erro1]\nCodigo=E2220\nCorrecao=\nDescricao=Nenhum documento localizado\n"
)

func TestRejeicaoSemErro(t *testing.T) {
	casos := map[string]struct {
		resposta string
		quero    bool
	}{
		"rejeição sem erro listado": {dfeRejeicaoMuda, true},
		"rejeição com CRLF":         {strings.ReplaceAll(dfeRejeicaoMuda, "\n", "\r\n"), true},
		"nenhum documento":          {dfeNenhumDocumento, false},
		"rejeição com erro listado": {"[ConsultarDFe]\n" + `XmlRetorno={"StatusProcessamento":"REJEICAO","Erros":[{"Codigo":"E1"}]}` + "\n", false},
		"retorno que não é JSON":    {"[ConsultarDFe]\nXmlRetorno=<retorno/>\n", false},
		"sem XmlRetorno":            {"[ConsultarDFe]\nSucesso=1\nUltimoNSU=7\n", false},
	}
	for nome, c := range casos {
		if got := rejeicaoSemErro(c.resposta); got != c.quero {
			t.Errorf("%s: rejeicaoSemErro = %v, quero %v", nome, got, c.quero)
		}
	}
}

// A rejeição muda do ADN chegava como 200, código 0 e nenhum erro: igual a uma
// fila sem documentos novos.
func TestDistribuicaoRejeitadaSemErroNaoEhSucesso(t *testing.T) {
	f := &libFake{resConsulta: acbr.Result{Resposta: dfeRejeicaoMuda}}
	rec := post(t, muxDe(f), "/nfse/distribuicao", envelope(munPadraoNacional, map[string]any{"nsu": 600}))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "distribuicao_rejeitada") {
		t.Fatalf("status = %d, quero 502 distribuicao_rejeitada: %s", rec.Code, rec.Body)
	}

	f = &libFake{resConsulta: acbr.Result{Resposta: dfeNenhumDocumento}}
	rec = post(t, muxDe(f), "/nfse/distribuicao", envelope(munPadraoNacional, map[string]any{"nsu": 600}))
	if rec.Code != http.StatusOK {
		t.Fatalf("nenhum documento virou erro: status = %d: %s", rec.Code, rec.Body)
	}
}
