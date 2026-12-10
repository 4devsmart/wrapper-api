# Limitações conhecidas

Preferimos dizer o que **não** fazemos a deixar você descobrir em produção.

O escopo, o que o serviço faz, o que não faz e por quê: está no
[README](../README.md#o-que-fazemos-e-o-que-não-fazemos). Aqui ficam as
consequências práticas, as que mordem em produção.

## O modelo: sem estado

O serviço **não persiste nada**. Não há banco, bucket, volume de dados nem
cadastro. O certificado A1 chega no corpo da requisição que transmite, é usado
em memória e vai embora com ela.

O que isso implica, e não é negociável:

- **Guardar o documento é responsabilidade do cliente.** A geração devolve o XML
  e a identidade dele (o `id_dps`). Se você não gravar, não há
  segunda via aqui.
- **O certificado trafega em toda transmissão.** Use TLS na borda. O PFX vai da
  API ao worker por socket unix e nunca sai do host, mas entre o seu sistema e a
  API ele viaja: proteja esse trecho.
- **Não há proteção contra duplicidade.** O `409` que um banco local daria antes
  de transmitir não existe. Sobram a rejeição do próprio fisco e a sua disciplina
  com número e série.
- **Sem métricas nem tracing.** Há `/healthz` (o processo está vivo) e `/readyz`
  (o motor fiscal atende). Nada de Prometheus ou OTel.

## O que ainda não foi exercitado contra o fisco

O caminho até a montagem do documento é verificado contra a biblioteca real, em
container: a DPS é montada no layout do município, e o XML volta a ser aceito
pela biblioteca (o DANFSE é gerado a partir dele). A imagem publicada é testada a cada build, e as libs nativas são
compiladas a partir do fonte pinado.

O que **não** foi exercitado em CI é o último passo: o envio de verdade ao
provedor, que exige um certificado A1 válido. Ele não roda em CI e não roda sem certificado
real de alguém.

Na prática, antes de apontar para produção:

1. transmita em **homologação** com o seu certificado, e confira que volta
   protocolo e `cstat`;
2. confira o `verAplic` do XML autorizado: é ele que identifica quem gerou o
   documento, e o default é o nome deste serviço mais o commit;
3. só então mude `MODO` para `producao`.

## Transmissão: o que fazer quando a resposta se perde

**Timeout na transmissão não é falha: é desfecho desconhecido.** O documento pode ter
sido autorizado. A API devolve `502 desfecho_indeterminado` justamente para não
convidar você a repetir.

O certo é **consultar pela identidade que a geração devolveu**:
`POST /v1/nfse/consulta-dps` com o `id_dps`.

Repetir a transmissão às cegas é como se duplica documento fiscal. A API **nunca**
reenvia sozinha, e o cliente RPC tem o keep-alive desligado de propósito para que
nem a stdlib o faça.

**Janela de emissão.** XML gerado hoje e transmitido semanas depois é rejeitado
por data de emissão atrasada. Gere e transmita no mesmo fluxo.

## Validação: o que a geração garante, e o que não

A biblioteca da NFS-e **não expõe validação de regras de negócio**: a resposta
da geração traz `validacao.suportada: false`. A da NF-e expõe, e a geração dela
devolve as rejeições que a SEFAZ daria em `validacao.mensagens`.

Também não é **validação de XSD**: o schema exige a tag `Signature`, e o
documento só é assinado no envio. O XSD é validado na transmissão, ainda **antes** de
transmitir: falhou ali, nada saiu.

## Escopo fiscal

- **NFS-e e NF-e modelo 55.** NFC-e, CT-e, MDF-e e boletos (com remessa e
  retorno CNAB) estão fora do escopo; os três últimos existiram até a v1.8.0 e
  foram removidos. O que a NF-e ainda não faz está [abaixo](#nf-e-modelo-55).
- **Todo campo do contrato ou chega ao documento, ou está registrado.** O teste
  de espelho preenche o modelo inteiro e cobra cada campo na saída; o que não
  sai está em `internal/*/testdata/nao_espelhadas*.tsv` com o motivo. Os casos
  mais comuns são campo que a biblioteca calcula (dígito verificador, QR Code),
  campo que existe só no outro layout da NFS-e, e o par CNPJ/CPF, onde só um
  viaja. "Aceito e descartado em silêncio" deixou de ser um estado possível.
- **NFS-e é multi-provedor e a capacidade é descoberta em runtime.** Não existe
  tabela do que cada município aceita: quando o provedor não implementa a
  operação, a resposta é `422 operacao_nao_suportada`, com o que aquele provedor
  de fato expõe nos detalhes. Nesse caso o limite é da biblioteca fiscal desta
  integração, não da prefeitura, e a mensagem diz isso. Para saber antes do
  clique, use `GET /v1/nfse/municipios/{codigo}?capacidades=1`, que devolve os
  webservices do provedor e quais eventos funcionam ali.
- **Cancelamento e substituição têm dois caminhos, e não é escolha nossa.** No
  Padrão Nacional o provedor não implementa os webservices `CancelaNFSe` e
  `SubstituiNFSe`: o cancelamento é o evento `e101101`, e a substituição é o
  grupo `subst` da própria DPS, emitido junto com a nota nova. Nos provedores
  ABRASF e próprios é o contrário, e a nota é identificada por NÚMERO, não por
  chave. A API roteia pelo município; o que muda para quem chama são os campos
  obrigatórios de cada caminho, descritos na spec.
- **Não dá para escolher o provedor de NFS-e.** Quem decide é o município, pela
  tabela embutida na biblioteca fiscal. Testado contra a lib: a chave de
  configuração `Provedor` é recusada em todas as formas, então não há override
  possível por aqui. Se um município migrou e a tabela da sua versão está
  atrasada, o caminho é atualizar a biblioteca.
- **Em Brasília, ME/EPP do Simples sai pelo Ambiente Nacional a partir da
  competência de 01/11/2026.** O ISSNet recusa essas notas com EM110, e quem não
  é do Simples continua nele, então o caminho depende do emitente e não cabe na
  tabela da lib: a regra fica em `vigencias`, em `internal/nfse/vigencia.go`,
  uma linha por município e regime. Não há campo novo: `opSimpNac` e `dCompet` decidem, na geração e na
  transmissão, e `provedor` na resposta do `/xml` diz por onde a nota vai sair.
  `opSimpNac` errado manda a nota para o caminho errado. MEI fica de fora, e
  os demais municípios só entram com a recusa comprovada.

  Cancelamento, consulta e DANFSE seguem a chave da nota, cuja posição 8 diz onde
  ela foi gerada, e `consulta-dps` procura primeiro no nacional e depois no
  ISSNet. As consultas sem chave (`/consultas/{tipo}`) continuam só no ISSNet.
  Na substituição, a nota nova decide: em competência a partir de 01/11 ela vai
  pelo Ambiente Nacional, mesmo com a antiga no ISSNet.

## NF-e modelo 55

O que existe: gerar (`/v1/nfe/xml`), transmitir, consultar pela chave ou pelo
XML, cancelar (`/v1/nfe/eventos/cancelamento`), a carta de correção
(`/v1/nfe/eventos/carta-correcao`), inutilizar numeração
(`/v1/nfe/inutilizacao`), o DANFE (`/v1/nfe/pdf`), a manifestação do
destinatário (`/v1/nfe/eventos/manifestacao`), a distribuição DF-e
(`/v1/nfe/distribuicao`) e o status do webservice da UF. O que ainda **não**
existe:

- **Cancelamento por substituição** (o da NFC-e).
- **DANFE personalizado.** O DANFE sai no leiaute padrão da lib, retrato e sem
  logotipo.
- **Contingência.** Só a emissão normal (`tpEmis=1`): SVC, EPEC e FS-DA não.
- **Lote assíncrono.** O envio é síncrono. Se a SEFAZ só receber o lote (cStat
  103), a resposta é `202 processando`, e o desfecho sai da consulta com o XML.
- **Grupos fora do contrato:** ISSQN (NF-e conjugada), aquisição de
  cana-de-açúcar, agropecuário, pagamento vinculado da Reforma e nota avulsa. A
  lista completa, com o motivo, está em `internal/nfe/testdata/nao_enviadas.tsv`.

**A recuperação é pelo XML.** Depois de `desfecho_indeterminado`, chame
`POST /v1/nfe/consulta` com o `xml_b64` da geração, e não com a chave: na nota
autorizada, a consulta pelo XML devolve o nfeProc, e a pela chave só diz a
situação. O nfeProc só é entregue quando a assinatura confere com o protocolo da
SEFAZ; sem isso a resposta traz `xml_pendente: true`.

**Cancelamento indeterminado se resolve pela consulta.** Depois de
`desfecho_indeterminado` no cancelamento, consulte pela chave: `cancelado`
confirma. Reenviar o mesmo cancelamento não duplica nada; a SEFAZ responde 573
(duplicidade de evento).

**A sequência da CC-e é do cliente.** Sem estado, o servidor não sabe qual foi
a última carta da nota: mande a seguinte, e o texto completo da correção, porque
cada carta substitui a anterior. Sequência repetida volta 573.

**O que foi exercitado contra a SEFAZ:** em homologação no DF, o status, a
transmissão (rejeitada por IE, cStat 209), as duas consultas, o cancelamento e a
CC-e (rejeitados por chave inexistente, 494). A inutilização foi aceita (102, e
563 na repetição, ambos com o procInutNFe); a ciência foi registrada no Ambiente
Nacional (136, com o procEventoNFe); a distribuição respondeu (137); e o DANFE
foi gerado pela lib na imagem. Uma nota **autorizada** ainda não passou por este
serviço, nem um cancelamento ou CC-e registrado: o nfeProc e esses eventos estão
cobertos por teste, não por uma autorização de verdade. Transmita e cancele em
homologação antes de produção.

**Campos usados por nenhum dos exemplos testados contra a lib real**, a
conferir no primeiro uso: a competência dos ajustes do IBS/CBS (`competApur`),
o `cEAN` omitido, `nAdicao` igual a 0 e a alíquota específica do Imposto
Seletivo (`adRemIS`).

## Representação gráfica (PDF)

A NFS-e **recupera o DANFSE pela chave** (`ObterDANFSE`), falando com o
provedor e exigindo certificado. Pelo XML autorizado, o render é local e não
exige certificado.

O render exige ambiente gráfico (GTK2 sob Xvfb), já embutido na imagem. É o
componente que mais crasha, por isso ele fica **fora** do caminho da emissão.

## Distribuição DF-e

A biblioteca fiscal escolhe a classe do provedor pelo município, e só algumas
implementam a distribuição de NFS-e. Por isso o município é opcional: informado,
a distribuição sai pelo provedor dele; quando a classe responde "não
implementado para este provedor" (ABRASF, próprio e parte das APIs próprias),
ou sem município, ela sai pelo ADN (Ambiente de Dados Nacional), por um
município fixo do Padrão Nacional e sem `credenciais` de prefeitura.

A fila nem sempre é a do ADN. Nos municípios Infisc do RS (Caxias do Sul,
Canoas, Campo Bom, Carlos Barbosa, Farroupilha, Garibaldi, Santiago, São Borja
e Sapucaia do Sul) ela é a do sefin da prefeitura, com NSU próprio. Um NSU só
vale na fila de onde veio: mande sempre o mesmo `municipio`, ou sempre nenhum,
para o mesmo cursor.

Na fila do ADN a consulta leva o `emitente.cnpj` como `cnpjConsulta`, que o ADN
exige: sem o parâmetro ele responde `REJEICAO` sem nenhum erro listado, mesmo com
o certificado do próprio CNPJ. A lib oficial não exporta a consulta com CNPJ; ela
vem do patch `0005` (ver [ACBRLIB.md](ACBRLIB.md)). No sefin da prefeitura a
consulta segue sem o parâmetro, que lá não foi testado. Uma rejeição sem motivo
volta como 502 `distribuicao_rejeitada`, e não como 200 sem documentos.

O cursor (NSU) vai e volta no payload: sem estado, é o cliente que guarda onde
parou. **Não paralelize a distribuição do mesmo CNPJ**, sem o lock que existia
com banco, chamadas simultâneas embaralham o cursor e você perde documentos sem
perceber.

## Operação

- **Plataforma `linux/amd64`.** A ACBrLib só é distribuída para x86_64; em hosts
  ARM tudo roda emulado.
- **Concorrência fiscal é explícita e baixa por padrão**: nº de workers ×
  `ACBR_WORKER_SLOTS`, default 1×1. Aumentar dá vazão e amplia quantas
  requisições um crash da lib leva junto.
- **O log da ACBr a partir do nível 3 grava XML e certificado em disco.** Num
  serviço cuja promessa é não persistir nada, isso torna a promessa falsa. O boot
  **recusa** nível ≥ 3 com `MODO=producao`. Se ligar para depurar, apague depois.
- **Campo desconhecido no JSON é `400`.** É deliberado: campo com nome errado que
  o servidor ignora vira documento transmitido com dado faltando, e isso só
  aparece depois de o fisco autorizar.

## Modelo de acesso

Um token (`API_TOKEN`) dá acesso a tudo. Não há OAuth2, escopo nem token por
cliente final: o multi-tenant fino é do sistema que consome a API, que é o dono
dos certificados.
