// Package fiscal é o vocabulário comum aos módulos de documento (hoje, a
// NFS-e): o certificado que chega no payload, o ambiente, a montagem
// do Sessao e a tradução dos erros da lib para HTTP.
//
// Existe para que essas quatro decisões sejam tomadas UMA vez. Num serviço em
// que cada requisição carrega um certificado alheio, "cada módulo trata do seu
// jeito" é como se vaza um.
package fiscal

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
)

// Certificado é o A1 (.pfx) que o cliente envia na chamada que transmite.
//
// Ele NÃO é persistido em lugar nenhum: vai para o worker por socket unix, é
// usado na sessão nativa e morre com ela. Os métodos String/LogValue abaixo
// existem para que um %v ou um slog distraído não o despeje em log: a única
// forma realista de ele escapar deste processo.
type Certificado struct {
	PFXBase64 string `json:"pfx_b64"`
	Senha     string `json:"senha"`
}

// String redige o conteúdo. Sem isto, um fmt.Sprintf("%v", pedido) num handler
// bastaria para gravar o certificado e a senha no log.
func (c Certificado) String() string { return "Certificado{redigido}" }

// LogValue redige no slog (que não usa String() para structs).
func (c Certificado) LogValue() slog.Value { return slog.StringValue("Certificado{redigido}") }

// Informado indica se veio algum certificado.
func (c Certificado) Informado() bool { return strings.TrimSpace(c.PFXBase64) != "" }

// tamanhoMaxPFX limita o .pfx aceito. Um A1 típico tem poucos KB; o teto barra
// corpo absurdo antes de gastar CPU decodificando.
const tamanhoMaxPFX = 512 << 10

// Validar confere presença e forma. Não abre o PFX: quem valida senha e
// conteúdo é a lib nativa, no worker; aqui é só a triagem barata.
func (c Certificado) Validar() error {
	if !c.Informado() {
		return errors.New("certificado.pfx_b64 é obrigatório para transmitir")
	}
	// Informado() já garantiu conteúdo não vazio, e base64 não vazio decodifica
	// para pelo menos um byte: não há caso de "decodificou para nada".
	bruto, err := base64.StdEncoding.DecodeString(strings.TrimSpace(c.PFXBase64))
	if err != nil {
		return errors.New("certificado.pfx_b64 não é base64 válido")
	}
	if len(bruto) > tamanhoMaxPFX {
		return fmt.Errorf("certificado.pfx_b64 tem %d bytes; o limite é %d", len(bruto), tamanhoMaxPFX)
	}
	if c.Senha == "" {
		return errors.New("certificado.senha é obrigatória")
	}
	return nil
}

// Ambientes aceitos no campo "ambiente" do payload. São os dois únicos valores:
// qualquer outro é erro do cliente, não um sinônimo de homologação.
const (
	AmbienteHomologacao = "homologacao"
	AmbienteProducao    = "producao"
)

// NormalizarAmbiente devolve o ambiente canônico e se o valor era reconhecido.
// Vazio é homologação: é o default declarado no contrato e o lado seguro.
//
// PONTO ÚNICO, e é o que importa aqui: o mesmo campo vira DOIS códigos
// diferentes (o ordinal da sessão nativa e o tpAmb do XML). Enquanto cada um
// normalizava por conta própria, "Producao" abria a sessão em produção e
// escrevia tpAmb=2 no documento: rejeição 252, ou um documento de homologação
// no webservice de produção. Os dois derivam desta função e não têm como
// divergir de novo.
func NormalizarAmbiente(ambiente string) (string, bool) {
	switch a := strings.ToLower(strings.TrimSpace(ambiente)); a {
	case "":
		return AmbienteHomologacao, true
	case AmbienteHomologacao, AmbienteProducao:
		return a, true
	default:
		return AmbienteHomologacao, false
	}
}

// reTpAmb casa o tpAmb declarado no XML montado.
var reTpAmb = regexp.MustCompile(`<tpAmb>\s*([12])\s*</tpAmb>`)

// AmbienteDoXML lê o ambiente do XML já montado, e devolve "" quando não acha.
//
// Existe para a transmissão NÃO depender de o cliente repetir o ambiente: o XML
// já diz em qual ele foi montado, e divergir disso é rejeição 252 na certa, ou
// pior, um documento de teste indo para o webservice de produção. O tpAmb da
// SEFAZ é 1=produção e 2=homologação, o oposto do ordinal da biblioteca, que é
// 0=produção; a conversão fica em AmbienteOrdinal.
func AmbienteDoXML(xml string) string {
	switch TpAmbDoXML(xml) {
	case 1:
		return AmbienteProducao
	case 2:
		return AmbienteHomologacao
	default:
		return ""
	}
}

