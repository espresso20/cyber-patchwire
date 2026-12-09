GO ?= go
BIN := bin/patchwire

# Signing identity and notary profile for `make release`. Local, not committed:
# copy release.local.mk.example to release.local.mk and fill it in.
-include release.local.mk

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

# What the program reports as its version. A clean vX.Y.Z tag becomes X.Y.Z, and
# anything else keeps the git describe text, which the program treats as a
# development build. TEAM_ID is set only by make release, from SIGN_IDENTITY.
VERSION_PKG := github.com/espresso20/cyber-patchwire/internal/version
GO_VERSION := $(shell echo '$(VERSION)' | sed -E 's/^v([0-9]+\.[0-9]+\.[0-9]+)$$/\1/')
TEAM_ID ?=
LDFLAGS := -X $(VERSION_PKG).Version=$(GO_VERSION)$(if $(TEAM_ID), -X $(VERSION_PKG).TeamID=$(TEAM_ID))

# The desktop app (Wails v2). Install the CLI once:
#   go install github.com/wailsapp/wails/v2/cmd/wails@latest
WAILS ?= $(shell command -v wails || echo $(HOME)/go/bin/wails)
APP_DIR := cmd/patchwire-app
APP := $(APP_DIR)/build/bin/PatchWire.app

.PHONY: linux-app install-linux build test lint fmt fmt-check run check app app-dev release publish redscript-linux release-linux

build:
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/patchwire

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
	cd $(APP_DIR) && $(WAILS) build -ldflags "$(LDFLAGS)"
	@echo "Built $(APP)"

app-dev:
	cd $(APP_DIR) && $(WAILS) dev

# release builds, signs (Developer ID, hardened runtime), notarises and staples
# PatchWire.app, and notarises the CLI. Outputs go to dist/. Needs
# release.local.mk (see README, "Releasing").
DIST := dist
CLI_BIN := $(BIN)
APP_ZIP := $(DIST)/PatchWire-$(VERSION)-macos-arm64.zip
CLI_ZIP := $(DIST)/patchwire-cli-$(VERSION)-macos-arm64.zip
NOTARIZE_ZIP := $(DIST)/PatchWire-notarize.zip

# The Team ID is the text in the last parentheses of SIGN_IDENTITY.
RELEASE_TEAM_ID := $(shell echo '$(SIGN_IDENTITY)' | sed -nE 's/.*\(([A-Za-z0-9]+)\)[^()]*$$/\1/p')

