package nfse

// Os tipos do contrato HTTP do módulo: o que cada rota recebe e devolve. O
// DPSPedido e os eventos aninhados moram em model.go, de onde sai a spec.

import (
	"encoding/json"
	"log/slog"

	"github.com/4devsmart/wrapper-api/internal/fiscal"
)

// RespostaXML é o retorno da geração.
//
// Não há "chave" aqui: a chave de acesso da NFS-e é atribuída pelo provedor na
// autorização. O que a geração entrega é o IDENTIFICADOR DA DPS, que é
// determinístico a partir do pedido, e é ele que recupera uma transmissão
// perdida, via POST /consulta-dps.
type RespostaXML struct {
	IDdps     string           `json:"id_dps,omitempty"`
	XMLBase64 string           `json:"xml_b64"`
	Assinado  bool             `json:"assinado"`
	Layout    string           `json:"layout"`
	Provedor  string           `json:"provedor,omitempty"`
	Validacao fiscal.Validacao `json:"validacao"`
}

// Credenciais são as credenciais de webservice de provedores não-Padrão
// Nacional (ABRASF e próprios), que exigem login/token além do certificado.
//
// Como o certificado, viajam no payload e não são persistidas.
type Credenciais struct {
	Usuario string `json:"usuario,omitempty"`
	Senha   string `json:"senha,omitempty"`
	Token   string `json:"token,omitempty"`
}

// String redige o conteúdo: senha e token de prefeitura são segredo tanto
// quanto o certificado.
func (c Credenciais) String() string { return "Credenciais{redigido}" }

// LogValue é obrigatório junto com String: o serviço loga em JSON, e o
// manipulador JSON do slog NÃO usa Stringer, ele serializa a struct campo a
// campo. Só com String() a senha e o token saíam inteiros no log. Verificado.
func (c Credenciais) LogValue() slog.Value { return slog.StringValue("Credenciais{redigido}") }

// PedidoTransmissao é o corpo da transmissão.
type PedidoTransmissao struct {
	XMLBase64 string `json:"xml_b64"`
	// Municipio decide o provedor. A DPS não o carrega em lugar previsível o
	// bastante para extrair do XML com segurança, então é obrigatório aqui.
	Municipio string `json:"municipio"`
	// Ambiente é FALLBACK: sai do tpAmb do XML quando a tag existe. Explícito
	// e diferente do tpAmb do XML, é recusado (ambiente_divergente).
	Ambiente    string             `json:"ambiente,omitempty"`
	Emitente    Emitente           `json:"emitente"`
	Certificado fiscal.Certificado `json:"certificado"`
	Credenciais Credenciais        `json:"credenciais,omitzero"`
}

// Emitente identifica o prestador para a configuração da sessão. Sem cadastro
// no servidor, ele vem no pedido.
type Emitente struct {
	CNPJ        string `json:"cnpj"`
	InscMun     string `json:"inscricao_municipal,omitempty"`
	RazaoSocial string `json:"razao_social,omitempty"`
}

// RespostaTransmissao é o retorno da transmissão.
type RespostaTransmissao struct {
	Numero            string     `json:"numero,omitempty"`
	Chave             string     `json:"chave,omitempty"`
	CodigoVerificacao string     `json:"codigo_verificacao,omitempty"`
	Protocolo         string     `json:"protocolo,omitempty"`
	Status            string     `json:"status"`
	Situacao          string     `json:"situacao,omitempty"`
	XMLBase64         string     `json:"xml_b64,omitempty"`
	Erros             []Mensagem `json:"erros,omitempty"`
	Alertas           []Mensagem `json:"alertas,omitempty"`
}

// statusEmissao traduz a Emissao no vocabulário comum aos módulos.
func statusEmissao(e Emissao) string {
	switch {
	case e.Sucesso && e.AguardaProcessamento():
		return "processando"
	case e.Sucesso:
		return "autorizado"
	case len(e.Erros) > 0:
		return "rejeitado"
	default:
		return "erro"
	}
}

