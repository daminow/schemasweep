SHELL := /bin/sh
GO ?= go
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/daminow/schemasweep/internal/version.Version=$(VERSION)
GOLANGCI_LINT_VERSION ?= v2.16.0

.PHONY: build test race lint fuzz bench golden integration check clean

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/schemasweep ./cmd/schemasweep

test:
	$(GO) test -count=1 ./...

race:
	$(GO) test -race -count=1 ./...

lint:
	$(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run

fuzz:
	$(GO) test ./internal/sqlscan -run '^$$' -fuzz FuzzSplit -fuzztime 60s

bench:
	$(GO) test ./... -run '^$$' -bench . -benchmem

golden:
	$(GO) test ./internal/engine -run TestGolden -update

integration:
	docker compose -f docker-compose.test.yml up -d --wait
	$(GO) test -tags integration -count=1 ./...

check:
	sh scripts/check.sh

clean:
	rm -rf bin .schemasweep
