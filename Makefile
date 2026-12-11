# Ledit Testing and Build Makefile
# Provides clear commands for different types of tests and builds

.PHONY: help test test-unit test-unit-lowmem test-race test-smoke test-cli-e2e test-acp-e2e test-wasm test-desktop-smoke test-all test-ci test-coverage \
       clean build build-all install build-version build-ui deploy-ui build-wasm \
       verify-ui-embedded test-webui lint lint-fix lint-go lint-go-new check-file-size dev build-webui-dist build-webui-dist-local \
       verify-dist verify-dist-local automate-run studio-providers build-spaces-package

# Default target
help:
	@echo "Ledit Testing and Build Commands:"
	@echo ""
	@echo "  make test-unit        - Run unit tests (fast, no dependencies)"
	@echo "  make test-unit-lowmem - Run unit tests in ~4GB RAM (no -race, low parallelism)"
	@echo "  make test-race        - Run unit tests with race detector (required CI check)"
	@echo "  make test-smoke       - Run smoke tests (basic functionality)"
	@echo "  make test-cli-e2e     - Drive the REPL in a pty and check the rendered screen"
	@echo "  make test-acp-e2e     - Drive `sprout agent --acp` over stdio and assert the session updates it emits"
	@echo "  make test-wasm        - Run the browser WASM bridge tests (cmd/wasm) under Node"
	@echo "  make test-desktop-smoke - Run desktop Electron smoke tests"
	@echo "  make test-all         - Run unit + smoke tests"
	@echo "  make test-coverage    - Run unit tests with coverage check (fails if < 40%)"
	@echo "  make clean            - Clean test artifacts"
	@echo ""
	@echo "Build Commands:"
	@echo "  make build            - Build sprout binary only"
	@echo "  make build-all        - Full build (UI + WASM + binary + spaces package)"
	@echo "  make install          - Build and install to ~/.local/bin/sprout"
	@echo "  make build-fast       - Fast incremental build (skips unchanged UI)"
	@echo "  make build-version    - Build with version information"
	@echo "  make build-llm-server  - Build local LLM server (mlx)"
	@echo "  make build-llm-download - Build model download helper (mlx)"
	@echo "  make build-ui         - Build React web UI only"
	@echo "  make deploy-ui        - Build and deploy React UI (incremental)"
	@echo "  make build-wasm       - Build WASM shell module"
	@echo "  make verify-ui-embedded - Fail if embedded UI assets are stale"
	@echo "  make test-webui       - Test React web UI server"
	@echo "  make lint             - Lint frontend code"
	@echo "  make lint-fix         - Auto-fix frontend linting issues"
	@echo "  make lint-go          - Lint Go code (golangci-lint, full repo)"
	@echo "  make lint-go-new      - Lint Go code for new code only (CI gate)"
	@echo "  make check-file-size  - Enforce the 500-line-per-file budget (CI gate)"
	@echo "Distribution Bundles:"
	@echo "  make build-webui-dist       - Build cloud-mode distributable WebUI bundle"
	@echo "  make build-webui-dist-local - Build local-mode distributable WebUI bundle"
	@echo "  make build-cloud            - Build cloud-mode binary (sprout-cloud)"
	@echo "  make verify-dist            - Verify cloud-mode dist bundle serves correctly"
	@echo "  make verify-dist-local      - Verify local-mode dist bundle serves correctly"
	@echo ""
	@echo "Automation:"
	@echo "  make automate-run WORKFLOW=<file>    - Run automate workflow under a renamed binary"
	@echo "                                         (sprout-automate) so pkill -f sprout inside"
	@echo "                                         the workflow can't kill itself."
	@echo "                                         Pass flags via AUTOMATE_ARGS=\"--yes --budget-usd 5\""
	@echo ""
	@echo "Local LLM (MLX):"
	@echo "  make local-model              - Download the recommended model for this machine's RAM"
	@echo "  make local-llm                - Build and run the local LLM server (auto-selects by RAM)"
	@echo "  make local-llm-status         - Check if the local LLM server is up (curl /health)"
	@echo ""
	@echo "Version Management:"
	@echo "  ./scripts/version-manager.sh build    - Build with version info"
	@echo ""
	@echo "Examples:"
	@echo "  make test-unit                    # Quick feedback loop"
	@echo "  make test-all                     # Pre-release validation"
	@echo "  make build-version                # Build with version info"
	@echo "  make deploy-ui                    # Build and deploy React UI"
	@echo "  make verify-ui-embedded          # Ensure embedded UI is current"
	@echo "  make test-webui                   # Test React web UI server"

# Copy tree-sitter grammar blobs from the gotreesitter module cache into
# pkg/ast/grammars/bin/ (gitignored).  Required before any go build / go test
# because pkg/ast/grammars_embed.go references them via //go:embed.  See
# SP-058 for the design rationale.
.PHONY: prepare-grammars
prepare-grammars:
	@bash scripts/prepare-grammars.sh

# Test parallelism knobs. Peak test-suite memory is roughly
#   (TEST_P concurrent test binaries) x (per-binary working set, inflated by
#   the race detector's ~5-10x shadow memory). Measured per-package peaks with
#   -race: pkg/agent_tools 940MB, pkg/agent 910MB, cmd
#   and pkg/webui ~645MB. With internal -parallel multiplying inside each
#   binary, the Go defaults (-p / -parallel = GOMAXPROCS) peak this suite at
#   30-40GB. TEST_P=2 keeps -race runs inside ~10GB (fits a 16GB laptop);
#   TEST_P=4 needs 24GB+ headroom. Drop -race (see test-unit-lowmem) and the
#   whole suite fits ~4GB. Override on the CLI, e.g.
#   `make test-unit TEST_P=8 TEST_PARALLEL=8` or `make test-unit TEST_RACE=`.
TEST_RACE     ?= -race
TEST_P        ?= 2
TEST_PARALLEL ?= 4

