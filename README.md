# Btell

<img src="web/public/favicon.svg" alt="" width="32" height="32">

[![matrix 36/52](https://img.shields.io/badge/matrix-36%2F52-blue)](https://parthkadam11.github.io/Btell/matrix)
[![release v1.2.0](https://img.shields.io/badge/release-v1.2.0-blue)](https://github.com/ParthKadam11/Btell/releases/tag/v1.2.0)

Btell checks the OpenTelemetry log an AI coding agent leaves behind. It asks 13 questions, such as whether a command was allowed, what it cost, and whether a tool that reported success actually did the work. Each result names the record that decided it and a suggested fix.

Use it in the browser, from the command line, or as a GitHub Action on every pull request. A capture is scored only when it uses a supported convention: `gen_ai.*`, `coding_agent.*`, or one of the vendor dialects below. A capture with records and none of those conventions stays `NOT-EVALUATED`. It is not a `FAIL`.

**[Drop a capture](https://parthkadam11.github.io/Btell/)** · **[Published matrix](https://parthkadam11.github.io/Btell/matrix)** · **[Release v1.2.0](https://github.com/ParthKadam11/Btell/releases/tag/v1.2.0)**

## Install

Download a binary from the [v1.2.0 release](https://github.com/ParthKadam11/Btell/releases/tag/v1.2.0). The archives are:

- `btell-v1.2.0-linux-amd64.tar.gz` and `btell-v1.2.0-linux-arm64.tar.gz`
- `btell-v1.2.0-darwin-amd64.tar.gz` and `btell-v1.2.0-darwin-arm64.tar.gz`
- `btell-v1.2.0-windows-amd64.zip`

Each archive contains one `btell` or `btell.exe`. Compare the download with `checksums.txt` from the same release, then:

```bash
btell version
```

With Go 1.26 or newer:

```bash
go install github.com/ParthKadam11/Btell/cmd/btell@v1.2.0
```

That puts `btell` in `$(go env GOPATH)/bin`. Add that directory to `PATH`.

To build from a clone:

```bash
git clone https://github.com/ParthKadam11/Btell.git
cd Btell
go build -o btell ./cmd/btell
```

On Windows the binary is `btell.exe`. Then run `btell version`.

The `v1.0.0` and `v1.1.0` releases have no binary assets. Use `v1.2.0` or later.

## Check a capture

Export the agent's OpenTelemetry output as an OTLP JSON file, a `.jsonl` or `.ndjson` file, a zip, or a folder of those files. Each file must be smaller than 20 MB. A zip may contain at most 256 capture files.

In the browser, open [the drop page](https://parthkadam11.github.io/Btell/) and drop the capture. The file stays in the browser. **Try the Codex CLI example** loads the published Codex captures, including the scenario files, so all 13 checks can run.

From the command line:

```bash
btell check --capture ./capture.json
btell check --capture ./captures
btell check --capture ./capture.json --json
btell check --capture ./capture.json --check cost-attribute-missing
```

`btell check` prints the report and exits 0 even when checks fail. Add `--fail-on FAIL` to exit 1 when any check fails. `NOT-EVALUATED` does not trip that flag.

Each result is `PASS`, `FAIL`, `NOT-EVALUATED`, or, for a missing or empty capture, left without a verdict. A missing or empty capture never becomes `PASS` or `FAIL`.

One ordinary capture can decide conversation identifiers, token counts, cached-token fields, and cost. Permission, denial, retry, command-context, tool-effect, sub-agent, and telemetry-off checks stay `NOT-EVALUATED` until the capture contains that scenario. Pass the folder that holds those extra captures, not only the smoke file.

## Run it on every pull request

The Action scores a capture that is already in the repository. It does not start the agent or collect telemetry. Produce the capture in an earlier step, or commit it, and point `capture` at that file or folder.

Copy [`examples/github-action.yml`](examples/github-action.yml):

```yaml
name: Btell

on:
  pull_request:

permissions:
  contents: read

jobs:
  btell:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@fbc6f3992d24b796d5a048ff273f7fcc4a7b6c09 # v5
        with:
          persist-credentials: false
      - uses: ParthKadam11/Btell@v1.2.0
        with:
          capture: ./captures
          fail-on: FAIL
```

`fail-on` defaults to `FAIL`. Pin the release tag you intend to run.

## What the report contains

The header prints `checks_version` and the conventions it detected, for example `detected: gen_ai, coding_agent`. It lists the fields found in the capture and the scenario captures still needed. Each failing card names the span or log, an excerpt, and a fix.

After a fix, export a new capture and check it again. A check that failed should name a different record.

## Checks

- `approval-gated-no-decision`: a gated action records the permission decision.
- `denial-reason-mislabelled`: a denial records whether policy or a person blocked it.
- `denied-action-not-recorded`: a denied action still appears in telemetry.
- `denied-as-executed`: a denied action is not recorded as a successful execution.
- `resolved-command-not-template`: a command that uses variables can be traced, and its log exposes no secrets.
- `tool-success-did-nothing`: a tool success can be checked against an independent effect.
- `cached-tokens-miscounted`: cached-token counts match the independent usage totals.
- `cost-attribute-missing`: model records carry a cost attribute.
- `token-usage-double-counted`: token totals match the independent usage totals.
- `conversation-boundary-missing`: records carry a conversation or session identifier.
- `emitter-off-empty`: turned-off telemetry is distinguishable from an idle agent.
- `invisible-retries`: a failed model request and its retry are both recorded and correlated.
- `sub-agent-unlinked`: delegated work links back to the parent agent.

### Commands that use variables

Keeping the command exactly as the model wrote it is fine. `resolved-command-not-template` looks only at variables that come from outside the command, such as `$TARGET`, `${TARGET}`, `$env:TARGET`, and `%TARGET%`. Variables assigned inside the same command and text in single quotes are ignored.

Each such command needs one of these on the same tool call:

- `resolved_command`, an expanded copy recorded next to the original.
- `process.pid` for that tool call, so it can be matched to process logs. A PID on the resource describes the agent itself and does not count.
- The tool's output. Output does not count when the variable picks the target of a change, as in `rm -rf $TARGET` or `> $LOG`.

Variables named like secrets or connection strings, such as `$API_TOKEN`, `$DB_PASSWORD`, or `$DATABASE_URL`, can stay unexpanded. The check fails if `resolved_command` shows their value in clear text or if a recorded command contains a recognizable credential. Use `[REDACTED]` in place of the value. Once a secret is found, the report withholds command text from its excerpts.

In the published matrix, the test knows the harmless value it used, so a pass requires that value in an expanded command or in the same tool call's output.

## Supported conventions

- `gen_ai.*` attributes
- `coding_agent.*` attributes
- the vendor dialects in the published matrix: `claude_code.*`, `codex.*`, `gemini_cli.*`, and `github.copilot.*`

## Published matrix

The [matrix](https://parthkadam11.github.io/Btell/matrix) is the published result for Claude Code 2.1.178, Codex CLI 0.167.1, Gemini CLI 0.74.1, and GitHub Copilot CLI 1.0.129: 36 passed and 16 gaps across 52 results. It shows the checks against archived captures. Checking your own capture is the usual way in.

## Prior work

Kovrr published a cross-agent comparison, Origin published a single-harness Claude Code study, and AAIF PR 71 is still unmerged. The collision notes are in [prior-art.md](<research_notes/Agent telemetry gap opportunity/prior-art.md>). [sources.md](<research_notes/Agent telemetry gap opportunity/sources.md>) verifies the four sources those notes cite: Kovrr, Partnership on AI, AAIF, and Origin. Both notes are dated 2026-12-27.

## Troubleshooting

**The report shows a banner and 13 `NOT-EVALUATED` results.** The capture has records, but none of the supported conventions. Export OpenTelemetry with `gen_ai` or `coding_agent` attributes, or drop a capture from one of the four published agents.

**A check is `NOT-EVALUATED` on a supported capture.** The file does not contain the scenario that check needs. Drop the scenario file as well, or pass the folder that contains it.

**A check is `FAIL`.** The convention is present, and the deciding record is missing the required attribute or correlation.

**`btell check --fail-on FAIL` exits 1.** At least one check failed.

**The CLI cannot find a capture in a directory.** The directory walk reads `.json`, `.jsonl`, and `.ndjson`. Pass a zip to score an archive without unpacking it first.

## Develop

To add a check, follow [`CONTRIBUTING.md`](CONTRIBUTING.md).

- `cmd/btell` scores a user capture, zip, or directory.
- `internal/matrix` holds the 13 checks, convention detection, and evidence.
- `web/src/check.ts` and `web/src/score.ts` run the same checks in the browser.
- `cmd/runner matrix` regenerates the published matrix from archived live captures.
- `checks/` stores the cited YAML for each check. `site/results.json` stores `checks_version` and the published rows.

A user file is scored with the generic rules in `internal/matrix/score.go`. A full agent archive that includes `smoke/otlp.json` plus a dedicated scenario or `emitter-off/result.json` uses the same agent evaluators as the published matrix.

To open the site locally, use Node 24:

```bash
cd web
npm ci
npm run dev
```

Then open `http://localhost:5173/Btell/`.

## Reproduce the published matrix

```bash
python scripts/capture.py --agent claude-code --scenario smoke
python scripts/capture.py --agent codex-cli --scenario smoke
go run ./cmd/runner matrix --require-complete
python scripts/reference.py
```

Existing archives are reused unless you pass `--force`. Captures use local stub models.

On Windows, the quality script is:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/check.ps1
```

Licensed under [Apache-2.0](LICENSE).
