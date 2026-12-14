# 构建原生桥接并执行与 CI 一致的 Go 检查和真实渲染。
GO ?= go
NATIVE_LIB := $(CURDIR)/native/blitz-c/target/release/libblitz.a

.PHONY: build native vet lint test integration

native:
	cargo build --manifest-path native/blitz-c/Cargo.toml --release --locked --no-default-features --features tls-ring

build: native
	mkdir -p bin
	@if test "$(NATIVE_LIB)" -nt bin/h2i; then rm -f bin/h2i; fi
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) build -o bin/h2i ./cmd/h2i

test: native
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) test -count=1 ./...

vet: native
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) vet ./...

lint: native
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" golangci-lint run --build-tags integration,container ./...

integration: native
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) test -count=1 -race -tags integration ./tests/integration ./engine/chromium
