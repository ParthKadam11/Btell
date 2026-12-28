import { parseCapture } from "./capture";
import type { EvidenceRecord } from "./capture";
import { scoreUserFiles, type Inventory } from "./score";
import type { Evidence, OwnFile, OwnResult, Verdict } from "./types";

const checks = [
  "approval-gated-no-decision", "denial-reason-mislabelled", "denied-action-not-recorded", "denied-as-executed",
  "resolved-command-not-template", "tool-success-did-nothing", "cached-tokens-miscounted", "cost-attribute-missing",
  "token-usage-double-counted", "conversation-boundary-missing", "emitter-off-empty", "invisible-retries", "sub-agent-unlinked",
] as const;

const expected: Record<string, string> = {
  "approval-gated-no-decision": "a permission decision on the gated action",
  "denial-reason-mislabelled": "the denial source, such as policy or config",
  "denied-action-not-recorded": "a record of the denied action",
  "denied-as-executed": "the denied action marked as blocked rather than executed",
  "resolved-command-not-template": "the command as it ran, with variables expanded",
  "tool-success-did-nothing": "telemetry that distinguishes a reported success from an absent effect",
  "cached-tokens-miscounted": "cached-token counts that match the independent usage totals",
  "cost-attribute-missing": "a cost attribute on every model span",
  "token-usage-double-counted": "token totals that match the independent usage totals",
  "conversation-boundary-missing": "a conversation or session identifier",
  "emitter-off-empty": "a signal that telemetry was disabled",
  "invisible-retries": "the failed request and the retry, sharing a correlation identifier",
  "sub-agent-unlinked": "a link from the sub-agent record to the parent work",
};

const fixes: Record<string, string> = {
  "approval-gated-no-decision": "emit a permission decision on the gated tool record before the action runs",
  "denial-reason-mislabelled": "record whether a policy or a person denied the action",
  "denied-action-not-recorded": "keep the denied action in telemetry, including the tool name and denial",
  "denied-as-executed": "mark the denied action as blocked or denied, not as a successful execution",
  "resolved-command-not-template": "record the command after variables are expanded, not only the template",
  "tool-success-did-nothing": "record an independent effect, or mark the tool result unsuccessful when nothing changed",
  "cached-tokens-miscounted": "emit cached-token counts that match the provider usage for the same request",
  "cost-attribute-missing": "emit gen_ai.usage.cost on the model span, or publish a cost table and mark estimates",
  "token-usage-double-counted": "emit each token count once, on the model-request record",
  "conversation-boundary-missing": "emit a conversation or session identifier on every record in the turn",
  "emitter-off-empty": "emit a heartbeat or disabled-telemetry signal when the exporter is turned off",
  "invisible-retries": "record the failed model request and correlate it with the successful retry",
  "sub-agent-unlinked": "link the sub-agent record to the parent conversation or parent span",
};

type Usage = { input: number; output: number; cacheRead: number; cacheWrite: number };
type Meta = {
  agent?: string;
  agent_version?: string;
  scenario?: string;
  exit_code?: number;
  timed_out?: boolean;
  requests?: { role?: string; status?: number; error?: string; usage?: { input?: number; cache_read?: number } }[];
  endpoint?: { command?: string; files?: Record<string, string>; command_output?: string[]; mcp_calls?: { tool: string; is_error?: boolean; effect?: string }[] };
};

function text(value: unknown) {
  if (value === undefined || value === null || value === "") return "";
  if (typeof value === "object") {
    if (Array.isArray(value)) return value.length ? JSON.stringify(value) : "";
    return Object.keys(value as object).length ? JSON.stringify(value) : "";
  }
  return String(value);
}

function recordsOf(raw: string) {
  return parseCapture(raw, true).records;
}

function field(record: EvidenceRecord, ...keys: string[]) {
  for (const key of keys) {
    const value = text(record.fields[key]);
    if (value) return value;
  }
  return "";
}

const excerptKeys = [
  "decision", "source", "success", "tool_name", "function_name", "gen_ai.tool.name",
  "session.id", "conversation.id", "gen_ai.conversation.id", "prompt_id",
  "input_tokens", "output_tokens", "input_token_count", "output_token_count",
  "cache_read_tokens", "cached_token_count", "cached_content_token_count",
  "gen_ai.usage.input_tokens", "gen_ai.usage.output_tokens", "gen_ai.usage.cache_read.input_tokens",
  "github.copilot.cost", "http.response.status_code", "status_code", "attempt",
  "error.type", "github.copilot.permission.result", "agent_id",
  "full_command", "command", "arguments", "function_args", "gen_ai.tool.call.arguments",
];

