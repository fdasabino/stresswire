GO ?= go
GOFMT ?= gofmt
CONFIG ?= examples/basic/stresswire.yaml
FUZZ_TIME ?= 5s
FUZZ_PARALLEL ?= 2
BENCH_COUNT ?= 3
BENCH_TIME ?= 1s

.PHONY: build run fmt-check lint test test-unit test-integration test-race fuzz workload benchmark vuln verify

build:
	mkdir -p bin
	$(GO) build -trimpath -o bin/stresswire ./cmd/stresswire

run: build
	./bin/stresswire -config "$(CONFIG)"

fmt-check:
	@files="$$($(GOFMT) -l cmd internal examples tests)" || exit $$?; \
	if test -n "$$files"; then printf '%s\n' "$$files"; exit 1; fi

lint: fmt-check
	$(GO) vet ./...

test: test-unit test-integration

test-unit:
	$(GO) test -timeout 60s ./cmd/... ./internal/... ./examples/...

test-integration:
	$(GO) test -timeout 60s ./tests/integration

test-race:
	$(GO) test -race -timeout 90s ./...

fuzz:
	$(GO) test ./internal/config -run '^$$' -fuzz '^FuzzParse$$' -fuzztime=$(FUZZ_TIME) -parallel=$(FUZZ_PARALLEL)
	$(GO) test ./internal/security -run '^$$' -fuzz '^FuzzRequestTarget$$' -fuzztime=$(FUZZ_TIME) -parallel=$(FUZZ_PARALLEL)

workload:
	$(GO) test -v -count=1 -timeout 60s -run '^TestSyntheticWorkload$$' ./tests/integration

benchmark:
	$(GO) test -run '^$$' -bench . -benchmem -count=$(BENCH_COUNT) -benchtime=$(BENCH_TIME) -timeout 5m ./tests/benchmarks

vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...

verify: lint test test-race fuzz build
