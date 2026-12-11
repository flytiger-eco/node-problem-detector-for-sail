# Makefile for node-problem-detector-for-sail
# Adapts to the docker buildx build flow in CI

BIN_DIR     ?= bin
CTR_ROOT    ?= ctr-root
DOCKERFILE  ?= deployments/docker/Dockerfile
BINARY      ?= node-problem-detector-for-sail
GIT_COMMIT_ID ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)

# ----------------------------------------------------------------------------
# buildx: create a docker buildx multi-arch builder
# ----------------------------------------------------------------------------
.PHONY: buildx
buildx:
	docker buildx create --name multiarch-builder --use 2>/dev/null || true
	docker buildx inspect --bootstrap

# ----------------------------------------------------------------------------
# docker-build-linux-amd64: build the linux/amd64 binary with docker buildx
# CI invocation: make docker-build-linux-amd64 BIN_DIR=./output_bin
# Builds via the Dockerfile builder stage and extracts binaries into BIN_DIR
# ----------------------------------------------------------------------------
.PHONY: docker-build-linux-amd64
docker-build-linux-amd64:
	@echo "=> [docker] building linux/amd64"
	@mkdir -p $(BIN_DIR) $(CTR_ROOT)/amd64
	docker buildx build \
		--build-arg GIT_COMMIT_ID=$(GIT_COMMIT_ID) \
		--target=builder \
		--platform linux/amd64 \
		--output type=local,dest=$(CTR_ROOT)/amd64 \
		-f $(DOCKERFILE) .
	@# Extract binaries from the build artifacts
	cp $(CTR_ROOT)/amd64/usr/bin/$(BINARY) $(BIN_DIR)/$(BINARY)-linux-amd64
	@# Extract mock-related binaries (if any)
	for bin in dmesg-mocker; do \
		if [ -f "$(CTR_ROOT)/amd64/usr/bin/$$bin" ]; then \
			cp $(CTR_ROOT)/amd64/usr/bin/$$bin $(BIN_DIR)/$$bin-linux-amd64; \
		fi; \
	done
	@echo "=> [docker] build finished: $(BIN_DIR)/$(BINARY)-linux-amd64"
	rm -rf $(CTR_ROOT)/amd64

# ----------------------------------------------------------------------------
# build: compile directly locally (no docker; only for macOS dev testing)
# Note: local compilation may fail due to syscall differences; docker-build-linux-amd64 is recommended
# ----------------------------------------------------------------------------
.PHONY: build
build:
	@echo "=> building node-problem-detector-for-sail"
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o $(BIN_DIR)/$(BINARY) ./cmd/

# ----------------------------------------------------------------------------
# clean: remove build artifacts
# ----------------------------------------------------------------------------
.PHONY: clean
clean:
	@echo "=> cleaning build artifacts"
	rm -rf $(BIN_DIR) $(CTR_ROOT)

# ----------------------------------------------------------------------------
# help
# ----------------------------------------------------------------------------
.PHONY: help
help:
	@echo "Available targets:"
	@echo "  build                       compile the binary locally (linux/amd64 only)"
	@echo "  buildx                      create a docker buildx builder"
	@echo "  docker-build-linux-amd64    build the linux/amd64 binary with docker buildx"
	@echo "                              set BIN_DIR to choose the output dir, e.g.: make docker-build-linux-amd64 BIN_DIR=./output_bin"
	@echo "  clean                       clean build artifacts"
