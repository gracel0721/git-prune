.PHONY: build test test-race vet lint cover install clean

GO ?= go
BINARY ?= git-prune

build:
	$(GO) build -o $(BINARY) ./cmd/git-prune

test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...

lint:
	$(GO) vet ./...

cover:
	$(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -html=coverage.out -o coverage.html

install:
	$(GO) install ./cmd/git-prune

clean:
	rm -f $(BINARY) coverage.out coverage.html
