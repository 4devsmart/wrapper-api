package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type tipoInfo struct {
	pacote string
	spec   *ast.TypeSpec
	doc    string
}

func chave(pacote, tipo string) string { return pacote + "." + tipo }

func carregarTipos(pacotes []string) (map[string]tipoInfo, error) {
	out := map[string]tipoInfo{}
	fset := token.NewFileSet()
	for _, p := range pacotes {
		dir := "internal/" + p
		entradas, err := os.ReadDir(dir)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", dir, err)
		}
		for _, e := range entradas {
			if e.IsDir() || !ehFonte(e.Name()) {
				continue
			}
			caminho := filepath.Join(dir, e.Name())
			arq, err := parser.ParseFile(fset, caminho, nil, parser.ParseComments)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", caminho, err)
			}
			for _, d := range arq.Decls {
				gd, ok := d.(*ast.GenDecl)
				if !ok || gd.Tok != token.TYPE {
					continue
				}
				for _, s := range gd.Specs {
					ts, ok := s.(*ast.TypeSpec)
					if !ok {
						continue
					}
					doc := semReferenciaInterna(textoDoc(ts.Doc))
					if doc == "" {
						doc = semReferenciaInterna(textoDoc(gd.Doc))
					}
					out[chave(p, ts.Name.Name)] = tipoInfo{pacote: p, spec: ts, doc: doc}
				}
			}
		}
	}
	return out, nil
}

// reEspelha casa "Tomador espelha NfseTomador.", que é referência ao tipo do
// contrato de origem.
var reEspelha = regexp.MustCompile(`(?i)\b\w+ espelha \w+\.?\s*`)

// semReferenciaInterna tira a nota de correspondência com o contrato de origem.
// Ela ajuda quem mantém o modelo e não diz nada a quem integra: saber que um
// tipo espelha outro do contrato de origem não ensina o que preencher.
func semReferenciaInterna(doc string) string {
	return semDetalheDeImplementacao(reEspelha.ReplaceAllString(doc, ""))
}

// Detalhes de COMO montamos o documento, que não pertencem ao contrato público:
// nomes de seção do arquivo intermediário ([Prestador], [Servico]), o nome da
// biblioteca e as funções nativas. O comentário no código continua com eles,
// porque ali são úteis; o que é publicado, não.
var (
	reSecaoINI  = regexp.MustCompile(`\s*\((?:seção|grupo|chaves)?\s*\[[^\]]+\](?:[^)]*)\)`)
	reSecaoSolt = regexp.MustCompile(`\s*(?:seção|grupo)\s+\[[^\]]+\][^,.;]*`)
	reColchete  = regexp.MustCompile(`\[[A-Za-z][A-Za-z0-9_]*\]`)
	reNativa    = regexp.MustCompile(`\b(?:NFSE|NFE)_[A-Za-z]+\b`)
	reACBrAPI   = regexp.MustCompile(`(?i)\s*\(?\b(?:espelha o |contrato )?ACBr\.API\b[^),.;]*\)?`)
	reACBrLib   = regexp.MustCompile(`(?i)\bACBrLib[A-Za-z]*\b|\bACBrNFSeX\b`)
	reACBr      = regexp.MustCompile(`(?i)\bo ACBr\b|\ba ACBr\b|\bACBr\b`)
	reINI       = regexp.MustCompile(`(?i)\bdo INI\b|\bno INI\b|\bo INI\b|\bINI\b`)
	reEspacos   = regexp.MustCompile(`\s{2,}`)

	// reInterno decide se um aparte é sobre a implementação. É a lista de tudo
	// que o público não deve ver: o nome do contrato de origem, o da biblioteca,
	// as funções nativas, o arquivo-fonte dela e as seções do INI.
	reInterno = regexp.MustCompile(`(?i)\bACBr|\bNuvem Fiscal\b|\.pas\b|\bespelha\b|\bseção \[|\[[A-Za-z][A-Za-z0-9_]*\]|\b(?:NFSE|NFE)_[A-Za-z]+`)

	// reFontePascal casa a citação de arquivo-fonte da biblioteca
	// ("ACBrNFSeX.LerIni.pas:3309"): é rastro de investigação, útil no código e ruído
	// no contrato.
	reFontePascal = regexp.MustCompile(`(?i)\s*\b[\w.]+\.pas(?::\d+)?\b`)

	// reProdutoOrigem tira o nome do produto privado de onde este serviço foi
	// portado, junto com a oração que o carrega.
	reProdutoOrigem = regexp.MustCompile(`(?i),?\s*(?:no |em )?(?:contrato|estilo|padrão) d[ao] Nuvem Fiscal\b[^.;]*|\s*\bNuvem Fiscal\b`)

	reParenOrfao = regexp.MustCompile(`\s*\([^).;]*(?:[.;]|$)`)
)

