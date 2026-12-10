package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"regexp"
	"strconv"
	"strings"
)

type gerador struct {
	tipos     map[string]tipoInfo
	enums     map[string][]opcao
	glossario map[string]string
	// doPacote é o glossário próprio de cada documento (internal/<pacote>/
	// glossario.tsv), consultado antes do comum: o mesmo nome de campo pode ter
	// sentido diferente em documentos diferentes, e uma entrada nova no comum
	// mudaria em silêncio a descrição do outro.
	doPacote map[string]map[string]string
	grupos   map[string]string
	feitos   map[string]bool
	saida    map[string]string
	apelidos map[string]string
}

func (g *gerador) nome(pacote, tipo string) string {
	if a, ok := g.apelidos[chave(pacote, tipo)]; ok {
		return a
	}
	return prefixo[pacote] + tipo
}

func (g *gerador) emitir(pacote, tipo string) {
	k := chave(pacote, tipo)
	if g.feitos[k] {
		return
	}
	g.feitos[k] = true

	info, ok := g.tipos[k]
	if !ok {
		return
	}
	st, ok := info.spec.Type.(*ast.StructType)
	if !ok {
		return // alias/enum: tratado inline por tipoDe
	}

	nome := g.nome(pacote, tipo)
	doc := semNomeDoTipoGo(info.doc, tipo, nome)
	if doc == "" {
		// O glossário de grupos é indexado pelo nome do TIPO, sem o prefixo do
		// documento: o mesmo grupo em dois documentos é o mesmo conceito.
		doc = g.grupos[tipo]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "    %s:\n      type: object\n", nome)
	if doc != "" {
		fmt.Fprintf(&b, "      description: %s\n", yamlStr(doc))
	}
	fmt.Fprintf(&b, "      properties:\n")

	vazio := true
	for _, f := range st.Fields.List {
		jsonNome, omitir := nomeJSON(f)
		if omitir {
			continue
		}
		if len(f.Names) == 0 { // struct embutida: achata os campos dela
			if id, ok := f.Type.(*ast.Ident); ok {
				g.achatar(&b, pacote, id.Name)
				vazio = false
			}
			continue
		}
		vazio = false
		fmt.Fprintf(&b, "        %s:\n", jsonNome)
		g.escreverCampo(&b, pacote, jsonNome, f, "          ")
	}
	if vazio {
		// Struct sem campo publicado é MARCADOR: o que informa é a presença dele.
		// Reescreve porque "properties:" sem nada embaixo é inválido, mas mantém a
		// descrição (a versão anterior dava Reset e a perdia) e FECHA o objeto: o
		// servidor recusa campo desconhecido, então additionalProperties: true
		// prometeria o que o handler nega.
		b.Reset()
		fmt.Fprintf(&b, "    %s:\n      type: object\n", nome)
		if doc != "" {
			fmt.Fprintf(&b, "      description: %s\n", yamlStr(doc))
		}
		fmt.Fprintf(&b, "      properties: {}\n      additionalProperties: false\n")
	}
	g.saida[nome] = b.String()
}

// achatar copia as propriedades de uma struct embutida (o JSON as promove ao
// nível de cima, e a spec precisa refletir isso).
func (g *gerador) achatar(b *strings.Builder, pacote, tipo string) {
	info, ok := g.tipos[chave(pacote, tipo)]
	if !ok {
		return
	}
	st, ok := info.spec.Type.(*ast.StructType)
	if !ok {
		return
	}
	for _, f := range st.Fields.List {
		jsonNome, omitir := nomeJSON(f)
		if omitir || len(f.Names) == 0 {
			continue
		}
		fmt.Fprintf(b, "        %s:\n", jsonNome)
		g.escreverCampo(b, pacote, jsonNome, f, "          ")
	}
}

