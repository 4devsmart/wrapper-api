// Command gerar-openapi extrai os schemas do corpo dos documentos fiscais a
// partir dos MODELOS Go e os injeta em api/openapi.yaml.
//
// Por que gerar em vez de escrever à mão: são ~270 structs. Uma spec escrita à
// mão vira uma segunda fonte da verdade, e a segunda fonte diverge da primeira
// no primeiro campo que alguém adicionar. Gerando, o contrato publicado é o
// contrato compilado, e `make openapi-check` no CI reprova a divergência.
//
// Usa go/ast (stdlib) em vez de reflexão porque só o código-fonte tem os
// COMENTÁRIOS, e é neles que está o conhecimento caro: "money com vírgula",
// "CodigoPais=1058 é obrigatório", "default 1 = erro na emissão".
package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// raiz é um tipo exposto no contrato HTTP e o nome que ele terá na spec.
type raiz struct {
	Pacote, Tipo, Nome string
}

// raizes são os tipos que aparecem no corpo de alguma rota. Ao expor um pedido
// novo, acrescente-o aqui: senão ele fica fora da documentação.
var raizes = []raiz{
	{"nfse", "DPSPedido", "NfseDocumento"},
	{"nfse", "CancelamentoPedido", "NfseEventoCancelamento"},
	{"nfse", "SubstituicaoPedido", "NfseEventoSubstituicao"},
	{"nfe", "PedidoEmissao", "NfeDocumento"},
}

// prefixo do pacote no nome do schema: o mesmo nome de tipo em dois pacotes
// são estruturas DIFERENTES, e achatá-las num nome só produziria uma spec errada.
var prefixo = map[string]string{
	"nfse": "Nfse",
	"nfe":  "Nfe",
}

const (
	inicioBloco = "    # >>> INÍCIO DOS SCHEMAS GERADOS, não edite à mão (make openapi)"
	fimBloco    = "    # <<< FIM DOS SCHEMAS GERADOS"
)

func main() {
	if err := executar(); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func executar() error {
	bloco, err := gerarBloco()
	if err != nil {
		return err
	}
	return substituirBloco("api/openapi.yaml", bloco)
}

// gerarBloco monta o bloco de schemas a partir do fonte, lido a partir da raiz
// do repositório.
func gerarBloco() (string, error) {
	pacotes := []string{"nfse", "nfe"}
	tipos, err := carregarTipos(pacotes)
	if err != nil {
		return "", err
	}
	enums, err := carregarEnums(pacotes)
	if err != nil {
		return "", err
	}
	glossario, err := carregarGlossario("internal/fiscal/glossario.tsv")
	if err != nil {
		return "", err
	}
	grupos, err := carregarGlossario("internal/fiscal/glossario-grupos.tsv")
	if err != nil {
		return "", err
	}

	doPacote := map[string]map[string]string{}
	for _, p := range pacotes {
		if doPacote[p], err = carregarGlossario("internal/" + p + "/glossario.tsv"); err != nil {
			return "", err
		}
	}

	g := &gerador{
		tipos: tipos, enums: enums, glossario: glossario, doPacote: doPacote, grupos: grupos,
		feitos: map[string]bool{}, saida: map[string]string{}, apelidos: map[string]string{},
	}
	for _, r := range raizes {
		if _, ok := tipos[chave(r.Pacote, r.Tipo)]; !ok {
			return "", fmt.Errorf("raiz %s.%s não encontrada", r.Pacote, r.Tipo)
		}
		g.apelidos[chave(r.Pacote, r.Tipo)] = r.Nome
	}
	for _, r := range raizes {
		g.emitir(r.Pacote, r.Tipo)
	}

	nomes := make([]string, 0, len(g.saida))
	for n := range g.saida {
		nomes = append(nomes, n)
	}
	sort.Strings(nomes)

	var b strings.Builder
	b.WriteString(inicioBloco + "\n")
	for _, n := range nomes {
		b.WriteString(g.saida[n])
	}
	b.WriteString(fimBloco + "\n")

	return b.String(), nil
}

// --- escrita ----------------------------------------------------------------

func substituirBloco(arquivo, bloco string) error {
	b, err := os.ReadFile(arquivo)
	if err != nil {
		return err
	}
	texto := string(b)
	before, _, ok := strings.Cut(texto, inicioBloco)
	j := strings.Index(texto, fimBloco)
	if !ok || j < 0 {
		return fmt.Errorf("marcadores do bloco gerado não encontrados em %s", arquivo)
	}
	novo := before + bloco + texto[j+len(fimBloco)+1:]
	if novo == texto {
		fmt.Println("openapi.yaml já está atualizado")
		return nil
	}
	fmt.Printf("openapi.yaml atualizado (%d bytes de schemas)\n", len(bloco))
	return os.WriteFile(arquivo, []byte(novo), 0o644)
}
