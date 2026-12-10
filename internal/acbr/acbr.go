// Package acbr é o binding para as ACBrLib (bibliotecas fiscais brasileiras,
// ABI C, compiladas em Free Pascal), na variante MultiThread (MT).
//
// Cada documento é uma .so e uma API separadas (hoje só a NFS-e:
// NFSE_*/libacbrnfse64), todas com o mesmo padrão de sessão MT (Inicializar →
// config → CarregarINI → operar → Finalizar). A fachada expõe um Servico por
// documento.
//
// Duas implementações selecionadas por build tag:
//
//   - sem tag (padrão):    stubs que reportam a lib indisponível. Permite
//     compilar/rodar a API (healthcheck, contrato, tradução INI) sem os .so.
//   - build tag "acbrlib": binding cgo real. Compilar com
//     CGO_ENABLED=1 go build -tags acbrlib ./...
package acbr

import (
	"context"
	"errors"
	"log/slog"

	"github.com/4devsmart/wrapper-api/internal/platform/config"
)

// ErrUnavailable é retornado pelos stubs quando a lib nativa não foi compilada.
var ErrUnavailable = errors.New("ACBrLib indisponível: compile com -tags acbrlib e CGO_ENABLED=1")

// ErrIndeterminado marca a falha em que NÃO se sabe o desfecho da operação: o
// pedido chegou a sair, mas a resposta se perdeu (worker crashou no meio,
// timeout). Numa emissão isso significa que o documento PODE estar na SEFAZ:
// repetir duplicaria. É deliberadamente distinta de ErrUnavailable (onde a
// chamada nunca saiu e repetir é seguro).
var ErrIndeterminado = errors.New("resultado indeterminado: a operação pode ter sido transmitida")

// ErrNaoSuportado marca a operação que a lib não expõe PARA AQUELE DOCUMENTO:
// não é falta da lib, é falta da função. O caso concreto é ValidarRegras na
// NFS-e: o ACBrNFSeX não exporta validação de regras de negócio. Distinta de ErrUnavailable de propósito: ali a lib não está
// disponível (503); aqui ela está, e a operação é que não existe (422).
var ErrNaoSuportado = errors.New("operação não suportada por este documento")

// ConfigKV é um par seção/chave/valor de configuração do ACBr (ex.: seção
// "DFe", chave "ArquivoPFX"). Permite ao chamador definir chaves específicas
// (ambiente, provedor, município) sem acoplar o binding a elas.
type ConfigKV struct {
	Section string
	Key     string
	Value   string
}

// Sessao é a configuração de UMA chamada à lib: vem do pedido e morre com ele.
// Não há cadastro de empresas aqui, e quem separa clientes é o sistema que
// consome a API. O certificado A1 (.pfx) é informado em base64 (PFXBase64) com a senha.
// SSL no Linux é configurado automaticamente (OpenSSL/LibXml2).
type Sessao struct {
	CNPJ      string
	PFXBase64 string // conteúdo do .pfx em base64 (vazio = sem certificado)
	SenhaPFX  string
	Config    []ConfigKV // chaves adicionais (Ambiente, CodigoMunicipio, etc.)
}

// String e LogValue redigem o tipo inteiro: ele carrega o PFX do cliente e a
// senha dele, e log é a única forma realista de um segredo escapar deste
// processo. Um %v distraído num handler, ou alguém logando a struct para
// depurar, bastaria.
//
// A serialização JSON continua carregando tudo, de propósito: é por ela que o
// certificado atravessa o socket até o worker. A redação é contra LOG, não
// contra transporte, e confundir as duas quebraria a transmissão.
func (t Sessao) String() string { return "Sessao{redigido}" }

// LogValue redige a sessão em logs estruturados, pelo mesmo motivo de String.
func (t Sessao) LogValue() slog.Value { return slog.StringValue("Sessao{redigido}") }