// escreverCampo emite o tipo do campo, os valores aceitos e a descrição.
//
// Quando o tipo é uma referência, embrulha em allOf: $ref com irmãos é legal em
// OpenAPI 3.1, mas parte das ferramentas (inclusive versões do Swagger UI)
// descarta o irmão, e a descrição sumiria justamente nos campos que apontam
// para outra estrutura.
func (g *gerador) escreverCampo(b *strings.Builder, pacote, jsonNome string, f *ast.Field, ind string) {
	desc := semDetalheDeImplementacao(semNomeDoTipoGo(descricaoCampo(f), "", jsonNome))
	if desc == "" {
		desc = cmp.Or(g.doPacote[pacote][jsonNome], g.glossario[jsonNome])
	}
	opcoes := g.enums[chave(pacote, valorTagCampo(f, "enum"))]
	if len(opcoes) > 0 {
		desc = strings.TrimSpace(semListaDeValores(desc) + " " + descricaoDasOpcoes(opcoes))
	}
	if fo, ok := formatos[valorTagCampo(f, "fmt")]; ok {
		desc = strings.TrimSpace(semDicaDeFormato(desc) + " " + fo.Descricao)
	}

	var tipo strings.Builder
	g.escreverTipo(&tipo, pacote, f.Type, ind+"    ")
	if ref := strings.TrimSpace(tipo.String()); strings.HasPrefix(ref, "$ref:") {
		if desc != "" {
			fmt.Fprintf(b, "%sdescription: %s\n", ind, yamlStr(desc))
		}
		fmt.Fprintf(b, "%sallOf:\n%s  - %s\n", ind, ind, ref)
		return
	}

	g.escreverTipo(b, pacote, f.Type, ind)
	if fo, ok := formatos[valorTagCampo(f, "fmt")]; ok {
		fmt.Fprintf(b, "%sformat: %s\n", ind, fo.Formato)
	}
	if len(opcoes) > 0 {
		// enum na spec faz o Swagger mostrar um seletor em vez de campo livre, e
		// permite que gerador de SDK crie o tipo. O rótulo vai na descrição
		// porque o enum do OpenAPI carrega só o valor.
		//
		// Em campo de lista quem tem os valores é o item, não o array: o enum
		// desce um nível, para dentro de items.
		indEnum, alvo := ind, semPonteiro(f.Type)
		if arr, ok := alvo.(*ast.ArrayType); ok && !ehListaDeBytes(arr) {
			indEnum, alvo = ind+"  ", arr.Elt
		}
		fmt.Fprintf(b, "%senum: [%s]\n", indEnum, valoresYAML(opcoes, ehNumerico(alvo)))
	}
	if desc != "" {
		fmt.Fprintf(b, "%sdescription: %s\n", ind, yamlStr(desc))
	}
}

// reListaDeValores casa a enumeração informal que muitos comentários trazem
// ("1=não optante, 2=MEI, 3=ME/EPP"), inclusive quando ela é o comentário todo.
var reListaDeValores = regexp.MustCompile(`\(?"?\b\d+"?\s*=\s*[^;.]*(?:,\s*"?\d+"?\s*=\s*[^;.]*)*\)?`)

// semListaDeValores tira do comentário a lista de valores escrita à mão. Com o
// enum na spec ela vira repetição, e o campo passaria a exibir a mesma
// informação duas vezes, uma delas desatualizável.
func semListaDeValores(desc string) string {
	return normalizarPontuacao(reListaDeValores.ReplaceAllString(desc, ""))
}

// reDicaDeFormato casa a dica de formato escrita à mão no comentário, como
// "(YYYY-MM-DD)" ou "; ISO".
var reDicaDeFormato = regexp.MustCompile(`\(?\b(?i:[AY]{4}-MM-DD|DD/MM/[AY]{4}|ISO ?8601|ISO|RFC ?3339)\b[^);.]*\)?`)

// semDicaDeFormato tira do comentário a dica de formato: com o campo `format` e
// a descrição canônica na spec, ela vira repetição, e repetição desatualiza.
func semDicaDeFormato(desc string) string {
	return normalizarPontuacao(reDicaDeFormato.ReplaceAllString(desc, ""))
}

// descricaoDasOpcoes rende os valores legíveis: "1 = Produção; 2 = Homologação".
func descricaoDasOpcoes(opcoes []opcao) string {
	partes := make([]string, 0, len(opcoes))
	for _, o := range opcoes {
		partes = append(partes, o.Valor+" = "+o.Rotulo)
	}
	txt := "Valores: " + strings.Join(partes, "; ")
	if strings.HasSuffix(txt, ".") {
		return txt
	}
	return txt + "."
}

