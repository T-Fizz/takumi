BINARY := takumi
MODULE := github.com/tfitz/takumi
BUILD_DIR := build
COVER_DIR := coverage

.PHONY: build test lint install cover cover-html integration-test integration-test-llm benchmark benchmark-llm benchmark-perf benchmark-perf-multi benchmark-iterate test-all clean

build:
	go build -o $(BUILD_DIR)/$(BINARY) ./cmd/takumi


install:
	go install ./cmd/takumi


test:
	go test ./...

lint:
	go vet ./...

cover:
	@mkdir -p $(COVER_DIR)
	go test -coverprofile=$(COVER_DIR)/coverage.out -covermode=atomic ./src/...
	go tool cover -func=$(COVER_DIR)/coverage.out

cover-html: cover
	go tool cover -html=$(COVER_DIR)/coverage.out -o $(COVER_DIR)/coverage.html
	@echo "Coverage report: $(COVER_DIR)/coverage.html"

TESTDATA := testdata

integration-test: build
	sh tests/integration/promptfoo/offline.sh
	go test -count=1 ./tests/integration/mcp

integration-test-llm: build
	@command -v npx >/dev/null 2>&1 || { echo "Error: npx not found. Install Node.js 18+."; exit 1; }
	@test -n "$$ANTHROPIC_API_KEY" || { echo "Error: ANTHROPIC_API_KEY not set."; exit 1; }
	cd tests/integration/promptfoo && TAKUMI_BIN=../../../$(BUILD_DIR)/$(BINARY) $(CURDIR)/tests/integration/promptfoo/node_modules/.bin/promptfoo eval -c promptfooconfig.llm.yaml --no-cache

benchmark: build
	@command -v npx >/dev/null 2>&1 || { echo "Error: npx not found. Install Node.js 18+."; exit 1; }
	cd tests/benchmark && TAKUMI_BIN=../../$(BUILD_DIR)/$(BINARY) $(CURDIR)/tests/integration/promptfoo/node_modules/.bin/promptfoo eval --no-cache

benchmark-llm: build
	@command -v npx >/dev/null 2>&1 || { echo "Error: npx not found. Install Node.js 18+."; exit 1; }
	@test -n "$$ANTHROPIC_API_KEY" || { echo "Error: ANTHROPIC_API_KEY not set."; exit 1; }
	cd tests/benchmark && TAKUMI_BIN=../../$(BUILD_DIR)/$(BINARY) $(CURDIR)/tests/integration/promptfoo/node_modules/.bin/promptfoo eval -c promptfooconfig.llm.yaml --no-cache

benchmark-perf benchmark-perf-multi:
	python3 -B -m unittest discover -s tests/benchmark/perf

benchmark-iterate:
	@echo 'Retired unsafe host runner. See docs/dev/benchmarks.md.' >&2
	@exit 1

test-all: test integration-test benchmark-perf
	sh tests/completion.sh
	PATH="$(CURDIR)/build:$$PATH" sh examples/quickstart/demo.sh
	python3 tests/installer.py
	python3 tests/onboarding.py
	sh tests/sibling-repos.sh

clean:
	rm -rf $(BUILD_DIR) $(COVER_DIR)
