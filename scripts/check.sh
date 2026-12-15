#!/bin/sh
# Runs every quality gate. There is no hosted CI: this script must pass
# before any push. Usage: sh scripts/check.sh
set -eu

cd "$(dirname "$0")/.."

GOLANGCI_LINT_VERSION=v2.16.0

echo "==> gofmt"
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "files need gofmt:"
	echo "$unformatted"
	exit 1
fi

echo "==> go vet (host)"
go vet ./...

# The project ships for three operating systems but is developed on one at a
# time; vetting the others catches build-tag and path-handling mistakes.
for target in linux/amd64 darwin/arm64 windows/amd64; do
	echo "==> go vet ($target)"
	GOOS=${target%/*} GOARCH=${target#*/} CGO_ENABLED=0 go vet ./...
done

echo "==> golangci-lint $GOLANGCI_LINT_VERSION"
if command -v golangci-lint >/dev/null 2>&1 && golangci-lint version 2>/dev/null | grep -q "${GOLANGCI_LINT_VERSION#v}"; then
	golangci-lint run
else
	go run "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$GOLANGCI_LINT_VERSION" run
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

echo "==> build (linux, darwin, windows)"
out=$(mktemp -d)
for target in linux/amd64 linux/arm64 darwin/arm64 windows/amd64; do
	GOOS=${target%/*} GOARCH=${target#*/} CGO_ENABLED=0 go build -trimpath -o "$out/" ./cmd/schemasweep
done
rm -rf "$out"

echo "all gates passed"
