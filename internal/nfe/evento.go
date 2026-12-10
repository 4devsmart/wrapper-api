package nfe

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/fiscal"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
	"github.com/4devsmart/wrapper-api/internal/platform/inifmt"
)

// Eventos da NF-e (NT 2011.004 e Manual de Orientação do Contribuinte). A lib
// lê o evento do INI [EVENTO]/[EVENTO001] (TEventoNFe.LerFromIni) e o envia
// num lote de um (NFE_EnviarEvento). Sem NF-e carregada, ela não completa
// nada: órgão, CNPJ, chave e protocolo vão todos no INI.

const (
	tpEventoCancelamento = "110111"
	tpEventoCCe          = "110110"
	// maxSeqCCe é o teto do nSeqEvento da CC-e: até 20 cartas por nota.
	maxSeqCCe    = 20
	versaoEvento = "1.00"
	// cStatLoteEventos é o lote de eventos processado: só então os itens têm
	// desfecho. Outro cStat no lote é recusa do lote inteiro.
	cStatLoteEventos = 128
)

// cStat do evento que o registram (ACBrNFeWebServices.TNFeEnvEvento): são os
// que trazem procEventoNFe.
var cStatEventoRegistrado = map[int]bool{
	135: true, // registrado e vinculado à NF-e
	136: true, // registrado, ainda não vinculado
	155: true, // cancelamento homologado fora de prazo
}

// dicaEvento é o que fazer com o evento de desfecho indeterminado: o mesmo
// evento, se já registrado, volta como duplicidade (573), sem efeito.
const dicaEvento = "repetir o mesmo evento é seguro: se ele já foi registrado, volta a rejeição 573"

var reProtocolo = regexp.MustCompile(`^\d{15}$`)

// condUsoCCe é o xCondUso da CC-e, um dos dois valores que o XSD admite (o sem
// acento, como a lib o tem por padrão). Precisa ir no INI: a leitura do INI
// troca o padrão da lib pelo que achar, e sem a chave ele fica vazio.
const condUsoCCe = "A Carta de Correcao e disciplinada pelo paragrafo 1o-A do art. 7o do Convenio S/N, " +
	"de 15 de dezembro de 1970 e pode ser utilizada para regularizacao de erro ocorrido na emissao de " +
	"documento fiscal, desde que o erro nao esteja relacionado com: I - as variaveis que determinam o " +
	"valor do imposto tais como: base de calculo, aliquota, diferenca de preco, quantidade, valor da " +
	"operacao ou da prestacao; II - a correcao de dados cadastrais que implique mudanca do remetente ou " +
	"do destinatario; III - a data de emissao ou de saida."

// Cancelar envia o evento de cancelamento de uma NF-e autorizada.
func (o *Operador) Cancelar(ctx context.Context, p PedidoCancelamento) (RespostaEvento, error) {
	chave := fiscal.SoDigitos(p.Chave)
	if err := conferirChave(chave); err != nil {
		return RespostaEvento{}, err
	}
	if !reProtocolo.MatchString(strings.TrimSpace(p.Protocolo)) {
		return RespostaEvento{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"protocolo é o nProt da autorização da nota: 15 dígitos")
	}
	just, err := textoLivre("justificativa", p.Justificativa, 255)
	if err != nil {
		return RespostaEvento{}, err
	}
	if err := validarCertificado(p.Certificado); err != nil {
		return RespostaEvento{}, err
	}
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, 0, ""); err != nil {
		return RespostaEvento{}, err
	}
	ev := evento{
		chave:    chave,
		tipo:     tpEventoCancelamento,
		seq:      1,
		detalhes: [][2]string{{"nProt", strings.TrimSpace(p.Protocolo)}, {"xJust", just}},
	}
	return o.enviarEvento(ctx, ev, p.Ambiente, p.Certificado)
}

