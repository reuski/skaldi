set shell := ["bash", "-euo", "pipefail", "-c"]

binary := "skaldi"
legacy_darwin_go_toolchain := "go" + shell("awk '/^go / {print $2}' go.legacy.mod")
legacy_ldflags := "-X github.com/reuski/skaldi/internal/bootstrap.nodeChannel=latest-v22.x -X github.com/reuski/skaldi/internal/update.assetSuffix=-macos11"
version := shell("git describe --tags --always --dirty 2>/dev/null || echo dev")
ldflags := "-s -w -X main.version=" + version

default: all

all: lint test build

fmt:
	gofmt -w .

fmt-check:
	test -z "$(gofmt -l .)"

lint: fmt-check
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest run
	go vet ./...

test:
	go test -v -race ./internal/...

build:
	go build -ldflags '{{ldflags}}' -o {{binary}} ./cmd/skaldi

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

release-build: release-build-current release-build-legacy-darwin

release-build-current:
	mkdir -p dist
	for pair in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do \
	  GOOS=${pair%/*} GOARCH=${pair#*/} \
	  go build -ldflags '{{ldflags}}' -o dist/skaldi-${pair%/*}-${pair#*/} ./cmd/skaldi; \
	done

release-build-legacy-darwin:
	mkdir -p dist
	for arch in amd64 arm64; do \
	  GOOS=darwin GOARCH=$arch GOTOOLCHAIN={{legacy_darwin_go_toolchain}} \
	  go build -modfile=go.legacy.mod -ldflags '{{ldflags}} {{legacy_ldflags}}' -o dist/skaldi-darwin-$arch-macos11 ./cmd/skaldi; \
	done

clean:
	go clean
	rm -f {{binary}} dist/*
