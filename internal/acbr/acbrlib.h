/* Declarações C das ACBrLib (variante MultiThread). Compartilhado pelos
 * arquivos cgo (acbr_cgo*.go) via #include, para que o tipo LibHandle seja o
 * mesmo entre eles e cada serviço fique em seu próprio .go.
 *
 * Assinaturas conferidas nos imports MT oficiais do ACBr
 * (Projetos/ACBrLib/Fontes/NFSe/*StaticImportMT.pas).
 * Boolean do Pascal = 1 byte → unsigned char no C ABI. */
#ifndef WRAPPER_ACBRLIB_H
#define WRAPPER_ACBRLIB_H

#include <stdlib.h>

typedef void* LibHandle;

/* ----- NFSe (libacbrnfse64) ----- */
extern int NFSE_Inicializar(LibHandle* handle, const char* eArqConfig, const char* eChaveCrypt);
extern int NFSE_Finalizar(LibHandle handle);
extern int NFSE_Versao(LibHandle handle, char* sVersao, int* esTamanho);
extern int NFSE_UltimoRetorno(LibHandle handle, char* sMensagem, int* esTamanho);
extern int NFSE_ConfigGravarValor(LibHandle handle, const char* eSessao, const char* eChave, const char* eValor);
extern int NFSE_CarregarINI(LibHandle handle, const char* eArquivoOuINI);
extern int NFSE_CarregarXML(LibHandle handle, const char* eArquivoOuXML);
extern int NFSE_ObterIni(LibHandle handle, int AIndex, char* sResposta, int* esTamanho);
extern int NFSE_ObterXml(LibHandle handle, int AIndex, char* sResposta, int* esTamanho);
extern int NFSE_ObterXmlRps(LibHandle handle, int AIndex, char* sResposta, int* esTamanho);
extern int NFSE_Emitir(LibHandle handle, const char* aLote, int aModoEnvio, unsigned char aImprimir, char* sResposta, int* esTamanho);
extern int NFSE_Cancelar(LibHandle handle, const char* eInfCancelamento, char* sResposta, int* esTamanho);
extern int NFSE_EnviarEvento(LibHandle handle, const char* aInfEvento, char* sResposta, int* esTamanho);
extern int NFSE_ObterInformacoesProvedor(LibHandle handle, char* sResposta, int* esTamanho);
extern int NFSE_SubstituirNFSe(LibHandle handle, const char* aNumeroNFSe, const char* aSerieNFSe, const char* aCodigoCancelamento, const char* aMotivoCancelamento, const char* aNumeroLote, const char* aCodigoVerificacao, char* sResposta, int* esTamanho);
extern int NFSE_SalvarPDF(LibHandle handle, char* sResposta, int* esTamanho);
extern int NFSE_ConsultarNFSePorChave(LibHandle handle, const char* aChaveNFSe, char* sResposta, int* esTamanho);
/* Consulta a NFS-e gerada a partir de uma DPS, pela chave DELA (o ADN atende
 * GET /dps/{chave}: ver PadraoNacional.Provider.pas:503). É o caminho de
 * recuperação quando a transmissão de uma DPS teve desfecho desconhecido.
 * Assinatura conferida em ACBrLibNFSeMT.pas:198 e ACBrNFSeMT.h:83. */
extern int NFSE_ConsultarDPSPorChave(LibHandle handle, const char* aChaveDPS, char* sResposta, int* esTamanho);
extern int NFSE_ObterDANFSE(LibHandle handle, const char* aChaveNFSe, char* sResposta, int* esTamanho);
/* Distribuição DF-e por NSU. Sem CNPJ a URL sai sem cnpjConsulta, que o ADN
 * recusa: a config do componente (Emitente.CNPJ) não entra nela. */
