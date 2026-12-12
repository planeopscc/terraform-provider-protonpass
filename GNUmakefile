default: fmt lint install generate

build:
	go build -v ./...

install: build
	go install -v ./...

lint:
	golangci-lint run

# Formats examples and generates docs with Terraform or OpenTofu.
generate:
	cd tools; go generate ./...
	"$(BASH)" scripts/generate-docs.sh

fmt:
	gofmt -s -w -e .

test:
	go test -v -cover -timeout=120s -parallel=10 ./...

testacc:
	TF_ACC=1 go test -v -cover -timeout 120m ./...

# On Windows, "bash" on PATH is usually C:\Windows\System32\bash.exe, which runs
# the script inside WSL (Linux) instead of on Windows. Use Git for Windows' bash.
ifeq ($(OS),Windows_NT)
# git --exec-path is <git root>/<mingw64|mingw32|clangarm64>/libexec/git-core
# (subst, unlike abspath, keeps spaces as in "C:/Program Files/Git").
GIT_EXEC_PATH := $(shell git --exec-path)
BASH ?= $(subst /mingw64/libexec/git-core,/bin/bash.exe,$(subst /mingw32/libexec/git-core,/bin/bash.exe,$(subst /clangarm64/libexec/git-core,/bin/bash.exe,$(GIT_EXEC_PATH))))
else
BASH ?= bash
endif

# Runs the acceptance tests against several pass-cli releases.
# Override the list with PASS_CLI_VERSIONS="2.2.4 latest".
testacc-versions:
	@command -v "$(BASH)" >/dev/null 2>&1 || { echo "bash not found at $(BASH); set BASH=<path to bash>"; exit 1; }
	"$(BASH)" scripts/testacc-versions.sh

.PHONY: fmt lint test testacc testacc-versions build install generate
