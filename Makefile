SHELL := /bin/bash

MODULE      := github.com/igun997/deploy-everything
VERSION     ?= $(shell git describe --tags --exact-match 2>/dev/null || echo dev)
COMMIT      ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_DATE  ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS := -s -w \
	-X $(MODULE)/internal/version.Version=$(VERSION) \
	-X $(MODULE)/internal/version.Commit=$(COMMIT) \
	-X $(MODULE)/internal/version.Date=$(BUILD_DATE)

DIST      := dist
IMAGE     ?= ghcr.io/igun997/deploy-everything
CLI_IMAGE ?= ghcr.io/igun997/deploy-everything-cli
PLATFORMS ?= linux/amd64,linux/arm64

.PHONY: help
help: ## Show targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "};{printf "  \033[36m%-18s\033[0m %s\n",$$1,$$2}'

.PHONY: tidy
tidy: ## go mod tidy
	go mod tidy

.PHONY: vet
vet: ## go vet
	go vet ./...

.PHONY: fmt-check
fmt-check: ## Fail if gofmt would change files
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

.PHONY: test
test: ## Run tests (integration tests skip without EASYPANEL_* env)
	go test ./... -count=1

.PHONY: build
build: ## Build both binaries for host platform into dist/
	mkdir -p $(DIST)
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(DIST)/deploy-everything .
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(DIST)/grpc-server ./cmd/grpc-server

.PHONY: build-cross
build-cross: ## Cross-compile release binaries for all platforms
	@mkdir -p $(DIST)
	@set -e; for p in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do \
		os=$${p%/*}; arch=$${p#*/}; ext=""; [ "$$os" = "windows" ] && ext=".exe"; \
		echo "-> $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags '$(LDFLAGS)' \
			-o $(DIST)/deploy-everything_$${os}_$${arch}$$ext .; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags '$(LDFLAGS)' \
			-o $(DIST)/grpc-server_$${os}_$${arch}$$ext ./cmd/grpc-server; \
	done

.PHONY: docker
docker: ## Build server image locally (tag: dev)
	docker build --target server \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg BUILD_DATE=$(BUILD_DATE) \
		-t $(IMAGE):dev .

.PHONY: docker-cli
docker-cli: ## Build CLI image locally (tag: dev)
	docker build --target cli \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg BUILD_DATE=$(BUILD_DATE) \
		-t $(CLI_IMAGE):dev .

.PHONY: docker-buildx
docker-buildx: ## Multi-arch server image (needs buildx; add PUSH=1 to push)
	docker buildx build --target server --platform $(PLATFORMS) \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg BUILD_DATE=$(BUILD_DATE) \
		-t $(IMAGE):$(VERSION) $(if $(PUSH),--push,--load) .

.PHONY: clean
clean: ## Remove build output
	rm -rf $(DIST)