# Unit Tests - Fast, no external dependencies
test-unit: prepare-grammars
	@echo "Running unit tests (race=$(TEST_RACE) -p $(TEST_P) -parallel $(TEST_PARALLEL))..."
	@bash -lc 'set -o pipefail; \
	go test $(TEST_RACE) -tags "browser grammar_blobs_external" ./pkg/... ./cmd/... -v -timeout=300s -short -p $(TEST_P) -parallel $(TEST_PARALLEL) -coverprofile=/tmp/sprout-unit-coverage.out > /tmp/sprout-test-unit.log 2>&1; \
	status=$$?; \
	if [ $$status -ne 0 ]; then \
		echo ""; \
		echo "Unit tests failed. Last 200 lines:"; \
		tail -n 200 /tmp/sprout-test-unit.log || true; \
		echo ""; \
		echo "Failing packages:"; \
		grep -naE "^(FAIL|--- FAIL:|panic:)" /tmp/sprout-test-unit.log || true; \
		exit $$status; \
	fi'
	@echo "Running the mockup module's tests (its own module, ./mockup)..."
	@cd mockup && go test $(TEST_RACE) ./... -timeout=120s

# Unit Tests, minimal memory footprint - drops the race detector (its ~5-10x
# shadow memory is the single biggest multiplier) and tightens parallelism so
# the entire suite completes inside ~4GB RAM. Verified to pass under a hard
# `systemd-run -p MemoryMax=4G -p MemorySwapMax=0` cap. Use on memory-constrained
# machines or when -race isn't needed; CI/`test-coverage` still run with -race.
test-unit-lowmem:
	@$(MAKE) test-unit TEST_RACE= TEST_P=4 TEST_PARALLEL=2

# Race Detector Tests — explicit -race run for CI gating.
# Uses tighter parallelism than test-unit to stay within memory limits
# on CI runners (race detector inflates memory ~5-10x).
test-race: prepare-grammars
	@echo "Running tests with race detection (-race -p 2 -parallel 4)..."
	@bash -lc 'set -o pipefail; \
	go test -race -tags "browser grammar_blobs_external" ./pkg/... ./cmd/... -v -timeout=120s -p 2 -parallel 4 > /tmp/sprout-test-race.log 2>&1; \
	status=$$?; \
	if [ $$status -ne 0 ]; then \
		echo ""; \
		echo "Race tests failed. Last 200 lines:"; \
		tail -n 200 /tmp/sprout-test-race.log || true; \
		echo ""; \
		echo "Failing packages:"; \
		grep -nE "^(FAIL|--- FAIL:|WARNING: DATA RACE|panic:)" /tmp/sprout-test-race.log || true; \
		exit $$status; \
	fi'

# Smoke Tests - Basic functionality check
test-smoke:
	@echo "Running smoke tests..."
	cd smoke_tests && chmod +x run_api_test.sh && ./run_api_test.sh

# CLI end-to-end tests: drive the built REPL (agent --mock-llm) in a pty and
# assert the rendered screen. Opt-in because they launch the binary.
test-cli-e2e: build
	@echo "Running CLI end-to-end tests..."
	SPROUT_CLI_E2E=1 SPROUT_E2E_BIN=$(CURDIR)/sprout go test ./test/clie2e/ -count=1

# ACP end-to-end tests: drive `sprout agent --acp` over stdio and assert the
# session updates the agent emits (diff/plan/status). Opt-in because they
# launch the binary.
test-acp-e2e: build
	@echo "Running ACP end-to-end tests..."
	SPROUT_ACP_E2E=1 SPROUT_E2E_BIN=$(CURDIR)/sprout go test ./test/acp-e2e/ -count=1

# WASM bridge tests - cmd/wasm is js/wasm only; Go's Node runner executes it.
# The harness exports multi-KB SPROUT_* prompt strings (SPROUT_TASK_PROMPT and
# friends); the Node wasm_exec.js runner copies argv+env into the WASM data
# section and fails with "total length of command line and environment
# variables exceeds limit". Those prompts are irrelevant to the bridge tests,
# so strip them before running (SPROUT_WASM_AGENT_TIMEOUT is left intact -
# it is a legitimate user override read by cmd/wasm).
test-wasm:
	@echo "Running WASM bridge tests..."
	@(unset SPROUT_SYSTEM_PROMPT_CORE SPROUT_TASK_PROMPT SPROUT_TASK_PROMPT_GZ SPROUT_TOOL_ALLOWLIST; \
		PATH="$$PATH:$$(go env GOROOT)/lib/wasm" GOOS=js GOARCH=wasm \
		go test -p 1 -tags "grammar_blobs_external osusergo" ./cmd/wasm/)

# Desktop Electron Smoke Tests - Run with Playwright under xvfb
test-desktop-smoke:
	@echo "Running desktop Electron smoke tests..."
	@which xvfb-run >/dev/null 2>&1 || ( echo "Error: xvfb-run not found. Install xvfb (e.g., sudo apt-get install xvfb)."; exit 1 )
	xvfb-run --auto-servernum --server-args="-screen 0 1280x720x24" npx playwright test --config=playwright.config.js

# Test All (except expensive e2e)
test-all: test-unit test-smoke
	@echo "All tests completed"

