SHELL := /bin/bash
BIN := bin
HELPER_SRC := helpers/findmy-helper/main.swift
HELPER_BIN := $(BIN)/findmy-helper
GO_BIN := $(BIN)/findmy
FACE_SRC := helpers/face-detect/face-detect.swift
FACE_BIN := $(BIN)/face-detect

# Stable code-signing identity. When this identity exists in the keychain, the
# built binaries are signed with it so their TCC designated requirement is
# cdhash-independent — Screen Recording / Accessibility grants then survive
# rebuilds instead of breaking on every `make` (ad-hoc signing pins the cdhash).
# Create it once with a self-signed code-signing cert named CODESIGN_ID.
# If the identity is absent (e.g. CI, another machine), binaries stay ad-hoc.
CODESIGN_ID ?= findmy-cli-signing

define codesign_stable
	@if security find-certificate -c "$(CODESIGN_ID)" >/dev/null 2>&1; then \
		codesign -f -s "$(CODESIGN_ID)" -i com.findmy-cli.$(notdir $(1)) "$(1)" \
			&& echo "signed $(1) with $(CODESIGN_ID)"; \
	else \
		echo "note: identity '$(CODESIGN_ID)' not in keychain — $(1) left ad-hoc"; \
	fi
endef

.PHONY: all build helper face-detect clean install

all: build

build: helper $(GO_BIN)

helper: $(HELPER_BIN)

face-detect: $(FACE_BIN)

$(HELPER_BIN): $(HELPER_SRC)
	@mkdir -p $(BIN)
	swiftc -O -o $@ $<
	$(call codesign_stable,$@)

$(FACE_BIN): $(FACE_SRC)
	@mkdir -p $(BIN)
	swiftc -O -framework AVFoundation -framework CoreML -o $@ $<

# AdaFace model management
FACE_MODEL_DIR := /opt/homebrew/share/face-detect
FACE_INSTALL_SCRIPT := helpers/face-detect/scripts/install-models.sh

face-detect-model: face-detect-models-ir18

face-detect-models-ir18:
	@$(FACE_INSTALL_SCRIPT) ir18

face-detect-models-ir50:
	@$(FACE_INSTALL_SCRIPT) ir50

face-detect-models: face-detect-models-ir18 face-detect-models-ir50

face-detect-models-status:
	@$(FACE_INSTALL_SCRIPT) status

$(GO_BIN): $(shell find cmd internal -name '*.go') go.mod
	@mkdir -p $(BIN)
	go build -o $@ ./cmd/findmy
	$(call codesign_stable,$@)

clean:
	rm -rf $(BIN)

install: build $(FACE_BIN) face-detect-model
	cp $(GO_BIN) $(HELPER_BIN) $(FACE_BIN) /usr/local/bin/

# Reinstall over Homebrew without sudo. Run `make claim` once first.
BREW_BIN := $(shell brew --cellar findmy-cli 2>/dev/null)/0.1.0/bin

reinstall: build
	@if [ -w "$(BREW_BIN)/findmy" ] 2>/dev/null; then \
		cp $(GO_BIN) $(BREW_BIN)/findmy && cp $(HELPER_BIN) $(BREW_BIN)/findmy-helper && echo "Installed to $(BREW_BIN)"; \
	else \
		echo "error: $(BREW_BIN) not writable. Run 'make claim' once (needs sudo)."; exit 1; \
	fi

# One-time: make Homebrew binaries writable so reinstall works without sudo.
claim:
	chmod u+w "$(BREW_BIN)/findmy" "$(BREW_BIN)/findmy-helper"
	@echo "Done — 'make reinstall' now works without sudo."
