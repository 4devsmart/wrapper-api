package fiscal

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/4devsmart/wrapper-api/internal/acbr"
	"github.com/4devsmart/wrapper-api/internal/platform/httpx"
)

// svcFake implementa só os dois métodos que a geração usa. O embed satisfaz o
// resto da interface; chamar qualquer outro método aqui é erro de teste, e o
// panic de ponteiro nil avisa na hora.
type svcFake struct {
	acbr.Servico

	xml          string
	codigoMontar int
	errMontar    error

	respValidar string
	errValidar  error
}

func (f svcFake) MontarXML(acbr.Sessao, string) (acbr.Result, error) {
	return acbr.Result{XML: f.xml, Codigo: f.codigoMontar}, f.errMontar
}

func (f svcFake) ValidarRegras(acbr.Sessao, string) (acbr.Result, error) {
	return acbr.Result{Resposta: f.respValidar}, f.errValidar
}

// --- a validação não pode engolir falha que não seja falta de suporte --------

// TestMontar_FalhaNaValidacaoNaoViraOK cobre o defeito que existia aqui: a
// geração são DUAS chamadas ao worker, e a segunda tratava qualquer erro como
// "esta lib não valida". Worker reciclado, timeout ou vaga esgotada viravam
// validacao{ok:true, suportada:false}, e o cliente transmitia um documento que
// ninguém conferiu, com resposta 200.
func TestMontar_FalhaNaValidacaoNaoViraOK(t *testing.T) {
	falha := errors.New("worker fiscal caiu: " + acbr.ErrUnavailable.Error())
	svc := svcFake{xml: "<DPS/>", errValidar: falha}

	xml, val, _, err := Montar(svc, acbr.Sessao{}, "[ide]")
	if err == nil {
		t.Fatalf("falha na validação precisa subir; veio xml=%q val=%+v", xml, val)
	}
	if val.OK {
		t.Error("validacao.ok=true numa validação que não rodou")
	}
	if xml != "" {
		t.Error("XML devolvido junto com o erro: o chamador pode achar que serve")
	}
}

// TestMontar_NaoSuportadoContinuaSendoRespostaValida garante que o conserto não
// virou rigor demais: NFS-e não expõe validação de regras, e a sentinela é o
// jeito de dizer isso sem mentir que passou.
func TestMontar_NaoSuportadoContinuaSendoRespostaValida(t *testing.T) {
	svc := svcFake{xml: "<DPS/>", errValidar: acbr.ErrNaoSuportado}

	xml, val, _, err := Montar(svc, acbr.Sessao{}, "[DPS]")
	if err != nil {
		t.Fatalf("ErrNaoSuportado não é falha da geração: %v", err)
	}
	if xml != "<DPS/>" {
		t.Errorf("XML perdido: %q", xml)
	}
	if val.Suportada {
		t.Error("validacao.suportada deveria ser false onde a lib não valida")
	}
	if !val.OK {
		t.Error("sem validação disponível, ok=true é o contrato declarado")
	}
}

func TestMontar_RejeicaoDeRegraDeNegocio(t *testing.T) {
	svc := svcFake{xml: "<DPS/>", respValidar: "252 - Ambiente informado diverge\n"}

	_, val, _, err := Montar(svc, acbr.Sessao{}, "[ide]")
	if err != nil {
		t.Fatalf("rejeição de regra não é erro de infraestrutura: %v", err)
	}
	if val.OK || !val.Suportada {
		t.Errorf("esperava reprovada e suportada, veio %+v", val)
	}
	if len(val.Mensagens) != 1 {
		t.Errorf("a rejeição precisa chegar ao cliente: %+v", val.Mensagens)
	}
}

// TestErroDaLib_StatusPorSentinela pina o mapeamento que o conserto
// acima passou a exercitar de verdade. A diferença entre 503 e 502 é a diferença
// entre "pode repetir" e "consulte antes de repetir".
func TestErroDaLib_StatusPorSentinela(t *testing.T) {
	casos := map[string]struct {
		err   error
		quero int
	}{
		"indisponível":  {acbr.ErrUnavailable, http.StatusServiceUnavailable},
		"não suportado": {acbr.ErrNaoSuportado, http.StatusUnprocessableEntity},
		"indeterminado": {acbr.ErrIndeterminado, http.StatusBadGateway},
		"erro da lib":   {errors.New("falhou"), http.StatusBadGateway},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			w := httptest.NewRecorder()
			httpx.ResponderErro(w, ErroDaLib("NFS-e", acbr.Result{}, c.err))
			if w.Code != c.quero {
				t.Errorf("status %d, esperava %d", w.Code, c.quero)
			}
		})
	}
}

// A montagem é a primeira chamada: se ela falha, não há XML nem validação, e o
// erro tem de chegar inteiro ao handler com o Result da lib junto (é dele que
// sai o "detalhes" com o código de retorno).
func TestMontar_FalhaNaMontagemSobeComOResultado(t *testing.T) {
	svc := svcFake{codigoMontar: -10, errMontar: errors.New("NFSE_CarregarINI falhou")}
	xml, val, res, err := Montar(svc, acbr.Sessao{}, "[ide]")
	if err == nil {
		t.Fatal("falha na montagem precisa subir")
	}
	if xml != "" || val.OK || val.Suportada {
		t.Errorf("nada deveria vir preenchido: xml=%q val=%+v", xml, val)
	}
	if res.Codigo != -10 {
		t.Errorf("o Result da lib se perdeu (codigo=%d): é dele que sai o detalhes do erro", res.Codigo)
	}
}