# Clean test artifacts
clean:
	@echo "Cleaning test artifacts..."
	rm -rf testing/
	rm -f e2e_results.csv
	rm -f /tmp/sprout-coverage.out /tmp/sprout-unit-coverage.out /tmp/sprout-coverage-func.txt
	rm -f /tmp/sprout-test-coverage.log /tmp/sprout-test-unit.log
	find . -name "*.test" -delete
	find . -name "test_failure_*.log" -delete

# Starter templates are embedded whole into the WASM binary, so an npm
# install inside one ends up inside the artifact: the platform-specific
# native binaries in node_modules take the binary from ~60 MB to hundreds
# of megabytes and add tens of minutes of brotli. They are gitignored and
# regenerated when a starter is used, so removing them is always safe.
clean-starters:
	@echo "Removing node_modules from starter templates..."
	@find pkg/starters/data -name node_modules -type d -prune -exec rm -rf {} +
	@echo "Done."
.PHONY: clean-starters

# Quick test for development (just unit tests)
test: test-unit

# CI-friendly test (unit only — integration suite removed)
test-ci: test-unit
	@echo "CI tests completed"

# Coverage Check - Run tests with coverage and enforce minimum threshold
# Note: timeout is the per-test-binary cap, not the wall clock. -race slows
# pkg/agent enough that 10m wasn't enough; 20m gives headroom.
#
# Packages with no *_test.go files are excluded from the coverage run. Go's
# coverage tooling (go tool covdata) crashes on Windows (STATUS_DLL_INIT_FAILED,
# 0xC000013A) and errors on some Linux toolchains ("no such tool covdata") when
# invoked against a package that has no test files. These packages contribute
# 0% coverage regardless, so excluding them is a no-op for the coverage number
# while making the run cross-platform stable.
#
# Set TEST_COVER=no to run tests without coverage instrumentation. The CI
# workflow uses this on Windows, where Go 1.25's coverage merge crashes at
# the OS level (STATUS_DLL_INIT_FAILED) — an unrecoverable process kill that
# no shell-level error handling can catch. Coverage is still collected on
# ubuntu/macos, which is sufficient for the threshold check.
test-coverage: prepare-grammars
	@echo "Running unit tests (race=$(TEST_RACE), cover=$(TEST_COVER))..."
	@bash -lc 'set -o pipefail; \
	test_pkgs=$$(go list -tags "browser grammar_blobs_external" ./pkg/... ./cmd/... | while read pkg; do \
		test_files=$$(go list -tags "browser grammar_blobs_external" -f "{{.TestGoFiles}}" "$$pkg"); \
		[ "$$test_files" = "[]" ] || echo "$$pkg"; \
	done); \
	cover_flag=""; \
	[ "$(TEST_COVER)" = "no" ] || cover_flag="-coverprofile=/tmp/sprout-coverage.out"; \
	verbose_flag=""; \
	[ "$(TEST_VERBOSE)" = "1" ] && verbose_flag="-v"; \
	go test $(TEST_RACE) -tags "browser grammar_blobs_external" $$test_pkgs -timeout=1200s -p $(TEST_P) -parallel $(TEST_PARALLEL) $$cover_flag $$verbose_flag > /tmp/sprout-test-coverage.log 2>&1; \
	status=$$?; \
	if [ $$status -ne 0 ]; then \
		echo ""; \
		if grep -qaE "WARNING: DATA RACE" /tmp/sprout-test-coverage.log; then \
			echo "DATA RACE detected — full race reports (last 800 lines of log):"; \
			tail -n 800 /tmp/sprout-test-coverage.log || true; \
			exit $$status; \
		fi; \
		if grep -qaE "^[[:space:]]*--- FAIL" /tmp/sprout-test-coverage.log; then \
			echo "Tests failed. Failing test names:"; \
			grep -aE "^[[:space:]]*--- FAIL" /tmp/sprout-test-coverage.log | head -40 || true; \
			echo ""; \
			echo "Failure detail (5 lines before / 25 after each failure):"; \
			grep -aB5 -A25 -E "^[[:space:]]*--- FAIL" /tmp/sprout-test-coverage.log | head -400 || true; \
			echo ""; \
			echo "Last 100 lines of test log:"; \
			tail -n 100 /tmp/sprout-test-coverage.log || true; \
			exit $$status; \
		fi; \
		if grep -qaE "requires cgo|no such tool covdata|STATUS_DLL_INIT_FAILED" /tmp/sprout-test-coverage.log; then \
			echo "ERROR: the Go toolchain cannot run this coverage run (see log)."; \
			grep -aE "requires cgo|no such tool covdata|STATUS_DLL_INIT_FAILED" /tmp/sprout-test-coverage.log | head -10 || true; \
			echo ""; \
			echo "Last 100 lines of test log:"; \
			tail -n 100 /tmp/sprout-test-coverage.log || true; \
			exit $$status; \
		fi; \
		if grep -qaE "\[build failed\]|cannot find package" /tmp/sprout-test-coverage.log; then \
			echo "ERROR: a package failed to build (build failure, not a coverage-tooling crash)."; \
			echo "Failing packages and build errors:"; \
			grep -aE "\[build failed\]|cannot find package" /tmp/sprout-test-coverage.log | head -40 || true; \
			echo ""; \
			echo "Last 100 lines of test log:"; \
			tail -n 100 /tmp/sprout-test-coverage.log || true; \
			exit $$status; \
		fi; \
		echo "ERROR: go test exited with status $$status, but no --- FAIL lines were found in the log."; \
		echo "That means the run crashed outside a test (an unknown tooling or build issue — not a"; \
		echo "go test test-failure, which would be reported above). A crashed run collects no"; \
		echo "coverage data, so it cannot prove the coverage threshold — failing instead of passing."; \
		echo "On Windows, use TEST_COVER=no (that skips coverage and still requires tests to pass)."; \
		echo ""; \
		echo "Failing packages and their exit status:"; \
		grep -aE "^FAIL|^exit status|panic:|test killed|got SIGQUIT" /tmp/sprout-test-coverage.log | head -40 || true; \
		echo ""; \
		echo "Kernel OOM evidence (empty means the binary was not OOM-killed):"; \
		sudo dmesg -T 2>/dev/null | grep -iE "out of memory|oom-kill|killed process" | tail -5 || true; \
		echo ""; \
		echo "Log lines that are neither ok-rows nor progress, first 30:"; \
		grep -avE "^ok |^=== |^--- PASS|^--- SKIP|^    --- |^ Elapsed|^=== RUN|^[[:space:]]*$$" /tmp/sprout-test-coverage.log | head -30 || true; \
		echo ""; \
		echo "Last 100 lines of test log:"; \
		tail -n 100 /tmp/sprout-test-coverage.log || true; \
		exit $$status; \
	fi; \
	if [ "$(TEST_COVER)" = "no" ]; then \
		echo ""; \
		echo "Coverage disabled (TEST_COVER=no). Tests completed."; \
		exit 0; \
	fi; \
	echo ""; \
	echo "Generating coverage report..."; \
	if [ ! -f /tmp/sprout-coverage.out ]; then \
		echo "ERROR: Coverage file /tmp/sprout-coverage.out not found after a successful test run."; \
		echo "Coverage cannot be verified, so this run fails. Set TEST_COVER=no to skip coverage."; \
		exit 1; \
	elif ! go tool cover -func=/tmp/sprout-coverage.out > /tmp/sprout-coverage-func.txt 2>/dev/null; then \
		echo "ERROR: Coverage file is corrupt or incomplete (go tool cover failed)."; \
		echo "This can happen when go test crashes during coverage merge on some platforms."; \
		echo "Coverage cannot be verified, so this run fails. Set TEST_COVER=no to skip coverage."; \
		exit 1; \
	else \
		go tool cover -func=/tmp/sprout-coverage.out > /tmp/sprout-coverage-func.txt; \
	fi; \
	total_coverage=$$(awk "/^total:/ {gsub(/[\r%]/,\"\",\$$NF); print \$$NF}" /tmp/sprout-coverage-func.txt); \
	if [ -z "$${total_coverage}" ]; then \
		echo "ERROR: Failed to extract coverage information from /tmp/sprout-coverage-func.txt."; \
		exit 1; \
	fi; \
	if ! echo "$${total_coverage}" | grep -qE "^[0-9]+\.?[0-9]*$$"; then \
		echo "ERROR: Invalid coverage value \"$${total_coverage}\"."; \
		exit 1; \
	fi; \
	echo ""; \
	echo "Total coverage: $${total_coverage}%"; \
	min_coverage=$${min_coverage:-40}; \
	if awk "BEGIN {exit !($${total_coverage} < $${min_coverage})}"; then \
		echo ""; \
		echo "ERROR: Coverage ($${total_coverage}%) is below minimum threshold ($${min_coverage}%)"; \
		echo "Packages with lowest coverage:"; \
		awk "!/^total:/ {print \$$NF, \$$0}" /tmp/sprout-coverage-func.txt | sort -n | head -10 | awk "{\$$1=\"\"; print substr(\$$0,2)}"; \
		exit 1; \
	fi; \
	echo ""; \
	echo "Coverage check passed: $${total_coverage}% >= $${min_coverage}%"'