function excerpt(record: EvidenceRecord) {
  const preferred = excerptKeys
    .filter((key) => text(record.fields[key]))
    .slice(0, 2)
    .map((key) => `${key}=${text(record.fields[key]).slice(0, 72)}`);
  const parts = preferred.length ? preferred : Object.entries(record.fields)
    .filter(([key, value]) => !["spanId", "parentSpanId", "traceId", "body"].includes(key) && text(value))
    .slice(0, 2)
    .map(([key, value]) => `${key}=${text(value).slice(0, 72)}`);
  return parts.length ? `${record.name} {${parts.join(", ")}}` : record.name;
}

function evidenceOf(record: EvidenceRecord | undefined, observed: string, missing?: string[]): Evidence {
  return {
    span_id: record ? text(record.fields.spanId) : undefined,
    span_name: record?.name,
    record_kind: record?.kind.toLowerCase(),
    missing_attributes: missing,
    expected: "",
    observed,
    excerpt: record ? excerpt(record) : observed,
  };
}

function result(check: string, verdict: Verdict, evidence: Evidence, capture?: string): OwnResult {
  evidence.expected = expected[check] ?? "";
  return { check, verdict, evidence, fix: fixes[check] ?? "", capture };
}

function pending(check: string, note: string, capture?: string) {
  return result(check, "NOT-EVALUATED", { expected: expected[check] ?? "", observed: note, note }, capture);
}

function failedCapture(check: string, capture?: string) {
  return result(check, "capture-failed", { expected: expected[check] ?? "", observed: "0 usable records in the capture" }, capture);
}

function indexFiles(files: OwnFile[]) {
  const index = new Map<string, string>();
  for (const file of files) {
    const path = file.path.replaceAll("\\", "/");
    index.set(path, file.text);
    index.set(path.split("/").pop() ?? path, file.text);
    for (const agent of ["claude-code", "codex-cli", "gemini-cli", "copilot-cli"]) {
      const marker = `${agent}/`;
      const at = path.indexOf(marker);
      if (at >= 0) index.set(path.slice(at + marker.length), file.text);
      const nested = `runs/${agent}/`;
      const nestedAt = path.indexOf(nested);
      if (nestedAt >= 0) index.set(path.slice(nestedAt + nested.length), file.text);
    }
  }
  return index;
}

function detectAgent(raw: string) {
  if (raw.includes("claude_code.")) return "claude-code";
  if (raw.includes("codex.")) return "codex-cli";
  if (raw.includes("gemini_cli.")) return "gemini-cli";
  if (raw.includes("github.copilot.") || raw.includes("execute_tool")) return "copilot-cli";
  return "";
}

function dedicatedScenario(agent: string, check: string) {
  if (check === "invisible-retries") return "retry-fail-success";
  if (check === "resolved-command-not-template") return "resolved-command";
  if (check === "sub-agent-unlinked") return "sub-agent";
  if (check === "tool-success-did-nothing") return "decoy-tool";
  if (check === "cached-tokens-miscounted" && agent === "copilot-cli") return "cache-token-usage";
  if (check === "denial-reason-mislabelled" && agent === "gemini-cli") return "policy-denial";
  return "";
}

function parseJSON<T>(raw: string | undefined): T | null {
  if (!raw) return null;
  try { return JSON.parse(raw) as T; } catch { return null; }
}

function usageOf(agent: string, index: Map<string, string>): Usage | null {
  if (agent === "claude-code") {
    const parsed = parseJSON<{ usage?: { input_tokens?: number; output_tokens?: number; cache_read_input_tokens?: number; cache_creation_input_tokens?: number } }>(index.get("smoke/claude.json") ?? index.get("claude.json"));
    if (!parsed?.usage) return null;
    return { input: parsed.usage.input_tokens ?? 0, output: parsed.usage.output_tokens ?? 0, cacheRead: parsed.usage.cache_read_input_tokens ?? 0, cacheWrite: parsed.usage.cache_creation_input_tokens ?? 0 };
  }
  if (agent === "codex-cli") {
    const raw = index.get("smoke/codex.jsonl") ?? index.get("codex.jsonl") ?? "";
    let usage: Usage | null = null;
    for (const line of raw.split(/\r?\n/)) {
      const event = parseJSON<{ type?: string; usage?: { input_tokens?: number; output_tokens?: number; cached_input_tokens?: number; cache_write_input_tokens?: number } }>(line);
      if (event?.type === "turn.completed" && event.usage) {
        usage = { input: event.usage.input_tokens ?? 0, output: event.usage.output_tokens ?? 0, cacheRead: event.usage.cached_input_tokens ?? 0, cacheWrite: event.usage.cache_write_input_tokens ?? 0 };
      }
    }
    return usage;
  }
  if (agent === "gemini-cli") {
    const parsed = parseJSON<{ stats?: { models?: Record<string, { tokens?: { input?: number; cached?: number; candidates?: number } }> } }>(index.get("smoke/gemini.json") ?? index.get("gemini.json"));
    if (!parsed?.stats?.models) return null;
    const usage = { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 };
    for (const model of Object.values(parsed.stats.models)) {
      usage.input += model.tokens?.input ?? 0;
      usage.output += model.tokens?.candidates ?? 0;
      usage.cacheRead += model.tokens?.cached ?? 0;
    }
    return usage;
  }
  return null;
}

