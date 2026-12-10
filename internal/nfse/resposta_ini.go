package nfse

import (
	"bufio"
	"strings"
)

// lerRespostaINI percorre a resposta INI da lib chamando campo() para cada par
// (seção, chave, valor), e devolve os blocos [ErroN]/[AlertaN] já montados.
//
// As respostas de emissão, cancelamento e evento têm a mesma forma: uma seção
// de resultado, com nome diferente em cada uma, e as mesmas listas de mensagens
// ao lado. Só a seção de resultado é assunto de cada parser; o resto era o mesmo
// laço escrito três vezes.
//
// Resposta que NÃO é INI vira um erro único com o texto cru. É o formato que a
// lib usa quando falha antes de montar a resposta, e é por ali que chega o
// "Serviço %s não implementado para este provedor" (ERR_NAO_IMP).
func lerRespostaINI(resp string, campo func(secao, chave, valor string)) (erros, alertas []Mensagem) {
	resp = strings.TrimSpace(resp)
	if resp == "" {
		return nil, nil
	}
	if !strings.HasPrefix(resp, "[") {
		return []Mensagem{{Descricao: resp}}, nil
	}

	var m mensagens
	sc := bufio.NewScanner(strings.NewReader(resp))
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			m.abrir(line[1 : len(line)-1])
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, val = strings.TrimSpace(key), strings.TrimSpace(val)
		if m.ehMensagem() {
			m.campo(key, val)
			continue
		}
		campo(m.secao, key, val)
	}
	m.abrir("")
	return m.erros, m.alertas
}

// mensagens acumula os blocos [ErroN] e [AlertaN] enquanto a resposta é lida.
type mensagens struct {
	secao          string // seção corrente
	atual          Mensagem
	erros, alertas []Mensagem
}

// abrir fecha a seção corrente, guardando a mensagem dela se houver uma, e
// passa para a próxima.
func (m *mensagens) abrir(proxima string) {
	vazia := m.atual.Codigo == "" && m.atual.Descricao == ""
	switch {
	case vazia:
	case strings.HasPrefix(m.secao, "Erro"):
		m.erros = append(m.erros, m.atual)
	case strings.HasPrefix(m.secao, "Alerta"):
		m.alertas = append(m.alertas, m.atual)
	}
	m.atual, m.secao = Mensagem{}, proxima
}

// ehMensagem diz se a seção corrente é uma [ErroN] ou [AlertaN].
func (m *mensagens) ehMensagem() bool {
	return strings.HasPrefix(m.secao, "Erro") || strings.HasPrefix(m.secao, "Alerta")
}

// campo guarda uma chave da mensagem corrente; as outras são ignoradas.
func (m *mensagens) campo(chave, valor string) {
	switch chave {
	case "Codigo":
		m.atual.Codigo = valor
	case "Descricao":
		m.atual.Descricao = valor
	}
}
