# Working in Btell

Use local stub models for all agent captures. Do not use real-model APIs or rerun live agents when an archived capture can answer the question.

## Low-token workflow

- `python scripts/inspect_captures.py matrix` prints the current verdicts. Add `--pending` or `--details`.
- `python scripts/inspect_captures.py capture runs/<agent>/<scenario>/otlp.json --names` lists telemetry records. Use `--filter <regex>` and `--attrs <regex>` for targeted details.
- Read targeted source ranges. Raw captures in `runs/`, generated `site/results.json`, `web/dist/`, and `web/node_modules/` are poor starting points for reading.
- `go run ./cmd/runner matrix --require-complete` regenerates results offline from archived captures and fails if any row lacks PASS or FAIL.
- `python scripts/capture.py` captures missing dedicated scenarios and reuses existing archives.
- After regenerating the matrix, run `python scripts/reference.py` and retain `history/` to preserve shared result links.
- During iteration, run `go test ./internal/<package>`. Run the full `scripts/check.ps1` once before finishing.

## Evidence rules

Every PASS or FAIL must come from an archived live capture. Missing or empty captures remain unevaluated or capture-failed. Preserve raw evidence.

`internal/scenario` defines scripts, `internal/stubmodel` encodes four model dialects, `internal/matrix` evaluates captures, and `cmd/runner/matrix.go` generates the matrix. `cmd/btell check` runs the same checks on a user-supplied capture. `site/results.json` stores `checks_version` and the generated rows, and `web/` displays them. A capture with records but no supported convention is NOT-EVALUATED, not FAIL.