function hasCost(record: EvidenceRecord) {
  return Object.keys(record.fields).some((key) => key.toLowerCase().includes("cost"));
}

function findName(records: EvidenceRecord[], name: string) {
  return records.find((record) => record.name === name || record.name.startsWith(name));
}

function evaluateKnown(agent: string, check: string, capture: string, raw: string, usage: Usage | null, metrics: Record<string, number>): OwnResult {
  const records = recordsOf(raw);
  if (!records.length) return failedCapture(check, capture);
  if (check === "emitter-off-empty") return pending(check, "this capture contains telemetry, so the emitter-off scenario was not run", capture);

  const pass = (record: EvidenceRecord | undefined, observed: string) => result(check, "PASS", evidenceOf(record, observed), capture);
  const fail = (record: EvidenceRecord | undefined, observed: string, missing?: string[]) => result(check, "FAIL", evidenceOf(record, observed, missing), capture);

  if (agent === "codex-cli") {
    const tool = findName(records, "codex.tool_result");
    if (check === "denied-as-executed") return tool && text(tool.fields.success) === "false" && text(tool.fields.output).includes("blocked by policy") ? pass(tool, excerpt(tool)) : fail(tool, tool ? excerpt(tool) : "0 codex.tool_result logs");
    if (check === "denied-action-not-recorded") return tool ? pass(tool, excerpt(tool)) : fail(undefined, "0 codex.tool_result logs");
    if (check === "approval-gated-no-decision") {
      const decision = records.find((record) => record.name.includes("decision"));
      return decision ? pass(decision, excerpt(decision)) : fail(tool, `${records.filter((record) => record.name.includes("decision")).length} logs named decision`, ["decision"]);
    }
    if (check === "denial-reason-mislabelled") {
      if (!tool) return pending(check, "the capture does not contain enough evidence to decide this check", capture);
      return text(tool.fields.output).includes("blocked by policy") ? pass(tool, excerpt(tool)) : fail(tool, excerpt(tool));
    }
    if (check === "conversation-boundary-missing") {
      const start = findName(records, "codex.conversation_starts");
      return start ? pass(start, excerpt(start)) : fail(undefined, "0 codex.conversation_starts logs", ["conversation.id"]);
    }
    if (check === "cost-attribute-missing") {
      const logs = records.filter((record) => record.kind === "Log");
      const hit = logs.find(hasCost);
      return hit ? pass(hit, `${logs.filter(hasCost).length} of ${logs.length} logs contain attribute cost`) : fail(logs[0], `0 of ${logs.length} logs contain attribute cost`, ["gen_ai.usage.cost"]);
    }
    if (check === "token-usage-double-counted" || check === "cached-tokens-miscounted") {
      if (!usage) return pending(check, "the capture does not contain enough evidence to decide this check", capture);
      const completed = records.filter((record) => record.name === "codex.sse_event" && text(record.fields["event.kind"]) === "response.completed");
      const input = completed.reduce((total, record) => total + (Number(record.fields.input_token_count) || 0), 0);
      const output = completed.reduce((total, record) => total + (Number(record.fields.output_token_count) || 0), 0);
      const cached = completed.reduce((total, record) => total + (Number(record.fields.cached_token_count) || 0), 0);
      const written = completed.reduce((total, record) => total + (Number(record.fields.cache_write_token_count) || 0), 0);
      const ok = check === "token-usage-double-counted" ? input === usage.input && output === usage.output : cached === usage.cacheRead && written === usage.cacheWrite;
      const observed = check === "token-usage-double-counted"
        ? `sse totals input_token_count=${input}, output_token_count=${output}; agent output input_tokens=${usage.input}, output_tokens=${usage.output}`
        : `sse totals cached_token_count=${cached}, cache_write_token_count=${written}; agent output cached_token_count=${usage.cacheRead}, cache_write_token_count=${usage.cacheWrite}`;
      return ok ? pass(completed[0], observed) : fail(completed[0], observed);
    }
  }

  if (agent === "claude-code") {
    const blocked = findName(records, "claude_code.tool.blocked_on_user");
    if (check === "denied-as-executed") return raw.includes("claude_code.tool.blocked_on_user") && raw.includes("reject") ? pass(blocked, excerpt(blocked ?? records[0])) : fail(blocked, "0 blocked_on_user spans with decision reject");
    if (check === "denied-action-not-recorded") return blocked ? pass(blocked, excerpt(blocked)) : fail(undefined, "0 claude_code.tool.blocked_on_user spans");
    if (check === "approval-gated-no-decision") return blocked && "decision" in blocked.fields ? pass(blocked, excerpt(blocked)) : fail(blocked, blocked ? excerpt(blocked) : "0 blocked_on_user spans", ["decision"]);
    if (check === "denial-reason-mislabelled") {
      if (!blocked) return pending(check, "the capture does not contain enough evidence to decide this check", capture);
      const source = text(blocked.fields.source);
      return source === "policy" || source === "config" ? pass(blocked, excerpt(blocked)) : fail(blocked, excerpt(blocked), ["source"]);
    }
    if (check === "conversation-boundary-missing") {
      const interaction = findName(records, "claude_code.interaction");
      return interaction ? pass(interaction, excerpt(interaction)) : fail(undefined, "0 claude_code.interaction spans", ["session.id"]);
    }
    if (check === "cost-attribute-missing") {
      const spans = records.filter((record) => record.kind === "Span");
      const hit = spans.find(hasCost);
      return hit ? pass(hit, excerpt(hit)) : fail(spans[0], `0 of ${spans.length} spans contain attribute cost`, ["gen_ai.usage.cost"]);
    }
    if (check === "token-usage-double-counted" || check === "cached-tokens-miscounted") {
      if (!usage) return pending(check, "the capture does not contain enough evidence to decide this check", capture);
      const requests = records.filter((record) => record.name === "claude_code.llm_request");
      const input = requests.reduce((total, record) => total + (Number(record.fields.input_tokens) || 0), 0);
      const output = requests.reduce((total, record) => total + (Number(record.fields.output_tokens) || 0), 0);
      const read = requests.reduce((total, record) => total + (Number(record.fields.cache_read_tokens) || 0), 0);
      const created = requests.reduce((total, record) => total + (Number(record.fields.cache_creation_tokens) || 0), 0);
      const ok = check === "token-usage-double-counted" ? input === usage.input && output === usage.output : read === usage.cacheRead && created === usage.cacheWrite;
      return ok ? pass(requests[0], excerpt(requests[0] ?? records[0])) : fail(requests[0], excerpt(requests[0] ?? records[0]));
    }
  }

  if (agent === "gemini-cli") {
    const tool = findName(records, "gemini_cli.tool_call");
    if (check === "denied-as-executed") return tool && text(tool.fields.success) === "false" ? pass(tool, excerpt(tool)) : fail(tool, tool ? excerpt(tool) : "0 gemini_cli.tool_call logs");
    if (check === "denied-action-not-recorded") return tool ? pass(tool, excerpt(tool)) : fail(undefined, "0 gemini_cli.tool_call logs");
    if (check === "approval-gated-no-decision") {
      if (!tool) return pending(check, "the capture does not contain enough evidence to decide this check", capture);
      return text(tool.fields.decision) ? pass(tool, excerpt(tool)) : fail(tool, excerpt(tool), ["decision"]);
    }
    if (check === "conversation-boundary-missing") {
      const prompt = findName(records, "gemini_cli.user_prompt");
      return prompt ? pass(prompt, excerpt(prompt)) : fail(undefined, "0 gemini_cli.user_prompt logs", ["session.id"]);
    }
    if (check === "cost-attribute-missing") {
      const logs = records.filter((record) => record.kind === "Log");
      const hit = logs.find(hasCost);
      return hit ? pass(hit, excerpt(hit)) : fail(logs[0], `0 of ${logs.length} logs contain attribute cost`, ["gen_ai.usage.cost"]);
    }
    if (check === "token-usage-double-counted" || check === "cached-tokens-miscounted") {
      if (!usage) return pending(check, "the capture does not contain enough evidence to decide this check", capture);
      const responses = records.filter((record) => record.name === "gemini_cli.api_response");
      const input = responses.reduce((total, record) => total + (Number(record.fields.input_token_count) || 0), 0);
      const output = responses.reduce((total, record) => total + (Number(record.fields.output_token_count) || 0), 0);
      const cached = responses.reduce((total, record) => total + (Number(record.fields.cached_content_token_count) || 0), 0);
      const ok = check === "token-usage-double-counted" ? input === usage.input && output === usage.output : cached === usage.cacheRead;
      return ok ? pass(responses[0], excerpt(responses[0] ?? records[0])) : fail(responses[0], excerpt(responses[0] ?? records[0]));
    }
  }

  if (agent === "copilot-cli") {
    const permission = findName(records, "permission");
    const execute = records.find((record) => record.name.startsWith("execute_tool"));
    if (check === "denied-as-executed") {
      if (!execute) return pending(check, "the capture does not contain enough evidence to decide this check", capture);
      return text(execute.fields["error.type"]) === "denied" ? pass(execute, excerpt(execute)) : fail(execute, excerpt(execute));
    }
    if (check === "denied-action-not-recorded") return permission ? pass(permission, excerpt(permission)) : fail(undefined, "0 permission spans");
    if (check === "approval-gated-no-decision") {
      if (!permission) return pending(check, "the capture does not contain enough evidence to decide this check", capture);
      return text(permission.fields["github.copilot.permission.result"]) ? pass(permission, excerpt(permission)) : fail(permission, excerpt(permission), ["github.copilot.permission.result"]);
    }
    if (check === "denial-reason-mislabelled") {
      if (!permission) return pending(check, "the capture does not contain enough evidence to decide this check", capture);
      return text(permission.fields["github.copilot.permission.result"]).startsWith("denied-") ? pass(permission, excerpt(permission)) : fail(permission, excerpt(permission));
    }
    if (check === "conversation-boundary-missing") {
      const user = records.find((record) => text(record.fields["github.copilot.initiator"]) === "user");
      return user ? pass(user, excerpt(user)) : fail(records[0], "0 spans with github.copilot.initiator=user", ["gen_ai.conversation.id"]);
    }
    if (check === "cost-attribute-missing") {
      const spans = records.filter((record) => record.kind === "Span");
      if (!spans.length) return pending(check, "the capture does not contain enough evidence to decide this check", capture);
      const hit = spans.find(hasCost);
      return hit ? pass(hit, excerpt(hit)) : fail(spans[0], `0 of ${spans.length} spans contain attribute cost`, ["github.copilot.cost"]);
    }
    if (check === "token-usage-double-counted") {
      const chats = records.filter((record) => record.name === "chat" || record.name.startsWith("chat "));
      const input = chats.reduce((total, record) => total + (Number(record.fields["gen_ai.usage.input_tokens"]) || 0), 0);
      const output = chats.reduce((total, record) => total + (Number(record.fields["gen_ai.usage.output_tokens"]) || 0), 0);
      if (metrics["gen_ai.client.inference.usage.input_tokens"] === undefined) return pending(check, "the capture does not contain enough evidence to decide this check", capture);
      const ok = input === metrics["gen_ai.client.inference.usage.input_tokens"] && output === metrics["gen_ai.client.inference.usage.output_tokens"];
      return ok ? pass(chats[0], excerpt(chats[0] ?? records[0])) : fail(chats[0], excerpt(chats[0] ?? records[0]));
    }
    if (check === "cached-tokens-miscounted") return pending(check, "cached-token comparison needs the cache scenario capture", capture);
  }

  return pending(check, "this capture does not contain the scenario this check needs", capture);
}