func semDetalheDeImplementacao(doc string) string {
	// Primeiro os APARTES: "(espelha o X do ACBr.API)", "(gReeRepRes, seção
	// [DocumentosNNNN])". Recortar por dentro deles é o que deixava parêntese
	// aberto e frase truncada no meio ("...do. Códigos/motivos variam").
	// Removido como unidade, o resto da frase fica inteiro.
	doc = removerApartesInternos(doc)

	doc = reSecaoINI.ReplaceAllString(doc, "")
	doc = reSecaoSolt.ReplaceAllString(doc, "")
	doc = reNativa.ReplaceAllString(doc, "a biblioteca fiscal")
	doc = reFontePascal.ReplaceAllString(doc, "")
	doc = reACBrAPI.ReplaceAllString(doc, "")
	doc = reProdutoOrigem.ReplaceAllString(doc, "")
	doc = reACBrLib.ReplaceAllString(doc, "a biblioteca fiscal")
	doc = reACBr.ReplaceAllString(doc, "a biblioteca fiscal")
	doc = reINI.ReplaceAllString(doc, "o documento")
	doc = reColchete.ReplaceAllString(doc, "")
	return normalizarPontuacao(doc)
}

// removerApartesInternos apaga cada parêntese cujo conteúdo é sobre COMO o
// serviço é feito: nome do contrato de origem, da biblioteca, de função nativa,
// de arquivo-fonte, de seção do arquivo intermediário.
//
// Funciona por varredura, não por expressão: parênteses aninhados quebram
// regex, e um aparte cortado pela metade é pior que um aparte inteiro.
func removerApartesInternos(doc string) string {
	var out strings.Builder
	for i := 0; i < len(doc); i++ {
		if doc[i] != '(' {
			out.WriteByte(doc[i])
			continue
		}
		fim, nivel := -1, 0
		for j := i; j < len(doc); j++ {
			switch doc[j] {
			case '(':
				nivel++
			case ')':
				if nivel--; nivel == 0 {
					fim = j
				}
			}
			if fim >= 0 {
				break
			}
		}
		if fim < 0 { // parêntese sem fecho: deixa como está e segue
			out.WriteByte(doc[i])
			continue
		}
		if reInterno.MatchString(doc[i+1 : fim]) {
			// come o espaço que ficaria sobrando antes do aparte
			atual := out.String()
			out.Reset()
			out.WriteString(strings.TrimRight(atual, " "))
			i = fim
			continue
		}
		out.WriteString(doc[i : fim+1])
		i = fim
	}
	return out.String()
}

// palavrasDeLigacao são as que a troca de nome costuma duplicar: o comentário
// dizia "a ACBrLib resolve", a troca põe "a biblioteca fiscal" no lugar do nome
// e sobra "a a biblioteca fiscal".
var palavrasDeLigacao = map[string]bool{
	"a": true, "o": true, "as": true, "os": true, "de": true, "da": true,
	"do": true, "em": true, "na": true, "no": true, "que": true,
}

