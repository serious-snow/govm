.PHONY: build test lint fmt check release-check

VERSION ?= dev
TOOL_RUN ?= mise exec --

build:
	go build -trimpath -ldflags "-s -w -X github.com/serious-snow/govm/cmd.Version=$(VERSION)" -o ./ ./cmds/govm/

test:
	go test ./...

lint:
	$(TOOL_RUN) golangci-lint run

fmt:
	$(TOOL_RUN) golangci-lint fmt

check: test lint
	go mod tidy -diff

release-check:
	$(TOOL_RUN) goreleaser check