// Result é o retorno cru de uma operação da ACBrLib: o código de retorno e a
// resposta (JSON ou INI, conforme a config TipoResposta da lib).
type Result struct {
	Codigo   int
	Resposta string
	XML      string // XML do documento (preenchido na emissão bem-sucedida)
	PDF      []byte // PDF (DANFSE) preenchido quando gerado
}

// Servico é a fachada comum de um documento fiscal. Cada operação recebe a
// Sessao e abre um handle próprio da lib. NFSeServico o estende.
type Servico interface {
	// Backend descreve a implementação ativa ("stub" ou "cgo").
	Backend() string
	// Version retorna a versão da ACBrLib carregada.
	Version(ctx context.Context) (string, error)
	// Emitir carrega o INI do documento e o transmite à SEFAZ/provedor.
	Emitir(ctx context.Context, t Sessao, ini string) (Result, error)
	// MontarXML carrega o INI e devolve o XML montado pela lib SEM transmitir
	// (CarregarINI → ObterXml). É a GERAÇÃO: o cliente recebe o
	// documento e a sua chave antes de qualquer byte sair para a SEFAZ, e é
	// isso, não a assinatura, que torna uma transmissão perdida recuperável.
	//
	// NÃO assina: nenhuma lib assina em CarregarINI, e a NFS-e sequer expõe
	// assinatura separada. Por isso gerar dispensa certificado.
	MontarXML(ctx context.Context, t Sessao, ini string) (Result, error)
	// ValidarRegras roda as validações de REGRAS DE NEGÓCIO da lib sobre o INI
	// carregado, sem certificado e sem rede: as rejeições que a SEFAZ daria,
	// antecipadas na geração.
	//
	// NÃO é validação de XSD: o schema exige a tag Signature, então a estrutura
	// só pode ser validada depois de assinar, o que acontece na transmissão, ainda
	// antes de transmitir. Devolve ErrNaoSuportado onde a lib não expõe a função
	// (NFS-e).
	ValidarRegras(ctx context.Context, t Sessao, ini string) (Result, error)
	// Transmitir carrega um XML JÁ MONTADO (o da geração) e o envia ao webservice
	// (CarregarXML → Enviar/Emitir). É a TRANSMISSÃO: o certificado chega aqui, e é
	// a lib que assina no envio.
	//
	// Como qualquer envio, NUNCA deve ser repetido às cegas: em falha
	// indeterminada (ErrIndeterminado) o documento pode ter sido transmitido, e
	// a recuperação correta é Consultar pela chave.
	Transmitir(ctx context.Context, t Sessao, xml string) (Result, error)
	// Consultar consulta um documento pela chave de acesso.
	Consultar(ctx context.Context, t Sessao, chave string) (Result, error)
	// Cancelar envia o evento de cancelamento. Recebe o INI do evento.
	Cancelar(ctx context.Context, t Sessao, ini string) (Result, error)
	// ObterPDF retorna o PDF (base64) da representação gráfica pela chave
	// (DANFSE).
	ObterPDF(ctx context.Context, t Sessao, chave string) (Result, error)
	// RenderizarPDF gera a representação gráfica a partir do XML JÁ AUTORIZADO
	// (CarregarXML → SalvarPDF), fora do fluxo de emissão.
	//
	// Existe por segurança fiscal: o render (FortesReport/GTK2) é o componente
	// que mais crasha, e antes ele rodava DENTRO da sessão de emissão, logo após
	// a transmissão: um SIGSEGV ali matava o processo com o documento já
	// autorizado na SEFAZ e nada persistido. Separado, o pior caso é perder o
	// PDF, que se regenera a partir do XML.
	RenderizarPDF(ctx context.Context, t Sessao, xml string) (Result, error)
	// Close libera recursos.
	Close() error
}

