package main

import (
	"go/ast"
	"regexp"
	"strconv"
	"strings"
)

// nomeJSON é o nome do campo no JSON, e se ele fica fora dele: a tag json
// decide, e sem tag vale o nome Go dos campos exportados.
func nomeJSON(f *ast.Field) (nome string, omitir bool) {
	if n, ok := nomeDaTag(f); ok {
		return n, n == ""
	}
	if len(f.Names) == 0 {
		return "", false // embutida: tratada por achatar
	}
	if !f.Names[0].IsExported() {
		return "", true
	}
	return f.Names[0].Name, false
}

// nomeDaTag lê o nome da tag json do campo. ok diz se a tag decide: um nome
// ("" quando é "-") ou nada, e aí vale o nome do campo.
func nomeDaTag(f *ast.Field) (nome string, ok bool) {
	if f.Tag == nil {
		return "", false
	}
	tag, err := strconv.Unquote(f.Tag.Value)
	if err != nil {
		return "", false
	}
	n, _, _ := strings.Cut(valorTag(tag, "json"), ",")
	switch n {
	case "":
		return "", false
	case "-":
		return "", true
	}
	return n, true
}

func valorTag(tag, chave string) string {
	for parte := range strings.FieldsSeq(tag) {
		if v, ok := strings.CutPrefix(parte, chave+":"); ok {
			s, err := strconv.Unquote(v)
			if err != nil {
				return strings.Trim(v, `"`)
			}
			return s
		}
	}
	return ""
}

// semNomeDoTipoGo tira o identificador que abre o comentário quando ele não é o
// nome publicado.
//
// A convenção de doc do Go manda começar pelo nome do que se documenta, e o
// gerador copiava a frase inteira: o schema NfseDocumento chegava ao contrato
// dizendo "DPSPedido é a DPS a ser gerada". O nome interno não existe do
// lado de fora, e quem lê a spec não tem como saber a que ele se refere.
//
// tipoGo vazio significa "qualquer identificador serve": é o caso dos campos,
// onde o nome Go (ExigibISS) e o publicado (exigibilidadeISS) quase nunca
// coincidem, e nenhum dos dois pertence à frase.
func semNomeDoTipoGo(doc, tipoGo, nomePublicado string) string {
	if doc == "" || tipoGo == nomePublicado {
		return doc
	}
	m := reAberturaGodoc.FindStringSubmatch(doc)
	if m == nil || (tipoGo != "" && m[1] != tipoGo) {
		return doc
	}
	resto := strings.TrimSpace(doc[len(m[0]):])
	if resto == "" {
		return doc
	}
	return strings.ToUpper(resto[:1]) + resto[1:]
}

// reAberturaGodoc casa "Nome <verbo de definição> " no início do comentário.
// Só os verbos de definição: "Emit informa o emitente" continua inteiro, porque
// ali o nome é o campo, não o tipo.
var reAberturaGodoc = regexp.MustCompile(
	`^([A-Z][A-Za-z0-9]*) (?:é|são|representa|espelha|reúne|agrega|descreve|identifica|traz|lista|marca|guarda|contém|modela|define|agrupa) `)

// descricaoCampo prefere o comentário ACIMA do campo; na falta, o da direita.
// É onde mora o conhecimento que não está no tipo.
func descricaoCampo(f *ast.Field) string {
	if d := textoDoc(f.Doc); d != "" {
		return d
	}
	return textoDoc(f.Comment)
}

func textoDoc(g *ast.CommentGroup) string {
	if g == nil {
		return ""
	}
	var partes []string
	for _, c := range g.List {
		t := strings.TrimPrefix(c.Text, "//")
		t = strings.TrimPrefix(t, "/*")
		t = strings.TrimSuffix(t, "*/")
		if t = strings.TrimSpace(t); t != "" {
			partes = append(partes, t)
		}
	}
	return strings.Join(partes, " ")
}

// yamlStr emite um escalar YAML seguro. Aspas simples com ” duplicado cobre
// dois-pontos, aspas duplas e acentos sem escapar nada.
func yamlStr(s string) string {
	s = strings.Join(strings.Fields(s), " ") // achata quebras de linha
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
