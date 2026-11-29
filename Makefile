GO ?= go
NATIVE_LIB := $(CURDIR)/native/blitz-c/target/release/libblitz.a

.PHONY: build native test integration

native:
	cargo build --manifest-path native/blitz-c/Cargo.toml --release --locked --no-default-features --features tls-ring

build: native
	mkdir -p bin
	@if test "$(NATIVE_LIB)" -nt bin/t2i; then rm -f bin/t2i; fi
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) build -o bin/t2i ./cmd/t2i

test: native
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) test -count=1 ./...

integration: native
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) test -count=1 -race -tags integration ./tests/integration
	CGO_ENABLED=0 $(GO) test -count=1 -tags integration ./tests/integration/alonabot
