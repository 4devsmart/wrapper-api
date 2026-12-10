package acbr

// Protocolo RPC entre a API e o processo fiscal-worker.
//
// Motivação: a lib nativa roda no MESMO processo de quem a chama, e um SIGSEGV
// dentro dela derruba esse processo inteiro. Isolando-a num worker, a API deixa
// de linkar o .so e um crash mata apenas a requisição em curso.
//
// O transporte é HTTP/1.1 (stdlib nos dois lados, timeout e cancelamento
// prontos, depurável com `curl --unix-socket`) sobre socket unix: assim o
// certificado A1 nunca sai do host. O corpo é JSON: TODOS os argumentos e
// retornos das interfaces de serviço já são dados simples (nenhum handle,
// ponteiro nativo ou callback atravessa a fronteira).

// Serviços endereçáveis no worker (o campo Servico do Pedido).
const (
	ServicoNFSe = "nfse"
	ServicoNFe  = "nfe"
)

// RotaRPC é o caminho HTTP da chamada; RotaHealth responde ao healthcheck do
// container (o worker não escuta em porta TCP).
const (
	RotaRPC    = "/rpc"
	RotaHealth = "/healthz"
)

// metodosLocais são os métodos que rodam INTEIRAMENTE dentro do worker: montam
// XML, validam regras, convertem, renderizam PDF. Nenhum deles abre conexão com
// a SEFAZ ou com a prefeitura.
//
// A distinção decide o status HTTP quando o worker cai no meio de uma chamada.
// Para quem transmite, a queda é indeterminada: o documento PODE estar na SEFAZ
// e repetir duplicaria (502). Para estes, não havia nada em trânsito: repetir é
// seguro (503). Sem a lista, uma falha ao GERAR o XML mandaria o cliente
// "consultar pela chave" de um documento que nunca saiu, e cuja chave ele
// justamente ainda não tem.
var metodosLocais = map[string]bool{
	"Version":       true,
	"MontarXML":     true,
	"ValidarRegras": true,
	"RenderizarPDF": true,
}

// Pedido é uma chamada de método do binding.
type Pedido struct {
	Servico string `json:"servico"`
	Metodo  string `json:"metodo"`
	// A tag continua "tenant" de propósito. API e worker sobem em containers
	// separados e o protocolo não tem versão: com outro nome, durante uma
	// atualização o lado antigo ignoraria o campo em silêncio e abriria a sessão
	// sem certificado.
	Sessao Sessao `json:"tenant"`
	Args   Args   `json:"args"`
}

// Args reúne os argumentos de TODOS os métodos das interfaces de serviço, cada
// um em seu campo nomeado (só os do método em questão vêm preenchidos). É
// deliberadamente explícito: um campo genérico tipo []any economizaria linhas e
// custaria a legibilidade dos dois lados do protocolo.
type Args struct {
	INI            string `json:"ini,omitempty"`             // Emitir, MontarXML, Cancelar, eventos
	XML            string `json:"xml,omitempty"`             // RenderizarPDF, Transmitir, ConsultarXML
	Chave          string `json:"chave,omitempty"`           // Consultar, ObterPDF
	Numero         string `json:"numero,omitempty"`          // ConsultarPorNumero/Faixa (inicial), ConsultarPorRps
	NumeroFinal    string `json:"numero_final,omitempty"`    // ConsultarPorFaixa
	Serie          string `json:"serie,omitempty"`           // ConsultarPorRps
	Tipo           string `json:"tipo,omitempty"`            // ConsultarPorRps
	CodVerificacao string `json:"cod_verificacao,omitempty"` // ConsultarPorRps
	Protocolo      string `json:"protocolo,omitempty"`       // ConsultarSituacao, ConsultarLoteRps
	NumLote        string `json:"num_lote,omitempty"`        // ConsultarSituacao, ConsultarLoteRps
	CNPJ           string `json:"cnpj,omitempty"`            // ConsultarDFe (cnpjConsulta)
	Pagina         int    `json:"pagina,omitempty"`          // ConsultarPorNumero/Faixa
	NSU            int    `json:"nsu,omitempty"`             // ConsultarDFe (NFS-e/ADN)

	Sub  *SubstituicaoNFSe `json:"sub,omitempty"`  // SubstituirNFSe
	Inut *InutilizacaoNFe  `json:"inut,omitempty"` // Inutilizar (NF-e)
	Dist *DistribuicaoNFe  `json:"dist,omitempty"` // DistribuirDFe (NF-e)
}

// Resposta devolve o Result da chamada mais o erro, se houve. Result e erro NÃO
// são excludentes: a lib costuma devolver código/mensagem junto com a falha, e
// os handlers usam os dois.
type Resposta struct {
	Codigo   int    `json:"codigo,omitempty"`
	Resposta string `json:"resposta,omitempty"`
	XML      string `json:"xml,omitempty"`
	PDF      []byte `json:"pdf,omitempty"`    // JSON serializa []byte em base64
	Versao   string `json:"versao,omitempty"` // método Version
	Erro     string `json:"erro,omitempty"`
	// Indisponivel preserva a sentinela ErrUnavailable através do RPC: o handler
	// da API distingue "a lib não está disponível" (503) de "a lib falhou" (502).
	Indisponivel bool `json:"indisponivel,omitempty"`
	// NaoSuportado preserva ErrNaoSuportado. Sem este campo a sentinela morreria
	// na serialização (do outro lado sobraria uma string) e a API responderia 502
	// a algo que é 422: a lib está viva, a operação é que não existe para aquele
	// documento: ValidarRegras na NFS-e é o caso.
	NaoSuportado bool `json:"nao_suportado,omitempty"`
}

// Result monta o Result a partir da resposta.
func (r Resposta) Result() Result {
	return Result{Codigo: r.Codigo, Resposta: r.Resposta, XML: r.XML, PDF: r.PDF}
}
