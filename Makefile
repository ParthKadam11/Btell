SHELL := /bin/sh

.PHONY: check test lint fmt build tools

check: fmt lint test build

fmt:
	gofumpt -w ./...
	@gofumpt -l ./...

lint:
	go vet ./...
	golangci-lint run
	staticcheck ./...

security:
	gosec -quiet ./...
	govulncheck ./...

test:
	go test -race -count=1 ./...

build:
	go build ./...

tools:
	go install mvdan.cc/gofumpt@latest
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
	go install honnef.co/go/tools/cmd/staticcheck@latest
	go install github.com/securego/gosec/v2/cmd/gosec@latest
	go install golang.org/x/vuln/cmd/govulncheck@latest