// CartaCorrecao envia a CC-e de uma NF-e autorizada. Cada carta substitui a
// anterior e precisa da sequência seguinte: quem guarda a última é o cliente.
func (o *Operador) CartaCorrecao(ctx context.Context, p PedidoCartaCorrecao) (RespostaEvento, error) {
	chave := fiscal.SoDigitos(p.Chave)
	if err := conferirChave(chave); err != nil {
		return RespostaEvento{}, err
	}
	if p.Sequencia < 1 || p.Sequencia > maxSeqCCe {
		return RespostaEvento{}, httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			"sequencia é o número desta carta para a nota, de 1 a 20: a primeira é 1, e cada nova substitui a anterior")
	}
	correcao, err := textoLivre("correcao", p.Correcao, 1000)
	if err != nil {
		return RespostaEvento{}, err
	}
	if err := validarCertificado(p.Certificado); err != nil {
		return RespostaEvento{}, err
	}
	if err := fiscal.AmbienteDoPedido(&p.Ambiente, 0, ""); err != nil {
		return RespostaEvento{}, err
	}
	ev := evento{
		chave:    chave,
		tipo:     tpEventoCCe,
		seq:      p.Sequencia,
		detalhes: [][2]string{{"xCorrecao", correcao}, {"xCondUso", condUsoCCe}},
	}
	return o.enviarEvento(ctx, ev, p.Ambiente, p.Certificado)
}

// evento é o que muda de um evento para outro; o resto do INI é comum.
type evento struct {
	chave, tipo string
	seq         int
	detalhes    [][2]string
	// orgao e autor valem para o evento que não é do emitente (a manifestação:
	// órgão 91, o Ambiente Nacional, e o CNPJ/CPF do destinatário). Zerados, são
	// a UF e o emitente da chave.
	orgao int
	autor string
}

func (e evento) cOrgao() int {
	if e.orgao != 0 {
		return e.orgao
	}
	return cufDaChave(e.chave)
}

func (e evento) documentoDoAutor() string {
	return fiscal.Primeiro(e.autor, documentoDaChave(e.chave))
}

// ini monta o INI do evento. O dhEvento sai no fuso da UF da chave, porque a
// lib carimba o offset pela UF do cOrgao: hora de outro fuso viraria evento
// no futuro, que a SEFAZ recusa.
func (e evento) ini() string {
	cuf := e.cOrgao()
	var b inifmt.Builder
	b.EmUF(cuf)
	b.Secao("EVENTO")
	b.KV("idLote", "1")
	b.Secao("EVENTO001")
	b.KV("chNFe", e.chave)
	b.KVInt("cOrgao", cuf)
	b.KV("CNPJ", e.documentoDoAutor())
	b.KV("dhEvento", b.DataHora(""))
	b.KV("tpEvento", e.tipo)
	b.KVInt("nSeqEvento", e.seq)
	b.KV("versaoEvento", versaoEvento)
	for _, kv := range e.detalhes {
		b.KV(kv[0], kv[1])
	}
	return b.String()
}

func (o *Operador) enviarEvento(ctx context.Context, e evento, ambiente string, cert fiscal.Certificado) (RespostaEvento, error) {
	uf := inifmt.UFDoCodigo(cufDaChave(e.chave))
	registrar(ctx, uf, ambiente)
	res, err := o.lib.Cancelar(ctx, o.sessao(e.documentoDoAutor(), uf, ambiente, cert), e.ini())
	if err != nil {
		return RespostaEvento{}, o.erroDaLibComDica(res, err, dicaEvento)
	}
	if res.Codigo != 0 && falhaDeSchemaDoEvento(res.Resposta) {
		registrarDesfecho(ctx, "schema_invalido", 0)
		return RespostaEvento{}, httpx.ErroComDetalhes(http.StatusUnprocessableEntity, "schema_invalido",
			"o evento assinado não passou no XSD; nada foi enviado à SEFAZ",
			map[string]any{"resposta": fiscal.SemCaminhos(res.Resposta)})
	}
	if res.Codigo != 0 {
		// A lib assina e envia na mesma chamada; a exceção não diz se o evento
		// saiu. A consulta pela chave mostra se a nota ficou cancelada.
		return RespostaEvento{}, o.erroDaLibComDica(res,
			fmt.Errorf("NFE_EnviarEvento retornou %d: %w", res.Codigo, acbr.ErrIndeterminado), dicaEvento)
	}
	r, ok := respostaDoEvento(res.Resposta)
	if !ok {
		return RespostaEvento{}, o.erroDaLibComDica(res,
			fmt.Errorf("resposta do evento ilegível: %w", acbr.ErrIndeterminado), dicaEvento)
	}
	r.Chave, r.Evento, r.Sequencia = fiscal.Primeiro(r.Chave, e.chave), e.tipo, e.seq
	registrarDesfecho(ctx, r.Status, r.CStat)
	return r, nil
}

