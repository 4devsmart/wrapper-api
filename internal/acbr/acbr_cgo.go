//go:build acbrlib

// Implementação real do binding via cgo, ligando a variante MultiThread (MT)
// da ACBrLibNFSe (libacbrnfse64.so).
//
// Fluxo por operação: NFSE_Inicializar (handle MT, exige caminho de config) →
// aplica config (SSL Linux + certificado + chaves da sessão) → CarregarINI /
// Emitir / Consultar → NFSE_Finalizar.
//
// ATENÇÃO: o agendador do Go troca goroutines de thread; toda sequência de
// chamadas nativas fixa a thread (runtime.LockOSThread) e opera sobre um
// handle dedicado. Um pool de handles por empresa seria a otimização óbvia:
// e continua não sendo feita, porque ninguém mediu que o custo importa.
//
// Build: CGO_ENABLED=1 go build -tags acbrlib ./...

package acbr

/*
#cgo CFLAGS: -I${SRCDIR}
#cgo LDFLAGS: -lacbrnfse64 -lacbrnfe64
#include "acbrlib.h"
*/
import "C"

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/4devsmart/wrapper-api/internal/platform/config"
)

// bufferLen é o tamanho inicial do buffer de resposta (mesma convenção do SDK
// oficial: BUFFER_LEN=256). Se a resposta for maior, esTamanho retorna o
// tamanho real e relemos via NFSE_UltimoRetorno.
//
// O buffer tem sempre um byte a mais: a lib copia até esTamanho bytes e ainda põe
// o NUL (StrLCopy), então um buffer do tamanho exato transborda em toda resposta
// que o preenche, e o byte cai no heap do Go.
const bufferLen = 256

// Valores de SSL obrigatórios no Linux (ver enums do ACBr / SDK C#):
// cryOpenSSL=1, httpOpenSSL=3, xsLibXml2=4.
const (
	sslCryptOpenSSL = "1"
	sslHTTPOpenSSL  = "3"
	sslXMLLibXML2   = "4"
)

// natFns são as funções nativas que toda ACBrLib exporta com a mesma
// assinatura, só com o prefixo trocado (NFSE_, NFE_). São elas que a sessão
// nativa precisa; as operações de cada documento ficam no binding dele.
type natFns struct {
	inicializar func(h *C.LibHandle, arqConfig, chave *C.char) C.int
	finalizar   func(h C.LibHandle) C.int
	config      func(h C.LibHandle, sec, key, val *C.char) C.int
	ultRetorno  func(h C.LibHandle, buf *C.char, size *C.int) C.int
}

// sessaoNativa é o ciclo de vida comum a todas as ACBrLib: Inicializar →
// config (SSL, fuso, caminhos, certificado) → operação → Finalizar, com a
// thread fixada e o diretório efêmero apagado no fim. Cada binding embute a
// sua, com as funções e seções da própria lib.
type sessaoNativa struct {
	cfg     config.ACBr
	fns     natFns
	prefixo string // prefixo das funções, para as mensagens ("NFSE")
	secCfg  string // seção da config do documento ("NFSe")
	secPDF  string // seção da representação gráfica ("DANFSe")
	schemas string // diretório de schemas XSD; vazio não configura
	slug    string // prefixo do diretório de sessão ("nfse")
	arqCfg  string // arquivo de config da sessão ("acbrlibnfse.ini")
}

type cgoLib struct {
	s sessaoNativa
}

var _ NFSeServico = (*cgoLib)(nil)

// newServicos (cgo) liga os bindings reais da NFS-e e da NF-e.
func newServicos(cfg config.ACBr) *Servicos {
	return &Servicos{NFSe: newNFSeLib(cfg), NFe: newNFeLib(cfg)}
}

