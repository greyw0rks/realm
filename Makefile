SHELL := /bin/bash

GO ?= go
GNOROOT ?= $(abspath .realm/gno)
GNO_BIN ?= $(abspath .realm/bin)
RPC_PORT ?= 38657
WEB_PORT ?= 38888
API_PORT ?= 7071
CONSOLE_PORT ?= 3049
REALM_RPC ?= http://127.0.0.1:$(RPC_PORT)
REALM_GNOWEB ?= http://127.0.0.1:$(WEB_PORT)
REALM_PUBLIC_ORIGIN ?= http://localhost:$(CONSOLE_PORT)

.PHONY: toolchain chain smoke-chain api web test contracts smoke cli templates

toolchain:
	mkdir -p "$(GNO_BIN)" "$(dir $(GNOROOT))"
	test -d "$(GNOROOT)/.git" || git clone --depth 1 --branch v1.8.0 https://github.com/gnolang/gno.git "$(GNOROOT)"
	test "$$(git -C "$(GNOROOT)" rev-parse HEAD)" = fc79041f4cd1a7b3ed4b316dc5ac14162eb78730
	cd "$(GNOROOT)" && $(GO) build -o "$(GNO_BIN)/" ./gnovm/cmd/gno ./gno.land/cmd/gnokey
	cd "$(GNOROOT)/contribs/gnodev" && $(GO) build -o "$(GNO_BIN)/gnodev" .

chain:
	GNOROOT="$(GNOROOT)" "$(GNO_BIN)/gnodev" local -root "$(GNOROOT)" -home "$(CURDIR)/.realm/gnokey" -empty-blocks -no-watch -no-examples -node-rpc-listener "127.0.0.1:$(RPC_PORT)" -web-listener "127.0.0.1:$(WEB_PORT)"

smoke-chain:
	scripts/smoke-chain.sh "$(GNOROOT)" "$(GNO_BIN)/gnodev" "$(RPC_PORT)" "$(WEB_PORT)"

api:
	REALM_RPC="$(REALM_RPC)" REALM_GNOWEB="$(REALM_GNOWEB)" REALM_LISTEN="127.0.0.1:$(API_PORT)" REALM_PUBLIC_ORIGIN="$(REALM_PUBLIC_ORIGIN)" $(GO) run ./cmd/api

web:
	REALM_API_URL="http://127.0.0.1:$(API_PORT)" pnpm dev --port "$(CONSOLE_PORT)"

contracts:
	GNOROOT="$(GNOROOT)" "$(GNO_BIN)/gno" lint ./contracts/...
	GNOROOT="$(GNOROOT)" "$(GNO_BIN)/gno" test ./contracts/...

test:
	$(GO) test ./...
	pnpm typecheck

smoke:
	REALM_SMOKE_RPC="$(REALM_RPC)" REALM_SMOKE_API="http://127.0.0.1:$(API_PORT)" $(GO) test -count=1 -v ./internal/server -run '^TestLocalRealmWorkflow$$'

cli:
	mkdir -p bin
	$(GO) build -o bin/realm ./cmd/realm

templates: cli
	@set -euo pipefail; workspace=$$(mktemp -d); trap 'rm -rf "$$workspace"' EXIT; \
		touch "$$workspace/gnowork.toml"; cp -R contracts/p "$$workspace/p"; mkdir "$$workspace/templates"; \
		while IFS= read -r template; do \
			REALM_NAMESPACE=realm bin/realm init -template "$$template" "$$workspace/templates/$$template" \
				"gno.land/p/realm/example/$${template//-/_}/v1"; \
		done < <(bin/realm kit templates); \
		cd "$$workspace"; GNOROOT="$(GNOROOT)" "$(GNO_BIN)/gno" lint ./templates/...; \
		GNOROOT="$(GNOROOT)" "$(GNO_BIN)/gno" test ./templates/...
