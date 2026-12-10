package acbr

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"

	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
)

// RPCHandler expõe os serviços do binding local como um servidor RPC (ver
// rpc.go). É Go puro: funciona sobre qualquer implementação das interfaces,
// então dá para testá-lo sem a lib nativa.
//
// slots limita quantas chamadas nativas correm em paralelo neste processo. É
// defesa em profundidade: o cliente já respeita o mesmo limite, mas o worker não
// depende disso para se proteger. slots<=0 vira 1.
//
// O canal devolvido é fechado quando o worker atinge maxCalls, sinalizando ao
// processo que ele deve drenar e sair (o supervisor sobe um novo). maxCalls<=0
// desliga a reciclagem.
func RPCHandler(s *Servicos, slots, maxCalls int) (http.Handler, <-chan struct{}) {
	if slots <= 0 {
		slots = 1
	}
	vagas := make(chan struct{}, slots)
	reciclar := make(chan struct{})
	var (
		mu        sync.Mutex
		atendidas int
	)
	contar := func() {
		if maxCalls <= 0 {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		atendidas++
		if atendidas == maxCalls {
			close(reciclar)
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+RotaHealth, func(w http.ResponseWriter, _ *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST "+RotaRPC, func(w http.ResponseWriter, r *http.Request) {
		var p Pedido
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			httpx.JSON(w, http.StatusBadRequest, Resposta{Erro: "pedido inválido: " + err.Error()})
			return
		}

		// Aguarda uma vaga; desiste se o chamador cancelar (timeout do cliente).
		select {
		case vagas <- struct{}{}:
			defer func() { <-vagas }()
		case <-r.Context().Done():
			httpx.JSON(w, http.StatusServiceUnavailable, Resposta{
				Erro: "worker ocupado: nenhuma vaga liberou a tempo", Indisponivel: true,
			})
			return
		}

		contar()
		resp, conhecido := Despachar(r.Context(), s, p)
		if !conhecido {
			httpx.JSON(w, http.StatusBadRequest, Resposta{
				Erro: "método desconhecido: " + p.Servico + "/" + p.Metodo,
			})
			return
		}
		httpx.JSON(w, http.StatusOK, resp)
	})
	return mux, reciclar
}

// Despachar executa o método pedido no serviço correspondente. conhecido=false
// quando o par serviço/método não existe: erro de protocolo, não de operação.
func Despachar(ctx context.Context, s *Servicos, p Pedido) (resp Resposta, conhecido bool) {
	switch {
	case p.Servico == ServicoNFSe && s.NFSe != nil:
		if r, ok := chamarComum(ctx, s.NFSe, p); ok {
			return r, true
		}
		return chamarNFSe(ctx, s.NFSe, p)
	case p.Servico == ServicoNFe && s.NFe != nil:
		if r, ok := chamarComum(ctx, s.NFe, p); ok {
			return r, true
		}
		return chamarNFe(ctx, s.NFe, p)
	default:
		return Resposta{}, false
	}
}

// chamarNFe trata os métodos próprios da NF-e.
func chamarNFe(ctx context.Context, sv NFeServico, p Pedido) (Resposta, bool) {
	switch p.Metodo {
	case "StatusServico":
		return resposta(sv.StatusServico(ctx, p.Sessao)), true
	case "ConsultarXML":
		return resposta(sv.ConsultarXML(ctx, p.Sessao, p.Args.XML)), true
	case "Inutilizar":
		var inut InutilizacaoNFe
		if p.Args.Inut != nil {
			inut = *p.Args.Inut
		}
		return resposta(sv.Inutilizar(ctx, p.Sessao, inut)), true
	case "DistribuirDFe":
		var dist DistribuicaoNFe
		if p.Args.Dist != nil {
			dist = *p.Args.Dist
		}
		return resposta(sv.DistribuirDFe(ctx, p.Sessao, dist)), true
	}
	return Resposta{}, false
}

// chamarComum trata os métodos da interface Servico.
func chamarComum(ctx context.Context, sv Servico, p Pedido) (Resposta, bool) {
	a := p.Args
	switch p.Metodo {
	case "Version":
		return respostaVersao(sv.Version(ctx)), true
	case "Emitir":
		return resposta(sv.Emitir(ctx, p.Sessao, a.INI)), true
	case "MontarXML":
		return resposta(sv.MontarXML(ctx, p.Sessao, a.INI)), true
	case "ValidarRegras":
		return resposta(sv.ValidarRegras(ctx, p.Sessao, a.INI)), true
	case "Transmitir":
		return resposta(sv.Transmitir(ctx, p.Sessao, a.XML)), true
	case "Consultar":
		return resposta(sv.Consultar(ctx, p.Sessao, a.Chave)), true
	case "Cancelar":
		return resposta(sv.Cancelar(ctx, p.Sessao, a.INI)), true
	case "ObterPDF":
		return resposta(sv.ObterPDF(ctx, p.Sessao, a.Chave)), true
	case "RenderizarPDF":
		return resposta(sv.RenderizarPDF(ctx, p.Sessao, a.XML)), true
	}
	return Resposta{}, false
}

func chamarNFSe(ctx context.Context, sv NFSeServico, p Pedido) (Resposta, bool) {
	a := p.Args
	switch p.Metodo {
	case "SubstituirNFSe":
		var sub SubstituicaoNFSe
		if a.Sub != nil {
			sub = *a.Sub
		}
		return resposta(sv.SubstituirNFSe(ctx, p.Sessao, a.INI, sub)), true
	case "EnviarEvento":
		return resposta(sv.EnviarEvento(ctx, p.Sessao, a.INI)), true
	case "InformacoesProvedor":
		return resposta(sv.InformacoesProvedor(ctx, p.Sessao)), true
	case "ConsultarDFe":
		return resposta(sv.ConsultarDFe(ctx, p.Sessao, a.CNPJ, a.NSU)), true
	case "ConsultarDPSPorChave":
		return resposta(sv.ConsultarDPSPorChave(ctx, p.Sessao, a.Chave)), true
	case "ConsultarPorNumero":
		return resposta(sv.ConsultarPorNumero(ctx, p.Sessao, a.Numero, a.Pagina)), true
	case "ConsultarPorFaixa":
		return resposta(sv.ConsultarPorFaixa(ctx, p.Sessao, a.Numero, a.NumeroFinal, a.Pagina)), true
	case "ConsultarPorRps":
		return resposta(sv.ConsultarPorRps(ctx, p.Sessao, a.Numero, a.Serie, a.Tipo, a.CodVerificacao)), true
	case "ConsultarSituacao":
		return resposta(sv.ConsultarSituacao(ctx, p.Sessao, a.Protocolo, a.NumLote)), true
	case "ConsultarLoteRps":
		return resposta(sv.ConsultarLoteRps(ctx, p.Sessao, a.Protocolo, a.NumLote)), true
	}
	return Resposta{}, false
}

// resposta traduz o par (Result, error) do binding para o protocolo, preservando
// a sentinela ErrUnavailable.
func resposta(r Result, err error) Resposta {
	resp := Resposta{Codigo: r.Codigo, Resposta: r.Resposta, XML: r.XML, PDF: r.PDF}
	marcarErro(&resp, err)
	return resp
}

func respostaVersao(v string, err error) Resposta {
	resp := Resposta{Versao: v}
	marcarErro(&resp, err)
	return resp
}

// marcarErro registra a mensagem e as sentinelas que precisam sobreviver à
// serialização. Um errors.Is não atravessa JSON, sem estes booleanos o cliente
// receberia só texto e teria de adivinhar o status HTTP pela mensagem.
func marcarErro(resp *Resposta, err error) {
	if err == nil {
		return
	}
	resp.Erro = err.Error()
	resp.Indisponivel = errors.Is(err, ErrUnavailable)
	resp.NaoSuportado = errors.Is(err, ErrNaoSuportado)
}
