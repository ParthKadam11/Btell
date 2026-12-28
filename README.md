# Agent telemetry gap matrix

A version-pinned, evidence-linked matrix for coding-agent OTel telemetry behavior.

## Prior work

This is not the first side-by-side agent comparison. Kovrr's August 2026 field
test ran five production coding agents against one collector on an identical
task. Origin's August 2026 study compared network, OTel, and endpoint layers
for Claude Code on Windows (versions 2.1.222–2.1.228). This repo's narrower
claim is the combination neither published: an open repo, per-row version
pins, committed raw captures, and CI regeneration.

## Live matrix

https://parthkadam11.github.io/Btell/

Each row links its raw capture and, where a live reproduction exists, the
exact reproduce command. Rows without a live capture are `NOT-EVALUATED`,
never inferred PASS/FAIL.

## Status

All four agents have live captures. All 52 rows are evaluated
(PASS/FAIL from capture evidence): 33 PASS and 19 FAIL.

## Run

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/check.ps1
go run ./cmd/runner matrix --require-complete
python scripts/reference.py
powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-claude.ps1
```

### Dedicated scenarios and compact inspection

Dedicated captures use local model stubs and require no model API quota.
Python 3.10 or later is required; no additional Python packages are needed.

```powershell
python scripts/capture.py
python scripts/capture.py --agent claude-code --scenario sub-agent --force
python scripts/inspect.py matrix --details
python scripts/inspect.py capture runs/claude-code/sub-agent/otlp.json --names
```

The capture command reuses archived captures unless `--force` is supplied.
Set `BTELL_CLAUDE`, `BTELL_CODEX`, `BTELL_GEMINI`, `BTELL_COPILOT`, or
`BTELL_OTELCOL` to override executable discovery.

Open the matrix through a local HTTP server from the repo root:

```powershell
python -m http.server 8080
```

Then open `http://localhost:8080/site/`. Raw capture links resolve to
`../runs/...` from that page.

## Published evidence and history

After regenerating the matrix, run `python scripts/reference.py` to update
`web/public/reference.json`. This offline step extracts the evidence, test
conditions, and field mappings used by the web interface.

Commit `history/` together with new captures. It preserves result snapshots,
allowing shared links to open the exact saved result. Capture scripts preserve
previous evidence before replacing it.

To add another agent, add its capture adapter and evaluate every check from
archived captures before publishing its results. The web interface also lets
visitors inspect their own OpenTelemetry files locally.

## Honesty states

- `PASS`: captured behavior satisfies the check.
- `FAIL`: captured behavior does not satisfy the check.
- `NOT-EVALUATED`: no live, reproducible verdict exists.
- `EMITTER-OFF`: emitter was explicitly disabled.
- `capture-failed`: no usable canary/capture exists.

Empty captures never become PASS or FAIL.

## Evidence

- `runs/claude-code/smoke/` is a live Claude 2.1.178 deny capture.
- `runs/codex-cli/smoke/result.json` records Codex NOT-EVALUATED evidence.
- `runs/gemini-cli/smoke/result.json` records Gemini NOT-EVALUATED evidence.
- `runs/copilot-cli/smoke/result.json` records Copilot NOT-EVALUATED evidence.
