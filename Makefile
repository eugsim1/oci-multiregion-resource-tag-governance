SHELL := /usr/bin/env bash
BIN_DIR := bin
BINARIES := namespace-manager compute-tag-manager adb-tag-manager network-tag-manager oke-tag-manager

.PHONY: all test clean $(BINARIES)

all: test $(BINARIES)

test:
	go test ./...

$(BINARIES):
	mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 go build -buildvcs=false -trimpath -o $(BIN_DIR)/$@ ./cmd/$@

clean:
	rm -f $(addprefix $(BIN_DIR)/,$(BINARIES))
