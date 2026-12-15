#!/usr/bin/env bash
# Builds the Go engine to public/engine.wasm and copies the matching wasm_exec.js
# and the blank USACE workbook that the Excel export fills in.
set -euo pipefail
cd "$(dirname "$0")/.."

if ! command -v go >/dev/null 2>&1; then
  echo "error: Go is not installed (need Go >= 1.24, see go.mod)" >&2
  exit 1
fi

mkdir -p public
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o public/engine.wasm ./cmd/wasm

GOROOT="$(go env GOROOT)"
for candidate in "$GOROOT/lib/wasm/wasm_exec.js" "$GOROOT/misc/wasm/wasm_exec.js"; do
  if [ -f "$candidate" ]; then
    cp "$candidate" public/wasm_exec.js
    break
  fi
done
if [ ! -f public/wasm_exec.js ]; then
  echo "error: wasm_exec.js not found under $GOROOT/lib/wasm or $GOROOT/misc/wasm" >&2
  exit 1
fi

cp reference/3031.xlsm public/form-template.xlsm

size=$(wc -c < public/engine.wasm | tr -d ' ')
echo "built public/engine.wasm ($((size / 1024)) KiB) and public/wasm_exec.js"