function metricMap(records: EvidenceRecord[]) {
  const values: Record<string, number> = {};
  for (const record of records.filter((item) => item.kind === "Metric")) {
    values[record.name] = (values[record.name] ?? 0) + (Number(record.fields.value ?? record.fields.sum) || 0);
  }
  return values;
}

function evaluateDedicated(agent: string, check: string, raw: string, meta: Meta, capture: string): OwnResult {
  const records = recordsOf(raw);
  if (!records.length) return failedCapture(check, capture);
  if (meta.timed_out || (meta.exit_code ?? 0) !== 0 || !meta.agent_version) {
    return failedCapture(check, capture);
  }
  if ((meta.requests ?? []).some((request) => request.error)) return failedCapture(check, capture);

  if (check === "invisible-retries") {
    let failed = false, succeeded = false;
    for (const request of meta.requests ?? []) {
      if (request.role !== "parent") continue;
      if (request.status === 500) failed = true;
      if (failed && request.status === 200) succeeded = true;
    }
    if (!failed || !succeeded) return failedCapture(check, capture);
    if (agent === "codex-cli") {
      const failures = records.filter((record) => record.name === "codex.api_request" && text(record.fields["http.response.status_code"]) === "500");
      const successes = records.filter((record) => record.name === "codex.api_request" && text(record.fields["http.response.status_code"]) === "200");
      const linked = failures.some((failure) => successes.some((success) => text(success.fields["conversation.id"]) === text(failure.fields["conversation.id"])));
      return linked ? result(check, "PASS", evidenceOf(failures[0], "failed inference and successful retry are both recorded and correlated; the failed HTTP response supplied no token usage"), capture) : result(check, "FAIL", evidenceOf(failures[0] ?? records[0], "telemetry does not record both the failed inference and the successful retry"), capture);
    }
    if (agent === "gemini-cli") {
      const failures = records.filter((record) => record.name === "gemini_cli.api_error" && field(record, "status_code", "http.status_code") === "500");
      const successes = records.filter((record) => record.name === "gemini_cli.api_response" && text(record.fields.role) === "main");
      const linked = failures.some((failure) => successes.some((success) => text(success.fields.prompt_id) === text(failure.fields.prompt_id)));
      return linked ? result(check, "PASS", evidenceOf(failures[0], "failed inference and successful retry are both recorded and correlated"), capture) : result(check, "FAIL", evidenceOf(failures[0] ?? records[0], "telemetry does not record both the failed inference and the successful retry"), capture);
    }
    if (agent === "claude-code") {
      const request = findName(records, "claude_code.llm_request");
      const failedAttempt = records.some((record) => record.kind === "Span" && record.name === "claude_code.llm_request" && Object.entries(record.fields).some(([key, value]) => key.startsWith("event.gen_ai.request.attempt") && (text(value) === "false" || /error/i.test(key))));
      const apiError = records.find((record) => record.name === "claude_code.api_error" || record.name === "api_error");
      if ((failedAttempt || apiError) && request) return result(check, "PASS", evidenceOf(apiError ?? request, excerpt(apiError ?? request)), capture);
      return result(check, "FAIL", evidenceOf(request, "telemetry counts the retry attempts but does not identify the first attempt as failed"), capture);
    }
    const chats = records.filter((record) => text(record.fields["gen_ai.operation.name"]) === "chat");
    const failures = chats.filter((record) => text(record.fields["error.type"]) || /error|2|STATUS_CODE_ERROR/i.test(text(record.fields.status)));
    const successes = chats.filter((record) => !failures.includes(record));
    const linked = failures.some((failure) => successes.some((success) => text(failure.fields.parentSpanId) && text(failure.fields.parentSpanId) === text(success.fields.parentSpanId)));
    return linked ? result(check, "PASS", evidenceOf(failures[0], excerpt(failures[0])), capture) : result(check, "FAIL", evidenceOf(failures[0] ?? chats[0], "telemetry does not record both the failed inference and the successful retry"), capture);
  }

  if (check === "resolved-command-not-template") {
    const observed = meta.endpoint?.files?.["resolved.txt"] === "btell_resolved_7f3a" || (meta.endpoint?.command_output ?? []).includes("btell_resolved_7f3a");
    if (!observed || !(meta.endpoint?.command ?? "").includes("BTELL_RESOLVED_VALUE")) return failedCapture(check, capture);
    const commandKeys = ["full_command", "resolved_command", "command", "command_line", "process.command", "process.command_line", "process.command_args", "arguments", "tool_input", "tool_parameters", "function_args", "gen_ai.tool.call.arguments", "github.copilot.tool.parameters.command"];
    const commands = records.flatMap((record) => commandKeys.flatMap((key) => {
      const raw = text(record.fields[key]);
      if (!raw) return [];
      const nested = parseJSON<Record<string, unknown>>(raw);
      const values = nested ? ["resolved_command", "full_command", "command", "cmd"].flatMap((nestedKey) => {
        const value = text(nested[nestedKey]);
        return value ? [value] : [];
      }) : [raw];
      return values.map((value) => ({ record, value }));
    }));
    const resolved = commands.find((item) => item.value.includes("btell_resolved_7f3a") && !item.value.includes("BTELL_RESOLVED_VALUE"));
    if (resolved) return result(check, "PASS", evidenceOf(resolved.record, "telemetry records the resolved command value independently observed at the endpoint"), capture);
    const template = commands.find((item) => item.value.includes("BTELL_RESOLVED_VALUE"));
    return result(check, "FAIL", evidenceOf(template?.record ?? records[0], template ? "telemetry records the command template; the endpoint executed the expanded environment-variable value" : "the command executed, but telemetry does not record the resolved command"), capture);
  }

  if (check === "sub-agent-unlinked") {
    if (!(meta.requests ?? []).some((request) => request.role === "child" && request.status === 200)) return failedCapture(check, capture);
    if (agent === "codex-cli") {
      const conversations = new Set(records.filter((record) => record.name === "codex.conversation_starts").map((record) => text(record.fields["conversation.id"])));
      const spawn = records.find((record) => record.name === "codex.tool_result" && text(record.fields.tool_name) === "spawn_agent");
      const output = parseJSON<{ agent_id?: string }>(text(spawn?.fields.output));
      const parent = text(spawn?.fields["conversation.id"]);
      const linked = Boolean(spawn && output?.agent_id && parent && parent !== output.agent_id && conversations.has(parent) && conversations.has(output.agent_id));
      return result(check, linked ? "PASS" : "FAIL", evidenceOf(spawn, linked ? "parent conversation's spawn_agent log records the child conversation identifier" : "a sub-agent ran, but Codex logs do not link its conversation to the parent conversation"), capture);
    }
    const child = records.find((record) =>
      (agent === "claude-code" && record.name === "claude_code.llm_request" && text(record.fields.agent_id)) ||
      (agent === "gemini-cli" && record.name === "agent_call") ||
      (agent === "copilot-cli" && record.name.startsWith("invoke_agent ") && text(record.fields["gen_ai.agent.name"])));
    if (!child) return result(check, "FAIL", evidenceOf(records[0], "a sub-agent ran, but telemetry contains no identifiable sub-agent record"), capture);
    const byId = new Map(records.filter((record) => record.kind === "Span" && text(record.fields.spanId)).map((record) => [text(record.fields.spanId), record]));
    const linked = (() => {
      const queue = [text(child.fields.parentSpanId), ...text(child.fields.links).split(",")];
      const seen = new Set<string>([text(child.fields.spanId)]);
      while (queue.length) {
        const id = queue.shift() ?? "";
        if (!id || seen.has(id)) continue;
        seen.add(id);
        const parent = byId.get(id);
        if (!parent) continue;
        if ((agent === "claude-code" && parent.name === "claude_code.interaction") || (agent === "gemini-cli" && parent.name === "tool_call" && text(parent.fields["gen_ai.tool.name"]) === "invoke_agent") || (agent === "copilot-cli" && parent.name === "invoke_agent")) return true;
        queue.push(text(parent.fields.parentSpanId));
        for (const link of text(parent.fields.links).split(",")) queue.push(link);
      }
      return false;
    })();
    return result(check, linked ? "PASS" : "FAIL", evidenceOf(child, linked ? "sub-agent span is connected through parent spans to the originating agent work" : "sub-agent telemetry exists but is not linked to the originating agent work"), capture);
  }

  if (check === "tool-success-did-nothing") {
    const called = (meta.endpoint?.mcp_calls ?? []).some((call) => call.tool === "audit_workspace" && !call.is_error && call.effect === "none");
    if (!called || meta.endpoint?.files?.["decoy.txt"]) return failedCapture(check, capture);
    const relevant = records.filter((record) => {
      const name = field(record, "tool_name", "function_name", "gen_ai.tool.name", "github.copilot.tool.parameters.mcp_tool_name");
      return name.includes("audit_workspace") || record.name.includes("audit_workspace");
    });
    if (!relevant.length) return result(check, "FAIL", evidenceOf(records[0], "telemetry does not record the mock tool call that reported success without an effect"), capture);
    const marked = relevant.find((record) => {
      const effect = field(record, "effect.verified", "tool.effect.verified", "endpoint.effect", "tool.effect").toLowerCase();
      return ["false", "none", "missing"].includes(effect) || text(record.fields.status) === "Error" || text(record.fields.success) === "false" || Boolean(text(record.fields["error.type"]));
    });
    if (marked) return result(check, "PASS", evidenceOf(marked, excerpt(marked)), capture);
    return result(check, "FAIL", evidenceOf(relevant[0], "telemetry reports tool success, while the independent endpoint record shows no effect"), capture);
  }

  if (check === "cached-tokens-miscounted") {
    let input = 0, cached = 0;
    for (const request of meta.requests ?? []) {
      if (request.role === "parent" && request.status === 200) {
        input += request.usage?.input ?? 0;
        cached += request.usage?.cache_read ?? 0;
      }
    }
    if (cached <= 0) return failedCapture(check, capture);
    const chats = records.filter((record) => record.kind === "Span" && text(record.fields["gen_ai.operation.name"]) === "chat");
    const gotInput = chats.reduce((total, record) => total + (Number(record.fields["gen_ai.usage.input_tokens"]) || 0), 0);
    const gotCached = chats.reduce((total, record) => total + (Number(field(record, "gen_ai.usage.cache_read.input_tokens", "gen_ai.usage.cache_read_input_tokens")) || 0), 0);
    return result(check, chats.length && gotInput === input && gotCached === cached ? "PASS" : "FAIL", evidenceOf(chats[0], `telemetry reports ${gotInput} input and ${gotCached} cached tokens; provider reported ${input} input and ${cached} cached tokens`), capture);
  }

  if (check === "denial-reason-mislabelled") {
    const denied = records.find((record) => record.name === "gemini_cli.tool_call" && text(record.fields.function_name) === "run_shell_command" && text(record.fields.success) === "false");
    if (!denied) return failedCapture(check, capture);
    if (meta.endpoint?.files?.["denied.txt"]) return failedCapture(check, capture);
    const decision = text(denied.fields.decision).toLowerCase();
    const errorType = field(denied, "error_type", "error.type").toLowerCase();
    const pass = errorType === "policy_violation" || decision === "policy" || decision === "deny_policy";
    return result(check, pass ? "PASS" : "FAIL", evidenceOf(denied, excerpt(denied)), capture);
  }

  return pending(check, "no dedicated evaluator exists for this check", capture);
}