release:
	@sh tools/release-guard.sh "$(VERSION)" $(APP_DIR)/wails.json
	@if [ -z "$(SIGN_IDENTITY)" ] || [ -z "$(NOTARY_PROFILE)" ]; then \
		echo "Set SIGN_IDENTITY and NOTARY_PROFILE in release.local.mk (see release.local.mk.example)."; \
		exit 1; \
	fi
	@if [ -z "$(RELEASE_TEAM_ID)" ]; then \
		echo "SIGN_IDENTITY needs the Team ID in parentheses at the end, like Developer ID Application: Your Name (TEAMID)."; \
		exit 1; \
	fi
	$(MAKE) app build TEAM_ID=$(RELEASE_TEAM_ID)
	set -e; \
	mkdir -p $(DIST); \
	rm -f $(APP_ZIP) $(CLI_ZIP) $(NOTARIZE_ZIP); \
	codesign --force --options runtime --timestamp --sign "$(SIGN_IDENTITY)" $(APP); \
	codesign --force --options runtime --timestamp --sign "$(SIGN_IDENTITY)" $(CLI_BIN); \
	codesign --verify --strict --verbose=2 $(APP); \
	codesign --verify --strict --verbose=2 $(CLI_BIN); \
	ditto -c -k --keepParent $(APP) $(NOTARIZE_ZIP); \
	out=$$(xcrun notarytool submit $(NOTARIZE_ZIP) --keychain-profile "$(NOTARY_PROFILE)" --wait 2>&1) || true; \
	echo "$$out"; \
	id=$$(echo "$$out" | awk '/^ *id:/ {print $$2; exit}'); \
	status=$$(echo "$$out" | awk '/^ *status:/ {print $$2; exit}'); \
	if [ "$$status" != "Accepted" ]; then \
		echo "App notarisation not accepted (status: $$status, id: $$id). Log:"; \
		xcrun notarytool log "$$id" --keychain-profile "$(NOTARY_PROFILE)" || true; \
		exit 1; \
	fi; \
	xcrun stapler staple $(APP); \
	ditto -c -k --keepParent $(APP) $(APP_ZIP); \
	rm -f $(NOTARIZE_ZIP); \
	ditto -c -k $(CLI_BIN) $(CLI_ZIP); \
	out=$$(xcrun notarytool submit $(CLI_ZIP) --keychain-profile "$(NOTARY_PROFILE)" --wait 2>&1) || true; \
	echo "$$out"; \
	id=$$(echo "$$out" | awk '/^ *id:/ {print $$2; exit}'); \
	status=$$(echo "$$out" | awk '/^ *status:/ {print $$2; exit}'); \
	if [ "$$status" != "Accepted" ]; then \
		echo "CLI notarisation not accepted (status: $$status, id: $$id). Log:"; \
		xcrun notarytool log "$$id" --keychain-profile "$(NOTARY_PROFILE)" || true; \
		exit 1; \
	fi; \
	spctl -a -vvv -t exec $(APP); \
	xcrun stapler validate $(APP); \
	ls -l $(APP_ZIP) $(CLI_ZIP) | awk '{print $$5, $$9}'

# publish checks the release is ready and prints the gh command. It runs it
# only after you answer y. See tools/publish.sh.
publish:
	@sh tools/publish.sh $(DIST)

# --- Linux -----------------------------------------------------------------
# PatchWire runs on Linux too, for the Windows game under Steam's Proton
# (docs/LINUX.md). `make build` and `make check` work there as they are.

# The redscript version the Linux build installs (setup.LinuxRelease).
REDSCRIPT_VERSION ?= 1.0.5

# redscript-linux builds scc and libscc_lib.so from the redscript tag and zips
# them into dist/. Needs Rust and libclang.
redscript-linux:
	sh tools/redscript-linux.sh $(REDSCRIPT_VERSION) $(DIST)

LINUX_TAR := $(DIST)/patchwire-cli-$(VERSION)-linux-amd64.tar.gz

# linux-app builds the CLI and the desktop app for Linux into bin/. The app
# links the system's GTK 3 and WebKitGTK 4.1 (gtk3-devel and
# webkit2gtk4.1-devel to build). install-linux copies both to PREFIX/bin and
# adds the app to Steam for Game Mode.
LINUX_APP_TAGS := desktop,production,webkit2_41
PREFIX ?= $(HOME)/.local

linux-app:
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/patchwire ./cmd/patchwire
	$(GO) build -trimpath -tags $(LINUX_APP_TAGS) -ldflags "$(LDFLAGS)" -o bin/patchwire-app ./cmd/patchwire-app

install-linux: linux-app
	install -Dm755 bin/patchwire $(PREFIX)/bin/patchwire
	install -Dm755 bin/patchwire-app $(PREFIX)/bin/patchwire-app
	$(PREFIX)/bin/patchwire add-to-steam $(STEAM_FLAGS)

# release-linux builds the Linux CLI (static, amd64) and packs it into dist/.
# Like release, it wants HEAD on a clean vX.Y.Z tag.
release-linux:
	@sh tools/release-guard.sh "$(VERSION)" $(APP_DIR)/wails.json
	mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/linux/patchwire ./cmd/patchwire
	tar -C $(DIST)/linux -czf $(LINUX_TAR) patchwire
	rm -rf $(DIST)/linux
	sha256sum $(LINUX_TAR)
