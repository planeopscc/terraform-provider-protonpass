default: fmt lint install generate

build:
	go build -v ./...

install: build
	go install -v ./...

lint:
	golangci-lint run

generate:
	cd tools; go generate ./...

fmt:
	gofmt -s -w -e .

test:
	go test -v -cover -timeout=120s -parallel=10 ./...

testacc:
	TF_ACC=1 go test -v -cover -timeout 120m ./...

# On Windows, "bash" on PATH is usually C:\Windows\System32\bash.exe, which runs
# the script inside WSL (Linux) instead of on Windows. Use Git for Windows' bash.
ifeq ($(OS),Windows_NT)
BASH ?= $(subst /mingw64/libexec/git-core,/bin/bash.exe,$(shell git --exec-path))
else
BASH ?= bash
endif

# Runs the acceptance tests against several pass-cli releases.
# Override the list with PASS_CLI_VERSIONS="2.2.4 latest".
testacc-versions:
	"$(BASH)" scripts/testacc-versions.sh

.PHONY: fmt lint test testacc testacc-versions build install generate
