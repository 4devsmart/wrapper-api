package nfe

// Os tipos do contrato HTTP do módulo: o que cada rota recebe e devolve. O
// PedidoEmissao e o documento aninhado moram em model.go, de onde sai a spec.

import "github.com/4devsmart/wrapper-api/internal/fiscal"

// RespostaXML é o retorno da geração.
//
// A chave sai aqui, antes de qualquer transmissão: é ela que recupera um envio
// cujo desfecho se perdeu (POST /consulta). Guarde-a junto com o XML.
type RespostaXML struct {
	Chave      string `json:"chave"`
	Referencia string `json:"referencia,omitempty"`
	XMLBase64  string `json:"xml_b64"`
	// Assinado é sempre false: a assinatura acontece na transmissão, com o
	// certificado. Este XML não é documento fiscal até voltar autorizado.
	Assinado  bool             `json:"assinado"`
	Validacao fiscal.Validacao `json:"validacao"`
}

// PedidoTransmissao é o corpo da transmissão: o XML da geração, como veio.
type PedidoTransmissao struct {
	XMLBase64 string `json:"xml_b64"`
	// Ambiente é FALLBACK: o tpAmb do XML é quem manda. Explícito e diferente
	// do tpAmb, é recusado (ambiente_divergente).
	Ambiente    string             `json:"ambiente,omitempty"`
	Certificado fiscal.Certificado `json:"certificado"`
}

// Desfecho é a situação de uma NF-e na SEFAZ, como a transmissão e a consulta
// a devolvem.
type Desfecho struct {
	Chave string `json:"chave,omitempty"`
	// Status é o vocabulário da API: autorizado, denegado, rejeitado,
	// processando, cancelado, inexistente ou erro. O cStat é o da SEFAZ.
	Status          string `json:"status"`
	CStat           int    `json:"cstat,omitempty"`
	Motivo          string `json:"motivo,omitempty"`
	Protocolo       string `json:"protocolo,omitempty"`
	DataRecebimento string `json:"data_recebimento,omitempty"`
	// XMLBase64 é o nfeProc (a NF-e assinada com o protocolo): o documento que
	// se guarda e de onde sai o DANFE. Só vem quando a nota tem protocolo e a
	// assinatura confere com ele.
	XMLBase64 string `json:"xml_b64,omitempty"`
	// XMLPendente marca a nota com protocolo cujo nfeProc não veio nesta
	// resposta. Recupere-o com POST /consulta enviando o xml_b64 da geração.
	XMLPendente bool `json:"xml_pendente,omitempty"`
}

// PedidoConsulta consulta a situação de uma NF-e. Informe a chave ou o XML da
// geração; com o XML, a autorização devolve também o nfeProc.
type PedidoConsulta struct {
	Chave     string `json:"chave,omitempty"`
	XMLBase64 string `json:"xml_b64,omitempty"`
	// Ambiente vale para a consulta pela chave (a chave não o carrega). Com o
	// XML, o tpAmb dele manda, como na transmissão.
	Ambiente    string             `json:"ambiente,omitempty"`
	Certificado fiscal.Certificado `json:"certificado"`
}

// PedidoStatus pergunta se o webservice de autorização da UF está no ar.
type PedidoStatus struct {
	UF          string             `json:"uf"`
	Ambiente    string             `json:"ambiente,omitempty"`
	Certificado fiscal.Certificado `json:"certificado"`
}

// RespostaStatus é o status do serviço de autorização da UF.
type RespostaStatus struct {
	UF       string `json:"uf"`
	Ambiente string `json:"ambiente"`
	// EmOperacao é o cStat 107. 108 e 109 são paralisação.
	EmOperacao  bool   `json:"em_operacao"`
	CStat       int    `json:"cstat,omitempty"`
	Motivo      string `json:"motivo,omitempty"`
	TempoMedio  int    `json:"tempo_medio_s,omitempty"`
	DataRetorno string `json:"data_retorno,omitempty"`
	Observacao  string `json:"observacao,omitempty"`
}
