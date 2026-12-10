BINARY := agys
INSTALL_DIR := $(HOME)/.local/bin
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

.PHONY: build test vet install screenshots clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/agys

test:
	go test -v ./...

vet:
	go vet ./...

install: build
	mkdir -p $(INSTALL_DIR)
	install -m 755 $(BINARY) $(INSTALL_DIR)/$(BINARY).tmp
	mv -f $(INSTALL_DIR)/$(BINARY).tmp $(INSTALL_DIR)/$(BINARY)

screenshots:
	go test -tags screenshots -count=1 -v -run TestGenerateScreenshots ./internal/tui

clean:
	rm -f $(BINARY)
