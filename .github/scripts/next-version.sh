#!/usr/bin/env bash
# Calcula a próxima versão semântica a partir dos commits desde a última tag,
# seguindo Conventional Commits:
#   feat!: / fix!: / "BREAKING CHANGE"  -> major
#   feat:                               -> minor
#   fix: / perf:                        -> patch
#   docs:, ci:, test:, chore:, build... -> não gera release
#
# Uso: next-version.sh [auto|patch|minor|major]
# Saída (stdout, formato GITHUB_OUTPUT): previous=, bump=, tag=
set -euo pipefail

forced="${1:-auto}"
initial="${INITIAL_VERSION:-v0.0.0}"

previous=$(git describe --tags --abbrev=0 --match 'v[0-9]*.[0-9]*.[0-9]*' 2>/dev/null || true)

if [[ -z "$previous" ]]; then
  range="HEAD"
  base="$initial"
else
  range="${previous}..HEAD"
  base="$previous"
fi

bump="none"
if [[ "$forced" != "auto" ]]; then
  bump="$forced"
else
  # %s = assunto, %b = corpo; separador para tratar cada commit
  log=$(git log --no-merges --format='%s%n%b%n--fim--' "$range")
  if grep -Eq '^[a-z]+(\([^)]*\))?!:|^BREAKING[ -]CHANGE:' <<<"$log"; then
    bump="major"
  elif grep -Eq '^feat(\([^)]*\))?:' <<<"$log"; then
    bump="minor"
  elif grep -Eq '^(fix|perf)(\([^)]*\))?:' <<<"$log"; then
    bump="patch"
  fi
fi

tag=""
if [[ "$bump" != "none" ]]; then
  IFS=. read -r major minor patch <<<"${base#v}"
  case "$bump" in
    major) major=$((major + 1)); minor=0; patch=0 ;;
    minor) minor=$((minor + 1)); patch=0 ;;
    patch) patch=$((patch + 1)) ;;
    *) echo "bump inválido: $bump" >&2; exit 1 ;;
  esac
  tag="v${major}.${minor}.${patch}"
fi

echo "previous=${previous}"
echo "bump=${bump}"
echo "tag=${tag}"
