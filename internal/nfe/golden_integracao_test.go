//go:build integracao

package nfe

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var atualizarGolden = flag.Bool("atualizar-golden", false, "regrava testdata/golden_xml")

// TestGoldenXML gera cada pedido de testdata/pedidos contra a biblioteca real
// e compara com testdata/golden_xml. Os testes de unidade só enxergam o INI; é
// aqui que se vê o XML que a lib monta com ele. Precisa de uma API com worker:
//
//	WRAPPER_API_URL=http://127.0.0.1:8080 WRAPPER_API_TOKEN=... make test-integracao-nfe
//
// Cobra também que as regras de negócio da lib aprovem o pedido: uma fixture
// que a SEFAZ rejeitaria não prova nada sobre o XML. A IE do emitente é
// trocada por uma válida em SP e o dhEmi pelo momento da chamada, e os dois
// campos que dependem do relógio (dhEmi e a chave, que leva AAMM) saem
// normalizados do golden. Mudança esperada: `make golden-nfe` e revise o diff.
func TestGoldenXML(t *testing.T) {
	base := strings.TrimRight(os.Getenv("WRAPPER_API_URL"), "/")
	if base == "" {
		t.Skip("WRAPPER_API_URL não definido")
	}
	token := os.Getenv("WRAPPER_API_TOKEN")
	arqs, err := filepath.Glob("testdata/pedidos/*.json")
	if err != nil || len(arqs) == 0 {
		t.Fatalf("nenhuma fixture: %v", err)
	}
	for _, a := range arqs {
		nome := strings.TrimSuffix(filepath.Base(a), ".json")
		t.Run(nome, func(t *testing.T) {
			p := carregar(t, filepath.Base(a))
			p.InfNFe.Emit.IE = "110042490114"
			p.InfNFe.Ide.CNF = 48271936 // sem sequência: a SEFAZ recusa 12345678 (897)
			p.InfNFe.Ide.VerProc = "golden"
			p.InfNFe.Ide.DhEmi = time.Now().Add(-time.Minute).Format(time.RFC3339)
			r := gerar(t, base, token, p)
			if !r.Validacao.OK {
				t.Errorf("a lib reprovou a fixture: %v", r.Validacao.Mensagens)
			}
			xml, err := base64.StdEncoding.DecodeString(r.XMLBase64)
			if err != nil {
				t.Fatal(err)
			}
			conferirGolden(t, filepath.Join("golden_xml", nome+".xml"), normalizar(string(xml)))
		})
	}
}

func gerar(t *testing.T, base, token string, p PedidoEmissao) RespostaXML {
	t.Helper()
	corpo, _ := json.Marshal(p)
	req, _ := http.NewRequest(http.MethodPost, base+"/v1/nfe/xml", bytes.NewReader(corpo))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("HTTP %d: %s", resp.StatusCode, b)
	}
	var r RespostaXML
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

var (
	reDhEmi = regexp.MustCompile(`<dhEmi>[^<]*</dhEmi>`)
	reID    = regexp.MustCompile(`Id="NFe\d{44}"`)
	reCDV   = regexp.MustCompile(`<cDV>\d</cDV>`)
)

// normalizar troca o que depende do relógio e quebra o XML em uma tag por
// linha, para o diff do golden apontar o campo e não "linha 1".
func normalizar(xml string) string {
	xml = reDhEmi.ReplaceAllString(xml, "<dhEmi>DHEMI</dhEmi>")
	xml = reID.ReplaceAllString(xml, `Id="NFeCHAVE"`)
	xml = reCDV.ReplaceAllString(xml, "<cDV>D</cDV>")
	return strings.ReplaceAll(xml, "><", ">\n<") + "\n"
}

func conferirGolden(t *testing.T, nome, obtido string) {
	t.Helper()
	caminho := filepath.Join("testdata", nome)
	if *atualizarGolden {
		if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(caminho, []byte(obtido), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(caminho)
	if err != nil {
		t.Fatalf("sem golden (rode make golden-nfe): %v", err)
	}
	if string(b) == obtido {
		return
	}
	quero, veio := strings.Split(string(b), "\n"), strings.Split(obtido, "\n")
	for i := 0; i < len(quero) && i < len(veio); i++ {
		if quero[i] != veio[i] {
			t.Fatalf("%s difere na linha %d:\n quero: %s\n  veio: %s", nome, i+1, quero[i], veio[i])
		}
	}
	t.Fatalf("%s difere no tamanho: %d linhas, quero %d", nome, len(veio), len(quero))
}