func valoresYAML(opcoes []opcao, numerico bool) string {
	partes := make([]string, 0, len(opcoes))
	for _, o := range opcoes {
		if numerico {
			partes = append(partes, strings.TrimLeft(o.Valor, "0")+"")
			if strings.TrimLeft(o.Valor, "0") == "" {
				partes[len(partes)-1] = "0"
			}
			continue
		}
		partes = append(partes, `"`+o.Valor+`"`)
	}
	return strings.Join(partes, ", ")
}

// semPonteiro desembrulha *T, que na spec é o mesmo tipo (a diferença é só se
// o campo pode ser omitido).
func semPonteiro(t ast.Expr) ast.Expr {
	if p, ok := t.(*ast.StarExpr); ok {
		return semPonteiro(p.X)
	}
	return t
}

// ehListaDeBytes reconhece o []byte, que na spec vira string base64 e não array.
func ehListaDeBytes(a *ast.ArrayType) bool {
	id, ok := a.Elt.(*ast.Ident)
	return ok && id.Name == "byte"
}

// ehNumerico decide se o enum sai como número ou string na spec: precisa casar
// com o tipo do campo, senão a validação do cliente rejeita o próprio exemplo.
func ehNumerico(t ast.Expr) bool {
	if p, ok := t.(*ast.StarExpr); ok {
		return ehNumerico(p.X)
	}
	id, ok := t.(*ast.Ident)
	if !ok {
		return false
	}
	switch id.Name {
	case "int", "int8", "int16", "int32", "int64", "float32", "float64":
		return true
	}
	return false
}

// valorTagCampo lê uma tag arbitrária do campo (enum, fmt).
func valorTagCampo(f *ast.Field, chave string) string {
	if f.Tag == nil {
		return ""
	}
	tag, err := strconv.Unquote(f.Tag.Value)
	if err != nil {
		return ""
	}
	return valorTag(tag, chave)
}

func (g *gerador) escreverTipo(b *strings.Builder, pacote string, t ast.Expr, ind string) {
	switch v := t.(type) {
	case *ast.StarExpr:
		g.escreverTipo(b, pacote, v.X, ind)
	case *ast.ArrayType:
		if id, ok := v.Elt.(*ast.Ident); ok && id.Name == "byte" {
			fmt.Fprintf(b, "%stype: string\n%sformat: byte\n", ind, ind)
			return
		}
		fmt.Fprintf(b, "%stype: array\n%sitems:\n", ind, ind)
		g.escreverTipo(b, pacote, v.Elt, ind+"  ")
	case *ast.MapType:
		fmt.Fprintf(b, "%stype: object\n%sadditionalProperties: true\n", ind, ind)
	case *ast.SelectorExpr: // json.RawMessage e afins
		fmt.Fprintf(b, "%stype: object\n%sadditionalProperties: true\n", ind, ind)
	case *ast.Ident:
		switch v.Name {
		case "string":
			fmt.Fprintf(b, "%stype: string\n", ind)
		case "bool":
			fmt.Fprintf(b, "%stype: boolean\n", ind)
		case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
			fmt.Fprintf(b, "%stype: integer\n", ind)
		case "float32", "float64":
			fmt.Fprintf(b, "%stype: number\n", ind)
		default:
			if info, ok := g.tipos[chave(pacote, v.Name)]; ok {
				if _, ehStruct := info.spec.Type.(*ast.StructType); ehStruct {
					fmt.Fprintf(b, "%s$ref: \"#/components/schemas/%s\"\n", ind, g.nome(pacote, v.Name))
					g.emitir(pacote, v.Name)
					return
				}
				// tipo nomeado sobre primitivo (ex.: type Familia string)
				g.escreverTipo(b, pacote, info.spec.Type, ind)
				return
			}
			fmt.Fprintf(b, "%stype: object\n%sadditionalProperties: true\n", ind, ind)
		}
	default:
		fmt.Fprintf(b, "%stype: object\n%sadditionalProperties: true\n", ind, ind)
	}
}