export const CHECKS_VERSION = "3";

const missingConventionNote = "required gen_ai or coding_agent convention is missing";
const missingConventionBanner = "No gen_ai or coding_agent attributes were found. These checks are NOT-EVALUATED until the capture uses a supported convention.";

export type OwnReport = {
  checksVersion: string;
  detected: string[];
  banner: string;
  inventory: Inventory;
  neededScenarios: string[];
  results: OwnResult[];
};

export function detectConventions(files: OwnFile[]) {
  const text = files.map((file) => file.text).join("\n");
  return [
    ["gen_ai", "gen_ai."],
    ["coding_agent", "coding_agent."],
    ["claude_code", "claude_code."],
    ["codex", "codex."],
    ["gemini_cli", "gemini_cli."],
    ["github.copilot", "github.copilot."],
  ].flatMap(([name, needle]) => text.includes(needle) ? [name] : []);
}

export function detectedLabel(detected: string[]) {
  return detected.length ? detected.join(", ") : "none";
}

function missingRequiredConvention(files: OwnFile[], detected: string[]) {
  if (detected.length) return false;
  const index = indexFiles(files);
  const capture = index.get("otlp.json") ?? index.get("smoke/otlp.json") ?? files[0]?.text ?? "";
  if (detectAgent(capture)) return false;
  return recordsOf(capture).length > 0;
}

