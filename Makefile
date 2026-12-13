.PHONY: all wasm test data icons smoke dev build preview clean

all: test build

wasm:
	./scripts/build_wasm.sh

test:
	go vet ./...
	GOOS=js GOARCH=wasm go vet ./cmd/wasm
	go test ./...

data:
	scripts/.venv/bin/python scripts/extract_reference_data.py

icons:
	python3 scripts/generate_icons.py

smoke: wasm
	node scripts/wasm_smoke.mjs

dev: wasm
	npx vite

build:
	npm run build

preview:
	npm run preview

clean:
	rm -rf dist public/engine.wasm public/wasm_exec.js