// NFSeServico estende Servico com a substituição de NFS-e (NFSE_SubstituirNFSe),
// disponível em provedores que expõem o webservice SubstituiNFSe.
type NFSeServico interface {
	Servico
	// SubstituirNFSe substitui uma NFS-e: carrega a DPS substituta (iniNovaDPS,
	// via NFSE_CarregarINI) e envia a substituição identificando a NFS-e antiga
	// (sub). O componente exige a DPS nova carregada antes (NotasFiscais.Count>0).
	SubstituirNFSe(ctx context.Context, t Sessao, iniNovaDPS string, sub SubstituicaoNFSe) (Result, error)
	// EnviarEvento transmite um evento de NFS-e a partir do INI [Evento]
	// (NFSE_EnviarEvento). É por aqui que o Padrão Nacional cancela: o provedor
	// dele não implementa o webservice CancelaNFSe, e o cancelamento é o evento
	// e101101 do pedido de registro de evento.
	EnviarEvento(ctx context.Context, t Sessao, ini string) (Result, error)
	// InformacoesProvedor devolve o que o provedor do município configurado na
	// sessão de fato expõe (NFSE_ObterInformacoesProvedor): identificação,
	// autenticações exigidas e a lista de serviços disponibilizados.
	//
	// Não vai à prefeitura: é a capacidade que a própria lib declara para aquele
	// provedor. Existe para que "não dá para cancelar aqui" seja uma resposta
	// verificada, e não um palpite nosso.
	InformacoesProvedor(ctx context.Context, t Sessao) (Result, error)
	// ConsultarDFe consulta a Distribuição DF-e por NSU.
	//
	// Com cnpj, a consulta sai com o cnpjConsulta (NFSE_ConsultarDFePorCNPJ, do
	// patch 0005), que o ADN exige. Vazio, sai sem ele, como a lib oficial faz:
	// é o caminho das classes que falam com o servidor da prefeitura, onde o
	// parâmetro não foi testado. A config da sessão não supre o CNPJ: o
	// componente não a lê para montar a URL.
	ConsultarDFe(ctx context.Context, t Sessao, cnpj string, nsu int) (Result, error)
	// ConsultarDPSPorChave consulta a NFS-e gerada a partir de uma DPS, usando a
	// chave DA DPS: a que a geração devolve, antes de qualquer transmissão.
	//
	// É a recuperação da NFS-e: sem estado no servidor, um envio cujo desfecho se
	// perdeu só é resolvível perguntando ao ADN se aquela DPS virou nota. É a
	// razão de a geração devolver o identificador da DPS.
	ConsultarDPSPorChave(ctx context.Context, t Sessao, chaveDPS string) (Result, error)
	// ConsultarPorNumero consulta a NFS-e pelo número (paginação por pagina≥1).
	ConsultarPorNumero(ctx context.Context, t Sessao, numero string, pagina int) (Result, error)
	// ConsultarPorFaixa consulta NFS-e numa faixa de números (paginação).
	ConsultarPorFaixa(ctx context.Context, t Sessao, inicial, final string, pagina int) (Result, error)
	// ConsultarPorRps consulta a NFS-e a partir do RPS que a originou.
	ConsultarPorRps(ctx context.Context, t Sessao, numeroRps, serie, tipo, codVerificacao string) (Result, error)
	// ConsultarSituacao consulta a situação de um lote pelo protocolo/numLote.
	ConsultarSituacao(ctx context.Context, t Sessao, protocolo, numLote string) (Result, error)
	// ConsultarLoteRps consulta o resultado de um lote de RPS pelo protocolo/numLote.
	ConsultarLoteRps(ctx context.Context, t Sessao, protocolo, numLote string) (Result, error)
}

