package nfe

import (
	"bufio"
	"regexp"
	"strconv"
	"strings"

	"github.com/4devsmart/wrapper-api/internal/fiscal"
)

// Leitura das respostas INI da ACBrLibNFe (TipoResposta=INI, o padrão). Os
// nomes das seções e chaves são os das classes de ACBrLibNFeRespostas.pas: a lib
// escreve o nome da propriedade publicada, e a caixa varia (CStat em [Envio],
// cStat em [NFe<n>]). Por isso tudo é lido em minúsculas.

// Códigos de retorno da lib (ACBrLibErros.inc e ACBrLibNFeConsts.pas).
const (
	// retornoValidacao é o ErrValidacaoNFe: a nota assinada não passou no XSD,
	// e o envio nem começou.
	retornoValidacao = -11
)

// cStat da SEFAZ que decidem o desfecho (Manual de Orientação do Contribuinte).
const (
	cStatAutorizado          = 100
	cStatCancelado           = 101
	cStatLoteRecebido        = 103
	cStatLoteEmProcessament  = 105
	cStatDenegado            = 110
	cStatForaDePrazo         = 150
	cStatCanceladoForaPrazo  = 151
	cStatCanceladoSemCiencia = 155
	cStatNaoConsta           = 217
	cStatDenegadoEmitente    = 301
	cStatDenegadoDest        = 302
	cStatDenegadoDestNaoHab  = 303
	cStatEmOperacao          = 107
)

type secoes map[string]map[string]string

// lerINI lê a resposta da lib em seção -> chave -> valor, com seção e chave em
// minúsculas. Resposta que não é INI devolve ok=false: é o texto cru de uma
// falha antes de a lib montar a resposta.
func lerINI(resp string) (s secoes, ok bool) {
	resp = strings.TrimSpace(resp)
	if !strings.HasPrefix(resp, "[") {
		return nil, false
	}
	s = secoes{}
	atual := ""
	sc := bufio.NewScanner(strings.NewReader(resp))
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		switch {
		case l == "":
		case strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]"):
			atual = strings.ToLower(l[1 : len(l)-1])
			if s[atual] == nil {
				s[atual] = map[string]string{}
			}
		default:
			if k, v, achou := strings.Cut(l, "="); achou && atual != "" {
				s[atual][strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
			}
		}
	}
	// Linha acima do teto do buffer interrompe a leitura: meia resposta não é
	// resposta (na distribuição, avançaria o cursor por documentos não lidos).
	if sc.Err() != nil {
		return nil, false
	}
	return s, true
}

func inteiro(v string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(v))
	return n
}

// desfechoDoEnvio lê a resposta de NFE_Enviar síncrono. [Envio] traz o cStat
// do protNFe quando há um (rejeição da nota) e o do lote quando não; a seção
// [NFe<número>] só existe com protocolo, e é dela que sai o desfecho da nota.
func desfechoDoEnvio(resp string) (Desfecho, bool) {
	s, ok := lerINI(resp)
	if !ok {
		return Desfecho{}, false
	}
	env := s["envio"]
	d := Desfecho{
		CStat:           inteiro(env["cstat"]),
		Motivo:          env["xmotivo"],
		Protocolo:       env["nprot"],
		DataRecebimento: env["dhrecbto"],
	}
	if item := itemDaNota(s); item != nil {
		d.Chave = item["chdfe"]
		d.Protocolo = fiscal.Primeiro(item["nprot"], d.Protocolo)
		d.DataRecebimento = fiscal.Primeiro(item["dhrecbto"], d.DataRecebimento)
		if c := inteiro(item["cstat"]); c != 0 {
			d.CStat, d.Motivo = c, fiscal.Primeiro(item["xmotivo"], d.Motivo)
		}
	}
	d.Status = statusDoCStat(d.CStat)
	return d, env != nil
}

// itemDaNota é a seção [NFe<número>] com o protNFe, ou nil.
func itemDaNota(s secoes) map[string]string {
	for nome, kv := range s {
		if strings.HasPrefix(nome, "nfe") && kv["chdfe"] != "" {
			return kv
		}
	}
	return nil
}