func newNFSeLib(cfg config.ACBr) *cgoLib {
	return &cgoLib{s: sessaoNativa{
		cfg: cfg,
		fns: natFns{
			inicializar: func(h *C.LibHandle, a, k *C.char) C.int { return C.NFSE_Inicializar(h, a, k) },
			finalizar:   func(h C.LibHandle) C.int { return C.NFSE_Finalizar(h) },
			config:      func(h C.LibHandle, s, k, v *C.char) C.int { return C.NFSE_ConfigGravarValor(h, s, k, v) },
			ultRetorno:  func(h C.LibHandle, b *C.char, sz *C.int) C.int { return C.NFSE_UltimoRetorno(h, b, sz) },
		},
		prefixo: "NFSE",
		secCfg:  "NFSe",
		secPDF:  "DANFSe",
		schemas: cfg.SchemasPath,
		slug:    "nfse",
		arqCfg:  "acbrlibnfse.ini",
	}}
}

// timeZonePorUF é o modo tzPCN do ACBr (TTimeZoneModoDeteccao): o offset do
// documento vem da UF, não do relógio do servidor.
const timeZonePorUF = "1"

func (l *cgoLib) Backend() string { return "cgo" }

func (l *cgoLib) Version(_ context.Context) (string, error) {
	res, err := l.s.run(Sessao{}, func(h C.LibHandle) (Result, error) {
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_Versao(h, buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
	if err != nil {
		return "", err
	}
	if res.Codigo != 0 {
		return "", fmt.Errorf("NFSE_Versao retornou %d: %s", res.Codigo, res.Resposta)
	}
	return res.Resposta, nil
}

func (l *cgoLib) Emitir(_ context.Context, t Sessao, iniNFSe string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		if code, resp := l.carregarINI(h, iniNFSe); code != 0 {
			return Result{Codigo: code, Resposta: resp}, fmt.Errorf("NFSE_CarregarINI falhou: %d", code)
		}
		// aLote: número do lote de envio (X111 se vazio). "1" para emissão
		// individual; lotes/numeração avançada ficam para iterações futuras.
		lote, freeLote := cstrFree("1")
		defer freeLote()
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			// aModoEnvio=0 (automático conforme provedor), aImprimir=0.
			return C.NFSE_Emitir(h, lote, 0, C.uchar(0), buf, size)
		})
		res := Result{Codigo: code, Resposta: resp}
		if code == 0 {
			// XML do documento gerado (índice 0).
			if _, xml := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
				return C.NFSE_ObterXml(h, 0, buf, size)
			}); xml != "" {
				res.XML = xml
			}
			// O PDF NÃO é gerado aqui. O render (FortesReport/GTK2) é o que mais
			// crasha, e neste ponto o documento JÁ foi autorizado pela prefeitura:
			// um SIGSEGV aqui deixava a nota emitida, o cliente com erro e nada
			// persistido. Agora ele acontece sob demanda, a partir do XML
			// autorizado: ver RenderizarPDF.
		}
		return res, nil
	})
}

// RenderizarPDF gera o DANFSE a partir do XML já autorizado (CarregarXML →
// SalvarPDF), fora do caminho de emissão. Exige o .so com widgetset GTK2 sob
// Xvfb (o nogui não rasteriza: TBitmap sem backend → SIGSEGV).
func (l *cgoLib) RenderizarPDF(_ context.Context, t Sessao, xml string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		cXML, free := cstrFree(xml)
		defer free()
		if code := int(C.NFSE_CarregarXML(h, cXML)); code != 0 {
			return Result{Codigo: code, Resposta: l.s.ultimoRetorno(h, 0)},
				fmt.Errorf("NFSE_CarregarXML falhou: %d", code)
		}
		pdf := l.salvarPDF(h)
		if len(pdf) == 0 {
			return Result{}, errors.New("NFSE_SalvarPDF não devolveu PDF")
		}
		return Result{PDF: pdf}, nil
	})
}

