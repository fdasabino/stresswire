GO ?= go
GOFMT ?= gofmt
NODE ?= node
NPM ?= npm
CONFIG ?= examples/basic/stresswire.yaml
STATE_DIR ?= .stresswire
MANAGEMENT_LISTEN ?= 127.0.0.1:8082
FUZZ_TIME ?= 5s
FUZZ_PARALLEL ?= 2
BENCH_COUNT ?= 3
BENCH_TIME ?= 1s
WORKLOAD_COUNT ?= 1

.PHONY: build run run-managed smoke-managed smoke-browser smoke-resilience smoke-cli web-build web-verify fmt-check lint test test-unit test-integration test-race fuzz workload benchmark vuln verify

build:
	mkdir -p bin
	$(GO) build -trimpath -o bin/stresswire ./cmd/stresswire

run: build
	./bin/stresswire -config "$(CONFIG)"

run-managed: build
	mkdir -p -m 700 "$(STATE_DIR)"
	./bin/stresswire -db "$(STATE_DIR)/stresswire.db" -config examples/managed/bootstrap.yaml -management-listen "$(MANAGEMENT_LISTEN)"

smoke-managed: build
	GO="$(GO)" sh examples/managed/smoke.sh

smoke-browser: build
	$(NODE) tests/browser/smoke.mjs

smoke-resilience: build
	GO="$(GO)" sh examples/resilience/smoke.sh

smoke-cli: build
	GO="$(GO)" NODE="$(NODE)" python3 tests/cli/smoke.py
	GO="$(GO)" NODE="$(NODE)" python3 tests/cli/propagation.py
	GO="$(GO)" python3 tests/cli/recipes.py

web-build:
	cd web && $(NPM) run build

web-verify:
	cd web && sh verify.sh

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
	$(GO) test ./internal/management -run '^$$' -fuzz '^FuzzDecodeManagementJSON$$' -fuzztime=$(FUZZ_TIME) -parallel=$(FUZZ_PARALLEL)
	$(GO) test ./internal/management -run '^$$' -fuzz '^FuzzBrowserCredential$$' -fuzztime=$(FUZZ_TIME) -parallel=$(FUZZ_PARALLEL)
	$(GO) test ./internal/management -run '^$$' -fuzz '^FuzzEventCursor$$' -fuzztime=$(FUZZ_TIME) -parallel=$(FUZZ_PARALLEL)

	$(GO) test ./internal/resilience -run '^$$' -fuzz '^FuzzParseSuite$$' -fuzztime=$(FUZZ_TIME) -parallel=$(FUZZ_PARALLEL)

workload:
	$(GO) test -v -count=$(WORKLOAD_COUNT) -timeout 60s -run '^Test(Managed)?SyntheticWorkload$$' ./tests/integration

benchmark:
	$(GO) test -run '^$$' -bench . -benchmem -count=$(BENCH_COUNT) -benchtime=$(BENCH_TIME) -timeout 5m ./tests/benchmarks

vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...

verify: lint test test-race fuzz build
