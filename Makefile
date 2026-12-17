BINARY := fitr
LDFLAGS := -s -w
BUILD_FLAGS := -trimpath
CGO := 0
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64
DIST_ASSETS := \
	fitr-linux-amd64 \
	fitr-linux-arm64 \
	fitr-darwin-amd64 \
	fitr-darwin-arm64 \
	fitr-windows-amd64.exe \
	fitr-windows-arm64.exe \
	LICENSE \
	NOTICE \
	THIRD_PARTY_NOTICES.md

.PHONY: all build test coverage vet fmt fmt-check lint dist dist-checksums clean install spec-sync screenshots

all: fmt vet test build

## spec/ at the repo root is canonical; go:embed cannot reach outside a package
## directory, so a copy lives beside the code that embeds it. This target keeps
## the copies honest, and drift tests in internal/eval and internal/device fail
## the build when they diverge.
spec-sync:
	@rm -rf internal/eval/tasks internal/device/profiles
	@mkdir -p internal/eval/tasks internal/device/profiles
	@cp -r spec/tasks/. internal/eval/tasks/
	@cp spec/version.json internal/eval/tasks/version.json
	@cp -r spec/profiles/. internal/device/profiles/
	@echo "spec synced"

build:
	CGO_ENABLED=$(CGO) go build $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" -o $(BINARY) ./cmd/fitr

test:
	go test ./... -count=1

coverage:
	sh scripts/check-coverage.sh 80

vet:
	go vet ./...

fmt:
	gofmt -l -w .

fmt-check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }

lint:
	golangci-lint run ./...

## dist cross-compiles every supported target. No runtime, no interpreter,
## no package manager on the user's machine -- that is the whole argument.
dist:
	@rm -rf dist
	@mkdir -p dist
	@set -e; for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=""; \
		if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		echo "  $$os/$$arch"; \
		CGO_ENABLED=$(CGO) GOOS=$$os GOARCH=$$arch go build $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" \
			-o dist/$(BINARY)-$$os-$$arch$$ext ./cmd/fitr; \
	done
	@cp LICENSE NOTICE THIRD_PARTY_NOTICES.md dist/
	@ls -lh dist/

## Keep the manifest in one target so release, CI, and native acceptance cannot
## silently publish different candidate sets.
dist-checksums:
	@cd dist && sha256sum $(DIST_ASSETS) > SHA256SUMS
	@test "$$(wc -l < dist/SHA256SUMS | tr -d ' ')" -eq "$$(printf '%s\n' $(DIST_ASSETS) | wc -l | tr -d ' ')"

install: build
	CGO_ENABLED=$(CGO) go install $(BUILD_FLAGS) -ldflags="$(LDFLAGS)" ./cmd/fitr

clean:
	rm -rf dist $(BINARY) $(BINARY).exe

## Regenerate the README's terminal images from mock data through the real
## display code paths - screenshots that cannot drift from the renderer.
screenshots:
	@go run ./cmd/fitr screenshots docs/assets
