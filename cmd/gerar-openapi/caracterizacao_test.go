package main

import (
	"os"
	"strings"
	"testing"
)

// O bloco de schemas commitado em api/openapi.yaml é a saída de referência do
// gerador: este teste roda o gerador inteiro sobre o fonte e cobra o mesmo
// texto, byte a byte. Uma mudança no gerador que altere a spec falha aqui, e
// uma mudança no modelo sem `make openapi` também.
func TestGerarBloco_IgualAoCommitado(t *testing.T) {
	t.Chdir("../..")

	bloco, err := gerarBloco()
	if err != nil {
		t.Fatalf("gerarBloco: %v", err)
	}
	spec, err := os.ReadFile("api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, depois, ok := strings.Cut(string(spec), inicioBloco)
	commitado, _, ok2 := strings.Cut(depois, fimBloco)
	if !ok || !ok2 {
		t.Fatal("marcadores do bloco gerado não encontrados em api/openapi.yaml")
	}
	commitado = inicioBloco + commitado + fimBloco + "\n"

	if bloco == commitado {
		return
	}
	g, c := strings.Split(bloco, "\n"), strings.Split(commitado, "\n")
	for i := range min(len(g), len(c)) {
		if g[i] != c[i] {
			t.Fatalf("a spec gerada diverge da commitada na linha %d do bloco:\n  gerada:    %q\n  commitada: %q\n(rode make openapi se a mudança for intencional)", i+1, g[i], c[i])
		}
	}
	t.Fatalf("a spec gerada tem %d linhas e a commitada %d", len(g), len(c))
}