// semPalavraRepetida remove a segunda ocorrência de uma palavra de ligação
// repetida em sequência. Em Go não dá para fazer isso com uma expressão: a RE2
// não tem retrovisor, e é por isso que a checagem mora aqui.
func semPalavraRepetida(doc string) string {
	campos := strings.Fields(doc)
	out := campos[:0]
	for i, p := range campos {
		if i > 0 && strings.EqualFold(p, campos[i-1]) && palavrasDeLigacao[strings.ToLower(p)] {
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, " ")
}

// normalizarPontuacao junta o que sobrou depois dos recortes. Sem ela o texto
// publicado sai com " .", ",.", "(", ou artigo repetido, e a descrição é o
// produto: um campo mal descrito custa uma integração.
func normalizarPontuacao(doc string) string {
	doc = semPalavraRepetida(doc)
	// Protege as reticências: a troca de ".." por "." transformaria "..." em
	// ".." e o texto sairia com pontuação estranha.
	doc = strings.ReplaceAll(doc, "...", "\x00")
	// O Replacer varre UMA vez: " ." vira "." e o ".." que nasce daí não é
	// revisto. Repetir até estabilizar é o que fecha os casos encadeados
	// (". ." -> ".." -> "."), com teto para não girar à toa.
	junta := strings.NewReplacer(
		" ,", ",", " .", ".", " :", ":", " ;", ";",
		",.", ".", ":.", ".", ";.", ".", "/.", ".", "..", ".",
		"()", "", "( )", "", "(,", "(", "(.", "",
	)
	for range 5 {
		antes := doc
		if doc = junta.Replace(doc); doc == antes {
			break
		}
	}
	doc = reEspacos.ReplaceAllString(doc, " ")
	// Sobrou parêntese sem par: apaga da abertura até o fim da frase, que é o
	// único corte que não deixa texto sem sentido.
	if strings.Count(doc, "(") != strings.Count(doc, ")") {
		doc = reParenOrfao.ReplaceAllString(doc, "")
	}
	doc = strings.TrimSpace(reEspacos.ReplaceAllString(doc, " "))
	doc = strings.ReplaceAll(doc, "\x00", "...")
	doc = strings.TrimSpace(strings.Trim(doc, ",;:-("))
	if doc != "" && !strings.ContainsAny(doc[len(doc)-1:], ".!?") {
		doc += "."
	}
	return doc
}

// ehFonte aceita o .go que não é teste. Substitui o filtro os.FileInfo que o
// parser.ParseDir recebia: ele saiu no Go 1.25 porque associava arquivo a
// pacote sem olhar build tag, e aqui o diretório é lido à mão.
func ehFonte(nome string) bool {
	return strings.HasSuffix(nome, ".go") && !strings.HasSuffix(nome, "_test.go")
}

// opcao é um valor aceito por um campo, com o rótulo do layout fiscal.
type opcao struct{ Valor, Rotulo string }

// carregarEnums lê os internal/<pacote>/enums.tsv. Os valores vêm das tabelas de
// conversão da ACBrLib (é o que a lib aceita de fato) e os rótulos, do layout do
// documento. Ficam em TSV, e não em Go, porque são DADO: assim o gerador os lê
// direto e não há uma cópia em código para divergir da tabela.
func carregarEnums(pacotes []string) (map[string][]opcao, error) {
	out := map[string][]opcao{}
	for _, p := range pacotes {
		b, err := os.ReadFile("internal/" + p + "/enums.tsv")
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for l := range strings.SplitSeq(string(b), "\n") {
			l = strings.TrimRight(l, "\r")
			if l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			c := strings.Split(l, "\t")
			if len(c) < 3 {
				return nil, fmt.Errorf("internal/%s/enums.tsv: linha inválida: %q", p, l)
			}
			k := chave(p, c[0])
			out[k] = append(out[k], opcao{Valor: c[1], Rotulo: c[2]})
		}
	}
	return out, nil
}

// carregarGlossario lê internal/fiscal/glossario.tsv: a descrição padrão dos
// nomes de campo do layout fiscal.
//
// Existe porque os mesmos nomes se repetem em vários grupos (CNPJ, xNome,
// cMun, vBC aparecem dezenas de vezes) e comentá-los um a um seria copiar a
// mesma frase em dezenas de lugares, para desatualizar em alguns deles. Um
// comentário no modelo sempre vence o glossário: ele é específico do contexto.
func carregarGlossario(arquivo string) (map[string]string, error) {
	out := map[string]string{}
	b, err := os.ReadFile(arquivo)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for l := range strings.SplitSeq(string(b), "\n") {
		l = strings.TrimRight(l, "\r")
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		c := strings.SplitN(l, "\t", 2)
		if len(c) != 2 {
			return nil, fmt.Errorf("%s: linha inválida: %q", arquivo, l)
		}
		out[c[0]] = c[1]
	}
	return out, nil
}

// formatos descreve o que a API espera em campos de data e hora. É o detalhe que
// mais custa tempo numa integração, e não está no tipo: "string" não diz nada.
var formatos = map[string]struct{ Formato, Descricao string }{
	"data": {"date", "Data no formato AAAA-MM-DD. Também aceita DD/MM/AAAA e " +
		"RFC 3339, caso em que a hora é descartada."},
	"data-hora": {"date-time", "Data e hora. COM offset (2026-08-23T14:05:00-03:00) " +
		"a entrada é um instante e é convertida para o fuso do documento; SEM offset " +
		"(2026-08-23T14:05:00) é lida como relógio de parede do emitente e não sofre " +
		"conversão. Vazio usa o momento da chamada."},
}