// TpAmbDoXML lê o tpAmb do XML já montado (1 ou 2), e devolve 0 quando não
// acha: é o formato que AmbienteDoPedido confere.
func TpAmbDoXML(xml string) int {
	m := reTpAmb.FindStringSubmatch(xml)
	if len(m) != 2 {
		return 0
	}
	n, _ := strconv.Atoi(m[1]) // o regex só deixa passar 1 ou 2
	return n
}

// AmbienteDoPedido normaliza o ambiente NO PRÓPRIO pedido, para que a sessão
// nativa e o arquivo intermediário leiam o mesmo valor, e confere o tpAmb
// explícito do documento contra ele.
//
// Dois valores para a mesma decisão é como um documento de homologação vai
// parar no webservice de produção: em vez de eleger um vencedor em silêncio,
// recusa e diz que se contradizem. tpAmb 0 é a ausência do campo. campoTpAmb é
// o caminho dele no payload, para a mensagem dizer ONDE está a contradição;
// vazio significa que aquele documento não tem tpAmb no contrato.
func AmbienteDoPedido(ambiente *string, tpAmb int, campoTpAmb string) error {
	amb, err := AmbienteValido(*ambiente)
	if err != nil {
		return err
	}
	*ambiente = amb
	if campoTpAmb != "" && (tpAmb == 1 || tpAmb == 2) && TpAmb(amb) != strconv.Itoa(tpAmb) {
		return httpx.NovoErro(http.StatusBadRequest, "ambiente_divergente",
			campoTpAmb+" contradiz o campo ambiente: informe um dos dois")
	}
	return nil
}

// AmbienteOrdinal traduz o ambiente para o valor que a ACBrLib espera na
// configuração da sessão. Produção = 0, homologação = 1 (é a ordem do enum do
// ACBr, não do tpAmb da SEFAZ: invertê-los emitiria em produção achando que era
// homologação).
func AmbienteOrdinal(ambiente string) string {
	if a, _ := NormalizarAmbiente(ambiente); a == AmbienteProducao {
		return "0"
	}
	return "1"
}

// TpAmb traduz o ambiente para o tpAmb que vai NO XML, na convenção da SEFAZ:
// 1 = produção, 2 = homologação. É o oposto do AmbienteOrdinal, e por isso os
// dois moram lado a lado: quem mexer num vê o outro.
func TpAmb(ambiente string) string {
	if a, _ := NormalizarAmbiente(ambiente); a == AmbienteProducao {
		return "1"
	}
	return "2"
}

// AmbienteValido normaliza o ambiente do pedido, recusando com 400 o valor que
// não é reconhecido. Devolve o canônico, que é o que deve seguir para a sessão
// E para o INI.
//
// Recusar em vez de assumir homologação é deliberado: um "prod" digitado errado
// que virasse homologação em silêncio produziria um documento sem valor fiscal
// com resposta 200.
func AmbienteValido(ambiente string) (string, error) {
	a, ok := NormalizarAmbiente(ambiente)
	if !ok {
		return "", httpx.NovoErro(http.StatusBadRequest, "ambiente_invalido",
			`ambiente deve ser "`+AmbienteHomologacao+`" ou "`+AmbienteProducao+`"; omitir assume homologação`)
	}
	return a, nil
}

// Sessao monta a configuração da sessão nativa. secao é a seção de config do
// documento na ACBrLib ("NFSe").
//
// cert zerado é legítimo e é o caso da geração: montar e validar não assinam
// nem falam com a SEFAZ, então não precisam de certificado.
func Sessao(cnpj, secao, ambiente string, cert Certificado) acbr.Sessao {
	return acbr.Sessao{
		CNPJ:      cnpj,
		PFXBase64: strings.TrimSpace(cert.PFXBase64),
		SenhaPFX:  cert.Senha,
		Config:    []acbr.ConfigKV{{Section: secao, Key: "Ambiente", Value: AmbienteOrdinal(ambiente)}},
	}
}