# Build sprout binary.
# MLX (local LLM) is a runtime-optional dependency on Darwin-arm64: sinter
# dlopens the MLX C library at runtime, so building no longer requires
# mlx-c — the binary works everywhere and the local LLM degrades gracefully
# when the library is absent (brew install mlx-c enables it).
BUILD_TAGS := grammar_blobs_external

# Vite bundles for webui + the spaces package hold the full module graph
# in one process and OOM at Node's default ~1.2 GB heap on low-memory
# machines (Termux/Android), crashing `deploy-ui` with
# "FATAL ERROR: Ineffective mark-compacts near heap limit". 8 GB matches
# the vitest-worker precedent in webui/vite.config.ts; the ceiling is a
# limit, not a reservation, so it is harmless on larger machines.
# Respect a caller-provided NODE_OPTIONS (env or make command line).
NODE_OPTIONS ?= --max-old-space-size=8192
export NODE_OPTIONS

build: prepare-grammars
	@echo "Building sprout (tags: $(BUILD_TAGS))..."
	GO111MODULE=on go build -tags $(BUILD_TAGS) -o sprout .
	@echo "Build completed"

# Install sprout binary and llm_server (if built) to common locations.
# Removes the destination before each cp rather than overwriting it in
# place: macOS caches a binary's code-signature validity per (device,
# inode), so cp'ing new content onto the same inode as a previous build can
# leave that cache stale — every exec of the file then gets SIGKILLed with
# "Taskgated Invalid Signature" until it's replaced at a fresh inode
# (rm+cp, same effect as an atomic rename here since these are same-volume
# copies into a directory only this install step writes to).
install: build build-spaces-package
	@echo "Installing sprout..."
	@mkdir -p ~/.local/bin ~/go/bin
	rm -f ~/.local/bin/sprout && cp sprout ~/.local/bin/sprout
	rm -f ~/go/bin/sprout && cp sprout ~/go/bin/sprout 2>/dev/null || true
	@# Copy llm_server alongside sprout if it exists (built via make build-llm-server)
	@if [ -f llm_server ]; then \
		rm -f ~/.local/bin/llm_server && cp llm_server ~/.local/bin/llm_server 2>/dev/null || true; \
		rm -f ~/go/bin/llm_server && cp llm_server ~/go/bin/llm_server 2>/dev/null || true; \
		echo "Installed llm_server alongside sprout"; \
	else \
		echo "Note: llm_server not built — run 'make build-llm-server' for local LLM support"; \
	fi
	@echo "Install completed"