// NFeServico estende Servico com o que é próprio da NF-e modelo 55.
//
// Dos métodos de Servico, a NF-e não tem ObterPDF (não há DANFE por chave sem
// o XML: devolve ErrNaoSuportado); o DANFE sai de RenderizarPDF. Emitir e
// Transmitir assinam e validam no XSD antes de enviar, dentro da lib.
type NFeServico interface {
	Servico
	// StatusServico consulta o status do webservice de autorização da UF e do
	// ambiente configurados na sessão (NFE_StatusServico). Não transmite
	// documento: é a pergunta "a SEFAZ está no ar?".
	StatusServico(ctx context.Context, t Sessao) (Result, error)
	// ConsultarXML carrega o XML da geração e consulta a situação dele na
	// SEFAZ (NFE_CarregarXML → NFE_Consultar). Se a nota foi autorizada, a lib
	// anexa o protocolo e o XML devolvido é o nfeProc: é a recuperação de uma
	// transmissão cujo desfecho se perdeu. Pela chave só, a consulta diz a
	// situação mas não devolve documento que se possa guardar.
	ConsultarXML(ctx context.Context, t Sessao, xml string) (Result, error)
	// Inutilizar pede à SEFAZ que inutilize uma faixa de numeração não usada
	// (NFE_Inutilizar). Transmite: a falha na chamada é indeterminada.
	Inutilizar(ctx context.Context, t Sessao, inut InutilizacaoNFe) (Result, error)
	// DistribuirDFe pede ao Ambiente Nacional os documentos em que o
	// interessado aparece (NFE_DistribuicaoDFePor{UltNSU,NSU,Chave}). É
	// leitura: repetir não muda nada na SEFAZ.
	DistribuirDFe(ctx context.Context, t Sessao, dist DistribuicaoNFe) (Result, error)
}

// DistribuicaoNFe é o pedido da distribuição DF-e. Exatamente um entre
// UltNSU, NSU e Chave escolhe a consulta; UltNSU "0" começa do início.
type DistribuicaoNFe struct {
	CUFAutor int
	CNPJCPF  string
	UltNSU   string
	NSU      string
	Chave    string
}

// InutilizacaoNFe é a faixa a inutilizar, como NFE_Inutilizar a recebe (evita
// parâmetros posicionais do mesmo tipo, fáceis de trocar).
type InutilizacaoNFe struct {
	CNPJCPF       string
	Justificativa string
	Ano           int // com 4 dígitos; a lib usa os dois últimos
	Modelo        int
	Serie         int
	NumeroInicial int
	NumeroFinal   int
}

// SubstituicaoNFSe identifica a NFS-e antiga numa substituição (evita parâmetros
// posicionais). Os valores vêm da emissão original (número/série/cód. verificação).
type SubstituicaoNFSe struct {
	NumeroNFSe         string
	SerieNFSe          string
	CodigoCancelamento string // default "1"
	MotivoCancelamento string
	NumeroLote         string
	CodigoVerificacao  string
}

// Servicos agrupa os bindings por documento. Campos podem apontar para stubs
// (lib indisponível) sem afetar os demais.
type Servicos struct {
	NFSe NFSeServico
	NFe  NFeServico
}

// Close libera os recursos de todos os serviços.
func (s *Servicos) Close() error {
	var firstErr error
	closers := []interface{ Close() error }{s.NFSe, s.NFe}
	for _, sv := range closers {
		if sv == nil {
			continue
		}
		if err := sv.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// New cria os bindings adequados à configuração e ao build atual.
//
// Havendo workers configurados (ACBR_WORKERS), devolve clientes RPC: a lib
// nativa roda em OUTRO processo (cmd/fiscal-worker) e este aqui não a carrega:
// um SIGSEGV dentro dela deixa de derrubar a API. Sem workers, cai no binding
// local (stub ou cgo, conforme a build tag), como sempre foi.
func New(cfg config.ACBr) *Servicos {
	if len(cfg.Workers) > 0 {
		return newRemotos(cfg)
	}
	return newServicos(cfg)
}

// NewLocal força o binding NO PROCESSO ATUAL (stub ou cgo, conforme a build
// tag), ignorando ACBR_WORKERS. É o que o fiscal-worker usa: ele é o processo
// que carrega a lib nativa, então delegar de novo seria uma recursão infinita.
func NewLocal(cfg config.ACBr) *Servicos {
	return newServicos(cfg)
}
