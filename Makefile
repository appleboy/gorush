EXECUTABLE := gorush
GO ?= go
# Developer tools (golangci-lint, air, protoc plugins) are pinned in go.tools.mod
# and run via `go tool`, so they never leak into the main go.mod.
TOOLS_MOD := -modfile=go.tools.mod
GOFILES := $(shell find . -name "*.go" -type f -not -path "./node_modules/*")
TAGS ?= sqlite
LDFLAGS ?= -X main.version=$(VERSION) -X main.commit=$(COMMIT)

# protoc-gen-js must match the google-protobuf version used by rpc/example/node
GRPC_TOOLS=1.13.1
PROTOC_GEN_JS=4.0.3

ifneq ($(shell uname), Darwin)
	EXTLDFLAGS = -extldflags "-static" $(null)
else
	EXTLDFLAGS =
endif

ifneq ($(DRONE_TAG),)
	VERSION ?= $(DRONE_TAG)
else
	VERSION ?= $(shell git describe --tags --always || git rev-parse --short HEAD)
endif

COMMIT ?= $(shell git rev-parse --short HEAD)

.PHONY: all help init install build test test-unit coverage clean rebuild version
.PHONY: lint fmt dev install-tools tools-update mod-tidy mod-verify
.PHONY: generate_proto generate_proto_go generate_proto_js
.PHONY: build_linux_amd64 build_linux_i386 build_linux_arm64 build_linux_arm build_linux_lambda
.PHONY: build_darwin_amd64 build_darwin_arm64 build_darwin_lambda

## all: build the gorush binary (default)
all: build

## help: print this help message
help:
	@echo 'Usage: make [target]'
	@echo ''
	@sed -n 's/^## //p' $(MAKEFILE_LIST) | column -t -s ':' | sed -e 's/^/  /'

## init: check the FCM_CREDENTIAL and FCM_TEST_TOKEN environment variables
init:
	@echo "==> Check FCM_CREDENTIAL and FCM_TEST_TOKEN"
ifeq ($(FCM_CREDENTIAL),)
	@echo "Missing FCM_CREDENTIAL Parameter"
	@exit 1
endif
ifeq ($(FCM_TEST_TOKEN),)
	@echo "Missing FCM_TEST_TOKEN Parameter"
	@exit 1
endif
	@echo "Already set FCM_CREDENTIAL and FCM_TEST_TOKEN."

## install: install the gorush binary to $GOPATH/bin
install: $(GOFILES)
	$(GO) install -v -tags '$(TAGS)' -ldflags '$(EXTLDFLAGS)-s -w $(LDFLAGS)'
	@echo "\n==>\033[32m Installed gorush to $(shell $(GO) env GOPATH)/bin/gorush\033[m"

## build: build the gorush binary to release/gorush
build: $(EXECUTABLE)

.PHONY: $(EXECUTABLE)
$(EXECUTABLE): $(GOFILES)
	$(GO) build -v -tags '$(TAGS)' -ldflags '$(EXTLDFLAGS)-s -w $(LDFLAGS)' -o release/$@

## test: run the full test suite with race detector (requires FCM credentials)
test: init test-unit

## test-unit: run tests without the FCM credential check (FCM tests fail without them)
test-unit:
	@$(GO) test -v -race -cover -tags '$(TAGS)' -coverprofile coverage.txt ./... && echo "\n==>\033[32m Ok\033[m\n" || exit 1

## coverage: open the test coverage report in browser
coverage:
	@test -f coverage.txt || $(MAKE) test-unit
	$(GO) tool cover -html=coverage.txt

# Cross-compile helper: $(call xbuild,GOOS,GOARCH,TAGS,OUTDIR[,EXTRA_ENV])
define xbuild
	CGO_ENABLED=0 GOOS=$(1) GOARCH=$(2) $(5) $(GO) build -trimpath -tags '$(3)' -ldflags '$(EXTLDFLAGS)-s -w $(LDFLAGS)' -o release/$(1)/$(4)/$(EXECUTABLE)
endef

