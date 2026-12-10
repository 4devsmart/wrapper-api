// Package httpx são os utilitários HTTP compartilhados: leitura de JSON,
// escrita de resposta e o envelope de erro.
//
// Não conhece domínio fiscal, o que é comum aos documentos mas específico do
// fisco (certificado, ambiente, tradução de erro da lib) mora em internal/fiscal.
package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// Erro é o envelope de erro da API. Um formato só, em toda rota: o cliente
// escreve UM tratamento.
//
// É também um error: quem decide a resposta devolve o *Erro e só a borda HTTP
// (ResponderErro) o escreve. Status fica fora do JSON; vai no código HTTP.
type Erro struct { //nolint:errname // o código é em português: Erro, não XxxError
	Status   int    `json:"-"`
	Codigo   string `json:"codigo"`
	Mensagem string `json:"mensagem"`
	Detalhes any    `json:"detalhes,omitempty"`
}

// NovoErro cria o erro de resposta, sem detalhes.
func NovoErro(status int, codigo, mensagem string) *Erro {
	return &Erro{Status: status, Codigo: codigo, Mensagem: mensagem}
}

// ErroComDetalhes cria o erro de resposta com um corpo auxiliar (lista de
// rejeições, XML montado, etc.).
func ErroComDetalhes(status int, codigo, mensagem string, detalhes any) *Erro {
	return &Erro{Status: status, Codigo: codigo, Mensagem: mensagem, Detalhes: detalhes}
}

func (e *Erro) Error() string { return e.Codigo + ": " + e.Mensagem }

// ResponderErro escreve err no envelope. Um erro que não é *Erro é falha do
// servidor e vira 500 genérico: a mensagem interna não vai para o cliente.
func ResponderErro(w http.ResponseWriter, err error) {
	var e *Erro
	if !errors.As(err, &e) {
		ErroJSON(w, http.StatusInternalServerError, "erro_interno", "erro interno")
		return
	}
	JSON(w, e.Status, envelopeErro{*e})
}

type envelopeErro struct {
	Erro Erro `json:"erro"`
}

// JSON escreve v como JSON com o status informado.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ErroJSON escreve o envelope de erro.
func ErroJSON(w http.ResponseWriter, status int, codigo, mensagem string) {
	JSON(w, status, envelopeErro{Erro{Codigo: codigo, Mensagem: mensagem}})
}

// ErroDetalhado escreve o envelope de erro com um corpo auxiliar (lista de
// rejeições, XML montado, etc.).
func ErroDetalhado(w http.ResponseWriter, status int, codigo, mensagem string, detalhes any) {
	JSON(w, status, envelopeErro{Erro{Codigo: codigo, Mensagem: mensagem, Detalhes: detalhes}})
}

// LerJSON decodifica o corpo em dst. O erro é um *Erro pronto para
// ResponderErro.
//
// Rejeita CAMPO DESCONHECIDO de propósito. Num contrato fiscal, um campo com
// nome errado que o servidor ignora em silêncio vira documento transmitido com
// dado faltando: o pior desfecho possível, porque só aparece depois de a SEFAZ
// autorizar. Melhor um 400 dizendo qual campo o cliente errou. Cliente e
// servidor deste wrapper versionam juntos, então não há compatibilidade
// prospectiva a preservar.
func LerJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return NovoErro(statusDeErroJSON(err), "json_invalido", mensagemDeErroJSON(err))
	}
	// Um segundo valor no corpo quase sempre é cliente montando o pedido errado.
	if dec.More() {
		return NovoErro(http.StatusBadRequest, "json_invalido", "o corpo deve conter um único objeto JSON")
	}
	return nil
}

func statusDeErroJSON(err error) int {
	var maxBytes *http.MaxBytesError
	if errors.As(err, &maxBytes) {
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusBadRequest
}

func mensagemDeErroJSON(err error) string {
	var maxBytes *http.MaxBytesError
	if errors.As(err, &maxBytes) {
		return "corpo maior que o limite do servidor (MAX_BODY_BYTES)"
	}
	var tipo *json.UnmarshalTypeError
	if errors.As(err, &tipo) {
		return "campo " + tipo.Field + ": esperava " + tipo.Type.String() + ", veio " + tipo.Value
	}
	msg := err.Error()
	// "json: unknown field \"x\"" é a mensagem mais útil da stdlib; traduz.
	if campo, ok := strings.CutPrefix(msg, "json: unknown field "); ok {
		return "campo desconhecido " + campo + ": confira o nome no contrato"
	}
	return "corpo JSON inválido: " + msg
}
