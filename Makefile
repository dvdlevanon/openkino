# openkino build. `make check` is what must be green after every task.

GO            ?= go
VERSION       ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BIN           := bin/openkino
TOOLS         := $(CURDIR)/.tools
LDFLAGS       := -s -w -X github.com/dvdlevanon/openkino/internal/buildinfo.Version=$(VERSION)

# Pinned tool versions (checked against the latest stable release, see docs/progress.md).
GOLANGCI_LINT_VERSION := v2.15.0
SQLC_VERSION          := v1.31.1

GOLANGCI_LINT := $(TOOLS)/golangci-lint-$(GOLANGCI_LINT_VERSION)
SQLC          := $(TOOLS)/sqlc-$(SQLC_VERSION)

UNIT_PKGS = $(shell $(GO) list ./... | grep -v /e2e)

# Tests run with no network but loopback (see scripts/offline.sh).
# OFFLINE= make test runs them in the normal network namespace.
OFFLINE ?= scripts/offline.sh

SQLC_OUT := internal/store/catalog/sqlite/db internal/store/state/sqlite/db

# The web UI is built with the first Node.js on PATH that is new enough.
NODE_DIR = $(or $(shell scripts/node-dir.sh),$(error the web UI needs Node.js 20.19 or later on PATH))
NPM       = PATH="$(NODE_DIR):$$PATH" npm --prefix web
UI_SRC   := $(shell find web/src web/public -type f 2>/dev/null) web/index.html web/vite.config.js web/svelte.config.js

.PHONY: all build ui ui-test static vet lint test e2e fixtures gen gen-check check install tools clean

all: build

## build: the UI, then the fully static binary with the UI embedded
build: ui
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/openkino

## ui: build the Svelte web UI into web/dist (embedded by the binary)
ui: web/dist/index.html

web/dist/index.html: web/node_modules/.package-lock.json $(UI_SRC)
	$(NPM) run build

web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	$(NPM) ci --no-audit --no-fund

## ui-test: the web UI's logic tests (node --test), offline
ui-test: web/node_modules/.package-lock.json
	$(OFFLINE) env PATH="$(NODE_DIR):$$PATH" npm --prefix web test

## static: prove the binary has no dynamic loader and no shared libraries
static: build
	@file $(BIN) | grep -q 'statically linked' || { file $(BIN); echo 'not statically linked'; exit 1; }
	@! ldd $(BIN) >/dev/null 2>&1 || { ldd $(BIN); echo 'ldd found dynamic dependencies'; exit 1; }
	@echo "$(BIN): fully static"

vet:
	$(GO) vet ./...

lint: $(GOLANGCI_LINT)
	$(GOLANGCI_LINT) run ./...

## test: unit tests (everything except e2e/), offline
test: fixtures
	$(OFFLINE) $(GO) test -race -count=1 $(UNIT_PKGS)

## e2e: the end-to-end suite against the built binary, offline
e2e: build fixtures
	OPENKINO_BIN=$(CURDIR)/$(BIN) $(OFFLINE) $(GO) test -count=1 ./e2e/...

## fixtures: generate the media fixtures now (tests also do it on demand)
fixtures:
	$(GO) test -count=1 -run '^TestMediaFixtures$$' ./internal/testkit >/dev/null

## gen: regenerate sqlc code from the schema and queries (after editing *.sql)
gen: $(SQLC)
	rm -rf $(SQLC_OUT)
	$(SQLC) generate

## gen-check: fail if the generated code is out of date
gen-check: $(SQLC)
	$(SQLC) diff

check: vet lint gen-check static test ui-test e2e

## install: copy the binary to a drive root, e.g. make install ROOT=/mnt/kino
install: build
	@test -n "$(ROOT)" || { echo 'usage: make install ROOT=<drive root>'; exit 1; }
	install -m 0755 $(BIN) $(ROOT)/openkino

tools: $(GOLANGCI_LINT) $(SQLC)

$(GOLANGCI_LINT):
	@mkdir -p $(TOOLS)
	GOBIN=$(TOOLS) $(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	mv $(TOOLS)/golangci-lint $@

$(SQLC):
	@mkdir -p $(TOOLS)
	GOBIN=$(TOOLS) $(GO) install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)
	mv $(TOOLS)/sqlc $@

clean:
	rm -rf bin testdata/gen testdata/gen.tmp
	find web/dist -mindepth 1 ! -name .gitkeep -delete