## build_linux_amd64: build the gorush binary for linux amd64
build_linux_amd64:
	$(call xbuild,linux,amd64,$(TAGS),amd64)

## build_linux_i386: build the gorush binary for linux i386
build_linux_i386:
	$(call xbuild,linux,386,$(TAGS),i386)

## build_linux_arm64: build the gorush binary for linux arm64
build_linux_arm64:
	$(call xbuild,linux,arm64,$(TAGS),arm64)

## build_linux_arm: build the gorush binary for linux arm (GOARM=7)
build_linux_arm:
	$(call xbuild,linux,arm,$(TAGS),arm,GOARM=7)

## build_linux_lambda: build the gorush binary for AWS Lambda (linux amd64)
build_linux_lambda:
	$(call xbuild,linux,amd64,lambda,lambda)

## build_darwin_amd64: build the gorush binary for darwin amd64
build_darwin_amd64:
	$(call xbuild,darwin,amd64,$(TAGS),amd64)

## build_darwin_arm64: build the gorush binary for darwin arm64
build_darwin_arm64:
	$(call xbuild,darwin,arm64,$(TAGS),arm64)

## build_darwin_lambda: build the gorush binary for lambda (darwin amd64)
build_darwin_lambda:
	$(call xbuild,darwin,amd64,lambda,lambda)

## clean: remove build artifacts, coverage and local db files
clean:
	$(GO) clean -x -i ./...
	find . -name coverage.txt -delete
	find . -name '*.tar.gz' -delete
	find . -name '*.db' -delete
	-rm -rf release dist .cover

## rebuild: clean and build
rebuild: clean build

## install-tools: download the developer tools pinned in go.tools.mod
install-tools:
	$(GO) mod download $(TOOLS_MOD)

## tools-update: upgrade all tools in go.tools.mod to latest (then sync CI golangci-lint version)
tools-update:
	$(GO) get $(TOOLS_MOD) tool

## mod-tidy: tidy go.mod (go.tools.mod is managed via `go get -modfile=go.tools.mod -tool`)
mod-tidy:
	$(GO) mod tidy

## mod-verify: verify module dependencies
mod-verify:
	$(GO) mod verify
	$(GO) mod verify $(TOOLS_MOD)

## generate_proto_js: generate the proto file for nodejs
generate_proto_js:
	npm install --prefix . --no-save --no-package-lock grpc-tools@$(GRPC_TOOLS) protoc-gen-js@$(PROTOC_GEN_JS)
	protoc -I rpc/proto rpc/proto/gorush.proto --js_out=import_style=commonjs,binary:rpc/example/node/ --grpc_out=grpc_js:rpc/example/node/ --plugin=protoc-gen-js="node_modules/.bin/protoc-gen-js" --plugin=protoc-gen-grpc="node_modules/.bin/grpc_tools_node_protoc_plugin"

## generate_proto_go: generate the proto file for golang
generate_proto_go:
	protoc -I rpc/proto rpc/proto/gorush.proto \
		--plugin=protoc-gen-go="$$($(GO) tool $(TOOLS_MOD) -n protoc-gen-go)" \
		--plugin=protoc-gen-go-grpc="$$($(GO) tool $(TOOLS_MOD) -n protoc-gen-go-grpc)" \
		--go_out=rpc/proto \
		--go-grpc_out=require_unimplemented_servers=false:rpc/proto

## generate_proto: generate both Go and JS proto files
generate_proto: generate_proto_go generate_proto_js

## dev: run gorush with hot reload (air)
dev:
	$(GO) tool $(TOOLS_MOD) air --build.cmd "make" --build.bin release/gorush

## version: print version information
version:
	@echo "Version: $(VERSION)"
	@echo "Commit: $(COMMIT)"
	@echo "Go Version: $(shell $(GO) version)"

## lint: run golangci-lint
lint:
	$(GO) tool $(TOOLS_MOD) golangci-lint run ./...

## fmt: format code using golangci-lint
fmt:
	$(GO) tool $(TOOLS_MOD) golangci-lint fmt ./...
