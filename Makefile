ROOT_DIR := $(shell dirname $(realpath $(lastword $(MAKEFILE_LIST))))
branch = $(shell git rev-parse --abbrev-ref HEAD)
# subject of the last commit, quotes removed: they would end the -ldflags string
commitMessage = $(subst ',,$(subst ",,$(shell git log -1 --pretty=%s)))
version = $(shell git describe --tags --always)
commit = $(shell git log --pretty=format:'%h' -n 1)
now = $(shell date "+%Y-%m-%d %T UTC%z")
compiler = $(shell go version)

BIN_DIR = $(ROOT_DIR)/bin
PICFIT_CONFIG_PATH ?= `pwd`/config.json
BIN = $(BIN_DIR)/picfit
SSL_DIR = $(ROOT_DIR)/ssl
APP_DIR = /go/src/github.com/thoas/picfit

export GO111MODULE=on

test: unit

run-server:
	@PICFIT_CONFIG_PATH=$(PICFIT_CONFIG_PATH) $(BIN)

serve:
	@modd

unit:
	go test -v -cover ./...

all: picfit
	@(mkdir -p $(BIN_DIR))

memory-analysis:
	go  build -gcflags="-m -m" .

build:
	@(echo "-> Compiling picfit binary")
	@(mkdir -p $(BIN_DIR))
	go build -ldflags "\
		-X github.com/thoas/picfit/constants.Version=$(version) \
		-X github.com/thoas/picfit/constants.Branch=$(branch) \
		-X github.com/thoas/picfit/constants.Revision=$(commit) \
		-X 'github.com/thoas/picfit/constants.BuildTime=$(now)' \
		-X 'github.com/thoas/picfit/constants.Compiler=$(compiler)'" -o $(BIN_DIR)/picfit ./cmd/picfit/main.go
	@(echo "-> picfit binary created")

format:
	@(go fmt ./...)
	@(go vet ./...)

build-static:
	@(echo "-> Creating release binary...")
	mkdir -p $(BIN_DIR)
	go build -ldflags "\
		-X github.com/thoas/picfit/constants.Version=$(version) \
		-X github.com/thoas/picfit/constants.Branch=$(branch) \
		-X github.com/thoas/picfit/constants.Revision=$(commit) \
		-X 'github.com/thoas/picfit/constants.BuildTime=$(now)' \
		-X 'github.com/thoas/picfit/constants.LatestCommitMessage=$(commitMessage)' \
		-X 'github.com/thoas/picfit/constants.Compiler=$(compiler)' \
		-s -w" -trimpath -o $(BIN_DIR)/picfit ./cmd/picfit/main.go

docker-build-static:
	make build-static


.PNONY: all test format

docker-build:
	@(echo "-> Preparing builder...")
	@(docker build -t picfit-builder -f Dockerfile.build .)
	@(mkdir -p $(BIN_DIR))
	@(docker run --rm -v $(BIN_DIR):$(APP_DIR)/bin picfit-builder)

lint:
	golangci-lint run .