# Run an automate workflow under a renamed binary so the workflow's own
# process tree (parent + child coordinator) shows up in `ps` as
# `sprout-automate` instead of `sprout`. The Playwright fixture still
# spawns `./sprout` for the e2e test backend — that one is the only
# process matching `pkill -f sprout` and it's the one the workflow
# legitimately owns, so a coder that tries to "clean up stale sprout
# processes" can only ever reach its own test backend.
#
# Usage:
#   make automate-run WORKFLOW=workflow.json
#   make automate-run WORKFLOW=workflow.json AUTOMATE_ARGS="--yes --budget-usd 5"
#   make automate-run WORKFLOW=automate/workflow.json   # dir prefix is stripped
#
# We use Make variables (not positional args) because Make parses
# `--flag` before any rule runs and rejects unknown options, and because
# positional args like `workflow.json` would compete with Make's built-in
# implicit rules (looking for a `.c → .json` compiler chain). The
# variable form sidesteps both: args reach the recipe intact and never
# enter Make's target-search machinery.
#
# The cp (not mv) is critical: test/webui/fixtures/sprout.ts hardcodes
# the on-disk path `./sprout` for the test backend. The renamed copy
# propagates through `os.Executable()` in cmd/automate.go (line ~320)
# to the child coordinator, so the whole automation tree inherits the
# new argv[0] without any code changes.
.PHONY: automate-run