// SoDigitos remove tudo que não é dígito.
func SoDigitos(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ErroDaLib traduz uma falha do binding no erro de resposta. A distinção
// entre os casos não é cosmética. Ela diz ao cliente se pode repetir:
//
//   - indisponível: a chamada NÃO saiu; repetir é seguro (503);
//   - não suportado: a lib está viva, a operação não existe para este documento (422);
//   - indeterminado: o pedido PODE ter chegado à SEFAZ; repetir pode duplicar (502);
//   - o resto: a lib falhou de forma conhecida (502).
func ErroDaLib(doc string, res acbr.Result, err error) *httpx.Erro {
	return ErroDaLibComDica(doc, res, err, "NÃO repita: consulte pela chave para saber o desfecho")
}

// ErroDaLibComDica é ErroDaLib com o que fazer no desfecho indeterminado dito
// pela operação: nem toda operação tem chave, e em algumas repetir é seguro.
func ErroDaLibComDica(doc string, res acbr.Result, err error, dica string) *httpx.Erro {
	detalhes := detalhesDaLib(res)
	codigo := codigoDoErroDaLib(err)
	switch codigo {
	case "lib_indisponivel":
		return httpx.ErroComDetalhes(http.StatusServiceUnavailable, codigo,
			"o motor fiscal de "+doc+" não está disponível; a chamada não foi enviada", detalhes)
	case "operacao_nao_suportada":
		return httpx.ErroComDetalhes(http.StatusUnprocessableEntity, codigo,
			"esta operação não existe para "+doc, detalhes)
	case "desfecho_indeterminado":
		return httpx.ErroComDetalhes(http.StatusBadGateway, codigo,
			"a operação pode ter sido transmitida e a resposta se perdeu: "+dica,
			detalhes)
	default:
		return httpx.ErroComDetalhes(http.StatusBadGateway, codigo,
			"o motor fiscal de "+doc+" falhou: "+err.Error(), detalhes)
	}
}

// codigoDoErroDaLib é o código que ErroDaLib dá ao erro.
func codigoDoErroDaLib(err error) string {
	switch {
	case errors.Is(err, acbr.ErrUnavailable):
		return "lib_indisponivel"
	case errors.Is(err, acbr.ErrNaoSuportado):
		return "operacao_nao_suportada"
	case errors.Is(err, acbr.ErrIndeterminado):
		return "desfecho_indeterminado"
	default:
		return "falha_na_lib"
	}
}

func detalhesDaLib(res acbr.Result) any {
	if res.Codigo == 0 && strings.TrimSpace(res.Resposta) == "" {
		return nil
	}
	return map[string]any{"codigo": res.Codigo, "resposta": SemCaminhos(res.Resposta)}
}

// reCaminho acha um caminho absoluto de arquivo (dois ou mais segmentos),
// sem pegar URL (o "/" depois de ":" ou de outro "/") nem tag de XML.
var reCaminho = regexp.MustCompile(`(^|[^\w:/.~-])/(?:[\w.@+~-]+/)+[\w.@+~-]*`)

// SemCaminhos troca os caminhos absolutos do texto da lib por "<caminho>". O
// texto vai ao cliente para diagnóstico; o layout do container (diretório da
// sessão, com o CNPJ no nome, schemas, log) não precisa ir junto.
func SemCaminhos(s string) string {
	return reCaminho.ReplaceAllString(s, "${1}<caminho>")
}

// --- gerar o XML -----------------------------------------------

// Validacao é o resultado das regras de negócio da lib.
//
// Suportada existe porque nem todo documento a expõe: a NFS-e não tem. Dizer
// "ok: true" quando validação nenhuma rodou seria mentir sobre a garantia que o
// cliente tem em mãos.
type Validacao struct {
	OK        bool     `json:"ok"`
	Suportada bool     `json:"suportada"`
	Mensagens []string `json:"mensagens,omitempty"`
}

// Montador é o que a geração precisa da lib: montar o XML e validar as regras.
// Qualquer binding de documento o satisfaz.
type Montador interface {
	MontarXML(ctx context.Context, t acbr.Sessao, ini string) (acbr.Result, error)
	ValidarRegras(ctx context.Context, t acbr.Sessao, ini string) (acbr.Result, error)
}

// Montar gera o documento, e é comum a todos: monta o XML a partir do INI e roda
// as regras de negócio. Não assina e não fala com a SEFAZ, por isso a Sessao
// que chega aqui não precisa (nem deve) trazer certificado.
//
// São duas sessões nativas. É deliberado: sem certificado, abrir sessão é
// barato: o custo real, carregar o PFX, só existe na transmissão. Juntar as duas num
// método do binding é otimização a fazer depois de medir.
func Montar(ctx context.Context, svc Montador, t acbr.Sessao, ini string) (xml string, val Validacao, res acbr.Result, err error) {
	res, err = svc.MontarXML(ctx, t, ini)
	if err != nil {
		return "", Validacao{}, res, err
	}
	val, resVal, err := validarRegras(ctx, svc, t, ini)
	if err != nil {
		// A validação é a segunda chamada, e falhar nela não é detalhe: o XML
		// existe, mas ninguém conferiu as regras. Devolver o documento com
		// "ok" aqui seria entregar um carimbo que não foi dado.
		return "", Validacao{}, resVal, err
	}
	return res.XML, val, res, nil
}

// validarRegras roda a validação de regras de negócio da lib.
//
// ARMADILHA DA ABI, e ela vale para todo documento: a lib devolve SEMPRE código
// 0 aqui, mesmo com rejeições: as ACBrLib fazem SetRetorno(ErrOK, Erros)
// incondicionalmente (ACBrLibCTeBase.pas:554 é um exemplo). Quem diz que
// passou é a RESPOSTA VIR VAZIA. Conferir o código daria "válido" para qualquer
// documento.
func validarRegras(ctx context.Context, svc Montador, t acbr.Sessao, ini string) (Validacao, acbr.Result, error) {
	res, err := svc.ValidarRegras(ctx, t, ini)
	switch {
	case errors.Is(err, acbr.ErrNaoSuportado):
		// A lib não expõe validação para este documento (NFS-e). Honesto é dizer
		// que não rodou, não fingir que passou.
		//
		// A sentinela é o ÚNICO erro tolerado aqui, e é por isso que ela
		// atravessa o RPC num campo próprio (rpc.go, NaoSuportado). Tratar
		// qualquer erro como "não suportada" transformava worker reiniciado,
		// timeout e vaga esgotada em "validação ok, só não rodou".
		return Validacao{OK: true, Suportada: false}, acbr.Result{}, nil
	case err != nil:
		return Validacao{}, res, err
	}
	msgs := Linhas(res.Resposta)
	return Validacao{OK: len(msgs) == 0, Suportada: true, Mensagens: msgs}, res, nil
}

// --- entrada e saída --------------------------------------------------------

// reDTD acha declaração de DTD ou de entidade, em qualquer caixa.
var reDTD = regexp.MustCompile(`(?i)<!(DOCTYPE|ENTITY)`)

// XMLdeBase64 decodifica o campo xml_b64 de um pedido. O erro (400) nomeia o
// campo que o cliente errou.
func XMLdeBase64(campo, b64 string) (string, error) {
	bruto, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return "", httpx.NovoErro(http.StatusBadRequest, "xml_invalido", campo+" não é base64 válido")
	}
	if len(strings.TrimSpace(string(bruto))) == 0 {
		return "", httpx.NovoErro(http.StatusBadRequest, "xml_invalido", campo+" está vazio")
	}
	// Documento fiscal não tem DTD. A libxml2 da lib, depois da primeira
	// assinatura na thread, expande entidades externas: um DOCTYPE com ENTITY
	// leria arquivos do container ou buscaria URLs, e o conteúdo voltaria no
	// DANFE ou no erro.
	if reDTD.Match(bruto) {
		return "", httpx.NovoErro(http.StatusBadRequest, "xml_invalido",
			campo+" tem DOCTYPE ou ENTITY, que documento fiscal não usa")
	}
	return string(bruto), nil
}

