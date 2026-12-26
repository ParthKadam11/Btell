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
	go install mvdan.cc/gofumpt@v0.9.2
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
	go install honnef.co/go/tools/cmd/staticcheck@v0.8.2
	go install github.com/securego/gosec/v2/cmd/gosec@v2.31.0
	go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
