package acbr

import (
	"context"
	"fmt"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/4devsmart/wrapper-api/internal/platform/config"
)

// O despacho RPC é uma tradução escrita à mão, duas vezes: o cliente monta
// Pedido{Metodo, Args} e o servidor lê aquele Args de volta para chamar o
// método. Nada no compilador liga as duas pontas: um nome de método com typo
// ou um campo de Args trocado compila, passa nos testes, e vira dado errado
// atravessando a fronteira em silêncio.
//
// O teste que existia (TestDespachoCobreTodasAsInterfaces) confere o SERVIDOR
// contra a interface: prova que existe um case para cada método. Não olha o
// cliente, e não olha os argumentos. Trocar Args{NumeroFinal: final} por
// Args{Numero: final} passa por ele inteiro.
//
// Este aqui percorre TODOS os métodos das interfaces de serviço, chama cada um pelo
// cliente remoto com uma sentinela distinta por posição, e cobra do outro lado
// o mesmo nome e os mesmos valores, na mesma ordem.

// espiao implementa as interfaces de serviço SEM embutir nada. É deliberado: método
// novo numa interface quebra a COMPILAÇÃO deste arquivo, e quem o acrescentar
// é obrigado a passar por aqui. Embutindo indisponivel, como faz o servicoFake,
// o método novo nasceria fora da conferência.
type espiao struct {
	metodo string
	sessao Sessao
	args   []any
}

func (e *espiao) reg(metodo string, t Sessao, args ...any) (Result, error) {
	e.metodo, e.sessao, e.args = metodo, t, args
	return Result{Resposta: "ok"}, nil
}

func (e *espiao) Backend() string { return "espiao" }
func (e *espiao) Close() error    { return nil }
func (e *espiao) Version(_ context.Context) (string, error) {
	e.metodo, e.args = "Version", nil
	return "1.0", nil
}

// Servico.
func (e *espiao) Emitir(_ context.Context, t Sessao, ini string) (Result, error) {
	return e.reg("Emitir", t, ini)
}
func (e *espiao) MontarXML(_ context.Context, t Sessao, ini string) (Result, error) {
	return e.reg("MontarXML", t, ini)
}
func (e *espiao) ValidarRegras(_ context.Context, t Sessao, ini string) (Result, error) {
	return e.reg("ValidarRegras", t, ini)
}
func (e *espiao) Transmitir(_ context.Context, t Sessao, xml string) (Result, error) {
	return e.reg("Transmitir", t, xml)
}
func (e *espiao) Consultar(_ context.Context, t Sessao, chave string) (Result, error) {
	return e.reg("Consultar", t, chave)
}
func (e *espiao) Cancelar(_ context.Context, t Sessao, ini string) (Result, error) {
	return e.reg("Cancelar", t, ini)
}
func (e *espiao) ObterPDF(_ context.Context, t Sessao, chave string) (Result, error) {
	return e.reg("ObterPDF", t, chave)
}
func (e *espiao) RenderizarPDF(_ context.Context, t Sessao, xml string) (Result, error) {
	return e.reg("RenderizarPDF", t, xml)
}

// NFS-e.
func (e *espiao) SubstituirNFSe(_ context.Context, t Sessao, ini string, sub SubstituicaoNFSe) (Result, error) {
	return e.reg("SubstituirNFSe", t, ini, sub)
}
func (e *espiao) InformacoesProvedor(_ context.Context, t Sessao) (Result, error) {
	return e.reg("InformacoesProvedor", t)
}
func (e *espiao) ConsultarDFe(_ context.Context, t Sessao, cnpj string, nsu int) (Result, error) {
	return e.reg("ConsultarDFe", t, cnpj, nsu)
}
func (e *espiao) ConsultarDPSPorChave(_ context.Context, t Sessao, chave string) (Result, error) {
	return e.reg("ConsultarDPSPorChave", t, chave)
}
func (e *espiao) ConsultarPorNumero(_ context.Context, t Sessao, numero string, pagina int) (Result, error) {
	return e.reg("ConsultarPorNumero", t, numero, pagina)
}
func (e *espiao) ConsultarPorFaixa(_ context.Context, t Sessao, inicial, final string, pagina int) (Result, error) {
	return e.reg("ConsultarPorFaixa", t, inicial, final, pagina)
}
func (e *espiao) ConsultarPorRps(_ context.Context, t Sessao, numero, serie, tipo, cod string) (Result, error) {
	return e.reg("ConsultarPorRps", t, numero, serie, tipo, cod)
}
func (e *espiao) ConsultarSituacao(_ context.Context, t Sessao, protocolo, numLote string) (Result, error) {
	return e.reg("ConsultarSituacao", t, protocolo, numLote)
}
func (e *espiao) ConsultarLoteRps(_ context.Context, t Sessao, protocolo, numLote string) (Result, error) {
	return e.reg("ConsultarLoteRps", t, protocolo, numLote)
}

