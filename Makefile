GO ?= go
NATIVE_LIB := $(CURDIR)/native/blitz-c/target/release/libblitz.a

.PHONY: build native demo test integration

native:
	cargo build --manifest-path native/blitz-c/Cargo.toml --release --locked --no-default-features --features tls-ring

build: native
	mkdir -p bin
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) build -a -o bin/t2i ./cmd/t2i

demo: build
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) run ./demo

test: native
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) test -a ./...

integration: native
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) test -a -race -tags integration ./integration ./httpapi
	cd alonabot && CGO_ENABLED=0 $(GO) test -tags integration ./...