// falhaDeSchemaDoEvento reconhece a recusa do XSD do evento. Diferente da
// NF-e, que tem código próprio (-11), o evento volta com o código genérico de
// exceção (-10): o TNFeEnvEvento levanta a exceção na montagem da mensagem,
// ANTES do envio, com um destes textos. Só o começo é comparado porque a lib
// devolve o acento em Latin-1 ou UTF-8 conforme a configuração.
func falhaDeSchemaDoEvento(resp string) bool {
	return strings.HasPrefix(resp, "Falha na valida") &&
		(strings.Contains(resp, "da Mensagem do Evento:") || strings.Contains(resp, "dos dados do Evento:"))
}

// respostaDoEvento lê a resposta de NFE_EnviarEvento: [Evento] é o lote, e
// [Evento001] o item, que só existe com o lote processado (128).
func respostaDoEvento(resp string) (RespostaEvento, bool) {
	s, ok := lerINI(resp)
	if !ok || s["evento"] == nil {
		return RespostaEvento{}, false
	}
	lote := s["evento"]
	r := RespostaEvento{CStat: inteiro(lote["cstat"]), Motivo: lote["xmotivo"], Status: "rejeitado"}
	item := s["evento001"]
	if r.CStat != cStatLoteEventos || item == nil {
		return r, true
	}
	r.Chave = item["chnfe"]
	r.CStat, r.Motivo = inteiro(item["cstat"]), item["xmotivo"]
	if cStatEventoRegistrado[r.CStat] {
		r.Status = "registrado"
		r.Protocolo = item["nprot"]
		r.DataRegistro = item["dhregevento"]
		if x := item["xml"]; strings.Contains(x, "<procEventoNFe") {
			r.XMLBase64 = fiscal.Base64(x)
		}
	}
	return r, true
}

// statusDoEvento: registrado 200; rejeitado 422, com o corpo completo.
func statusDoEvento(r RespostaEvento) int {
	if r.Status == "registrado" {
		return http.StatusOK
	}
	return http.StatusUnprocessableEntity
}

// textoLivre normaliza o texto livre de um evento para os tipos do XSD
// (justificativa e correção): de 15 a max caracteres de Latin-1, sem quebra de
// linha nem espaço nas pontas. Espaços repetidos viram um. Caractere fora do
// Latin-1 (travessão, emoji) é recusa aqui, em vez de falha de schema na lib.
func textoLivre(campo, s string, maxRunas int) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	n := utf8.RuneCountInString(s)
	if n < 15 || n > maxRunas {
		return "", httpx.NovoErro(http.StatusBadRequest, "campo_obrigatorio",
			campo+" precisa ter de 15 a "+strconv.Itoa(maxRunas)+" caracteres (veio com "+strconv.Itoa(n)+")")
	}
	for _, r := range s {
		// Controle (C0, DEL, C1) o XSD não aceita, e o NUL cortaria a string
		// C a caminho da lib, depois desta conferência de tamanho.
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			return "", httpx.NovoErro(http.StatusBadRequest, "pedido_invalido",
				campo+" tem caractere de controle")
		}
		if r > 0xFF {
			return "", httpx.ErroComDetalhes(http.StatusBadRequest, "pedido_invalido",
				campo+" só aceita caracteres de Latin-1 (sem travessão, aspas curvas ou emoji)",
				map[string]any{"caractere": string(r)})
		}
	}
	return s, nil
}
