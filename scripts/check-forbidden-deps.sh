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
  printf 'no production files found for forbidden dependency scan\n' >&2
  exit 1
fi

forbidden=(
  "google.golang.org/genai"
  "github.com/google/generative-ai-go"
  "github.com/googleapis/go-genai"
  "cloud.google.com/go/vertexai"
  "cloud.google.com/go/aiplatform"
  "github.com/playwright-community/playwright-go"
  "github.com/chromedp/chromedp"
  "github.com/go-rod/rod"
  "github.com/mafredri/cdp"
  "github.com/tebeka/selenium"
  "go-openai"
  "github.com/openai/"
  "github.com/anthropics/"
  "anthropic-sdk-go"
)

for pattern in "${forbidden[@]}"; do
  matches="$(grep -I -F -i -n -- "$pattern" "${files[@]}" || true)"
  if [[ -n "$matches" ]]; then
    printf 'forbidden dependency or browser automation reference: %s\n%s\n' "$pattern" "$matches" >&2
    exit 1
  fi
done

printf 'forbidden dependency check passed\n'