// ConsultarDPSPorChave pergunta ao provedor se a DPS de chave informada virou
// NFS-e (no Padrão Nacional, GET /dps/{chave} no ADN).
//
// É o que fecha o modelo sem estado para a NFS-e: a geração devolve o
// identificador da DPS antes de qualquer envio, e é com ele que o cliente
// descobre o desfecho de uma transmissão cuja resposta se perdeu: em vez de
// reenviar e arriscar duplicar.
func (l *cgoLib) ConsultarDPSPorChave(_ context.Context, t Sessao, chaveDPS string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		c, free := cstrFree(chaveDPS)
		defer free()
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_ConsultarDPSPorChave(h, c, buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// MontarXML carrega o INI e devolve o XML montado, SEM transmitir ao provedor.
// Para a NFS-e o documento gerado é o RPS/DPS (NFSE_ObterXmlRps); o NFSE_ObterXml
// devolve a NFS-e final, que só existe após a autorização (vazio no preview).
func (l *cgoLib) MontarXML(_ context.Context, t Sessao, ini string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		if code, resp := l.carregarINI(h, ini); code != 0 {
			return Result{Codigo: code, Resposta: resp}, fmt.Errorf("NFSE_CarregarINI falhou: %d", code)
		}
		code, xml := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_ObterXmlRps(h, 0, buf, size)
		})
		if xml == "" { // fallback: alguns provedores expõem só o ObterXml
			code, xml = l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
				return C.NFSE_ObterXml(h, 0, buf, size)
			})
		}
		return Result{Codigo: code, Resposta: xml, XML: xml}, nil
	})
}

// ValidarRegras não existe para a NFS-e: o ACBrNFSeX não exporta validação de
// regras de negócio. Falha explícita em vez de devolver
// "ok" silencioso, que faria o cliente confiar numa validação que não ocorreu.
func (l *cgoLib) ValidarRegras(context.Context, Sessao, string) (Result, error) {
	return Result{}, ErrNaoSuportado
}

// Transmitir envia a DPS montada na geração (NFSE_CarregarXML → NFSE_Emitir). É
// aqui que o provedor assina: a NFS-e não expõe assinatura separada, então a
// geração entrega a DPS crua e o certificado só é necessário neste ponto.
func (l *cgoLib) Transmitir(_ context.Context, t Sessao, xml string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		cXML, free := cstrFree(xml)
		defer free()
		if code := int(C.NFSE_CarregarXML(h, cXML)); code != 0 {
			return Result{Codigo: code, Resposta: l.s.ultimoRetorno(h, 0)},
				fmt.Errorf("NFSE_CarregarXML falhou: %d", code)
		}
		lote, freeLote := cstrFree("1")
		defer freeLote()
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			// aModoEnvio=0 (automático conforme provedor), aImprimir=0.
			return C.NFSE_Emitir(h, lote, 0, C.uchar(0), buf, size)
		})
		res := Result{Codigo: code, Resposta: resp}
		if code == 0 {
			if _, x := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
				return C.NFSE_ObterXml(h, 0, buf, size)
			}); x != "" {
				res.XML = x
			}
		}
		return res, nil
	})
}

// Cancelar envia o evento de cancelamento. eInfCancelamento é o INI
// [CancelarNFSe] (passado diretamente, não via CarregarINI). Em caso de
// sucesso, tenta capturar o XML do evento gerado (ObterXml índice 0).
func (l *cgoLib) Cancelar(_ context.Context, t Sessao, iniCancel string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		cIni, freeIni := cstrFree(iniCancel)
		defer freeIni()
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_Cancelar(h, cIni, buf, size)
		})
		res := Result{Codigo: code, Resposta: resp}
		if code == 0 {
			if _, xml := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
				return C.NFSE_ObterXml(h, 0, buf, size)
			}); xml != "" {
				res.XML = xml
			}
		}
		return res, nil
	})
}

// EnviarEvento transmite um evento de NFS-e (NFSE_EnviarEvento). aInfEvento é o
// INI [Evento] montado por internal/nfse.ToINIEvento, passado direto (não via
// CarregarINI, como no Cancelar).
//
// É o caminho do cancelamento no Padrão Nacional: o provedor dele herda de
// TACBrNFSeProviderProprio sem sobrescrever PrepararCancelaNFSe, então
// NFSE_Cancelar levanta ERR_NAO_IMP antes de qualquer byte sair
// (ACBrNFSeXProviderProprio.pas:682). O que o PN implementa é o pedido de
// registro de evento, e o cancelamento é o tpEvento e101101.
func (l *cgoLib) EnviarEvento(_ context.Context, t Sessao, ini string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		cIni, freeIni := cstrFree(ini)
		defer freeIni()
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_EnviarEvento(h, cIni, buf, size)
		})
		res := Result{Codigo: code, Resposta: resp}
		if code == 0 {
			if _, xml := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
				return C.NFSE_ObterXml(h, 0, buf, size)
			}); xml != "" {
				res.XML = xml
			}
		}
		return res, nil
	})
}

