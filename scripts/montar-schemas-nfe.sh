#!/usr/bin/env bash
# Monta acbr-libs/schemas-nfe.tar.gz a partir dos pacotes OFICIAIS de schemas
# da NF-e, listados (com o SHA-256 de cada ZIP) em scripts/schemas-nfe.lista.
#
# O ACBr não distribui os XSD da NF-e, e sem eles o NFE_Enviar recusa toda nota
# na validação que roda antes de enviar. Eles vêm do Portal Nacional da NF-e e
# entram no release das libs como um anexo próprio, ao lado do schemas.tar.gz
# da NFS-e (que continua com os mesmos bytes).
#
# Reprodutível: o SHA-256 de cada ZIP é conferido, e o tar sai com ordem, datas
# e dono fixos, então dois `make acbr-schemas-nfe` dão o mesmo arquivo.
#
#   make acbr-schemas-nfe            # monta em acbr-libs/
set -euo pipefail

LISTA="${SCHEMAS_NFE_LISTA:-scripts/schemas-nfe.lista}"
DESTINO="${ACBR_LIBS_DIR:-acbr-libs}"
PORTAL="https://www.nfe.fazenda.gov.br/portal"

tmp="$(mktemp -d)"
# Os ZIPs do portal trazem arquivos sem permissão de escrita: sem o chmod, a
# limpeza falha.
trap 'chmod -R u+w "$tmp"; rm -rf "$tmp"' EXIT

# O portal usa a cadeia nova do Let's Encrypt (ISRG Root YR), que nem todo
# repositório de CAs traz ainda. A raiz vem do próprio letsencrypt.org, na
# versão assinada pela ISRG Root X1 (que todos confiam): a verificação TLS
# continua inteira, sem -k.
cas="$tmp/cas.pem"
for b in /etc/ssl/certs/ca-certificates.crt /etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem; do
  [[ -f "$b" ]] && { cat "$b" > "$cas"; break; }
done
[[ -s "$cas" ]] || { echo "ERRO: não achei o repositório de CAs do sistema" >&2; exit 1; }
curl -fsSL --retry 3 https://letsencrypt.org/certs/gen-y/root-yr-by-x1.pem >> "$cas"

# Sessão do portal: sem o cookie ele redireciona em laço.
jar="$tmp/cookies"
curl -fsSL --cacert "$cas" -c "$jar" -b "$jar" -o /dev/null \
  "$PORTAL/listaConteudo.aspx?tipoConteudo=BMPFMBoln3w="

mkdir -p "$tmp/achatado"
while IFS=$'\t' read -r nome conteudo sha descricao; do
  [[ -z "$nome" || "$nome" == \#* ]] && continue
  echo "  · $nome: $descricao"
  url="$PORTAL/exibirArquivo.aspx?conteudo=$(python3 -c 'import sys,urllib.parse;print(urllib.parse.quote(sys.argv[1],safe=""))' "$conteudo")"
  curl -fsSL --retry 3 --cacert "$cas" -c "$jar" -b "$jar" -o "$tmp/$nome.zip" "$url"
  obtido="$(sha256sum "$tmp/$nome.zip" | cut -d' ' -f1)"
  if [[ "$obtido" != "$sha" ]]; then
    echo "ERRO: $nome veio com SHA-256 $obtido, a lista pinou $sha." >&2
    echo "      O portal trocou o pacote? Confira antes de atualizar a lista." >&2
    exit 1
  fi
  mkdir -p "$tmp/x/$nome"
  unzip -q "$tmp/$nome.zip" -d "$tmp/x/$nome"
  # Achata: a ACBrLib procura os XSD direto em PathSchemas. Nome repetido fica
  # com o primeiro pacote da lista (ver a ordem em schemas-nfe.lista).
  while IFS= read -r -d '' f; do
    base="$(basename "$f" | tr -d ' ')" # o portal já publicou "e112120_v1.00 .xsd"
    [[ -e "$tmp/achatado/$base" ]] || cp "$f" "$tmp/achatado/$base"
  done < <(find "$tmp/x/$nome" -type f -iname '*.xsd' -print0 | sort -z)
done < "$LISTA"

# Os schemas que a lib carrega precisam COMPILAR juntos, achatados como estão.
# Conflito entre pacotes (o mesmo tipo definido em dois arquivos) só aparece
# assim, e na lib vira recusa de toda operação que valida com aquele schema.
# A lib valida a NF-e com nfe_v4.00, o lote de eventos com envEvento_v1.00, e o
# detalhe de cada evento com o e<tipo>.
command -v xmllint >/dev/null || { echo "ERRO: falta o xmllint (libxml2) para conferir os schemas" >&2; exit 1; }
echo '<x/>' > "$tmp/vazio.xml"
# O xmllint sai com erro mesmo com o schema bom (o XML vazio não valida), e com
# pipefail isso esconderia o grep: a saída é lida antes.
for s in nfe_v4.00 envEvento_v1.00 e110111_v1.00 e110110_v1.00 \
  envConfRecebto_v1.00 e210200_v1.00 e210210_v1.00 e210220_v1.00 e210240_v1.00; do
  saida="$(xmllint --noout --schema "$tmp/achatado/$s.xsd" "$tmp/vazio.xml" 2>&1 || true)"
  if grep -q 'failed to compile' <<< "$saida"; then
    echo "ERRO: $s.xsd não compila com os pacotes achatados:" >&2
    grep -v 'vazio.xml' <<< "$saida" | head -5 >&2
    exit 1
  fi
done

mkdir -p "$DESTINO" "$tmp/pacote"
mv "$tmp/achatado" "$tmp/pacote/schemas-nfe"
tar -C "$tmp/pacote" --sort=name --mtime='2000-01-01 00:00:00Z' \
  --owner=0 --group=0 --numeric-owner --mode='u=rwX,go=rX' -cf - schemas-nfe | gzip -n > "$DESTINO/schemas-nfe.tar.gz"

echo "schemas-nfe: $(tar -tzf "$DESTINO/schemas-nfe.tar.gz" | grep -c '\.xsd$') XSD em $DESTINO/schemas-nfe.tar.gz"
sha256sum "$DESTINO/schemas-nfe.tar.gz"
