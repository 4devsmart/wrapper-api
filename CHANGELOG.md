# Changelog

Escrito por `make release`. Nao edite a mao.

## 2.1.0 — 2026-12-10

### Funcionalidades

- **nfe**: cancelamento da NF-e autorizada (1cd7ef3)
- **nfe**: carta de correção (CC-e) da NF-e autorizada (4b31a91)
- **acbr**: inutilização da NF-e no binding (7744a37)
- **nfe**: inutilização de numeração e DANFE (a945c87)
- **acbr**: distribuição DF-e da NF-e no binding (6227e76)
- **nfe**: manifestação do destinatário e distribuição DF-e (87ed2e5)

### Correcoes

- **nfse**: dhEmi leva a hora da emissão, no fuso do prestador (ea56f7e)
- **acbr**: schemas da NF-e com o envelope de eventos que compila (1c00fd4)
- **fiscal**: XML do cliente com DOCTYPE ou ENTITY é recusado (f88173a)
- **nfe**: desfechos e validações apontados na revisão das fases 2 a 4 (9517285)
- **fiscal**: texto da lib devolvido ao cliente sem caminhos do container (b556566)
- **inifmt**: o "agora" das datas vazias recua dois minutos, até a meia-noite (5d206db)

### Documentacao

- **acbr**: comentário do ObterPDF da NF-e volta para cima dele (9eff16b)

## 2.0.1 — 2026-12-10

### Correcoes

- **go**: toolchain 1.27.4 contra a GO-2026-6859 do net/http (60716f7)

## 2.0.0 — 2026-12-10

### Mudancas incompativeis

- **api**: remove CT-e, MDF-e e boletos; o wrapper fica com NFS-e e NF-e (ef20b29)

### Funcionalidades

- **api**: remove CT-e, MDF-e e boletos; o wrapper fica com NFS-e e NF-e (ef20b29)
- **acbr**: binding da NF-e modelo 55 no worker (dce1a28)
- **nfe**: contrato JSON da NF-e 55 e conversão para INI (c7e5f3a)
- **acbr**: consulta da NF-e a partir do XML, com nfeProc na autorização (c405a6e)
- **nfe**: rotas de geração, transmissão, consulta e status da NF-e 55 (5bb3de6)

### Correcoes

- **worker**: falha no boot fecha a lib antes de sair (b717a4c)
- **acbr**: falha ao apagar o diretório da sessão vai para o log (9f911df)
- **nfse**: toda recusa deixa o código como desfecho no log da operação (2a8e54a)
- **acbr**: pedido cancelado antes de sair nunca vira resultado indeterminado (b080680)
- **httpx**: erro sem envelope que vira 500 deixa a causa no log (a97f93c)
- **nfse**: transmissão recusa ambiente explícito que contradiz o tpAmb do XML (279d531)

### Refatoracao

- adota os idiomas de Go 1.22+ que o modernize aponta (f01ea1f)
- nomes e comentários no padrão que o revive e o gocritic cobram (3c08779)
- **fiscal**: erros de pedido viram *httpx.Erro em vez de escrita no writer (39c2432)
- **nfse**: a trilha do log de operação viaja no contexto, não no writer (573b55e)
- **nfse**: Operador concentra as operações; geração, transmissão e lote migram (1cbfae8)
- **nfse**: eventos, consultas, PDF e municípios migram para o Operador (4797610)
- **fiscal**: Montar pede um Montador de dois métodos, não o binding inteiro (f3e726d)
- **acbr**: context.Context em todo o caminho até o worker (3278ec4)
- **nfse**: construtores do INI com um método por seção (95b9d5d)
- **openapi**: gerador dividido em carga, geração e nomes (edeeed3)
- **httpx**: remove ErroDetalhado, sem uso desde o erro tipado (4eb8d5b)
- **nfse**: receptor do Operador com o mesmo nome em todos os arquivos (fb08a5a)
- **nfse**: desfecho da recusa anotado só na borda, pelo código do erro (fbf702b)
- **acbr**: sessão nativa separada das funções da NFS-e (afd118f)

### Documentacao

- **claude**: carrega as skills de Go do cc-skills-golang (913bb2a)
- **acbr**: comentários sem a contagem de interfaces de antes da remoção (e7f1640)
- **nfe**: escopo da NF-e 55 e o que ela ainda não faz (f91e172)

### Testes

- **openapi**: caracterização do gerador contra a spec commitada (3875405)

### Infraestrutura

- **lint**: amplia o golangci-lint e cria make lint / make lint-cgo (af096b0)
- **go**: go.mod exige Go 1.27 e adota os idiomas que ele libera (8437ae9)
- **acbr**: schemas da NF-e dos pacotes oficiais do Portal NF-e (5fd86ba)
- **acbr**: publicar num release existente mescla o SHA256SUMS (5b77318)
- **acbr**: snapshot das chaves que o leitor de INI da NF-e lê (9eff53e)

## 1.8.0 — 2026-11-10

### Antes de atualizar

- 27 municípios trocam de provedor ou versão; quem emite neles passa a sair pelo provedor novo, e pode precisar de outras credenciais.
- Centi: ItemListaServico sai como enviado (01.05, antes 105); confira o formato que a prefeitura aceita.
- em homologação o Padrão Nacional usa a NT 009: o XML muda, e deduções e reembolsos são recusados. Produção não muda.
- a distribuição que voltava 200 sem documentos por uma rejeição muda do ADN agora volta 502 distribuicao_rejeitada; trate esse código como falha, não como fila vazia.

### Funcionalidades

- **nfse**: notas técnicas registradas no fonte e cobradas contra a lib (51aa8d0)

### Correcoes

- **make**: help lista também os alvos do fluxo git (6b42f2b)
- **nfse**: distribuição pelo ADN envia o cnpjConsulta (0d2af84)

