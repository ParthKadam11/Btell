# Contributing a check

A check is a cited claim about coding-agent telemetry. It merges only when the YAML, the evaluator, and the archived evidence all agree.

## YAML shape

Add one file under `checks/`. The loader requires `id`, `gap`, and `source`.

```yaml
id: cost-attribute-missing
gap: no standard cost attribute and estimates unmarked
source: AAIF PR 71
applies_to: [span, metric]
assert: |
  cost must use a standard attribute or explicitly mark estimates and source
evidence: cost attribute and estimate marker
```

- `id` is the stable check name used by the CLI, the matrix, and the site.
- `gap` is the failure the check is looking for.
- `source` is the citation. A check without a citation does not merge.
- `applies_to` lists the record kinds the assertion reads.
- `assert` is the rule in plain language.
- `evidence` names the fields a reviewer must be able to see in the capture.

The current files in `checks/` are the accepted examples.

## Evidence requirement

Every PASS or FAIL must come from an archived live capture under `runs/`. A missing or empty capture stays `NOT-EVALUATED` or `capture-failed`. Do not invent a verdict from a fixture that was not captured from an agent.

A user capture that lacks `gen_ai.*`, `coding_agent.*`, and the vendor dialects Btell already evaluates is also `NOT-EVALUATED`. Missing convention is not a FAIL.

A user capture is scored from traces, logs, metrics, and resource attributes together. Always-on checks may FAIL when a required field is missing. Scenario checks stay `NOT-EVALUATED` until the capture contains that scenario, and the report names the capture still needed.

## Implementation

1. Add the YAML file.
2. Add the check id to `CheckIDs()` in `internal/matrix/evidence.go`, plus the expected line and the fix line.
3. Evaluate the check in the agent files under `internal/matrix/` and in the matching browser path in `web/src/check.ts`.
4. Keep `cmd/btell check` and the drop-zone report on the same verdicts.
5. If the check needs a scenario the smoke capture cannot show, add that scenario to `internal/scenario` and capture it with the local stub model.

## Rule set version

`checks_version` in `site/results.json` identifies the rule set. Bump `matrix.ChecksVersion` when a merged check changes how an existing capture is scored.

Keep `cmd/btell check` and `web/src/score.ts` on the same generic verdicts. Archive scoring lives in `internal/matrix/own.go` and `web/src/check.ts`.

## Setup

Install Go 1.26.12, Node 24, and Python 3. The quality script is `scripts/check.ps1`. On Windows the race detector needs a C compiler on `PATH`. Capture scripts look for `otelcol` on `PATH` or in `OTELCOL`.

## Verify

```powershell
go test ./internal/matrix ./internal/checks ./cmd/btell ./cmd/runner
go run ./cmd/runner matrix --require-complete
python scripts/reference.py
cd web; npm ci; npm run build; npx tsx ../scripts/browser_parity.mjs
powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/check.ps1
```

Use local stub models for captures. Do not call real-model APIs.