func (e *espiao) EnviarEvento(_ context.Context, t Sessao, ini string) (Result, error) {
	return e.reg("EnviarEvento", t, ini)
}

// NF-e.
func (e *espiao) StatusServico(_ context.Context, t Sessao) (Result, error) {
	return e.reg("StatusServico", t)
}
func (e *espiao) ConsultarXML(_ context.Context, t Sessao, xml string) (Result, error) {
	return e.reg("ConsultarXML", t, xml)
}
func (e *espiao) Inutilizar(_ context.Context, t Sessao, inut InutilizacaoNFe) (Result, error) {
	return e.reg("Inutilizar", t, inut)
}
func (e *espiao) DistribuirDFe(_ context.Context, t Sessao, dist DistribuicaoNFe) (Result, error) {
	return e.reg("DistribuirDFe", t, dist)
}

// --- o teste ----------------------------------------------------------------

func TestDespacho_CadaMetodoChegaComOsArgumentosCertos(t *testing.T) {
	// Um espião por serviço: com um só, um método da NF-e despachado para a
	// NFS-e passaria despercebido.
	eNFSe, eNFe := &espiao{}, &espiao{}
	ts := httptest.NewServer(handlerDeTeste(&Servicos{NFSe: eNFSe, NFe: eNFe}, 1))
	t.Cleanup(ts.Close)
	svc := newRemotos(config.ACBr{Workers: []string{ts.URL}, WorkerSlots: 1, WorkerTimeout: 5 * time.Second})

	sessao := Sessao{CNPJ: "12345678000199", PFXBase64: "cGZ4", SenhaPFX: "segredo"}

	casos := []struct {
		servico string
		cliente any
		iface   reflect.Type
		espiao  *espiao
	}{
		{ServicoNFSe, svc.NFSe, reflect.TypeFor[NFSeServico](), eNFSe},
		{ServicoNFe, svc.NFe, reflect.TypeFor[NFeServico](), eNFe},
	}

	conferidos := 0
	for _, c := range casos {
		v := reflect.ValueOf(c.cliente)
		for m := range c.iface.Methods() {
			switch m.Name {
			case "Backend", "Close", "Version":
				continue // não atravessam a fronteira com argumentos
			}
			t.Run(c.servico+"/"+m.Name, func(t *testing.T) {
				entradas, esperado := sentinelas(t, m.Type, sessao)
				e := c.espiao
				*eNFSe, *eNFe = espiao{}, espiao{}

				saida := v.MethodByName(m.Name).Call(entradas)
				if err, _ := reflect.TypeAssert[error](saida[len(saida)-1]); err != nil {
					t.Fatalf("a chamada não chegou ao worker: %v", err)
				}
				// Nome errado no cliente vira "método desconhecido" no servidor,
				// e o espião não registra nada.
				if e.metodo != m.Name {
					t.Fatalf("o worker executou %q; o cliente devia ter pedido %q", e.metodo, m.Name)
				}
				if e.sessao.PFXBase64 != sessao.PFXBase64 {
					t.Errorf("o sessao não atravessou: %+v", e.sessao)
				}
				if !reflect.DeepEqual(e.args, esperado) {
					t.Errorf("os argumentos chegaram trocados ou incompletos.\n  enviado:  %#v\n  recebido: %#v",
						esperado, e.args)
				}
			})
			conferidos++
		}
	}
	// Se a varredura parar de encontrar métodos, o teste passaria vazio.
	if conferidos < 15 {
		t.Errorf("só %d métodos conferidos; a varredura das interfaces quebrou", conferidos)
	}
}

