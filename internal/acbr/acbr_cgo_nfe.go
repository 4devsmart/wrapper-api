//go:build acbrlib

// Binding cgo da ACBrLibNFe (libacbrnfe64, variante MT), modelo 55. Usa a
// mesma sessaoNativa da NFS-e: só as funções e as seções de config mudam.

package acbr

/*
#include "acbrlib.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"

	"github.com/4devsmart/wrapper-api/internal/platform/config"
)

// Valores booleanos do ABI Pascal (Boolean = 1 byte).
const (
	cFalso      = C.uchar(0)
	cVerdadeiro = C.uchar(1)
)

// loteUnico é o idLote de envio e de evento: o wrapper manda um documento por
// chamada, então o lote não identifica nada para o cliente.
const loteUnico = 1

type nfeLib struct {
	s sessaoNativa
}

var _ NFeServico = (*nfeLib)(nil)

func newNFeLib(cfg config.ACBr) *nfeLib {
	return &nfeLib{s: sessaoNativa{
		cfg: cfg,
		fns: natFns{
			inicializar: func(h *C.LibHandle, a, k *C.char) C.int { return C.NFE_Inicializar(h, a, k) },
			finalizar:   func(h C.LibHandle) C.int { return C.NFE_Finalizar(h) },
			config:      func(h C.LibHandle, s, k, v *C.char) C.int { return C.NFE_ConfigGravarValor(h, s, k, v) },
			ultRetorno:  func(h C.LibHandle, b *C.char, sz *C.int) C.int { return C.NFE_UltimoRetorno(h, b, sz) },
		},
		prefixo: "NFE",
		secCfg:  "NFe",
		secPDF:  "DANFE",
		schemas: cfg.SchemasPathNFe,
		slug:    "nfe",
		arqCfg:  "acbrlibnfe.ini",
	}}
}

func (l *nfeLib) Backend() string { return "cgo" }
func (l *nfeLib) Close() error    { return nil } // sessões são por chamada

func (l *nfeLib) Version(_ context.Context) (string, error) {
	res, err := l.s.run(Sessao{}, func(h C.LibHandle) (Result, error) {
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFE_Versao(h, buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
	if err != nil {
		return "", err
	}
	if res.Codigo != 0 {
		return "", fmt.Errorf("NFE_Versao retornou %d: %s", res.Codigo, res.Resposta)
	}
	return res.Resposta, nil
}

// MontarXML carrega o INI e devolve o XML montado pela lib, sem assinar e sem
// transmitir. O Id do infNFe já traz a chave: é ela que o cliente guarda antes
// de qualquer envio.
func (l *nfeLib) MontarXML(_ context.Context, t Sessao, ini string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		if res, err := l.carregarINI(h, ini); err != nil {
			return res, err
		}
		code, xml := l.obterXML(h)
		return Result{Codigo: code, Resposta: xml, XML: xml}, nil
	})
}

// ValidarRegras roda as regras de negócio da lib sobre o INI carregado, sem
// certificado e sem rede. Resposta vazia é "passou".
func (l *nfeLib) ValidarRegras(_ context.Context, t Sessao, ini string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		if res, err := l.carregarINI(h, ini); err != nil {
			return res, err
		}
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFE_ValidarRegrasdeNegocios(h, buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// Emitir carrega o INI e transmite na mesma sessão. As rotas usam o fluxo em
// dois passos (MontarXML, depois Transmitir); este existe porque a interface
// comum o exige.
func (l *nfeLib) Emitir(_ context.Context, t Sessao, ini string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		if res, err := l.carregarINI(h, ini); err != nil {
			return res, err
		}
		return l.enviar(h), nil
	})
}

// Transmitir carrega o XML da geração e o envia de forma síncrona. A lib
// assina e valida no XSD antes de enviar (TACBrLibNFe.Enviar): uma falha de
// validação volta com código de erro SEM nada ter saído.
func (l *nfeLib) Transmitir(_ context.Context, t Sessao, xml string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		if res, err := l.carregarXML(h, xml); err != nil {
			return res, err
		}
		return l.enviar(h), nil
	})
}

// Consultar consulta a situação da NF-e na SEFAZ pela chave, sem extrair os
// eventos para arquivo.
func (l *nfeLib) Consultar(_ context.Context, t Sessao, chave string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		c, free := cstrFree(chave)
		defer free()
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFE_Consultar(h, c, cFalso, buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// Cancelar envia o evento de cancelamento a partir do INI [EVENTO] do evento
// (NFE_CarregarEventoINI → NFE_EnviarEvento).
func (l *nfeLib) Cancelar(_ context.Context, t Sessao, ini string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		C.NFE_LimparListaEventos(h)
		cIni, free := cstrFree(ini)
		defer free()
		if code := int(C.NFE_CarregarEventoINI(h, cIni)); code != 0 {
			return Result{Codigo: code, Resposta: l.s.ultimoRetorno(h, 0)},
				fmt.Errorf("NFE_CarregarEventoINI falhou: %d", code)
		}
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFE_EnviarEvento(h, C.int(loteUnico), buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// ConsultarXML carrega o XML, assina e consulta a nota carregada: com a lista
// não vazia, NFE_Consultar ignora a chave e usa o Id da última nota, e na
// autorização anexa o protNFe a ela. O XML devolvido é então o nfeProc.
//
// Assinar antes é o que torna o nfeProc válido. O XML da geração não é
// assinado, e sem assinatura a lib anexaria o protocolo mesmo assim (o
// ValidarDigest só compara quando há DigestValue): sairia um nfeProc sem
// Signature. A assinatura RSA da NF-e é determinística, então o mesmo XML com o
// mesmo certificado reproduz a do envio, e o ValidarDigest (ligado por padrão)
// recusa se o digVal do protocolo não for o desta nota.
func (l *nfeLib) ConsultarXML(_ context.Context, t Sessao, xml string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		if res, err := l.carregarXML(h, xml); err != nil {
			return res, err
		}
		if code := int(C.NFE_Assinar(h)); code != 0 {
			return Result{Codigo: code, Resposta: l.s.ultimoRetorno(h, 0)},
				fmt.Errorf("NFE_Assinar falhou: %d", code)
		}
		vazio, free := cstrFree("")
		defer free()
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFE_Consultar(h, vazio, cFalso, buf, size)
		})
		res := Result{Codigo: code, Resposta: resp}
		if code == 0 {
			if _, x := l.obterXML(h); x != "" {
				res.XML = x
			}
		}
		return res, nil
	})
}

// Inutilizar envia a inutilização da faixa. A lib monta e assina o pedido e não
// o valida no XSD; rejeição da SEFAZ volta com código 0 e o cStat na resposta.
func (l *nfeLib) Inutilizar(_ context.Context, t Sessao, inut InutilizacaoNFe) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		doc, freeDoc := cstrFree(inut.CNPJCPF)
		defer freeDoc()
		just, freeJust := cstrFree(inut.Justificativa)
		defer freeJust()
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFE_Inutilizar(h, doc, just, C.int(inut.Ano), C.int(inut.Modelo), C.int(inut.Serie),
				C.int(inut.NumeroInicial), C.int(inut.NumeroFinal), buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// DistribuirDFe consulta a distribuição DF-e pelo último NSU, por um NSU ou
// pela chave, conforme o campo preenchido.
func (l *nfeLib) DistribuirDFe(_ context.Context, t Sessao, dist DistribuicaoNFe) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		doc, freeDoc := cstrFree(dist.CNPJCPF)
		defer freeDoc()
		uf := C.int(dist.CUFAutor)
		var (
			arg  string
			call func(*C.char, *C.char, *C.int) C.int
		)
		switch {
		case dist.Chave != "":
			arg = dist.Chave
			call = func(a, buf *C.char, size *C.int) C.int {
				return C.NFE_DistribuicaoDFePorChave(h, uf, doc, a, buf, size)
			}
		case dist.NSU != "":
			arg = dist.NSU
			call = func(a, buf *C.char, size *C.int) C.int {
				return C.NFE_DistribuicaoDFePorNSU(h, uf, doc, a, buf, size)
			}
		default:
			arg = dist.UltNSU
			call = func(a, buf *C.char, size *C.int) C.int {
				return C.NFE_DistribuicaoDFePorUltNSU(h, uf, doc, a, buf, size)
			}
		}
		a, freeArg := cstrFree(arg)
		defer freeArg()
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int { return call(a, buf, size) })
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// ObterPDF não existe para a NF-e: sem o XML não há DANFE. O DANFE sai de
// RenderizarPDF, a partir do XML autorizado que o cliente guardou.
func (l *nfeLib) ObterPDF(context.Context, Sessao, string) (Result, error) {
	return Result{}, ErrNaoSuportado
}

// RenderizarPDF gera o DANFE a partir do XML autorizado (CarregarXML →
// SalvarPDF), fora do caminho da emissão: ver Servico.RenderizarPDF.
func (l *nfeLib) RenderizarPDF(_ context.Context, t Sessao, xml string) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		if res, err := l.carregarXML(h, xml); err != nil {
			return res, err
		}
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFE_SalvarPDF(h, buf, size)
		})
		pdf := pdfDaResposta(code, resp)
		if len(pdf) == 0 {
			return Result{}, errors.New("NFE_SalvarPDF não devolveu PDF")
		}
		return Result{PDF: pdf}, nil
	})
}

// StatusServico consulta o status do webservice da UF e do ambiente da sessão.
func (l *nfeLib) StatusServico(_ context.Context, t Sessao) (Result, error) {
	return l.s.run(t, func(h C.LibHandle) (Result, error) {
		code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
			return C.NFE_StatusServico(h, buf, size)
		})
		return Result{Codigo: code, Resposta: resp}, nil
	})
}

// --- auxiliares ---------------------------------------------------------------

// enviar transmite a nota carregada de forma síncrona e, se a lib aceitou,
// devolve também o XML que ela guardou (o nfeProc quando autorizada).
func (l *nfeLib) enviar(h C.LibHandle) Result {
	code, resp := l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
		return C.NFE_Enviar(h, C.int(loteUnico), cFalso, cVerdadeiro, cFalso, buf, size)
	})
	res := Result{Codigo: code, Resposta: resp}
	if code == 0 {
		if _, xml := l.obterXML(h); xml != "" {
			res.XML = xml
		}
	}
	return res
}

func (l *nfeLib) carregarINI(h C.LibHandle, ini string) (Result, error) {
	C.NFE_LimparLista(h)
	cIni, free := cstrFree(ini)
	defer free()
	if code := int(C.NFE_CarregarINI(h, cIni)); code != 0 {
		return Result{Codigo: code, Resposta: l.s.ultimoRetorno(h, 0)},
			fmt.Errorf("NFE_CarregarINI falhou: %d", code)
	}
	return Result{}, nil
}

func (l *nfeLib) carregarXML(h C.LibHandle, xml string) (Result, error) {
	C.NFE_LimparLista(h)
	cXML, free := cstrFree(xml)
	defer free()
	if code := int(C.NFE_CarregarXML(h, cXML)); code != 0 {
		return Result{Codigo: code, Resposta: l.s.ultimoRetorno(h, 0)},
			fmt.Errorf("NFE_CarregarXML falhou: %d", code)
	}
	return Result{}, nil
}

func (l *nfeLib) obterXML(h C.LibHandle) (int, string) {
	return l.s.callBuffer(h, func(buf *C.char, size *C.int) C.int {
		return C.NFE_ObterXml(h, 0, buf, size)
	})
}