// Base64 codifica um texto para devolver ao cliente.
func Base64(s string) string {
	if s == "" {
		return ""
	}
	return base64.StdEncoding.EncodeToString([]byte(s))
}

// DecodarAninhado decodifica um bloco aninhado do pedido (o "evento"), recusando
// campo desconhecido como no nível de cima. Devolve a mensagem de erro, ou "".
func DecodarAninhado(rotulo string, bruto json.RawMessage, dst any) string {
	if len(bruto) == 0 {
		bruto = json.RawMessage("{}")
	}
	dec := json.NewDecoder(strings.NewReader(string(bruto)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if campo, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return rotulo + ": campo desconhecido " + campo
		}
		return rotulo + ": " + err.Error()
	}
	return ""
}

// --- status HTTP ------------------------------------------------------------

// StatusDoDesfecho mapeia o desfecho de uma transmissão para HTTP. Rejeitado é
// 422 (o documento do cliente não passou), não 200, mas o corpo vai completo,
// com cStat e motivo, porque é isso que ele precisa para corrigir.
//
// Processando é 202: o provedor aceitou o lote e ainda não decidiu. Não é
// sucesso para gravar a nota como emitida, nem falha para reenviar.
func StatusDoDesfecho(status string) int {
	switch status {
	case "autorizado":
		return http.StatusOK
	case "processando":
		return http.StatusAccepted
	// Denegado (NF-e) também é 422, mas o corpo traz o XML: a nota existe na
	// SEFAZ, o número foi consumido e o documento denegado se guarda.
	case "rejeitado", "denegado":
		return http.StatusUnprocessableEntity
	default:
		return http.StatusBadGateway
	}
}

// StatusDoEvento é o equivalente para eventos.
func StatusDoEvento(status string) int {
	switch status {
	case "concluido":
		return http.StatusOK
	case "rejeitado":
		return http.StatusUnprocessableEntity
	default:
		return http.StatusBadGateway
	}
}

// --- utilidades -------------------------------------------------------------

// Linhas quebra um texto em linhas não vazias (saída de validação da lib).
func Linhas(s string) []string {
	var out []string
	for l := range strings.SplitSeq(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// Primeiro devolve o primeiro valor não vazio.
func Primeiro(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
