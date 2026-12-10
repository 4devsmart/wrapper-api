package acbr

import "context"

// indisponivel é uma implementação de NFSeServico (e, portanto, de Servico) que
// reporta a lib nativa indisponível. Usada pelos stubs (build sem -tags acbrlib).
type indisponivel struct{}

// indisponivel satisfaz a interface de serviço (é o stub sem -tags acbrlib,
// compilado no CI). No build cgo, a conformidade do tipo real é garantida pela
// construção em newServicos (acbr_cgo.go).
var _ NFSeServico = indisponivel{}

func (indisponivel) Backend() string                           { return "stub" }
func (indisponivel) Version(_ context.Context) (string, error) { return "", ErrUnavailable }
func (indisponivel) Emitir(context.Context, Sessao, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) MontarXML(context.Context, Sessao, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) ValidarRegras(context.Context, Sessao, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) Transmitir(context.Context, Sessao, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) Consultar(context.Context, Sessao, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) Cancelar(context.Context, Sessao, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) ObterPDF(context.Context, Sessao, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) RenderizarPDF(context.Context, Sessao, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) EnviarEvento(context.Context, Sessao, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) SubstituirNFSe(context.Context, Sessao, string, SubstituicaoNFSe) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) InformacoesProvedor(context.Context, Sessao) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) ConsultarDFe(context.Context, Sessao, string, int) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) ConsultarDPSPorChave(context.Context, Sessao, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) ConsultarPorNumero(context.Context, Sessao, string, int) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) ConsultarPorFaixa(context.Context, Sessao, string, string, int) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) ConsultarPorRps(context.Context, Sessao, string, string, string, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) ConsultarSituacao(context.Context, Sessao, string, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) ConsultarLoteRps(context.Context, Sessao, string, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) StatusServico(context.Context, Sessao) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) ConsultarXML(context.Context, Sessao, string) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) Inutilizar(context.Context, Sessao, InutilizacaoNFe) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) DistribuirDFe(context.Context, Sessao, DistribuicaoNFe) (Result, error) {
	return Result{}, ErrUnavailable
}
func (indisponivel) Close() error { return nil }