// PedidoEvento é o envelope dos eventos da NFS-e.
type PedidoEvento struct {
	Chave       string             `json:"chave"`
	Municipio   string             `json:"municipio"`
	Ambiente    string             `json:"ambiente,omitempty"`
	Emitente    Emitente           `json:"emitente"`
	Certificado fiscal.Certificado `json:"certificado"`
	Credenciais Credenciais        `json:"credenciais,omitzero"`
	Evento      json.RawMessage    `json:"evento,omitempty"`
}

// RespostaEvento é o retorno de um evento.
type RespostaEvento struct {
	Tipo      string     `json:"tipo"`
	Chave     string     `json:"chave,omitempty"`
	Status    string     `json:"status"`
	Situacao  string     `json:"situacao,omitempty"`
	Protocolo string     `json:"protocolo,omitempty"`
	DataHora  string     `json:"data_hora,omitempty"`
	XMLBase64 string     `json:"xml_b64,omitempty"`
	Erros     []Mensagem `json:"mensagens,omitempty"`
	Alertas   []Mensagem `json:"alertas,omitempty"`
	// NFSe é a nota que o evento atingiu: a cancelada ou a substituída.
	NFSe *NotaDoEvento `json:"nfse,omitempty"`
	// Substituta é a nota que nasceu da substituição. Só vem nela, e só quando o
	// provedor a aceitou.
	Substituta *NotaDoEvento `json:"substituta,omitempty"`
	// NFSeJaCancelada marca o cancelamento recusado porque a nota já estava
	// cancelada. O status continua rejeitado, como sempre foi: o campo só diz
	// que o desfecho que o cliente queria já existe.
	NFSeJaCancelada bool `json:"nfse_ja_cancelada,omitempty"`
}

// PedidoConsulta é o envelope das consultas ao provedor.
type PedidoConsulta struct {
	Chave       string             `json:"chave,omitempty"`
	Municipio   string             `json:"municipio"`
	Ambiente    string             `json:"ambiente,omitempty"`
	Emitente    Emitente           `json:"emitente"`
	Certificado fiscal.Certificado `json:"certificado"`
	Credenciais Credenciais        `json:"credenciais,omitzero"`
	// Parâmetros das consultas específicas (POST /consultas/{tipo}).
	Numero            string `json:"numero,omitempty"`
	NumeroFinal       string `json:"numero_final,omitempty"`
	Serie             string `json:"serie,omitempty"`
	Tipo              string `json:"tipo,omitempty"`
	CodigoVerificacao string `json:"codigo_verificacao,omitempty"`
	Protocolo         string `json:"protocolo,omitempty"`
	NumeroLote        string `json:"numero_lote,omitempty"`
	Pagina            int    `json:"pagina,omitempty"`
	NSU               int    `json:"nsu,omitempty"`
}

// RespostaConsulta é o retorno cru das consultas ao provedor: o código e o
// texto da lib, e o XML quando a consulta traz um documento.
type RespostaConsulta struct {
	Codigo    int    `json:"codigo"`
	Resposta  string `json:"resposta"`
	XMLBase64 string `json:"xml_b64,omitempty"`
}

// PedidoPDF gera o DANFSE. A NFS-e recupera o PDF pela CHAVE (ObterDANFSE no provedor), então perder o XML não é definitivo.
// Por chave a operação fala com o provedor e exige certificado; por XML é render
// local e não exige.
//
// O município é obrigatório por chave e opcional por XML: é ele que decide o
// provedor, e no caminho do XML sai do próprio documento quando não vem no
// pedido. Informe-o para vencer o que está no XML.
type PedidoPDF struct {
	Chave       string             `json:"chave,omitempty"`
	XMLBase64   string             `json:"xml_b64,omitempty"`
	Municipio   string             `json:"municipio,omitempty"`
	Ambiente    string             `json:"ambiente,omitempty"`
	Emitente    Emitente           `json:"emitente,omitzero"`
	Certificado fiscal.Certificado `json:"certificado,omitzero"`
	Credenciais Credenciais        `json:"credenciais,omitzero"`
}

// RespostaPDF é o DANFSE gerado.
type RespostaPDF struct {
	PDFBase64 string `json:"pdf_b64"`
}