// InformacoesProvedor lê as capacidades declaradas do provedor do município
// configurado na sessão (NFSE_ObterInformacoesProvedor). Sem rede e sem
// certificado: a resposta sai de ConfiguracoesGeral, preenchida quando o
// provedor foi selecionado pelo CodigoMunicipio.
func (l *cgoLib) InformacoesProvedor(_ context.Context, t Sessao) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_ObterInformacoesProvedor(h, buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// salvarPDF chama NFSE_SalvarPDF: gera o DANFSE da nota emitida/carregada e
// devolve o PDF. Best-effort: nil se não gerar um PDF válido.
func (l *cgoLib) salvarPDF(h C.LibHandle) []byte {
	return pdfDaResposta(l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
		return C.NFSE_SalvarPDF(h, buf, size)
	}))
}

// pdfDaResposta extrai o PDF da resposta do SalvarPDF de qualquer lib: base64
// (o normal) ou já binário. nil quando não é um PDF. A resposta é grande, e o
// callBuffer já a releu inteira pelo UltimoRetorno.
func pdfDaResposta(code int, resp string) []byte {
	if code != 0 || resp == "" {
		return nil
	}
	resp = strings.TrimSpace(resp)
	if pdf, err := base64.StdEncoding.DecodeString(resp); err == nil && bytes.HasPrefix(pdf, []byte("%PDF")) {
		return pdf
	}
	if strings.HasPrefix(resp, "%PDF") { // já veio binário
		return []byte(resp)
	}
	return nil
}

// SubstituirNFSe carrega a DPS substituta (NFSE_CarregarINI) e transmite a
// substituição da NFS-e antiga (NFSE_SubstituirNFSe). O componente exige a nota
// nova carregada antes. Em sucesso captura o XML; o PDF sai sob demanda.
func (l *cgoLib) SubstituirNFSe(_ context.Context, t Sessao, iniNovaDPS string, sub SubstituicaoNFSe) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		if code, resp := l.carregarINI(h, iniNovaDPS); code != 0 {
			return Result{Codigo: code, Resposta: resp}, fmt.Errorf("NFSE_CarregarINI (DPS substituta) falhou: %d", code)
		}
		cNum := C.CString(sub.NumeroNFSe)
		cSerie := C.CString(sub.SerieNFSe)
		cCod := C.CString(sub.CodigoCancelamento)
		cMot := C.CString(sub.MotivoCancelamento)
		cLote := C.CString(sub.NumeroLote)
		cVerif := C.CString(sub.CodigoVerificacao)
		defer C.free(unsafe.Pointer(cNum))
		defer C.free(unsafe.Pointer(cSerie))
		defer C.free(unsafe.Pointer(cCod))
		defer C.free(unsafe.Pointer(cMot))
		defer C.free(unsafe.Pointer(cLote))
		defer C.free(unsafe.Pointer(cVerif))
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_SubstituirNFSe(h, cNum, cSerie, cCod, cMot, cLote, cVerif, buf, size)
		})
		res := Result{Codigo: code, Resposta: resp}
		if code == 0 {
			if _, xml := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
				return C.NFSE_ObterXml(h, 0, buf, size)
			}); xml != "" {
				res.XML = xml
			}
			// PDF sob demanda (ver RenderizarPDF): não renderiza no caminho da
			// substituição, que também já transmitiu.
		}
		return res, nil
	})
}