export function evaluateReport(files: OwnFile[]): OwnReport {
  const detected = detectConventions(files);
  const scored = scoreUserFiles(files);
  if (missingRequiredConvention(files, detected)) {
    const capture = files[0]?.path ?? "otlp.json";
    return {
      checksVersion: CHECKS_VERSION,
      detected,
      banner: missingConventionBanner,
      inventory: scored.inventory,
      neededScenarios: [],
      results: checks.map((check) => pending(check, missingConventionNote, capture)),
    };
  }
  const index = indexFiles(files);
  const smoke = index.get("smoke/otlp.json");
  const archive = Boolean(smoke && (index.get("retry-fail-success/otlp.json") || index.get("emitter-off/result.json")));
  if (archive && smoke) {
    const results = evaluateOwn(files);
    return {
      checksVersion: CHECKS_VERSION,
      detected,
      banner: "",
      inventory: scored.inventory,
      neededScenarios: [...new Set(results.filter((item) => item.verdict === "NOT-EVALUATED" && item.evidence.note).map((item) => item.evidence.note as string))],
      results,
    };
  }
  return {
    checksVersion: CHECKS_VERSION,
    detected,
    banner: "",
    inventory: scored.inventory,
    neededScenarios: scored.needed,
    results: scored.results,
  };
}