### Infraestrutura

- **acbr**: relatório do que muda antes de atualizar a revisão (ea936a2)
- **acbr**: ensaio do update para a r49010 (6d42d85)
- **acbr**: atualiza a ACBrLib para a r49010 (beb4974)
- **acbr**: patch 0005 exporta a distribuição DF-e com cnpjConsulta (5d5c8be)

## v1.7.0 - 2026-11-06

### Antes de atualizar

**Tempo de parada: defina 120s na API e no worker.** Uma transmissão pode levar até 90s, e o `docker stop` mata o container em 10s. Sem um prazo maior, um deploy no meio de uma emissão corta a transmissão: a nota pode sair sem que a sua aplicação receba a resposta. A imagem não tem como definir esse prazo: ele é de quem inicia o container, e vale com log ligado ou não.

| Como você sobe | O que definir |
|---|---|
| `docker-compose.yml` deste repositório | Nada: já vem com `stop_grace_period: 120s` |
| Compose próprio | `stop_grace_period: 120s` nos dois serviços |
| `docker run` | `--stop-timeout 120` nos dois containers |
| Kubernetes | `terminationGracePeriodSeconds: 120` |

Se aumentar `ACBR_WORKER_TIMEOUT_SECONDS`, suba este prazo junto.

**`ACBR_LOG_PATH` em produção.** Só afeta quem definiu essa variável. Com `MODO=producao`, `ACBR_LOG_PATH` sem `ACBR_LOG_NIVEL` passa a ter o boot recusado, porque o nível padrão grava XML e certificado em disco. Remova a variável ou defina um nível abaixo de 3.

**Teste um evento de CT-e ou MDF-e em homologação.** O `dhEvento` agora é convertido para o fuso do documento, e o formato enviado à lib mudou.

### Adicionado

- nfse: log por operação, com rota, motivo, ambiente, desfecho e códigos de rejeição, sem dados pessoais (#44)
- nfse: tabela de vigências do Ambiente Nacional no fonte, uma linha por município e regime (#43)

### Corrigido

- nfse: nota autorizada não volta mais como `422` por citar "implementado" e "provedor" no XML (#45)
- acbr: o buffer de resposta deixa espaço para o NUL da lib, que caía fora dele (#46)
- config: produção sobe pelo compose, porque o worker deixou de exigir `API_TOKEN` (#47)
- compose: `ACBR_WORKER_SLOTS` e `ACBR_WORKER_TIMEOUT_SECONDS` chegam à API, onde fica o pool (#47)
- encerramento: o prazo cobre o teto de uma chamada, em vez de 60s fixos (#47)
- acbr: esperar na fila não encurta a transmissão (#49)
- readyz: não disputa a vaga com as emissões, e não acusa indisponível um worker ocupado (#49)
- cte, mdfe: `dhEvento` e o `dhEmi` do EPEC saem no fuso do documento (#50)

### Alterado

- publicação: só a imagem aprovada vira `:<sha>` e `:latest` (#48)
- release: só a versão mais alta move `:stable` e `:vN`; a tag precisa ser `vX.Y.Z` (#48)
- nfse: a rota é decidida em um lugar só, e `MunicipioADN` virou `SessaoNacional` (#42, #43)
- testes: golden de rotas e de XML por combinação de provedor (#41)

## v1.6.0 - 2026-11-06

### Adicionado

- nfse: ME/EPP de Brasília sai pelo Ambiente Nacional desde 01/11 (#33)

## v1.5.2 - 2026-11-06

### Alterado

- acbr: chave da DPS sai do cLocEmi informado (patch 0004) (#32)

## v1.5.1 - 2026-11-06

Sem mudança de código: republica as libs nativas desta revisão.

## v1.5.0 - 2026-10-21

### Corrigido

- nfse: distribuição tenta o município antes do ADN; tomador sem documento é recusado (#29)

### Alterado

- deps: Go 1.27.3 nos dois lugares (#30)
- deps: sobe o ACBr para r48784 (#31)

## v1.4.1 - 2026-10-21

### Corrigido

- nfse: distribuição DF-e sai sempre pelo ADN, sem pedir município (#27)

## v1.4.0 - 2026-10-05

### Adicionado

- nfse: eventos identificam a nota e o cancelamento já feito (#26)

## v1.3.2 - 2026-10-03

### Corrigido

- nfse: municípios da API própria do provedor saem no Padrão Nacional (#24)

### Alterado

- release: confere as libs dentro da imagem e registra o digest (#25)

## v1.3.1 - 2026-09-16

### Alterado

- acbr: as libs publicadas passam a levar os patches locais (#23)

## v1.3.0 - 2026-09-16

### Adicionado

- nfse: INI completo, lote assíncrono e cancelamento no ABRASF (#22)

## v1.2.0 - 2026-09-09

### Corrigido

- nfse: cancelamento e substituição pelo webservice que o provedor tem (#21)

## v1.1.2 - 2026-09-08

### Corrigido

- release: notas dizem onde estão os binários da ACBrLib (#18)
- release: confere os anexos da ACBrLib antes de apontar para eles (#19)
- nfse: DANFSE por XML seleciona o provedor antes de carregar (#20)

## v1.1.1 - 2026-09-07

### Alterado

- release: binários da ACBrLib passam a ser anexos da tag da versão (#17)

## v1.1.0 - 2026-09-07

### Adicionado

- ci: o release passa a criar a própria página (#11)

### Corrigido

- release: pacote da ACBrLib não pode levar o selo Latest (#16)

### Alterado

- deps: sobe o ACBr para r48100 (#14)
- lockstep: compara INI gerado com chaves extraídas do fonte (#15)

## v1.0.0 - 2026-08-24

Primeira versão pública.
