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

// PedidoCancelamento cancela uma NF-e autorizada: o evento 110111.
type PedidoCancelamento struct {
	Chave string `json:"chave"`
	// Protocolo é o nProt da AUTORIZAÇÃO da nota, os 15 dígitos que vieram em
	// protocolo na transmissão ou na consulta.
	Protocolo string `json:"protocolo"`
	// Justificativa vai para a SEFAZ como está, de 15 a 255 caracteres.
	Justificativa string `json:"justificativa"`
	// Ambiente: a chave não o carrega, então vale o do pedido, ou o MODO do
	// servidor quando ausente.
	Ambiente    string             `json:"ambiente,omitempty"`
	Certificado fiscal.Certificado `json:"certificado"`
}

// PedidoCartaCorrecao corrige uma NF-e autorizada: o evento 110110 (CC-e).
// Não corrige valor, imposto, remetente, destinatário nem data: é a regra da
// própria CC-e, e a SEFAZ não a confere.
type PedidoCartaCorrecao struct {
	Chave string `json:"chave"`
	// Correcao é o texto COMPLETO da correção, de 15 a 1000 caracteres. Cada
	// carta substitui a anterior: repita nela o que ainda vale das outras.
	Correcao string `json:"correcao"`
	// Sequencia é o nSeqEvento desta carta, de 1 a 20: a primeira da nota é 1,
	// e cada nova é a anterior mais um. O servidor não guarda a última.
	Sequencia   int                `json:"sequencia"`
	Ambiente    string             `json:"ambiente,omitempty"`
	Certificado fiscal.Certificado `json:"certificado"`
}

// RespostaEvento é o desfecho de um evento da NF-e na SEFAZ.
type RespostaEvento struct {
	Chave string `json:"chave"`
	// Evento é o código do tipo de evento: 110111 é o cancelamento, 110110 a
	// carta de correção.
	Evento    string `json:"evento"`
	Sequencia int    `json:"sequencia"`
	// Status é registrado ou rejeitado. Registrado é o evento vinculado à nota:
	// no cancelamento, a nota está cancelada.
	Status string `json:"status"`
	CStat  int    `json:"cstat,omitempty"`
	Motivo string `json:"motivo,omitempty"`
	// Protocolo é o nProt do EVENTO, não o da autorização da nota.
	Protocolo    string `json:"protocolo,omitempty"`
	DataRegistro string `json:"data_registro,omitempty"`
	// XMLBase64 é o procEventoNFe (o evento assinado com o retorno da SEFAZ):
	// é ele que se guarda junto com o nfeProc. Só vem no evento registrado.
	XMLBase64 string `json:"xml_b64,omitempty"`
}

// PedidoInutilizacao inutiliza uma faixa de numeração da NF-e que não foi nem
// será usada: um salto na sequência que precisa ser declarado à SEFAZ.
type PedidoInutilizacao struct {
	// UF do emitente: escolhe a SEFAZ.
	UF string `json:"uf"`
	// Emitente é o CNPJ (ou CPF) de quem inutiliza, o mesmo do certificado.
	Emitente string `json:"emitente"`
	// Serie é ponteiro para que a ausência não passe por série 0.
	Serie *int `json:"serie"`
	// NumeroInicial e NumeroFinal fecham a faixa; um número só é a faixa de um.
	NumeroInicial int `json:"numero_inicial"`
	NumeroFinal   int `json:"numero_final"`
	// Ano da numeração, com 4 dígitos. Vazio é o ano corrente na UF.
	Ano           int                `json:"ano,omitempty"`
	Justificativa string             `json:"justificativa"`
	Ambiente      string             `json:"ambiente,omitempty"`
	Certificado   fiscal.Certificado `json:"certificado"`
}

