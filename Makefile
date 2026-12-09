BINARY := agys
INSTALL_DIR := $(HOME)/.local/bin

.PHONY: build test vet install clean

build:
	go build -o $(BINARY) ./cmd/agys

test:
	go test -v ./...

vet:
	go vet ./...

install: build
	mkdir -p $(INSTALL_DIR)
	cp $(BINARY) $(INSTALL_DIR)/$(BINARY)

clean:
	rm -f $(BINARY)
