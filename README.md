# Btell

Btell checks coding-agent OpenTelemetry data. Drop a capture from your own harness and get a report of which checks fail, the span or log that decided each result, and a suggested fix. Any harness that emits OpenTelemetry works. No adapter is required.

**[Drop a capture](https://parthkadam11.github.io/Btell/)** · **[What we found on the four biggest agents](https://parthkadam11.github.io/Btell/matrix)**

Licensed under [Apache-2.0](LICENSE).

## Five minutes

### 1. Get a capture

Export your collector to an OTLP JSON file, or record one of the supported agents against the local test model:

```powershell
python scripts/capture.py --agent codex-cli --scenario smoke
```

### 2. Drop the file

Open the site and drop the file, a zip, or a folder of captures. The file stays in the browser.

```powershell
cd web
npm ci
npm run dev
```

Then open `http://localhost:5173/Btell/`. Drop `runs/codex-cli/smoke/otlp.json`, or use **Try the Codex CLI example**. That committed capture loads the matching Codex scenario files so all 13 checks can run.

### 3. Read the failing checks

Each card names the verdict, the deciding record, an excerpt, and a fix. The same check can be run offline:

```powershell
go run ./cmd/btell check --capture runs/codex-cli --check cost-attribute-missing
```

### 4. Re-run

Change the agent or collector settings, export a new capture, and drop it again. A check that failed should name a different record after the fix.

## Worked example

The [matrix](https://parthkadam11.github.io/Btell/matrix) is the published result for Claude Code 2.1.178, Codex CLI 0.167.1, Gemini CLI 0.74.1, and GitHub Copilot CLI 1.0.129. It shows that the checks work. It is not the front door.

A missing or empty capture never becomes PASS or FAIL.

## Checks

- `approval-gated-no-decision` — a gated action records the permission decision.
- `denial-reason-mislabelled` — a denial records whether policy or a person blocked it.
- `denied-action-not-recorded` — a denied action still appears in telemetry.
- `denied-as-executed` — a denied action is not recorded as a successful execution.
- `resolved-command-not-template` — the command is recorded after variables are expanded.
- `tool-success-did-nothing` — a tool success can be checked against an independent effect.
- `cached-tokens-miscounted` — cached-token counts match the independent usage totals.
- `cost-attribute-missing` — model records carry a cost attribute.
- `token-usage-double-counted` — token totals match the independent usage totals.
- `conversation-boundary-missing` — records carry a conversation or session identifier.
- `emitter-off-empty` — turned-off telemetry is distinguishable from an idle agent.
- `invisible-retries` — a failed model request and its retry are both recorded and correlated.
- `sub-agent-unlinked` — delegated work links back to the parent agent.

## Reproduce the published matrix

```powershell
python scripts/capture.py --agent claude-code --scenario smoke
python scripts/capture.py --agent codex-cli --scenario smoke
go run ./cmd/runner matrix --require-complete
python scripts/reference.py
```

Existing archives are reused unless you pass `--force`.

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/check.ps1
```
