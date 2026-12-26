# Build spec v2: the agent telemetry gap matrix (revised after verification, 2026-12-27)

Status: build committed (full redesigned build; weekly maintenance staffed by owner).
Supersedes: `agent-telemetry-matrix-spec.md` (v1). Verification report:
`reports/Agent telemetry gap opportunity.md`.

## Decisions locked at verification

1. **Full redesigned build**, not the v1 single-stub rig. Value target: standards
   evidence (AAIF gap register / OTel GenAI SIG citations), not product revenue.
2. **Weekly maintenance is staffed.** A stale matrix is worse than none.
3. **Claude Cowork: dropped from the rig-driven matrix** (no headless CLI, no
   documented local-stub redirect). Collector-only row only if revisited later.
4. **Gemini CLI: pin-or-replace decision is a Week-1 gate.** Gemini CLI was
   replaced by Antigravity CLI for unpaid/Google One users on 2026-06-18.
   Never publish against an unpinned moving target.
5. **Scripted stub dialects, zero model spend** (kept from v1). Real-model
   gateway rigs only as fallback for un-stubbable rows.

## What changed from v1 (and why)

| v1 section | v2 change | Evidence |
|---|---|---|
| §4 single OpenAI-compatible stub | Scenario core + 4 dialect encoders: Anthropic Messages SSE (Claude), OpenAI Responses SSE (Codex), Gemini `generateContent` (Gemini), OpenAI Chat (Copilot BYOK only) | 0/4 agents fit v1 stub: Claude=Anthropic, Codex=Responses-only (Chat dropped), Gemini=Google dialect |
| §6.2 single `env:` adapter block | Adapters are per-agent **config writers** on throwaway homes (`CODEX_HOME`, `COPILOT_HOME`, fixture settings), exact keys recorded in `meta.json` | Codex ignores `OTEL_*` env + project-local `otel`; Claude traces need `CLAUDE_CODE_ENHANCED_TELEMETRY_BETA=1`; Copilot silently disables plain-HTTP OTLP |
| §4 otelcol-for-everyone | otelcol file exporter for Claude/Codex; normalize Copilot/Gemini native file-exporter output into `otlp.json` | Copilot refuses `http://` endpoints (`COPILOT_OTEL_FILE_EXPORTER_PATH`); Gemini `outfile` needs no collector |
| (missing) | **Telemetry-flow assertion** between capture and checks: span/event count > 0 + canary present, else `capture-failed` — never a PASS/FAIL verdict | Claude beta-traces gate and Copilot HTTP trap both produce silent empty captures identical to Kovrr's "quiet week" finding |
| §8 D5 go/no-go | D5 = **dialect proof per agent + one recorded denial per CLI that supports it**, not "one scenario on one agent" | See kill table in verification report |
| §10 risks | Added: dialect mismatch, silent-empty false-negatives, vendor dismiss/gaming (Origin closed "informational"), weekly churn, AAIF shipping its runnable-checks library first (PR 71 step 4), Gemini lifecycle replacement | Verification report §"Missed risks" |

## Revised architecture

```
runner (Go)
  ├─ stubmodel: scenario engine (ordered script: tool_call / text / error / retry)
  │    ├─ anthropic encoder   POST /v1/messages SSE -> message_stop   (Claude Code)
  │    ├─ responses encoder   POST /responses SSE -> response.completed (Codex)
  │    ├─ gemini encoder      :streamGenerateContent, benign aux answers (Gemini/Antigravity?)
  │    └─ openai encoder      /v1/chat/completions tool_calls          (Copilot BYOK)
  ├─ stubtools: mock MCP server (success / fail / deny-by-config)
  ├─ capture: otelcol file exporter (Claude/Codex) | native file exporter normalized (Copilot/Gemini)
  ├─ per-agent config writers (throwaway homes, exact keys -> meta.json)
  ├─ telemetry-flow assertion (count + canary; else capture-failed)
  └─ runs/<agent>/<ver>/<scenario>/{otlp.json, meta.json}  (committed raw captures)
checks (YAML) -> results.json -> site/ (diff view, span-viewer links, PASS/FAIL/NOT-EVALUATED/EMITTER-OFF)
```

Semantics that port across agents: ordered script, tool name/args, stop. Wire details
that do **not**: SSE framing, tool-call encoding, usage fields, stop reasons.

## Plan (4 weeks + Week 4 upstream)

- **Week 1 D1–2:** scenario engine + Anthropic encoder; prove end-to-end on Claude
  Code (`claude -p` reaches `message_stop`, traces > 0 with beta flag + content gates).
  Telemetry-flow assertion built before any check.
- **Week 1 D3–5 (D5 gate):** Responses encoder + `CODEX_HOME` writer; Gemini encoder
  or documented pin/replace/drop decision; Copilot BYOK `providers.json` + file
  exporter; one config-driven deny scenario per CLI that supports it.
  **Kill/pivot rules:** Claude dialect fails -> kill build. >=2 of 4 CLIs cannot
  produce non-empty reproducible telemetry -> pivot to single-agent study.
- **Week 2:** 13 checks as YAML against signals each agent actually emits
  (log-event checks where spans absent); 3 repetitions; hand-review every verdict.
- **Week 3:** site with expected-vs-captured diff view, span-viewer links, stable
  version+hash citation URLs, `make reproduce` printing adapter config; weekly CI
  diff + issue-on-change.
- **Week 4:** submit rows upstream in AAIF #81 shape (documented vs demonstrated vs
  next action), shared tests via #42, results via #47, packet to OTel GenAI SIG;
  only then public post (standards people first, not vendors).

## Non-goals (unchanged from v1)

Not an eval platform. Not a collector (official `otelcol` + native file exporters).
Not an SDK/wrapper/proxy. Not a startup — the dataset is the deliverable.

## Definition of done (unchanged, plus honesty states)

Four agents, one table, every row linked to a committed raw capture,
`make reproduce agent=... check=...` works on a clean machine, table regenerates
on agent version change with visible diff. Rows distinguish
PASS / FAIL / NOT-EVALUATED / EMITTER-OFF / capture-failed.
