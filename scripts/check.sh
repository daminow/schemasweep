#!/bin/sh
# Runs every gate CI runs. Usage: sh scripts/check.sh
set -eu

cd "$(dirname "$0")/.."

echo "==> gofmt"
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "files need gofmt:"
	echo "$unformatted"
	exit 1
fi

echo "==> go vet"
go vet ./...

echo "==> golangci-lint"
if command -v golangci-lint >/dev/null 2>&1; then
	golangci-lint run
else
	echo "golangci-lint not installed; skipped (CI runs it)"
fi

echo "==> go test"
if [ "$(go env CGO_ENABLED)" = "1" ]; then
	go test -race -count=1 ./...
else
	go test -count=1 ./...
fi

echo "==> golden determinism"
go test -count=2 ./internal/engine -run TestGolden

echo "==> fuzz smoke"
go test ./internal/sqlscan -run '^$' -fuzz FuzzSplit -fuzztime 10s

echo "==> build"
CGO_ENABLED=0 go build -trimpath -o "${TMPDIR:-/tmp}/schemasweep-check" ./cmd/schemasweep

echo "all gates passed"
