# Btell

Btell compares the OpenTelemetry data recorded by coding agents. It helps platform, observability, and security engineers see which actions, permission decisions, and usage details each agent records, and verify those findings against archived captures.

**[Open the live telemetry matrix](https://parthkadam11.github.io/Btell/)**

## Tested agents

The matrix contains 13 checks for each of four CLI agents: 52 results, with 33 passing and 19 failing. The checks cover permissions and policies, tools and commands, usage and cost, and sessions and reliability.

| Agent | Tested version | Pass | Fail | Captures |
| --- | --- | ---: | ---: | --- |
| Claude Code | 2.1.178 | 7 | 6 | [runs/claude-code](runs/claude-code/) |
| Codex CLI | 0.167.1 | 8 | 5 | [runs/codex-cli](runs/codex-cli/) |
| Gemini CLI | 0.74.1 | 8 | 5 | [runs/gemini-cli](runs/gemini-cli/) |
| Copilot CLI | 1.0.129 | 10 | 3 | [runs/copilot-cli](runs/copilot-cli/) |

The agents ran on Windows against scripted local models. Each result shows the settings and date of its capture. Behavior can differ on other operating systems, agent versions, or configurations.

## Using the matrix

- Select a result to see the telemetry behind the verdict, the test conditions, and any trade-offs. Passing results explain how to query the recorded data; failing results suggest workarounds.
- Use **Choose required checks** to compare agents against your team's requirements. Filters separate differences between agents from gaps shared by all of them.
- Open **Compare recorded fields** to compare the field names used by each agent.
- Open **Test history** to review saved results and check for newer agent releases.
- Open **Supported agents** to see which agents have been tested or to inspect your own OpenTelemetry file in the browser.

Filters are stored in the URL. Copying a result link pins it to the saved evidence shown at that time.

## Run locally

You need Go 1.26.12, Python 3.10 or later, and Node.js 24. The Python scripts use only the standard library. Regenerating and viewing existing results works offline from archived captures and requires no model API access.

From the repository root in PowerShell:

```powershell
go run ./cmd/runner matrix --require-complete
python scripts/reference.py
Copy-Item site/results.json web/public/results.json

cd web
npm ci
npm run dev
```

Open the URL printed by Vite, usually `http://localhost:5173/Btell/`. To check a production build, run `npm run build` and then `npm run preview` in `web/`.

## Inspect results

```powershell
python scripts/inspect_captures.py matrix --details
python scripts/inspect_captures.py matrix --pending
python scripts/inspect_captures.py capture runs/claude-code/sub-agent/otlp.json --names
python scripts/inspect_captures.py capture runs/claude-code/sub-agent/otlp.json --filter tool --attrs decision
```

## Record new captures

Install the agent CLIs and an OpenTelemetry Collector before recording captures. The capture scripts were written for Windows.

```powershell
python scripts/capture.py
python scripts/capture.py --agent claude-code --scenario sub-agent --force

powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-claude.ps1
powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-claude.ps1 -EmitterOff
```

`scripts/capture.py` records missing dedicated scenarios and reuses existing archives. Use `--force` to replace an existing capture. The `scripts/smoke-*.ps1` scripts record the basic and disabled-telemetry scenarios for each agent.

Set `BTELL_CLAUDE`, `BTELL_CODEX`, `BTELL_GEMINI`, `BTELL_COPILOT`, or `BTELL_OTELCOL` to override executable discovery in `scripts/capture.py`.

After recording captures, regenerate the matrix and evidence details:

```powershell
go run ./cmd/runner matrix --require-complete
python scripts/reference.py
Copy-Item site/results.json web/public/results.json
```

Commit the new captures, `site/results.json`, `web/public/results.json`, `web/public/reference.json`, and `history/` together. Capture scripts preserve previous evidence before replacing it, and `history/` keeps shared links tied to the original saved results.

To add another agent, add its capture adapter and evaluate every check from archived captures before publishing its results.

## Verdicts

- `PASS`: the captured behavior satisfies the check.
- `FAIL`: the captured behavior does not satisfy the check.
- `NOT-EVALUATED`: no live, reproducible verdict exists.
- `EMITTER-OFF`: telemetry was explicitly disabled.
- `capture-failed`: no usable capture exists.

Missing or empty captures never become `PASS` or `FAIL`. Preserve raw captures when working with this repository.

## Project structure

| Path | Contents |
| --- | --- |
| `checks/`, `scenarios/` | Check definitions and test scenarios |
| `internal/scenario/` | Scripted agent scenarios |
| `internal/stubmodel/` | Local models for the agents' API formats |
| `internal/matrix/`, `cmd/runner/` | Capture evaluation and matrix generation |
| `scripts/` | Capture, inspection, and evidence generation tools |
| `runs/`, `history/` | Raw captures and saved result history |
| `web/` | React and TypeScript interface |
| `site/` | Generated matrix data and the earlier static interface |

## Checks and deployment

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/check.ps1
cd web
npm run build
```

The [quality workflow](.github/workflows/ci.yml) checks the Go code and regenerates the matrix from archived captures. The [Pages workflow](.github/workflows/pages.yml) builds and publishes the website to GitHub Pages whenever changes are pushed to `main`. Testing a new agent release requires a new capture.

## Prior work

Kovrr's August 2026 field test ran five production coding agents against one collector on an identical task. Origin's August 2026 study compared network, OpenTelemetry, and endpoint layers for Claude Code on Windows (versions 2.1.222–2.1.228). Btell combines an open repository, a version pin for every result, committed raw captures, and offline regeneration in CI. See the [prior-work notes](<research_notes/Agent telemetry gap opportunity/prior-art.md>).