func (l *cgoLib) Consultar(_ context.Context, t Sessao, chave string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		cChave := C.CString(chave)
		defer C.free(unsafe.Pointer(cChave))
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_ConsultarNFSePorChave(h, cChave, buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// ConsultarDFe consulta a Distribuição DF-e por NSU. Com cnpj, chama a função
// do patch 0005, que leva o cnpjConsulta; sem, a da lib oficial. A resposta é o
// INI de [ConsultarDFe] + [Arquivo###].
func (l *cgoLib) ConsultarDFe(_ context.Context, t Sessao, cnpj string, nsu int) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		if cnpj == "" {
			code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
				return C.NFSE_ConsultarDFe(h, C.int(nsu), buf, size)
			})
			return Result{Codigo: code, Resposta: resp}, nil
		}
		cCNPJ := C.CString(cnpj)
		defer C.free(unsafe.Pointer(cCNPJ))
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_ConsultarDFePorCNPJ(h, cCNPJ, C.int(nsu), buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// ConsultarPorNumero consulta a NFS-e pelo número (paginação por pagina≥1).
func (l *cgoLib) ConsultarPorNumero(_ context.Context, t Sessao, numero string, pagina int) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		cn := C.CString(numero)
		defer C.free(unsafe.Pointer(cn))
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_ConsultarNFSePorNumero(h, cn, C.int(pagina), buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// ConsultarPorFaixa consulta NFS-e numa faixa de números (paginação).
func (l *cgoLib) ConsultarPorFaixa(_ context.Context, t Sessao, inicial, final string, pagina int) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		ci := C.CString(inicial)
		cf := C.CString(final)
		defer C.free(unsafe.Pointer(ci))
		defer C.free(unsafe.Pointer(cf))
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_ConsultarNFSePorFaixa(h, ci, cf, C.int(pagina), buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// ConsultarPorRps consulta a NFS-e a partir do RPS que a originou.
func (l *cgoLib) ConsultarPorRps(_ context.Context, t Sessao, numeroRps, serie, tipo, codVerificacao string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		cn := C.CString(numeroRps)
		cs := C.CString(serie)
		ct := C.CString(tipo)
		cv := C.CString(codVerificacao)
		defer C.free(unsafe.Pointer(cn))
		defer C.free(unsafe.Pointer(cs))
		defer C.free(unsafe.Pointer(ct))
		defer C.free(unsafe.Pointer(cv))
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_ConsultarNFSePorRps(h, cn, cs, ct, cv, buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// ConsultarSituacao consulta a situação de um lote pelo protocolo/numLote.
func (l *cgoLib) ConsultarSituacao(_ context.Context, t Sessao, protocolo, numLote string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		cp := C.CString(protocolo)
		cl := C.CString(numLote)
		defer C.free(unsafe.Pointer(cp))
		defer C.free(unsafe.Pointer(cl))
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_ConsultarSituacao(h, cp, cl, buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// ConsultarLoteRps consulta o resultado de um lote de RPS pelo protocolo/numLote.
//
// Quando o lote gerou nota, a lib a carrega na lista (a sessão começa vazia, então
// é o índice 0) e o XML dela vem junto, como na transmissão. É o único jeito de
// ter o documento autorizado de um provedor assíncrono.
func (l *cgoLib) ConsultarLoteRps(_ context.Context, t Sessao, protocolo, numLote string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		cp := C.CString(protocolo)
		cl := C.CString(numLote)
		defer C.free(unsafe.Pointer(cp))
		defer C.free(unsafe.Pointer(cl))
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_ConsultarLoteRps(h, cp, cl, buf, size)
		})
		res := Result{Codigo: code, Resposta: resp}
		if code == 0 {
			if c, x := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
				return C.NFSE_ObterXml(h, 0, buf, size)
			}); c == 0 && x != "" {
				res.XML = x
			}
		}
		return res, nil
	})
}

func (l *cgoLib) ObterPDF(_ context.Context, t Sessao, chave string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		cChave := C.CString(chave)
		defer C.free(unsafe.Pointer(cChave))
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFSE_ObterDANFSE(h, cChave, buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

func (l *cgoLib) Close() error { return nil } // sessões são por-chamada; nada a fechar

// run inicializa um handle MT com o config da sessão, aplica a configuração,
// executa fn e finaliza. Fixa a thread do SO durante toda a sequência (a lib
// não é reentrante por handle).
func (s *sessaoNativa) run(t Sessao, fn func(h C.LibHandle) (Result, error)) (Result, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	base := s.cfg.IniBasePath
	if base == "" {
		base = os.TempDir()
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return Result{}, fmt.Errorf("criando diretório base: %w", err)
	}
	// Diretório efêmero por operação: guarda o config (com o cert em texto
	// puro) e os XMLs/JSONs que o ACBr salva (PathSalvar). Apagado por inteiro
	// ao fim da sessão: nada sensível fica em repouso.
	sessionDir, err := os.MkdirTemp(base, s.slug+"-"+rotuloDaSessao(t.CNPJ)+"-")
	if err != nil {
		return Result{}, fmt.Errorf("criando diretório de sessão: %w", err)
	}
	defer apagarSessao(base, sessionDir)
	cfgPath := filepath.Join(sessionDir, s.arqCfg)

	// Log de depuração do ACBr: o logger é inicializado no Inicializar lendo do
	// arquivo de config, então gravamos [Principal] LogNivel/LogPath ANTES.
	if s.cfg.LogPath != "" {
		_ = os.MkdirAll(s.cfg.LogPath, 0o755)
		preCfg := "[Principal]\nLogNivel=" + s.cfg.LogNivel + "\nLogPath=" + s.cfg.LogPath + "\n"
		_ = os.WriteFile(cfgPath, []byte(preCfg), 0o644)
	}

	cArqConfig, freeArq := cstrFree(cfgPath)
	defer freeArq()
	cChaveCrypt, freeChave := cstrFree("")
	defer freeChave()

	var h C.LibHandle
	if ret := s.fns.inicializar(&h, cArqConfig, cChaveCrypt); ret != 0 {
		return Result{}, fmt.Errorf("%s_Inicializar falhou: código %d", s.prefixo, int(ret))
	}
	defer s.fns.finalizar(h)

	if err := s.applyConfig(h, t, sessionDir); err != nil {
		return Result{}, err
	}
	return fn(h)
}

// applyConfig grava as chaves de configuração na instância: SSL para Linux,
// certificado A1 (se informado) e as chaves adicionais da sessão.
func (s *sessaoNativa) applyConfig(h C.LibHandle, t Sessao, savePath string) error {
	kvs := []ConfigKV{
		{"DFe", "SSLCryptLib", sslCryptOpenSSL},
		{"DFe", "SSLHttpLib", sslHTTPOpenSSL},
		{"DFe", "SSLXmlSignLib", sslXMLLibXML2},
		// Fuso do documento pela UF do emitente, não pelo relógio do servidor.
		// O default da lib (tzSistema) carimba o fuso do PROCESSO, e o container
		// roda em UTC, então todo dhEmi saía com +00:00: uma nota emitida às 08:00
		// em São Paulo virava 08:00Z, três horas adiantado. Com tzPCN a lib usa a
		// tabela oficial por UF (AC -05, AM/RR/RO/MT/MS -04, demais -03), com
		// horário de verão. Ver GetUTCUF em ACBrUtil.DateTime.pas.
		{"DFe", "TimeZone.Modo", timeZonePorUF},
		// Caminho gravável para os XMLs (o default cai no dir do executável,
		// não-gravável).
		{s.secCfg, "PathSalvar", savePath},
		// Representação gráfica: diretório gravável para o PDF gerado pelo
		// FortesReport. O SalvarPDF devolve base64, mas a lib também grava aqui.
		{s.secPDF, "PathPDF", savePath},
	}
	// Schemas XSD (validação). Interno: o cliente não informa isso.
	if s.schemas != "" {
		kvs = append(kvs, ConfigKV{s.secCfg, "PathSchemas", s.schemas})
	}
	if t.PFXBase64 != "" {
		kvs = append(kvs,
			ConfigKV{"DFe", "DadosPFX", t.PFXBase64},
			ConfigKV{"DFe", "Senha", t.SenhaPFX},
		)
	}
	kvs = append(kvs, t.Config...)

	for _, kv := range kvs {
		if code := s.configGravarValor(h, kv); code != 0 {
			return fmt.Errorf("ConfigGravarValor [%s]%s falhou: %d", kv.Section, kv.Key, code)
		}
	}
	return nil
}

func (s *sessaoNativa) configGravarValor(h C.LibHandle, kv ConfigKV) int {
	cs, freeS := cstrFree(kv.Section)
	defer freeS()
	ck, freeK := cstrFree(kv.Key)
	defer freeK()
	cv, freeV := cstrFree(kv.Value)
	defer freeV()
	return int(s.fns.config(h, cs, ck, cv))
}

// callBuffer aplica a convenção de buffer da ACBrLib (mesma do SDK oficial):
// chama com um buffer de bufferLen; se esTamanho > bufferLen, a resposta é
// maior e é relida via UltimoRetorno. Em caso de erro sem conteúdo no
// buffer, busca a mensagem no último retorno.
func (s *sessaoNativa) callBuffer(h C.LibHandle, call func(buf *C.char, size *C.int) C.int) (int, string) {
	buf := make([]byte, bufferLen+1)
	size := C.int(bufferLen)
	ret := int(call((*C.char)(unsafe.Pointer(&buf[0])), &size))

	var resp string
	if int(size) > bufferLen {
		resp = s.ultimoRetorno(h, int(size))
	} else {
		resp = cstr(buf)
	}
	if ret != 0 && resp == "" {
		resp = s.ultimoRetorno(h, 0)
	}
	return ret, resp
}

// ultimoRetorno lê o UltimoRetorno da lib com dimensionamento (hint do tamanho).
func (s *sessaoNativa) ultimoRetorno(h C.LibHandle, hint int) string {
	n := max(hint, bufferLen)
	buf := make([]byte, n+1)
	size := C.int(n)
	s.fns.ultRetorno(h, (*C.char)(unsafe.Pointer(&buf[0])), &size)
	if int(size) > n { // resposta maior que o hint: realoca uma vez
		n = int(size)
		buf = make([]byte, n+1)
		size = C.int(n)
		s.fns.ultRetorno(h, (*C.char)(unsafe.Pointer(&buf[0])), &size)
	}
	return cstr(buf)
}

// carregarINI é o NFSE_CarregarINI com a mensagem do último retorno na falha.
func (l *cgoLib) carregarINI(h C.LibHandle, ini string) (int, string) {
	cIni, freeIni := cstrFree(ini)
	defer freeIni()
	code := int(C.NFSE_CarregarINI(h, cIni))
	if code != 0 {
		return code, l.s.ultimoRetorno(h, 0)
	}
	return 0, ""
}

// cstrFree aloca uma C string e devolve o ponteiro + a função que a libera (use
// com `defer`). Encapsula o par C.CString / C.free(unsafe.Pointer(...)). Em código
// NOVO do binding, prefira-o ao free manual: esquecer um free vaza memória nativa.
// Ver docs/BINDING-CGO.md.
func cstrFree(s string) (*C.char, func()) {
	c := C.CString(s)
	return c, func() { C.free(unsafe.Pointer(c)) }
}

// cstr lê a string C (até o NUL) de um buffer, normalizando o encoding para
// UTF-8. As respostas estruturadas vêm em UTF-8, mas mensagens de exceção do
// ACBr podem vir em Latin-1/CP1252 (literais Pascal). Se não for UTF-8 válido,
// trata como Latin-1 (acentos PT-BR são idênticos nas duas codificações).
func cstr(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	if utf8.Valid(b) {
		return string(b)
	}
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		sb.WriteRune(rune(c)) // byte Latin-1 -> rune (code point idêntico)
	}
	return sb.String()
}

// rotuloDaSessao reduz o CNPJ a dígitos para compor um nome de arquivo seguro.
func rotuloDaSessao(cnpj string) string {
	var b strings.Builder
	for _, r := range cnpj {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "default"
	}
	return b.String()
}

// apagarSessao remove o diretório efêmero da sessão. Uma falha aqui deixa o
// certificado em texto puro no disco, então não pode passar em silêncio. O log
// leva só a base e o errno: o nome do diretório carrega o CNPJ do emitente.
func apagarSessao(base, dir string) {
	err := os.RemoveAll(dir)
	if err == nil {
		return
	}
	causa := err
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		causa = pe.Err
	}
	slog.Error("diretório da sessão não foi apagado: o certificado ficou em disco", "base", base, "err", causa)
}
