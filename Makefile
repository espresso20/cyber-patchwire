GO ?= go
BIN := bin/patchwire

.PHONY: build test lint fmt fmt-check run check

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
