SHELL := /bin/sh

.PHONY: matrix smoke-claude smoke-codex

matrix:
	go run ./cmd/runner matrix
	python scripts/reference.py

check-capture:
	go run ./cmd/btell check --capture $(CAPTURE)

web:
	cd web && npm ci && npm run build

site: matrix
	cd web && npm run dev

smoke-claude:
	pwsh -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-claude.ps1

smoke-codex:
	pwsh -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-codex.ps1

.PHONY: check test lint fmt build tools

check: fmt lint test build

fmt:
	gofumpt -w ./...
	test -z "$$(gofumpt -l ./...)"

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
