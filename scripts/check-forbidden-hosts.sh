#!/usr/bin/env bash
set -euo pipefail

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$ROOT"

files=()
while IFS= read -r -d '' file; do
  case "$file" in
    ./references/*|./docs/*|./tests/*|./scripts/*|./.git/*) continue ;;
    *_test.go) continue ;;
    ./go.mod|./go.sum|*.go|*.yaml|*.yml) files+=("$file") ;;
  esac
done < <(find . \( -path ./references -o -path ./docs -o -path ./tests -o -path ./scripts -o -path ./.git \) -prune -o -type f -print0)

if [[ "${#files[@]}" -eq 0 ]]; then
  printf 'no production files found for forbidden host scan\n' >&2
  exit 1
fi

forbidden=(
  "generativelanguage.googleapis.com"
  "aiplatform.googleapis.com"
  "openai.com"
  "api.anthropic.com"
)

for pattern in "${forbidden[@]}"; do
  matches="$(grep -I -F -i -n -- "$pattern" "${files[@]}" || true)"
  if [[ -n "$matches" ]]; then
    printf 'forbidden upstream host reference: %s\n%s\n' "$pattern" "$matches" >&2
    exit 1
  fi
done

printf 'forbidden host check passed\n'
