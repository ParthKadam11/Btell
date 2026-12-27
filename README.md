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

https://parthkadam11.github.io/Btell/site/

Each row links its raw capture and, where a live reproduction exists, the
exact reproduce command. Rows without a live capture are `NOT-EVALUATED`,
never inferred PASS/FAIL.

## Status

All four agents have live captures. 27 of 52 rows are evaluated
(PASS/FAIL from capture evidence); the rest are **NOT-EVALUATED** pending
dedicated scenarios (retries, emitter-off, decoy success, resolved command,
sub-agent linkage).

## Run

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/check.ps1
go run ./cmd/runner matrix
powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-claude.ps1
```

Open the matrix through a local HTTP server from the repo root:

```powershell
python -m http.server 8080
```

Then open `http://localhost:8080/site/`. Raw capture links resolve to
`../runs/...` from that page.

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