extern int NFSE_ConsultarDFe(LibHandle handle, int aNSU, char* sResposta, int* esTamanho);
/* Com o cnpjConsulta. Não existe na lib oficial: vem do patch 0005. */
extern int NFSE_ConsultarDFePorCNPJ(LibHandle handle, const char* aCNPJ, int aNSU, char* sResposta, int* esTamanho);
/* Consultas pontuais (sem TDateTime). As por período/serviço ficam p/ outra passada. */
extern int NFSE_ConsultarNFSePorNumero(LibHandle handle, const char* aNumero, int aPagina, char* sResposta, int* esTamanho);
extern int NFSE_ConsultarNFSePorFaixa(LibHandle handle, const char* aNumeroInicial, const char* aNumeroFinal, int aPagina, char* sResposta, int* esTamanho);
extern int NFSE_ConsultarNFSePorRps(LibHandle handle, const char* aNumeroRps, const char* aSerie, const char* aTipo, const char* aCodigoVerificacao, char* sResposta, int* esTamanho);
extern int NFSE_ConsultarSituacao(LibHandle handle, const char* aProtocolo, const char* aNumLote, char* sResposta, int* esTamanho);
extern int NFSE_ConsultarLoteRps(LibHandle handle, const char* aProtocolo, const char* aNumLote, char* sResposta, int* esTamanho);

/* ----- NF-e (libacbrnfe64) -----
 * Assinaturas conferidas em Projetos/ACBrLib/Fontes/NFe/ACBrLibNFeMT.pas.
 * Boolean do Pascal = unsigned char; Integer = int. */
extern int NFE_Inicializar(LibHandle* handle, const char* eArqConfig, const char* eChaveCrypt);
extern int NFE_Finalizar(LibHandle handle);
extern int NFE_Versao(LibHandle handle, char* sVersao, int* esTamanho);
extern int NFE_UltimoRetorno(LibHandle handle, char* sMensagem, int* esTamanho);
extern int NFE_ConfigGravarValor(LibHandle handle, const char* eSessao, const char* eChave, const char* eValor);
extern int NFE_CarregarINI(LibHandle handle, const char* eArquivoOuINI);
extern int NFE_CarregarXML(LibHandle handle, const char* eArquivoOuXML);
extern int NFE_ObterXml(LibHandle handle, int AIndex, char* sResposta, int* esTamanho);
extern int NFE_LimparLista(LibHandle handle);
extern int NFE_LimparListaEventos(LibHandle handle);
extern int NFE_CarregarEventoINI(LibHandle handle, const char* eArquivoOuINI);
extern int NFE_ValidarRegrasdeNegocios(LibHandle handle, char* sResposta, int* esTamanho);
extern int NFE_StatusServico(LibHandle handle, char* sResposta, int* esTamanho);
extern int NFE_Assinar(LibHandle handle);
extern int NFE_DistribuicaoDFePorUltNSU(LibHandle handle, int AcUFAutor, const char* eCNPJCPF,
                                        const char* eultNSU, char* sResposta, int* esTamanho);
extern int NFE_DistribuicaoDFePorNSU(LibHandle handle, int AcUFAutor, const char* eCNPJCPF,
                                     const char* eNSU, char* sResposta, int* esTamanho);
extern int NFE_DistribuicaoDFePorChave(LibHandle handle, int AcUFAutor, const char* eCNPJCPF,
                                       const char* echNFe, char* sResposta, int* esTamanho);
extern int NFE_Inutilizar(LibHandle handle, const char* ACNPJ, const char* AJustificativa,
                          int Ano, int Modelo, int Serie, int NumeroInicial, int NumeroFinal,
                          char* sResposta, int* esTamanho);
extern int NFE_Consultar(LibHandle handle, const char* eChaveOuNFe, unsigned char AExtrairEventos, char* sResposta, int* esTamanho);
extern int NFE_Enviar(LibHandle handle, int ALote, unsigned char AImprimir, unsigned char ASincrono, unsigned char AZipado, char* sResposta, int* esTamanho);
extern int NFE_EnviarEvento(LibHandle handle, int idLote, char* sResposta, int* esTamanho);
extern int NFE_SalvarPDF(LibHandle handle, char* sResposta, int* esTamanho);

#endif /* WRAPPER_ACBRLIB_H */
