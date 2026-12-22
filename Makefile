VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo.Version=$(VERSION)

.PHONY: build test lint deps mutation all
build:
	go build -ldflags "$(LDFLAGS)" -o bin/mcp-opensearch ./cmd/mcp-opensearch

test:
	go test -race ./...

lint:
	go vet ./...
	golangci-lint run

# Internal packages must keep pointing downward. `metrics` in particular imports
# nothing from this module, which is what makes the fanout counter in `opensearch`
# and the hook adapter in `mcpserver` possible at all. See the Global Constraints.
# The guards skip a package that does not exist yet, so this target works from Task 1 on.
deps:
	@if [ -d internal/metrics ]; then \
	  out=$$(go list -deps ./internal/metrics | grep 'go-opensearch-mcp' | grep -v '/internal/metrics$$' || true); \
	  if [ -n "$$out" ]; then echo "internal/metrics must not import project packages:"; echo "$$out"; exit 1; fi; \
	fi
	@if [ -d internal/opensearch ]; then \
	  out=$$(go list -deps ./internal/opensearch | grep 'go-opensearch-mcp/internal' | grep -v '/internal/opensearch$$' | grep -v '/internal/config$$' | grep -v '/internal/buildinfo$$' || true); \
	  if [ -n "$$out" ]; then echo "internal/opensearch may only import internal/config and internal/buildinfo:"; echo "$$out"; exit 1; fi; \
	fi

all: lint deps test build

mutation:
	@if ! command -v gremlins >/dev/null 2>&1; then \
	  echo "gremlins not found on PATH; install it (mise, brew, or the release page)"; exit 1; \
	fi; \
	gremlins unleash ./internal/...