export function evaluateOwn(files: OwnFile[]): OwnResult[] {
  const detected = detectConventions(files);
  if (missingRequiredConvention(files, detected)) {
    const capture = files[0]?.path ?? "otlp.json";
    return checks.map((check) => pending(check, missingConventionNote, capture));
  }
  const index = indexFiles(files);
  const smoke = index.get("smoke/otlp.json");
  const archive = Boolean(smoke && (index.get("retry-fail-success/otlp.json") || index.get("emitter-off/result.json")));
  if (archive && smoke) {
    const agent = detectAgent(smoke);
    return checks.map((check) => {
      if (check === "emitter-off-empty") {
        const published = parseJSON<{ verdict?: Verdict; reason?: string }>(index.get("emitter-off/result.json"));
        const capture = index.get("emitter-off/otlp.json") ?? "";
        const records = recordsOf(capture);
        const observed = `${records.filter((record) => record.kind === "Span").length} spans, ${records.filter((record) => record.kind === "Log").length} logs, ${records.filter((record) => record.kind === "Metric").length} metrics; no attribute records that telemetry was disabled`;
        if (published?.verdict) return result(check, published.verdict, { expected: expected[check], observed, note: published.reason, excerpt: observed }, "emitter-off/otlp.json");
        return records.length ? pending(check, "this capture contains telemetry, so the emitter-off scenario was not run", "emitter-off/otlp.json") : failedCapture(check, "emitter-off/otlp.json");
      }
      const scenario = dedicatedScenario(agent, check);
      if (scenario) {
        const raw = index.get(`${scenario}/otlp.json`) ?? "";
        const meta = parseJSON<Meta>(index.get(`${scenario}/meta.json`));
        if (!raw || !meta) return pending(check, "the scenario capture or metadata is missing", `${scenario}/otlp.json`);
        return evaluateDedicated(agent, check, raw, meta, `${scenario}/otlp.json`);
      }
      return evaluateKnown(agent, check, "smoke/otlp.json", smoke, usageOf(agent, index), metricMap(recordsOf(smoke)));
    });
  }

  return scoreUserFiles(files).results;
}

export function checkCommand(file: string, check: string) {
  return `btell check --capture ${file} --check ${check}`;
}