// sentinelas monta os argumentos de uma chamada, um valor distinto por posição,
// e devolve também o que o espião deve receber do outro lado. Distinto por
// posição é o que faz um campo de Args trocado aparecer: dois argumentos do
// mesmo tipo com o mesmo valor esconderiam a troca.
func sentinelas(t *testing.T, tipo reflect.Type, sessao Sessao) ([]reflect.Value, []any) {
	t.Helper()
	var entradas []reflect.Value
	var esperado []any
	for i := range tipo.NumIn() {
		in := tipo.In(i)
		if in == reflect.TypeFor[Sessao]() {
			entradas = append(entradas, reflect.ValueOf(sessao))
			continue
		}
		// O contexto não atravessa o fio: entra na chamada e não é conferido.
		if in == reflect.TypeFor[context.Context]() {
			entradas = append(entradas, reflect.ValueOf(context.Background()))
			continue
		}
		v := sentinela(t, in, i)
		entradas = append(entradas, v)
		esperado = append(esperado, v.Interface())
	}
	return entradas, esperado
}

func sentinela(t *testing.T, tipo reflect.Type, pos int) reflect.Value {
	t.Helper()
	if tipo == reflect.TypeFor[SubstituicaoNFSe]() {
		return reflect.ValueOf(SubstituicaoNFSe{
			NumeroNFSe: "n-1", SerieNFSe: "s-2", CodigoCancelamento: "c-3",
			MotivoCancelamento: "m-4", NumeroLote: "l-5", CodigoVerificacao: "v-6",
		})
	}
	if tipo == reflect.TypeFor[InutilizacaoNFe]() {
		return reflect.ValueOf(InutilizacaoNFe{
			CNPJCPF: "d-1", Justificativa: "j-2", Ano: 2026, Modelo: 55, Serie: 3, NumeroInicial: 4, NumeroFinal: 5,
		})
	}
	if tipo == reflect.TypeFor[DistribuicaoNFe]() {
		return reflect.ValueOf(DistribuicaoNFe{CUFAutor: 53, CNPJCPF: "d-1", UltNSU: "u-2", NSU: "n-3", Chave: "c-4"})
	}
	switch tipo.Kind() {
	case reflect.String:
		return reflect.ValueOf(fmt.Sprintf("arg-%d", pos)).Convert(tipo)
	case reflect.Int:
		return reflect.ValueOf(8100000 + pos)
	case reflect.Bool:
		return reflect.ValueOf(true)
	default:
	}
	t.Fatalf("sentinela não sabe montar %s: acrescente o caso", tipo)
	return reflect.Value{}
}

// metodosLocais é outra lista de STRINGS que precisa casar com nomes de método,
// e é ela que decide o status quando o worker cai no meio de uma chamada: 503
// para quem não transmitiu nada, 502 para quem pode ter transmitido.
//
// Um nome com typo ali não quebra nada visível: o método simplesmente deixa de
// ser reconhecido como local, e uma queda ao MONTAR o XML passa a mandar o
// cliente "consultar pela chave" de um documento que nunca saiu, e cuja chave
// ele justamente ainda não tem.
//
// O erro na outra direção (método que transmite listado como local) é o
// perigoso de verdade, e esse nenhum teste pega: é decisão humana, e está
// documentada no comentário da lista.
func TestMetodosLocais_TodosExistemNasInterfaces(t *testing.T) {
	daInterface := map[string]bool{}
	for _, tipo := range []reflect.Type{
		reflect.TypeFor[NFSeServico](),
	} {
		for m := range tipo.Methods() {
			daInterface[m.Name] = true
		}
	}
	if len(daInterface) < 20 {
		t.Fatalf("só %d métodos encontrados; a varredura quebrou", len(daInterface))
	}

	for metodo := range metodosLocais {
		if !daInterface[metodo] {
			t.Errorf("metodosLocais cita %q, que não é método de interface nenhuma: "+
				"uma queda nesse método viraria 502 e mandaria consultar um documento que nunca saiu", metodo)
		}
	}
}
