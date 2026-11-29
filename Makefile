GO ?= go
BIN := bin/patchwire

# Signing identity and notary profile for `make release`. Local, not committed:
# copy release.local.mk.example to release.local.mk and fill it in.
-include release.local.mk

VERSION ?= $(shell git describe --tags --always --dirty)

# The desktop app (Wails v2). Install the CLI once:
#   go install github.com/wailsapp/wails/v2/cmd/wails@latest
WAILS ?= $(shell command -v wails || echo $(HOME)/go/bin/wails)
APP_DIR := cmd/patchwire-app
APP := $(APP_DIR)/build/bin/PatchWire.app

.PHONY: build test lint fmt fmt-check run check app app-dev

build:
	$(GO) build -o $(BIN) ./cmd/patchwire

test:
	$(GO) test ./...

lint:
	$(GO) tool golangci-lint run

fmt:
	$(GO) tool gofumpt -w .

fmt-check:
	@out=$$($(GO) tool gofumpt -l .); \
	if [ -n "$$out" ]; then echo "gofumpt needs to be run on:"; echo "$$out"; exit 1; fi

run:
	$(GO) run ./cmd/patchwire $(ARGS)

check: fmt-check lint test

# app builds PatchWire.app into $(APP). Built in place it finds the repo by
# walking up from the executable (dev mode). A copy in /Applications finds no
# repo and runs in installed mode, on the mods embedded in the binary.
app:
	cd $(APP_DIR) && $(WAILS) build
	@echo "Built $(APP)"

app-dev:
	cd $(APP_DIR) && $(WAILS) dev
