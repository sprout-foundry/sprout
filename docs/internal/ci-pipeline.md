# CI Pipeline Details

CI (`.github/workflows/build.yml`) tests on ubuntu (macOS and Windows run nightly and on demand), then runs a WASM smoke test and builds 6 binaries.

A push or pull request that only changes documentation skips the test, lint, WASM and binary jobs. The `changes` job runs the base commit's `scripts/ci-code-changed.sh`, which answers `code=false` only when every changed file is Markdown under `docs/`, `roadmap/` or the top level, other than `docs/api/`, `docs/__tests__/`, `README.md`, `docs/CONSUMPTION_GUIDE.md` and `docs/CLOUD_BACKEND_CONTRACT.md` (files a check reads). A skipped job reports as passing, so the required `Run Tests (ubuntu-latest)` check clears; if `changes` fails, the jobs run. A release skips its own test run only when the tagged commit's Build and Test run actually ran that job and passed.

## Gates to run before pushing

```bash
make vet && make fmt-check && make lint && make build-all   # fast (~30s)
make lint-go-new                                            # new-code Go lint gate (golangci-lint)
make check-file-size                                        # 500-line-per-file budget (no new violations, grandfathered files may only shrink)
SKIP_NETWORK_TESTS=1 make test-coverage                      # slow (~15min)
make prepare-grammars && bash scripts/wasm-tool-roster-smoke.sh   # WASM
```

Go lint: `.golangci.yml` (golangci-lint v2, standard set + gosec minus
structural G301/G304/G306). `make lint-go` runs the full repo and surfaces
the historical backlog; CI runs the official golangci-lint-action with
`only-new-issues: true` so PRs block only on issues they introduce. Ramp
the full gate in by clearing `make lint-go` findings and switching CI to
the full run.

## `//go:embed` of gitignored directories

`pkg/webui/static/` and `pkg/ast/grammars/bin/` are generated at build time and gitignored.

1. **Add a tracked placeholder** via `.gitignore` `!` exception (see `pkg/webui/static/placeholder`). Keeps `go vet` green on clean checkouts.
2. **Run `make prepare-grammars`** in any CI step that compiles standalone (not through a Make target).

## Hermetic test requirements

- Use `newTestAgent(t)` / `createTestAgentWithTempConfig(t)`, never `agent.NewAgent()` directly.
- Scope env with `t.Setenv`.
- Guard network tests behind `SKIP_NETWORK_TESTS` or credential skip.
- Set `GIT_EDITOR=true`, `GIT_SEQUENCE_EDITOR=true`, `GIT_MERGE_AUTOEDIT=no` in test helpers to prevent editor hangs.

## Map iteration flakiness

Don't take the first entry from `range` over a map — Go randomizes order. Filter to one satisfying preconditions.

## Background goroutine field guarding

Every field a background goroutine reads must go through the same mutex as setter methods. Snapshot under RLock, release before I/O.

## Windows Go 1.25 workarounds

Search `STATUS_DLL_INIT_FAILED` for context:
1. No-test packages filtered from `go test -coverprofile`.
2. Windows test step uses `continue-on-error` + `TEST_COVER=no`.
