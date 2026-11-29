GO ?= go
BIN := bin/patchwire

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

# app builds PatchWire.app into $(APP). The repo path is compiled in, so the
# app still finds its folder after it is copied to /Applications.
app:
	cd $(APP_DIR) && $(WAILS) build -ldflags "-X main.builtRepo=$(CURDIR)"
	@echo "Built $(APP)"

app-dev:
	cd $(APP_DIR) && $(WAILS) dev
