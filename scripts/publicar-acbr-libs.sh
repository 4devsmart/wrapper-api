#!/usr/bin/env bash
# Publica o cache local (acbr-libs/) como anexos de um release, para que
# scripts/baixar-acbr-libs.sh possa consumi-lo.
#
# Rode UMA VEZ por revisão do ACBr, depois de compilar as libs do fonte e ANTES do
# commit que sobe ACBR_REV: o `make finish` e o publicar.yml baixam deste release, e
# a revisão nova não passa sem ele. Exige o gh CLI autenticado.
#
#   make acbr-fonte acbr-compilar acbr-extrair ACBR_REV=49010
#   make acbr-libs-publicar ACBR_REV=49010 ACBR_LIBS_RELEASE=acbrlib-r49010
#
set -euo pipefail

REPO="${ACBR_REPO:-4devsmart/wrapper-api}"
REV="${ACBR_REV:?defina ACBR_REV (o Makefile passa)}"
ORIGEM="${ACBR_LIBS_DIR:-acbr-libs}"
# Release próprio da revisão, acbrlib-rNNNNN: a lib não depende de versão do wrapper
# existir, e várias versões usam as mesmas libs. Sai como pré-release para nunca
# levar o selo "Latest", que é das versões do serviço.
TAG="${ACBR_LIBS_RELEASE:?defina ACBR_LIBS_RELEASE (o Makefile passa)}"

ARQUIVOS=(libacbrnfse64.so libacbrnfe64.so schemas.tar.gz schemas-nfe.tar.gz)

for f in "${ARQUIVOS[@]}"; do
  [[ -s "$ORIGEM/$f" ]] || { echo "ERRO: falta $ORIGEM/$f" >&2; exit 1; }
done

# O SHA256SUMS é gerado aqui e vai junto: é ele que o download verifica. O
# revisao.txt amarra os binários ao ACBR_REV, já que a tag do release não
# carrega mais o número da revisão.
(cd "$ORIGEM" && sha256sum "${ARQUIVOS[@]}" > SHA256SUMS)
echo "$REV" > "$ORIGEM/revisao.txt"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# Release que já existe é compartilhado com as versões publicadas antes: o
# acbrlib-r49010 ainda serve a v1.8.0, cujo download exige as linhas das libs
# de CT-e, MDF-e e boleto no SHA256SUMS. Por isso o SHA256SUMS é MESCLADO (as
# linhas dos outros arquivos ficam; as nossas entram ou são trocadas) e só
# sobe o anexo que mudou de bytes.
enviar=("${ARQUIVOS[@]}")
mkdir -p "$tmp/sobe"
cp "$ORIGEM/SHA256SUMS" "$tmp/sobe/SHA256SUMS"
if gh release view "$TAG" --repo "$REPO" >/dev/null 2>&1; then
  gh release download "$TAG" --repo "$REPO" --pattern SHA256SUMS --pattern revisao.txt --dir "$tmp"
  if [[ "$(tr -d '[:space:]' < "$tmp/revisao.txt")" != "$REV" ]]; then
    echo "ERRO: o release $TAG é da r$(tr -d '[:space:]' < "$tmp/revisao.txt"), não da r$REV." >&2
    exit 1
  fi
  enviar=()
  for f in "${ARQUIVOS[@]}"; do
    local_sha="$(awk -v f="$f" '$2 == f {print $1}' "$ORIGEM/SHA256SUMS")"
    remoto_sha="$(awk -v f="$f" '$2 == f || $2 == "*"f {print $1}' "$tmp/SHA256SUMS")"
    if [[ "$local_sha" != "$remoto_sha" ]]; then
      [[ -n "$remoto_sha" ]] && echo "AVISO: $f muda de bytes no release ($remoto_sha -> $local_sha)" >&2
      enviar+=("$f")
    fi
  done
  awk -v lista=" ${ARQUIVOS[*]} " 'index(lista, " " $2 " ") == 0' "$tmp/SHA256SUMS" > "$tmp/mesclado"
  cat "$ORIGEM/SHA256SUMS" >> "$tmp/mesclado"
  # O mesclado só vai para o release: o SHA256SUMS do cache local continua
  # listando só os arquivos que estão nele.
  cp "$tmp/mesclado" "$tmp/sobe/SHA256SUMS"
else
  gh release create "$TAG" --repo "$REPO" --prerelease --latest=false \
    --title "ACBrLib r$REV" --notes "Binários da ACBrLib r$REV com os patches de docker/acbr-patches."
fi
echo "checksums do release:"; sed 's/^/  /' "$tmp/sobe/SHA256SUMS"

if [[ ${#enviar[@]} -eq 0 ]]; then
  echo "nada mudou: o release $TAG já tem estes bytes."
  exit 0
fi
echo "enviando: ${enviar[*]}"
gh release upload "$TAG" --repo "$REPO" --clobber \
  "${enviar[@]/#/$ORIGEM/}" "$tmp/sobe/SHA256SUMS" "$ORIGEM/revisao.txt"

echo "publicado: https://github.com/${REPO}/releases/tag/${TAG}"

# Confere o resultado em vez de confiar nas flags. A pergunta que importa para
# quem abre o repositório é qual release leva o selo "Latest": tem de ser uma
# tag v*, nunca um pacote da ACBrLib.
ultimo=$(gh release list --repo "$REPO" --limit 30 \
  --json tagName,isLatest --jq '.[] | select(.isLatest) | .tagName' 2>/dev/null || true)
case "$ultimo" in
  v*)
    echo "latest do repositório: $ultimo"
    ;;
  "")
    echo "AVISO: nenhum release marcado como latest" >&2
    ;;
  *)
    echo "ERRO: o latest do repositório é '$ultimo', e deveria ser uma tag v*." >&2
    echo "      Conserte com: gh release edit $ultimo --repo $REPO --prerelease --latest=false" >&2
    exit 1
    ;;
esac
