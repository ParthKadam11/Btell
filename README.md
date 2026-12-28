# Btell

[![matrix 33/52](https://img.shields.io/badge/matrix-33%2F52-blue)](https://parthkadam11.github.io/Btell/matrix)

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

## Supported conventions

Btell scores a capture when it finds at least one of these conventions:

- `gen_ai.*` attributes
- `coding_agent.*` attributes
- the vendor dialects already in the published matrix: `claude_code.*`, `codex.*`, `gemini_cli.*`, and `github.copilot.*`

The report header prints `checks_version` and the conventions it detected, for example `detected: gen_ai, coding_agent`. It also lists the fields found in the capture and the extra scenario captures still needed.

Always-on checks can PASS or FAIL from one capture: conversation identifiers, token counts, cached-token fields, and cost. Permission, retry, command, tool-effect, sub-agent, and emitter-off checks stay NOT-EVALUATED until the capture contains that scenario.

## Troubleshooting

**The report shows a banner and 13 NOT-EVALUATED results.** The capture has records, but none of the supported conventions. That is not a FAIL. Export OpenTelemetry with `gen_ai` or `coding_agent` attributes, or drop a capture from one of the four published agents.

**A check is NOT-EVALUATED on a supported capture.** The file does not contain the scenario that check needs. A normal model-call capture cannot decide a denial, retry, expanded command, tool effect, or sub-agent. The report names the capture still needed. Drop that scenario file, or use the Codex example, which loads the matching published set.

**A check is FAIL.** The convention is present and the deciding record is missing the required attribute or correlation. The card names that record and the fix.

**`btell check --fail-on FAIL` exits 1.** At least one check failed. NOT-EVALUATED does not trip `--fail-on FAIL`.

Copy the example GitHub Action from [`examples/github-action.yml`](examples/github-action.yml). To add a check, follow [`CONTRIBUTING.md`](CONTRIBUTING.md).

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
