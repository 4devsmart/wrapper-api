# wrapper-api

Gera o XML do documento fiscal a partir do seu JSON, assina, transmite à SEFAZ
ou à prefeitura, e devolve o documento **protocolado**. Atende a NFS-e e a NF-e
modelo 55. Na NF-e: gerar, transmitir, consultar, cancelar, carta de correção,
inutilizar numeração, DANFE, manifestação do destinatário, distribuição DF-e e
o status da SEFAZ (veja
[LIMITACOES](docs/LIMITACOES.md#nf-e-modelo-55)).

**Nada é guardado no servidor.** Nem o XML, nem o certificado.

O que mudou em cada versão, e o que fazer antes de atualizar, está no
[CHANGELOG](CHANGELOG.md).

> **English.** Stateless JSON REST API (Go) wrapping the native ACBrLib for
> Brazilian fiscal documents. It generates, signs and transmits the XML, and
> returns the authorized document. It stores nothing: your application owns the
> data. Domain code and comments are in Portuguese, because the domain is
> Brazil-specific and the terms have no useful translation.

## O que fazemos, e o que não fazemos

| Fazemos | Não fazemos |
|---|---|
| traduzir o seu JSON em XML fiscal e assinar | **decidir o que preencher.** CFOP, CST, alíquota, natureza da operação e valores são seus |
| transmitir ao fisco e devolver o retorno protocolado, autorizado ou rejeitado com o motivo | **controlar numeração e série**, ou impedir duplicidade |
| enviar os eventos: cancelamento e substituição | **guardar o XML.** Nem o autorizado. Não há histórico, listagem nem segunda via |
| gerar o DANFSE, pelo XML ou pela chave | **guardar o certificado.** Ele chega no corpo da requisição e morre com ela |
| | fila, retry, agendamento, tela de cadastro ou relatório |

**A responsabilidade pelo conteúdo fiscal é de quem emite.** Validamos o que a
biblioteca fiscal valida, que são as regras de negócio e o schema, e
transmitimos o que você mandou. Se o CFOP está errado, o documento é autorizado
errado.

## Como ele roda

**Como serviço Docker, dentro da sua stack.** São dois containers que você
acrescenta ao `docker-compose.yml` da sua aplicação: a API e o worker que
carrega a biblioteca fiscal.

```yaml
services:
  minha-app:            # a sua aplicação
    environment:
      FISCAL_URL: http://fiscal-api:8080     # chamada interna, sem sair da rede

  fiscal-api:
    image: ghcr.io/4devsmart/wrapper-api/api:v1
    stop_grace_period: 120s    # ver "Tempo de parada", em Subindo
    environment:
      API_TOKEN: ${FISCAL_API_TOKEN}
      ACBR_WORKERS: /run/wrapper/fiscal.sock
    volumes: [fiscal-run:/run/wrapper]

  fiscal-worker:
    image: ghcr.io/4devsmart/wrapper-api/api:v1
    command: ["worker"]
    stop_grace_period: 120s
    volumes: [fiscal-run:/run/wrapper]

volumes: { fiscal-run: }
```

Repare que **`fiscal-api` não publica porta**. A sua aplicação alcança o serviço
pelo nome do container, na rede interna do Docker. Publicar a porta é opcional e
serve só para você abrir o `/docs` durante o desenvolvimento.

Não há interface para pessoa: nem tela, nem login, nem cadastro. Quem chama é o
seu código.

### Quem é responsável pelo quê

```
  sua aplicação  ────▶  wrapper-api  ────▶  prefeitura / ADN / SEFAZ
                HTTP                  HTTPS
                interno               com o certificado que você enviou

  sua aplicação guarda:          wrapper-api guarda:
    o XML protocolado              nada
    o protocolo e a chave
    a numeração e a série
    o certificado A1
```

O seu sistema decide o conteúdo do documento, controla a numeração, guarda o XML
protocolado e trata os erros. Este serviço recebe o JSON, devolve o XML, e
transmite quando você mandar.

## Por que foi desenhado assim

**O estado fiscal já vive no seu sistema.** Guardá-lo aqui também criaria duas
fontes da verdade, que divergem no primeiro erro de rede. A sua é a que vale.
Sem banco, não há o que sincronizar, migrar ou reconciliar.

**Certificado de terceiro em repouso é um risco que ninguém quer.** Sem
persistência, um comprometimento deste servidor não vaza certificado nenhum,
porque não há o que vazar. O A1 chega na chamada que transmite, é usado em
memória e some com ela.

**Gerar e transmitir são chamadas separadas** para que o documento e a chave
estejam nas suas mãos antes de qualquer byte sair. É isso que torna recuperável
uma transmissão cuja resposta se perdeu: você consulta pelo identificador em vez
de reenviar e duplicar. Sem essa separação, um timeout viraria documento fantasma,
autorizado no fisco e desconhecido para você.

### A biblioteca fiscal roda em outro processo

Quem fala com a SEFAZ é a **ACBrLib**, uma biblioteca nativa. Ela pode falhar de
um jeito que não dá para tratar em Go: um SIGSEGV, que é o sistema operacional
matando o processo. Não existe `recover` para isso. Se ela rodasse dentro da
API, uma falha dessas derrubaria o servidor inteiro e todas as requisições em
andamento junto.

Por isso ela roda num processo separado, o `fiscal-worker`. A API não carrega a
biblioteca: conversa com o worker por um socket unix. Quando a biblioteca falha:

1. o worker morre, e leva junto **apenas a requisição que estava atendendo**;
2. o Docker reinicia o worker em segundos;
3. a API continua de pé e responde `503` enquanto isso;
4. a requisição afetada recebe erro tipado, não uma conexão cortada.

Você configura quantas requisições um crash pode levar junto: é o número de
workers vezes `ACBR_WORKER_SLOTS`, que por padrão é 1 × 1. Mais slots dão mais
vazão e aumentam o estrago de uma falha, na mesma proporção.

O mesmo raciocínio vale para o PDF. A geração da representação gráfica é o que
mais falha na biblioteca, então ela fica **fora** do caminho da transmissão: o
documento é transmitido primeiro, e o PDF é gerado depois, numa chamada
separada. Assim o pior caso é você não conseguir o PDF, e não um documento
autorizado no fisco que você nunca soube que existiu.

### A biblioteca acompanha as notas técnicas

A ACBrLib é mantida em cima das **notas técnicas** publicadas pelo fisco, e
segue o ciclo de atualização de layout da NFS-e e da NF-e. Quando uma nota
técnica muda um campo, uma regra de validação ou uma URL de webservice, a
mudança chega pela biblioteca.

O que isso exige de você: **manter a versão em dia**. Atualizar a biblioteca é
subir a revisão pinada, regenerar os artefatos e publicar uma imagem nova.
Prazos de nota técnica são obrigatórios, e uma versão atrasada é rejeição na
data de virada. Ver [docs/ACBRLIB.md](docs/ACBRLIB.md).

Na NFS-e há um detalhe a mais: cada município escolhe o seu provedor, e a tabela
que mapeia município para provedor muda com frequência, porque municípios vão
migrando para o Padrão Nacional. Essa tabela também vem da biblioteca, e
`GET /v1/nfse/municipios/{codigo}` diz o que a sua versão conhece.

## Subindo

> [!IMPORTANT]
> **Tempo de parada: defina 120s na API e no worker.** Uma transmissão pode levar
> até 90s, e o `docker stop` mata o container em 10s. Sem um prazo maior, um deploy
> no meio de uma emissão corta a transmissão: a nota pode sair sem que a sua
> aplicação receba a resposta. A imagem não tem como definir isso: o prazo é de
> quem inicia o container, e vale com log ligado ou não.
>
> | Como você sobe | O que definir |
> |---|---|
> | `docker-compose.yml` deste repositório | Nada: já vem definido |
> | Compose próprio | `stop_grace_period: 120s` |
> | `docker run` | `--stop-timeout 120` |
> | Kubernetes | `terminationGracePeriodSeconds: 120` |
>
> Se aumentar `ACBR_WORKER_TIMEOUT_SECONDS`, suba este prazo junto.

```bash
git clone https://github.com/4devsmart/wrapper-api && cd wrapper-api
cp .env.example .env            # defina API_TOKEN
make acbr-libs-baixar           # libs nativas (~56 MB, fora do clone)
docker compose up -d
curl localhost:8080/healthz
```

Abra **`http://localhost:8080/docs`**. É o Swagger UI, servido do próprio
binário, com todos os campos de todos os documentos.

Para embutir na stack de outro projeto, veja [Como ele roda](#como-ele-roda).
A imagem é pública: não há `docker login`.

### Sem clonar nada, só com `docker run`

O jeito mais curto de ver o serviço de pé. Não precisa do repositório nem do
`make acbr-libs-baixar`: as libs nativas já estão dentro da imagem.

São **dois containers**, e não um: a biblioteca fiscal é nativa e pode receber
SIGSEGV, então ela roda isolada no worker. Quando ela morre, leva só a
requisição que atendia. O worker não publica porta, quem escuta é a API.

```bash
docker network create wrapper
docker volume create wrapper-run

docker run -d --name wrapper-worker --network wrapper --stop-timeout 120 \
  -v wrapper-run:/run/wrapper \
  ghcr.io/4devsmart/wrapper-api/api:latest worker

docker run -d --name wrapper-api --network wrapper --stop-timeout 120 -p 8080:8080 \
  -e API_TOKEN=troque-este-token \
  -e ACBR_WORKERS=/run/wrapper/fiscal.sock \
  -v wrapper-run:/run/wrapper \
  ghcr.io/4devsmart/wrapper-api/api:latest

curl localhost:8080/readyz     # espere o {"status":"ok"}
```

O `/run/wrapper` é um volume **nomeado** nos dois containers, e é por ele que o
socket RPC aparece para a API. Não troque por um diretório do host: ele nasce do
root, a imagem roda como usuário sem privilégio, e o worker fica sem permissão
para criar o socket. A API sobe, responde `/healthz`, e devolve 503 no
`/readyz` para sempre.

Espere pelo **`/readyz`**, não pelo `/healthz`: o segundo responde assim que a
porta abre e não diz nada sobre a biblioteca ter carregado.

Para desfazer:

```bash
docker rm -f wrapper-api wrapper-worker
docker network rm wrapper && docker volume rm wrapper-run
```

Configuração é **só por variável de ambiente**, e o `.env.example` lista todas:
um teste recusa a lista incompleta, dos dois lados. Na prática você define
`API_TOKEN` e `MODO`; o resto tem default de imagem.

---

## Gerar e transmitir

**1. Gerar.** Devolve a DPS e o `id_dps`. Sem certificado, sem rede.

```bash
curl -X POST localhost:8080/v1/nfse/xml \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d @dps.json
```
```json
{
  "id_dps": "DPS530010821234567800019900001000000000000001",
  "xml_b64": "PD94bWwgdmVyc2lvbj0iMS4wIj8+...",
  "assinado": false,
  "layout": "padrao_nacional",
  "validacao": { "ok": true, "suportada": false }
}
```

**2. Transmitir.** O certificado entra aqui, e só aqui.

```bash
curl -X POST localhost:8080/v1/nfse/transmissao \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"xml_b64":"PD94bWw...","municipio":"5300108","emitente":{"cnpj":"..."},
       "certificado":{"pfx_b64":"MIIK...","senha":"..."}}'
```
```json
{
  "numero": "1", "chave": "5300108...", "protocolo": "...",
  "status": "autorizado",
  "xml_b64": "PD94bWw..."
}
```

**Guarde o XML autorizado.** Este serviço não guarda nada; o DANFSE pode ser
recuperado pela chave, o XML não.

### Quando a resposta se perde

`502 desfecho_indeterminado` significa que o documento **pode** ter sido
autorizado. Não repita: consulte pelo `id_dps` que você guardou ao gerar.

```bash
curl -X POST localhost:8080/v1/nfse/consulta-dps \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"chave":"DPS5300108...","municipio":"5300108","certificado":{...}}'
```

### NF-e

O mesmo fluxo, sem município: a UF do emitente escolhe a SEFAZ. A geração
devolve a **chave** junto com o XML, e a recuperação é a consulta com o XML que
você guardou, que na nota autorizada devolve o nfeProc.

```bash
curl -X POST localhost:8080/v1/nfe/xml -d @nfe.json ...          # chave + xml_b64
curl -X POST localhost:8080/v1/nfe/transmissao \
  -d '{"xml_b64":"PD94bWw...","certificado":{...}}' ...            # nfeProc
curl -X POST localhost:8080/v1/nfe/consulta \
  -d '{"xml_b64":"PD94bWw...","certificado":{...}}' ...            # recuperação
```

Autorizada é 200 com o nfeProc; denegada é 422 e também traz o nfeProc (o número
foi consumido e o documento se guarda); rejeitada é 422 com `cstat` e `motivo`.

---

## Rotas

`GET /v1/capacidades` lista o que a build atende. Resumo:

| Módulo | Rotas (sob `/v1`) |
|---|---|
| `nfse` | `xml` · `transmissao` · `eventos/{2 tipos}` · `consulta` · `consulta-dps` · `consultas/{5 tipos}` · `distribuicao` · `pdf` · `municipios/{codigo}` |
| `nfe` | `xml` · `transmissao` · `consulta` · `status` · `eventos/{3 tipos}` · `inutilizacao` · `distribuicao` · `pdf` |

Eventos da NFS-e: `cancelamento`, `substituicao`. Da NF-e: `cancelamento`,
`carta-correcao`, `manifestacao`.

**Quase tudo é POST**, inclusive consultas: toda operação que fala com o fisco
carrega o certificado no corpo, e certificado não vai em query string.

Sem autenticação: `/healthz`, `/readyz`, `/docs`, `/openapi.yaml`.

### Limite por endereço

`API_RATE_PER_MIN` (default 240) limita as requisições por minuto **por
endereço do chamador**, e vale **antes** do Bearer: sem isso, adivinhar o token
sairia ao ritmo da rede. Estourar devolve `429` com `Retry-After`. As sondas
`/healthz` e `/readyz` não gastam ficha. `0` desliga, o que é razoável atrás de
um gateway que já limita.

Por padrão o endereço é o da **conexão**. `TRUST_PROXY_HEADERS=true` manda ler
`X-Forwarded-For`, e só ligue isso se houver mesmo um proxy na frente
reescrevendo o cabeçalho: dentro do Docker o peer é o gateway da bridge, então
sem proxy de verdade todo chamador pareceria interno e um valor forjado furaria
o limite. Da cadeia vale a entrada mais à direita que seja externa, não a
primeira. Desligado, quem vem por um proxy divide um balde só.

---

## Erros

Formato único em toda rota:

```json
{ "erro": { "codigo": "...", "mensagem": "...", "detalhes": {} } }
```

Trate por `codigo`, nunca pela mensagem:

| Código | HTTP | Significado | Pode repetir? |
|---|---|---|---|
| `json_invalido` | 400 | corpo malformado, ou **campo com nome desconhecido** | corrija |
| `campo_obrigatorio` | 400 | falta um campo do envelope | corrija |
| `certificado_invalido` | 400 | `pfx_b64`/`senha` ausente ou ilegível | corrija |
| `regras_de_negocio` | 422 | a lib reprovou; nada foi transmitido | corrija |
| `provedor_nao_suportado` | 422 | município sem provedor de NFS-e conhecido | não |
| `operacao_nao_suportada` | 422 | o provedor não implementa esta operação | não |
| `layout_divergente` | 500 | o XML gerado não é do layout do município; nada foi devolvido | não. reporte |
| `limite_de_requisicoes` | 429 | passou de `API_RATE_PER_MIN`; veja `Retry-After` | sim, depois |
| `desfecho_indeterminado` | 502 | **pode ter sido transmitido** | **não.** consulte |
| `lib_indisponivel` | 503 | a chamada **não** saiu | sim |
| `falha_na_lib` | 502 | erro conhecido da lib | avalie |
| `pedido_invalido` | 400 | NF-e: escolhas que o leiaute não admite; `detalhes.problemas` lista todas | corrija |
| `chave_invalida` | 400 | NF-e: chave sem 44 dígitos ou com DV errado | corrija |
| `modelo_nao_suportado` | 422 | NF-e: a chave não é de modelo 55 | não |
| `schema_invalido` | 422 | NF-e: a nota assinada não passou no XSD; nada foi enviado | corrija |

Rejeição do fisco não é erro de protocolo: volta `422` com o corpo completo
(`status`, `cstat`, `motivo`, `erros[]`).

**Campo com nome errado é `400`, não é ignorado.** É deliberado: campo ignorado
em silêncio vira documento transmitido com dado faltando, e isso só aparece
depois de o fisco autorizar.

---

## Log por operação

Além da linha `http`, cada chamada à NFS-e gera uma linha `nfse` em JSON, com por
onde ela saiu e como terminou:

```json
{"msg":"nfse","operacao":"transmissao","http":422,"ms":812,"municipio":"5300108",
 "sessao":"3304557","provedor":"PadraoNacional","layout":"padrao_nacional",
 "motivo":"vigencia","ambiente":"producao","desfecho":"rejeitado","rejeicoes":["E0314"]}
```

- `municipio` é o do documento; `sessao` e `provedor` são o caminho efetivo.
- `motivo` diz por que a rota é aquela: `tabela`, `vigencia`, `chave`,
  `consulta-dps` ou `distribuicao`.
- `desfecho` é o status da nota ou o código do erro. `desfecho_indeterminado` é o
  que se procura depois de um timeout: a nota pode ter saído.

A NF-e tem a linha `nfe`, com `uf`, `ambiente`, `desfecho` e `cstat`.

A linha não leva CNPJ, CPF, chave, número da nota, XML nem a descrição da
rejeição, só o código. Para ligar a linha a uma nota, cruze com o horário e o
município no sistema que chamou a API.

## Antes de produção

Leia **[docs/LIMITACOES.md](docs/LIMITACOES.md)**. O essencial:

- **não há proteção contra duplicidade.** Número e série são sua disciplina;
- **NFS-e é multi-provedor** e a capacidade é descoberta em tempo de execução.
  Consulte
  `/v1/nfse/municipios/{codigo}` antes de montar;
- **a validação da geração não é XSD** (o schema exige assinatura); o XSD roda na
  transmissão, ainda antes de o documento sair;
- **não paralelize a distribuição DF-e do mesmo CNPJ.** O cursor é seu;
- **o envio ao provedor não é exercitado em CI**, porque exige um certificado A1
  real. Transmita em homologação com o seu certificado antes de mudar `MODO`;
- **na NF-e, a sequência da CC-e é sua.** O servidor não guarda a última carta;
- **dê 120s para o container encerrar**, como explica o aviso em [Subindo](#subindo).

---

## Por dentro

```
Cliente ──HTTP/JSON──▶ api (Go, sem cgo)
  servidor: mux, auth, teto de corpo      internal/servidor
  um módulo por documento                 internal/nfse, internal/nfe
  vocabulário comum aos documentos        internal/fiscal
  binding da lib nativa                   internal/acbr
         │
         └── RPC (JSON sobre socket unix) ──▶ fiscal-worker (cgo)
                                              carrega a lib; é quem pode crashar
```

**Nós não escrevemos o XML.** Traduzimos o seu JSON para o INI que a
biblioteca consome, e é ela que monta, assina e transmite. Essa tradução, do
contrato JSON até o layout que a biblioteca entende, é o grosso do trabalho de
domínio deste repositório.

Um módulo não importa outro módulo, não conhece o servidor, e `platform/` não
conhece domínio fiscal. Isso é verificado por teste sobre o grafo de imports,
não por convenção.

---

## Desenvolvendo

```bash
make test        # unidade, sem lib nativa e sem certificado
make test-cgo    # type-check + link do binding contra as .so reais
make openapi     # regenera os schemas da spec a partir dos modelos Go
make help
```

O domínio inteiro é testável **sem a biblioteca e sem certificado**, que é
consequência direta de a geração não assinar.

Os schemas do `openapi.yaml` são **gerados dos modelos Go**, com as descrições
vindas dos comentários do fonte: o contrato publicado é o contrato compilado, e
o CI reprova se a spec envelhecer.

Não há `required`: no domínio fiscal a obrigatoriedade é condicional, porque
depende do provedor, do tipo de emitente e do regime tributário. Um `required` estático
mentiria em metade dos casos.

[CONTRIBUTING.md](CONTRIBUTING.md) tem as armadilhas que já custaram tempo.

---

## Licença

**[AGPL-3.0](LICENSE)**, núcleo público, sem porção fechada. A ACBrLib é
redistribuída sob LGPL; veja [NOTICE](NOTICE) para atribuição e recompilação.
