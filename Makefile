GO ?= go
NATIVE_LIB := $(CURDIR)/native/blitz-c/target/release/libblitz.a

.PHONY: build native check vet test integration

check:
	$(GO) run ./scripts/check

native:
	cargo build --manifest-path native/blitz-c/Cargo.toml --release --locked --no-default-features --features tls-ring

build: native
	mkdir -p bin
	@if test "$(NATIVE_LIB)" -nt bin/htmlrender; then rm -f bin/htmlrender; fi
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) build -o bin/htmlrender ./cmd/htmlrender

test: native
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) test -count=1 ./...

vet: native
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) vet ./...

integration: native
	CGO_LDFLAGS="$(NATIVE_LIB) $(CGO_LDFLAGS)" $(GO) test -count=1 -race -tags integration ./tests/integration
	CGO_ENABLED=0 $(GO) test -count=1 -tags integration ./tests/integration/alonabot