// desfechoDaConsulta lê a resposta de NFE_Consultar ([Consulta]).
func desfechoDaConsulta(resp string) (Desfecho, bool) {
	s, ok := lerINI(resp)
	if !ok || s["consulta"] == nil {
		return Desfecho{}, false
	}
	c := s["consulta"]
	d := Desfecho{
		Chave:           c["chnfe"],
		CStat:           inteiro(c["cstat"]),
		Motivo:          c["xmotivo"],
		Protocolo:       c["nprot"],
		DataRecebimento: c["dhrecbto"],
	}
	d.Status = statusDoCStat(d.CStat)
	return d, true
}

// statusDoServico lê a resposta de NFE_StatusServico ([Status]).
func statusDoServico(resp string) (RespostaStatus, bool) {
	s, ok := lerINI(resp)
	if !ok || s["status"] == nil {
		return RespostaStatus{}, false
	}
	st := s["status"]
	cstat := inteiro(st["cstat"])
	return RespostaStatus{
		EmOperacao:  cstat == cStatEmOperacao,
		CStat:       cstat,
		Motivo:      st["xmotivo"],
		TempoMedio:  inteiro(st["tmed"]),
		DataRetorno: st["dhretorno"],
		Observacao:  st["xobs"],
	}, true
}

// statusDoCStat traduz o cStat no vocabulário da API.
//
// Denegado não é rejeitado: a nota existe na SEFAZ, o número foi consumido, e
// o XML denegado precisa ser guardado. Rejeitado não consumiu nada.
func statusDoCStat(c int) string {
	switch c {
	case cStatAutorizado, cStatForaDePrazo:
		return "autorizado"
	case cStatDenegado, cStatDenegadoEmitente, cStatDenegadoDest, cStatDenegadoDestNaoHab:
		return "denegado"
	case cStatLoteRecebido, cStatLoteEmProcessament:
		return "processando"
	case cStatCancelado, cStatCanceladoForaPrazo, cStatCanceladoSemCiencia:
		return "cancelado"
	case cStatNaoConsta:
		return "inexistente"
	case 0:
		return "erro"
	default:
		return "rejeitado"
	}
}

// temProtocolo diz se o desfecho é de nota que existe na SEFAZ com número
// consumido: são as que têm nfeProc para guardar.
func temProtocolo(status string) bool {
	return status == "autorizado" || status == "denegado"
}

var (
	reChave       = regexp.MustCompile(`<infNFe\b[^>]*\bId="NFe(\d{44})"`)
	reDigest      = regexp.MustCompile(`<DigestValue>\s*([^<\s]+)\s*</DigestValue>`)
	reDigVal      = regexp.MustCompile(`<protNFe\b[\s\S]*?<digVal>\s*([^<\s]+)\s*</digVal>`)
	reChaveDigits = regexp.MustCompile(`^\d{44}$`)
)

// chaveDoXML extrai a chave de acesso do Id do infNFe.
func chaveDoXML(xml string) string {
	if m := reChave.FindStringSubmatch(xml); m != nil {
		return m[1]
	}
	return ""
}

// procConfere diz se o XML é um nfeProc cuja assinatura é a que a SEFAZ
// protocolou: o DigestValue da Signature igual ao digVal do protNFe. É a
// prova de que o documento devolvido é o mesmo que foi autorizado.
func procConfere(xml string) bool {
	dig := reDigest.FindStringSubmatch(xml)
	val := reDigVal.FindStringSubmatch(xml)
	return dig != nil && val != nil && dig[1] == val[1]
}

// chaveValida confere o formato e o dígito verificador (módulo 11) da chave.
func chaveValida(chave string) bool {
	if !reChaveDigits.MatchString(chave) {
		return false
	}
	soma, peso := 0, 2
	for i := 42; i >= 0; i-- {
		soma += int(chave[i]-'0') * peso
		if peso++; peso > 9 {
			peso = 2
		}
	}
	dv := 11 - soma%11
	if dv >= 10 {
		dv = 0
	}
	return int(chave[43]-'0') == dv
}

// Partes da chave de acesso (cUF, AAMM, CNPJ/CPF, mod, série, nNF, tpEmis, cNF, DV).
func cufDaChave(chave string) int          { return inteiro(chave[0:2]) }
func documentoDaChave(chave string) string { return chave[6:20] }
func modeloDaChave(chave string) string    { return chave[20:22] }