automate-run: build
	@if [ -z "$(WORKFLOW)" ]; then \
		echo "Usage: make automate-run WORKFLOW=<workflow-file> [AUTOMATE_ARGS=\"...\"]"; \
		echo "Example: make automate-run WORKFLOW=workflow.json"; \
		echo ""; \
		echo "Available workflows:"; \
		ls automate/*.json 2>/dev/null | sed 's|automate/|  |' || echo "  (none)"; \
		exit 1; \
	fi
	@cp sprout sprout-automate
	@chmod +x sprout-automate
	@echo "Renamed sprout → sprout-automate (covered by existing 'sprout-*' gitignore rule)"
	@echo "Running workflow as sprout-automate (workflow=$(notdir $(WORKFLOW)), extra=$(AUTOMATE_ARGS))"
	@./sprout-automate automate run $(notdir $(WORKFLOW)) $(AUTOMATE_ARGS)

# ---------------------------------------------------------------------------
# Local LLM (MLX) — see docs/LOCAL_LLM.md for the full guide.
# ---------------------------------------------------------------------------

# Download the model the catalog recommends for this machine's RAM.
local-model:
	@echo "Downloading recommended local model..."
	@[ "$$(go env GOOS)-$$(go env GOARCH)" = "darwin-arm64" ] || { echo "local models require Apple Silicon (darwin/arm64)"; exit 1; }
	go run ./cmd/llm_download

# Build and run the local LLM server (auto-selects the best installed model
# for this machine's RAM; serves OpenAI-compatible API on 127.0.0.1:18081).
local-llm:
	@echo "Building local LLM server..."
	go build -tags mlx -o llm_server ./cmd/llm_server
	@echo "Starting local LLM server on http://127.0.0.1:18081 ..."
	@./llm_server -port 18081

# Build the local LLM server binary (used by sprout's auto-discovery).
build-llm-server:
	@echo "Building llm_server binary..."
	go build -tags mlx -o llm_server ./cmd/llm_server

# Build the model download helper binary.
build-llm-download:
	@echo "Building llm_download binary..."
	go build -tags mlx -o llm_download ./cmd/llm_download

# Check whether the local LLM server is up and which model it loaded.
local-llm-status:
	@curl -s -m 5 http://127.0.0.1:18081/health || echo "local LLM server is not running (start it with 'make local-llm')"

# Build sprout binary with parallel compilation and cache
build-parallel: prepare-grammars
	@echo "Building sprout (parallel, tags: $(BUILD_TAGS))..."
	GO111MODULE=on GOFLAGS="-p=8" go build -tags $(BUILD_TAGS) -o sprout .
	@echo "Build completed"

# Build with version information
build-version:
	@echo "Building sprout with version information..."
	./scripts/version-manager.sh build
	@echo "Versioned build completed"

# React Web UI Commands

# Check if React UI needs rebuild (incremental build support)
check-needs-react-rebuild:
	@bash scripts/check-needs-react-rebuild.sh

# Lint frontend code
lint:
	@echo "Linting frontend code..."
	@cd webui && npm run lint && npm run format:check && npm run type-check && echo "Lint completed successfully"
	@echo "Validating docs/CONSUMPTION_GUIDE.md against packages/ui..."
	@node docs/__tests__/consumption-guide.test.js
	@echo "Validating the @sprout-foundry/spaces build artifact..."
	@node docs/__tests__/spaces-package.test.js

# Auto-fix frontend linting issues
lint-fix:
	@echo "Auto-fixing frontend linting issues..."
	@cd webui && npm run lint:fix && npm run format && echo "Lint fix completed"

# Go lint via golangci-lint (config: .golangci.yml). Full-repo run surfaces
# the historical backlog; CI gates on lint-go-new so it doesn't block PRs.
# GOMAXPROCS=2 keeps the run inside ~2GB on small machines.
GOLANGCI_LINT_VERSION ?= v2.13.2
# golangci-lint 2.13.2 bundles a go/packages that cannot decode a newer Go's
# export data ("version 5 is greater than maximum supported version 4"), so on
# a machine whose installed Go is newer than go.mod's toolchain every package
# fails to typecheck. Pin the run to go.mod's toolchain — read from the file
# rather than repeated here, so a toolchain bump cannot leave lint behind.
GOLANGCI_LINT_GOTOOLCHAIN ?= $(shell sed -n 's/^toolchain //p' go.mod)
.PHONY: lint-go lint-go-new
lint-go: prepare-grammars
	@command -v golangci-lint >/dev/null 2>&1 || go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	@GOTOOLCHAIN=$(GOLANGCI_LINT_GOTOOLCHAIN) GOMAXPROCS=2 golangci-lint run ./...

# New-code gate: only issues introduced after NEW_FROM_REV (default HEAD~1).
# CI passes the PR base ref via NEW_FROM_REV so merge commits work.
lint-go-new: prepare-grammars
	@command -v golangci-lint >/dev/null 2>&1 || go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	@rev="$(NEW_FROM_REV)"; [ -z "$$rev" ] && rev="HEAD~1"; \
	GOTOOLCHAIN=$(GOLANGCI_LINT_GOTOOLCHAIN) GOMAXPROCS=2 golangci-lint run --new-from-rev="$$rev" ./...

check-file-size:
	@bash scripts/check-file-size.sh

# Quality gates
.PHONY: vet fmt-check vulncheck
vet: prepare-grammars
	go vet ./...
	cd mockup && go vet ./...

# Reachable-vulnerability scan. Reports only advisories the code actually
# calls, so a clean run is a real signal rather than a dependency-count
# report. Pinned to go.mod's toolchain for the same reason as lint-go.
GOVULNCHECK_VERSION ?= latest
vulncheck:
	@command -v govulncheck >/dev/null 2>&1 || go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
	@GOTOOLCHAIN=$(GOLANGCI_LINT_GOTOOLCHAIN) govulncheck ./...

fmt-check:
	@gofmt_bin="$$(scripts/gofmt-toolchain.sh)"; \
	unformatted=$$("$$gofmt_bin" -l pkg/ cmd/ internal/ 2>/dev/null); \
	if [ -n "$$unformatted" ]; then \
		echo "❌ gofmt found unformatted files:"; \
		echo "$$unformatted"; \
		exit 1; \
	else \
		echo "✅ all Go files are gofmt-clean"; \
	fi

# Install the pre-commit hook (fast staged-file format/lint gates).
# The hook runs gofmt/prettier/eslint on staged files only — it mirrors the
# CI gates (fmt-check, format:check, lint) without the slow full-suite steps.
# Run once after clone: `make install-hooks`.
.PHONY: install-hooks
install-hooks:
	@mkdir -p .git/hooks
	@cp scripts/pre-commit .git/hooks/pre-commit
	@chmod +x .git/hooks/pre-commit
	@echo "✅ Installed pre-commit hook (.git/hooks/pre-commit) — staged-file gofmt/prettier/eslint gates"

# Build React web UI only (doesn't deploy to Go static)
# Root npm ci installs every workspace (packages/events, packages/ui, webui);
# the @sprout/* packages are then built explicitly because their `prepare`
# script was removed in 61ba3f17 and webui resolves their `exports` from
# `dist/` at Vite-bundle time.
#
# The dep-existence check covers the cases where webui's direct deps
# aren't yet hoisted to the workspace root. 'vite' and 'isomorphic-git'
# are workspace-install sentinels; 'buffer' is a direct dep added in
# 3edba290 (SP-120) for the Buffer polyfill in webui/src/index.tsx —
# without an explicit check it stays nested inside
# isomorphic-git/node_modules/... and Vite falls through to the
# __vite-browser-external stub, failing with "Buffer is not exported".
build-ui:
	@echo "Building React web UI with Vite..."
	@if [ ! -d webui ]; then \
		echo "Error: webui directory not found"; \
		exit 1; \
	fi
	@if [ ! -d node_modules/vite ] || [ ! -d node_modules/isomorphic-git ] || [ ! -d node_modules/buffer ]; then \
		echo "WebUI deps missing — running npm ci..."; \
		npm ci || { echo "npm ci failed" >&2; exit 1; }; \
	fi
	@npm run build -w @sprout/events  || { echo "@sprout/events build failed" >&2; exit 1; }
	@npm run build -w @sprout/ui      || { echo "@sprout/ui build failed" >&2; exit 1; }
	@npm run build -w sprout-webui     || { echo "sprout-webui build failed" >&2; exit 1; }
	@echo "React web UI build completed in webui/dist/"

# Build React web UI and deploy to Go static directory (for embedding)
# Optimized: skips React build if source files haven't changed
#
# Every step uses '|| exit 1' so a WebUI build failure propagates as
# a non-zero recipe exit code; make build-all then stops before the
# Go binary step, instead of embedding whatever stale assets are in
# pkg/webui/static/ from a prior good run. See SP-120 for rationale.
deploy-ui:
	@echo "Checking if React UI needs rebuild..."
	@if bash scripts/check-needs-react-rebuild.sh; then \
		echo "Building React web UI with Vite..."; \
		if [ ! -d node_modules/vite ] || [ ! -d node_modules/isomorphic-git ] || [ ! -d node_modules/buffer ]; then \
			echo "WebUI deps missing — running npm ci..."; \
			npm ci || { echo "npm ci failed" >&2; exit 1; }; \
		fi; \
		npm run build -w @sprout/events  || { echo "@sprout/events build failed" >&2; exit 1; } && \
		npm run build -w @sprout/ui      || { echo "@sprout/ui build failed" >&2; exit 1; } && \
		npm run build -w sprout-webui     || { echo "sprout-webui build failed" >&2; exit 1; } && \
		echo "React web UI build completed in webui/dist/" && \
		node scripts/build-webui-embed.mjs --no-build || { echo "embed copy failed" >&2; exit 1; }; \
	else \
		echo "React UI is up-to-date, skipping rebuild"; \
		echo "Deploying existing React build to Go static directory..."; \
		cd "$(CURDIR)" && node scripts/build-webui-embed.mjs --no-build || { echo "embed copy failed" >&2; exit 1; }; \
	fi
	@echo "React web UI deployed to pkg/webui/static/"
	@echo "Build artifacts in pkg/webui/static/ are now embedded at compile time."

verify-ui-embedded:
	@echo "Verifying embedded UI assets are available..."
	@test -d pkg/webui/static || ( echo "pkg/webui/static/ does not exist. Run 'make deploy-ui'."; exit 1 )
	@test -f pkg/webui/static/index.html || ( echo "pkg/webui/static/index.html is missing. Run 'make deploy-ui'."; exit 1 )
	@echo "Embedded UI assets are available (served from pkg/webui/static/ in production)"

# Test React web UI server
test-webui:
	@echo "Building and testing React web UI server..."
	@if [ ! -f "test/test_webserver" ]; then \
		echo "Building test web server..."; \
		go build -o test/test_webserver ./test/; \
	fi
	@echo "Starting React web UI test server on port 8801..."
	@echo "Open http://localhost:8801 to test the UI"
	@echo "Press Ctrl+C to stop the server"
	cd test && ./test_webserver

# Run vitest unit tests for the webui (React component layer with jsdom)
test-webui-vitest:
	@echo "Running webui vitest tests..."
	@cd webui && npx vitest run --reporter=verbose

# Regenerate the cloud-backend endpoint tables in docs/CLOUD_BACKEND_CONTRACT.md
# from webui's cloudEndpointRegistry. --check mode (exit 1 when stale) is the
# CI gate.
gen-cloud-endpoints:
	@npx tsx scripts/gen-cloud-endpoints.mjs
gen-cloud-endpoints-check:
	@npx tsx scripts/gen-cloud-endpoints.mjs --check

# Build WASM shell module (sprout.wasm + wasm_exec.js)
build-wasm: prepare-grammars
	@echo "Building WASM shell module..."
	@./scripts/build-wasm.sh
	@echo "WASM shell module build completed"

# Build cloud-mode distributable WebUI bundle (sets VITE_SPROUT_MODE=cloud)
build-webui-dist:
	@echo "Building cloud-mode WebUI distribution..."
	@node scripts/build-webui-dist.mjs --mode cloud
	@echo "Cloud-mode distribution ready in dist/cloud/"

# Build local-mode distributable WebUI bundle (sets VITE_SPROUT_MODE=local)
build-webui-dist-local:
	@echo "Building local-mode WebUI distribution..."
	@node scripts/build-webui-dist.mjs --mode local
	@echo "Local-mode distribution ready in dist/local/"

# Verify cloud-mode dist bundle can be served from static HTTP server
verify-dist:
	@echo "Verifying cloud-mode dist bundle..."
	@bash scripts/verify-dist-bundle.sh dist/cloud

# Verify local-mode dist bundle can be served from static HTTP server
verify-dist-local:
	@echo "Verifying local-mode dist bundle..."
	@bash scripts/verify-dist-bundle.sh dist/local

# Export endpoint manifest (for Foundry Service Worker sync)
export-endpoint-manifest:
	@node scripts/export-endpoint-manifest.mjs

# Regenerate the STUDIO_PROVIDERS snapshot in the studio bridge from the
# provider registry (pkg/agent_providers/configs/*.json + providercatalog),
# then re-sync the kept-identical iOS/Android mirror copies so CI's
# check-sync gate stays green. The generator rewrites ONLY the
# `var STUDIO_PROVIDERS = [...];` line; everything else is preserved
# byte-for-byte. Run from the sprout repo root.
.PHONY: studio-providers
studio-providers:
	@echo "Regenerating STUDIO_PROVIDERS snapshot..."
	@go run ./cmd/generate_studio_providers -bridge ../sprout-studio/shared/studio-bridge.js
	@echo "Syncing studio-bridge.js mirrors (iOS + Android)..."
	@cp ../sprout-studio/shared/studio-bridge.js ../sprout-studio/ios/App/sprout-studio/Bridge/studio-bridge.js
	@cp ../sprout-studio/shared/studio-bridge.js ../sprout-studio/android/app/src/main/assets/studio-bridge.js
	@echo "Done. Review with: git -C ../sprout-studio diff shared/studio-bridge.js"

# Build the @sprout-foundry/spaces package (the hosted artifact, SP-160
# §160e): the Vite library build that emits dist/index.js + its lazily loaded
# chunks + the type declarations. `deploy-ui` builds the workspace packages it
# federates (@sprout/events, @sprout/ui) first, so this depends on it and
# inputs are edge-driven — an unchanged tree rebuilds nothing.
#
# The artifact assertions (docs/__tests__/spaces-package.test.js) run from
# `make lint` and from the `install` step below, so the built dist is always
# checked before it is used.
build-spaces-package: deploy-ui build-wasm
	@echo "Building @sprout-foundry/spaces package..."
	@npm run build -w @sprout-foundry/spaces || { echo "@sprout-foundry/spaces build failed" >&2; exit 1; }
	@echo "Validating the @sprout-foundry/spaces build artifact..."
	@node docs/__tests__/spaces-package.test.js
	@echo "@sprout-foundry/spaces package build completed in packages/spaces/dist/"

# Full development build: UI + WASM + Go binary + the hosted package
# Optimized: skips React rebuild if source files haven't changed
#
# Order matters: build-wasm refreshes webui/public/wasm/sprout.wasm
# which Vite copies verbatim into webui/dist/ on the deploy-ui step.
# Running deploy-ui BEFORE build-wasm would embed the previous WASM
# blob into pkg/webui/static and ship it inside the Go binary, leaving
# users on the prior turn's WASM until the next full build.
#
# build-spaces-package comes last (and itself depends on deploy-ui for the
# @sprout/events + @sprout/ui dists its library build federates): the signed
# binary is produced before the artifact assertions run, and the step sits on
# the same edge-driven build-deploy-ui prerequisite, so the default local
# build still rebuilds only what changed.
build-all: build-wasm deploy-ui build build-spaces-package
	@echo "Full build completed: React UI + WASM shell + Go binary + spaces package"

# Generate the shared Go→TS type contract at webui/src/types/generated.ts.
#
# SP-034-5a (the actual generator wiring) is deferred — until that
# lands, this target is a verification-only no-op. It looks for the
# `@ts-generated` marker comments on the canonical Go types and warns
# if any are missing or if the TS file is out of sync (lexical hint
# only; not a full schema check). When tygo or an equivalent generator
# is wired up, replace the body below with the actual emit command.
generate-ts-types:
	@echo "[gen-ts] Verifying @ts-generated markers on canonical Go types..."
	@grep -lr "@ts-generated" pkg/webui pkg/events 2>/dev/null | sed 's/^/[gen-ts]   marked: /' || echo "[gen-ts]   (no @ts-generated markers found yet)"
	@test -f webui/src/types/generated.ts || { echo "[gen-ts] webui/src/types/generated.ts missing — hand-author it from the marked Go types" >&2; exit 1; }
	@echo "[gen-ts] OK. SP-034-5a will replace this with a real generator run."
.PHONY: generate-ts-types

# Build cloud-mode binary (sprout-cloud) — embeds cloud-mode WebUI
# Produces a separate binary so it doesn't overwrite the local-mode 'sprout'
#
# Each step uses '|| { echo ...; exit 1; }' so a WebUI build or embed
# failure propagates and stops make before producing a broken
# sprout-cloud binary. See SP-120 for the same fix applied to deploy-ui.
build-cloud: build-wasm
	@echo "Building cloud-mode WebUI..."
	@if [ ! -d node_modules/vite ] || [ ! -d node_modules/isomorphic-git ] || [ ! -d node_modules/buffer ]; then \
		echo "WebUI deps missing — running npm ci..."; \
		npm ci || { echo "npm ci failed" >&2; exit 1; }; \
	fi
	@cd webui && npm run build:cloud || { echo "cloud build failed" >&2; exit 1; }
	@cd "$(CURDIR)" && node scripts/build-webui-embed.mjs || { echo "embed copy failed" >&2; exit 1; }
	@echo "Building sprout-cloud..."
	GO111MODULE=on go build -o sprout-cloud . || { echo "go build failed" >&2; exit 1; }
	@echo "Cloud build completed: sprout-cloud"

# Fast incremental build (only builds what changed)
build-fast:
	@echo "🚀 Fast incremental build..."
	@# Skip React if unchanged, always rebuild WASM and Go binary
	@if bash scripts/check-needs-react-rebuild.sh; then \
		echo "  Building React UI with Vite..."; \
		if [ ! -d node_modules/vite ] || [ ! -d node_modules/isomorphic-git ] || [ ! -d node_modules/buffer ]; then \
			echo "  WebUI deps missing — running npm ci..."; \
			npm ci || { echo "npm ci failed" >&2; exit 1; }; \
		fi; \
		cd webui && npm run build || { echo "vite build failed" >&2; exit 1; }; \
		cd "$(CURDIR)" && node scripts/build-webui-embed.mjs || { echo "embed copy failed" >&2; exit 1; }; \
	else \
		echo "  React UI up-to-date (skipped)"; \
	fi
	@echo "  Building WASM..."
	@./scripts/build-wasm.sh || { echo "wasm build failed" >&2; exit 1; }
	@echo "  Building Go binary..."
	@go build -o sprout . || { echo "go build failed" >&2; exit 1; }
	@echo "✅ Fast build completed"

# Quick development workflow
dev: deploy-ui
	@echo "Development build ready: React UI deployed"
	@echo "Run 'make build' to create Go binary with embedded UI"

# Enable the repo's git hooks (commit-msg rejects AI-tool attribution).
.PHONY: hooks
hooks:
	@git config core.hooksPath .githooks
	@echo "git hooks enabled (core.hooksPath=.githooks)"