// RespostaInutilizacao é o desfecho da inutilização na SEFAZ.
type RespostaInutilizacao struct {
	UF            string `json:"uf"`
	Serie         int    `json:"serie"`
	NumeroInicial int    `json:"numero_inicial"`
	NumeroFinal   int    `json:"numero_final"`
	Ano           int    `json:"ano"`
	// Status é inutilizado ou rejeitado.
	Status          string `json:"status"`
	CStat           int    `json:"cstat,omitempty"`
	Motivo          string `json:"motivo,omitempty"`
	Protocolo       string `json:"protocolo,omitempty"`
	DataRecebimento string `json:"data_recebimento,omitempty"`
	// XMLBase64 é o procInutNFe (o pedido assinado com o retorno): guarde-o
	// como prova da inutilização. Só vem com o 102; no 563 a faixa já estava
	// inutilizada, e a prova é a do pedido que a inutilizou.
	XMLBase64 string `json:"xml_b64,omitempty"`
}

// PedidoPDF pede o DANFE de uma NF-e. É render local, sem SEFAZ e sem
// certificado.
type PedidoPDF struct {
	// XMLBase64 é o nfeProc que a transmissão ou a consulta devolveu. O XML da
	// geração, sem protocolo, também é aceito, para conferência: o DANFE dele
	// não acompanha mercadoria.
	XMLBase64 string `json:"xml_b64"`
}

// RespostaPDF é o DANFE em PDF.
type RespostaPDF struct {
	PDFBase64 string `json:"pdf_b64"`
	// Protocolado diz se o XML tinha o protocolo de autorização. Sem ele, o
	// DANFE é só conferência.
	Protocolado bool `json:"protocolado"`
}

// PedidoManifestacao é a manifestação do destinatário sobre uma NF-e emitida
// contra ele. Vai ao Ambiente Nacional, assinada pelo destinatário.
type PedidoManifestacao struct {
	Chave string `json:"chave"`
	// Tipo é confirmacao, ciencia, desconhecimento ou nao_realizada.
	Tipo string `json:"tipo"`
	// Destinatario é o CNPJ (ou CPF) de quem manifesta, o do certificado.
	Destinatario string `json:"destinatario"`
	// Justificativa só existe, e é obrigatória, em nao_realizada.
	Justificativa string             `json:"justificativa,omitempty"`
	Ambiente      string             `json:"ambiente,omitempty"`
	Certificado   fiscal.Certificado `json:"certificado"`
}

// PedidoDistribuicao pede ao Ambiente Nacional os documentos fiscais em que o
// interessado aparece: notas emitidas contra ele, resumos e eventos.
type PedidoDistribuicao struct {
	// UF do interessado (cUFAutor).
	UF string `json:"uf"`
	// Interessado é o CNPJ (ou CPF) do certificado.
	Interessado string `json:"interessado"`
	// No máximo um entre ult_nsu, nsu e chave. Nenhum é ult_nsu 0: começar do
	// início. A próxima página é o ult_nsu da resposta.
	UltNSU      string             `json:"ult_nsu,omitempty"`
	NSU         string             `json:"nsu,omitempty"`
	Chave       string             `json:"chave,omitempty"`
	Ambiente    string             `json:"ambiente,omitempty"`
	Certificado fiscal.Certificado `json:"certificado"`
}

// RespostaDistribuicao é uma página da distribuição.
type RespostaDistribuicao struct {
	// Status é localizado (138), nenhum (137) ou rejeitado.
	Status string `json:"status"`
	CStat  int    `json:"cstat,omitempty"`
	Motivo string `json:"motivo,omitempty"`
	// UltNSU é o último NSU desta página: o ponto de partida da próxima.
	UltNSU string `json:"ult_nsu,omitempty"`
	// MaxNSU é o maior NSU do interessado; com UltNSU igual a ele, acabou.
	MaxNSU     string                 `json:"max_nsu,omitempty"`
	Documentos []DocumentoDistribuido `json:"documentos"`
}

// DocumentoDistribuido é um documento da página.
type DocumentoDistribuido struct {
	NSU string `json:"nsu"`
	// Tipo é o schema do documento: resNFe, procNFe, resEvento ou
	// procEventoNFe. O resumo (resNFe) vira procNFe depois da ciência ou da
	// confirmação.
	Tipo      string `json:"tipo"`
	Chave     string `json:"chave,omitempty"`
	XMLBase64 string `json:"xml_b64"`
}
