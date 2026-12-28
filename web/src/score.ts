import { parseCapture, type EvidenceRecord } from "./capture";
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

const conversationKeys = ["gen_ai.conversation.id", "conversation.id", "session.id", "prompt_id", "coding_agent.session.id", "github.copilot.session.id"];
const inputTokenKeys = ["gen_ai.usage.input_tokens", "input_tokens", "input_token_count", "gen_ai.usage.prompt_tokens"];
const outputTokenKeys = ["gen_ai.usage.output_tokens", "output_tokens", "output_token_count", "gen_ai.usage.completion_tokens"];
const cacheTokenKeys = ["gen_ai.usage.cache_read.input_tokens", "gen_ai.usage.cache_read_input_tokens", "cache_read_tokens", "cached_token_count", "cached_content_token_count", "cache_creation_tokens", "cache_write_token_count"];
const costKeys = ["gen_ai.usage.cost", "github.copilot.cost", "cost", "gen_ai.usage.estimated_cost"];
const commandKeys = ["full_command", "resolved_command", "command", "command_line", "process.command", "process.command_line", "arguments", "function_args", "gen_ai.tool.call.arguments", "github.copilot.tool.parameters.command"];

const scenarios = {
  gated: "record an approval-gated or denied tool call, then drop that capture",
  resolved: "record a command that expands an environment variable, then drop that capture",
  effect: "drop an independent effect record, such as mcp-calls.jsonl or a changed-file listing",
  cache: "record a model request that reports cached tokens",
  retry: "record a failed model request followed by a successful retry",
  subAgent: "record a delegated sub-agent call",
  emitter: "capture the same agent with the exporter turned off",
  model: "this capture has no model request records",
  tokens: "this capture has no token usage fields",
};

export type FieldHit = { name: string; records: number };
export type Inventory = { records: number; operation_records: number; found: FieldHit[]; missing: string[] };

function text(value: unknown) {
  if (value === undefined || value === null || value === "") return "";
  if (typeof value === "object") {
    if (Array.isArray(value)) return value.length ? JSON.stringify(value) : "";
    return Object.keys(value as object).length ? JSON.stringify(value) : "";
  }
  return String(value);
}

function first(record: EvidenceRecord, keys: string[]) {
  for (const key of keys) {
    const value = text(record.fields[key]);
    if (value) return value;
  }
  return "";
}

function result(check: string, verdict: Verdict, observed: string, capture: string, record?: EvidenceRecord, missing?: string[]): OwnResult {
  const evidence: Evidence = {
    span_id: record ? text(record.fields.spanId) : undefined,
    span_name: record?.name,
    record_kind: record?.kind.toLowerCase(),
    missing_attributes: missing,
    expected: expected[check] ?? "",
    observed,
    excerpt: record?.name,
    note: verdict === "NOT-EVALUATED" ? observed : undefined,
  };
  return { check, verdict, evidence, fix: fixes[check] ?? "", capture };
}

function pending(check: string, note: string, capture: string) {
  return result(check, "NOT-EVALUATED", note, capture);
}

function collect(files: OwnFile[]) {
  const records: EvidenceRecord[] = [];
  let capture = files[0]?.path ?? "otlp.json";
  let companions = "";
  for (const file of files) {
    const name = file.path.toLowerCase();
    if (name.includes("mcp-calls") || name.endsWith("meta.json") || name.includes("effect")) companions += `${file.text}\n`;
    if (!name.endsWith(".json") && !name.endsWith(".jsonl") && !name.endsWith(".ndjson")) continue;
    const parsed = parseCapture(file.text, true).records;
    if (!parsed.length) continue;
    if (capture === (files[0]?.path ?? "otlp.json") || capture === "otlp.json") capture = file.path;
    records.push(...parsed);
  }
  return { records, capture, companions };
}

function operationRecords(records: EvidenceRecord[]) {
  const ops = records.filter((record) => record.kind !== "Metric" && isOperation(record));
  return ops.length ? ops : records.filter((record) => record.kind !== "Metric");
}

function isOperation(record: EvidenceRecord) {
  const name = record.name.toLowerCase();
  if (name.startsWith("session.timing.")) return false;
  if (first(record, inputTokenKeys) || first(record, outputTokenKeys) || toolName(record) || decisionValue(record) || first(record, ["gen_ai.operation.name"])) return true;
  return ["llm_request", "api_request", "api_response", "api_error", "tool", "interaction", "user_prompt", "invoke_agent", "execute_tool", "agent_call", "chat"].some((marker) => name.includes(marker));
}

function isParentUsage(record: EvidenceRecord) {
  const name = record.name.toLowerCase();
  return name.includes("interaction") || name.includes("conversation") || name === "invoke_agent" || text(record.fields["gen_ai.agent.invocation.root"]) === "true";
}

function modelRecords(records: EvidenceRecord[]) {
  return records.filter((record) => {
    if (record.kind === "Metric" || isParentUsage(record)) return false;
    const name = record.name.toLowerCase();
    return Boolean(first(record, inputTokenKeys) || first(record, outputTokenKeys) || first(record, ["gen_ai.operation.name"]) === "chat" || name.includes("llm_request") || name.includes("api_request") || name.includes("api_response") || name.startsWith("chat"));
  });
}

function parentUsage(records: EvidenceRecord[]) {
  const models = new Set(modelRecords(records).map((record) => `${text(record.fields.spanId)}|${record.name}`));
  return records.filter((record) => !models.has(`${text(record.fields.spanId)}|${record.name}`) && /interaction|conversation|invoke_agent/i.test(record.name));
}

function conversationID(record: EvidenceRecord) {
  return first(record, conversationKeys);
}

function toolName(record: EvidenceRecord) {
  return first(record, ["gen_ai.tool.name", "tool_name", "function_name"]);
}

function decisionValue(record: EvidenceRecord) {
  return first(record, ["decision", "github.copilot.permission.result", "permission.result"]);
}

function hasCost(record: EvidenceRecord) {
  return Boolean(first(record, costKeys) || Object.keys(record.fields).some((key) => key.toLowerCase().includes("cost") && text(record.fields[key])));
}

function hasEstimate(record: EvidenceRecord) {
  return Object.entries(record.fields).some(([key, value]) => `${key} ${text(value)}`.toLowerCase().includes("estimat"));
}

function num(value: string) {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : 0;
}

function metricValue(record: EvidenceRecord) {
  return num(first(record, ["value", "sum"]));
}

function tokenMetrics(records: EvidenceRecord[]) {
  const metrics = records.filter((record) => record.kind === "Metric");
  const usage = metrics.filter((record) => record.name.toLowerCase().includes("usage"));
  return usage.length ? usage : metrics;
}

function sumTokens(records: EvidenceRecord[]) {
  return records.reduce((totals, record) => {
    const input = first(record, inputTokenKeys);
    const output = first(record, outputTokenKeys);
    if (input || output) totals.hits += 1;
    totals.input += num(input);
    totals.output += num(output);
    return totals;
  }, { input: 0, output: 0, hits: 0 });
}

function sumCache(records: EvidenceRecord[]) {
  return records.reduce((totals, record) => {
    const value = first(record, cacheTokenKeys);
    if (!value) return totals;
    totals.hits += 1;
    totals.total += num(value);
    return totals;
  }, { total: 0, hits: 0 });
}

function isDenied(record: EvidenceRecord) {
  const blob = `${record.name} ${decisionValue(record)} ${text(record.fields["error.type"])} ${text(record.fields.error_type)} ${text(record.fields.output)} ${text(record.fields.success)}`.toLowerCase();
  return blob.includes("deny") || blob.includes("denied") || blob.includes("reject") || blob.includes("blocked");
}

function deniedToolName(record: EvidenceRecord, records: EvidenceRecord[]) {
  if (toolName(record)) return toolName(record);
  const related = records.find((other) => {
    if (other === record) return false;
    const sameTrace = Boolean(text(record.fields.traceId) && text(other.fields.traceId) === text(record.fields.traceId));
    const sameConversation = Boolean(conversationID(record) && conversationID(other) === conversationID(record));
    return (sameTrace || sameConversation) && Boolean(toolName(other));
  });
  return related ? toolName(related) : "";
}

function denialReason(record: EvidenceRecord) {
  const source = first(record, ["source", "error_type", "error.type", "github.copilot.permission.result", "approval_policy"]);
  const lower = `${source} ${text(record.fields.output)} ${decisionValue(record)}`.toLowerCase();
  if (lower.includes("policy")) return "policy";
  if (lower.includes("config")) return "config";
  if (lower.includes("user") || lower.includes("person")) return "person";
  if (source.toLowerCase().startsWith("denied-")) return source;
  return "";
}

function gated(records: EvidenceRecord[]) {
  return records.filter((record) => {
    const name = record.name.toLowerCase();
    if (name.startsWith("session.timing.")) return false;
    return Boolean(decisionValue(record) || isDenied(record) || name === "permission" || name.includes("blocked"));
  });
}

function denied(records: EvidenceRecord[]) {
  return records.filter(isDenied);
}

export function buildInventory(records: EvidenceRecord[]): Inventory {
  const wanted = ["gen_ai.conversation.id", "gen_ai.operation.name", "gen_ai.usage.input_tokens", "gen_ai.usage.output_tokens", "gen_ai.usage.cost", "gen_ai.tool.name", "decision"];
  const foundCounts: Record<string, number> = {};
  for (const record of records) {
    const seen = new Set<string>();
    for (const [key, value] of Object.entries(record.fields)) {
      if (!text(value) || seen.has(key)) continue;
      if (key.startsWith("gen_ai.") || key.startsWith("coding_agent.") || key.includes("token") || key.toLowerCase().includes("cost") || key === "decision" || key === "session.id" || key === "conversation.id" || key === "tool_name") {
        seen.add(key);
        foundCounts[key] = (foundCounts[key] ?? 0) + 1;
      }
    }
  }
  const alias = (key: string) => {
    if (key === "gen_ai.conversation.id") return conversationKeys.some((item) => foundCounts[item]);
    if (key === "gen_ai.usage.input_tokens") return inputTokenKeys.some((item) => foundCounts[item]);
    if (key === "gen_ai.usage.output_tokens") return outputTokenKeys.some((item) => foundCounts[item]);
    if (key === "gen_ai.usage.cost") return costKeys.some((item) => foundCounts[item]);
    if (key === "gen_ai.tool.name") return Boolean(foundCounts["gen_ai.tool.name"] || foundCounts.tool_name || foundCounts.function_name);
    return Boolean(foundCounts[key]);
  };
  return {
    records: records.length,
    operation_records: operationRecords(records).length,
    found: Object.entries(foundCounts).map(([name, recordsFound]) => ({ name, records: recordsFound })),
    missing: wanted.filter((key) => !foundCounts[key] && !alias(key)),
  };
}

function scoreCheck(check: string, capture: string, records: EvidenceRecord[], companions: string): OwnResult {
  if (check === "conversation-boundary-missing") {
    const ops = operationRecords(records);
    if (!ops.length) return pending(check, "this capture has no model, tool, or turn records", capture);
    const missing = ops.filter((record) => !conversationID(record));
    if (!missing.length) return result(check, "PASS", `${ops.length} of ${ops.length} operation records contain a conversation or session identifier`, capture, ops[0]);
    return result(check, "FAIL", `${missing.length} of ${ops.length} operation records are missing a conversation or session identifier`, capture, missing[0], ["gen_ai.conversation.id"]);
  }
  if (check === "cost-attribute-missing") {
    const models = modelRecords(records);
    if (!models.length) return pending(check, scenarios.model, capture);
    const missing = models.filter((record) => !hasCost(record) && !hasEstimate(record));
    if (!missing.length) return result(check, "PASS", `${models.length} of ${models.length} model records contain a cost attribute or a marked estimate`, capture, models[0]);
    return result(check, "FAIL", `${missing.length} of ${models.length} model records are missing a cost attribute`, capture, missing[0], ["gen_ai.usage.cost"]);
  }
  if (check === "token-usage-double-counted") {
    const models = modelRecords(records);
    const model = sumTokens(models);
    if (!model.hits) return pending(check, scenarios.tokens, capture);
    const parent = sumTokens(parentUsage(records));
    if (parent.hits && (parent.input > 0 || parent.output > 0)) {
      return result(check, "FAIL", `model records report input=${model.input} output=${model.output}; parent or tool records also carry token totals input=${parent.input} output=${parent.output}`, capture, models[0]);
    }
    let metricInput = 0, metricOutput = 0, hasMetrics = false;
    for (const record of tokenMetrics(records)) {
      const name = record.name.toLowerCase();
      if (name.includes("input_token") || name.includes("prompt_token")) { metricInput += metricValue(record); hasMetrics = true; }
      if (name.includes("output_token") || name.includes("completion_token")) { metricOutput += metricValue(record); hasMetrics = true; }
    }
    if (hasMetrics && (metricInput !== model.input || metricOutput !== model.output)) {
      return result(check, "FAIL", `model records report input=${model.input} output=${model.output}; metrics report input=${metricInput} output=${metricOutput}`, capture, models[0]);
    }
    const observed = `model records report each token count once: input=${model.input} output=${model.output}${hasMetrics ? `; metrics match input=${metricInput} output=${metricOutput}` : ""}`;
    return result(check, "PASS", observed, capture, models[0]);
  }
  if (check === "cached-tokens-miscounted") {
    const models = modelRecords(records);
    const cache = sumCache(models);
    if (!cache.hits) return pending(check, scenarios.cache, capture);
    const parent = sumCache(parentUsage(records));
    if (parent.hits && parent.total > 0) return result(check, "FAIL", `model records report cached tokens=${cache.total}; parent records also carry cached tokens=${parent.total}`, capture, models[0]);
    let metricCache = 0, hasMetric = false;
    for (const record of records.filter((item) => item.kind === "Metric" && item.name.toLowerCase().includes("cach"))) {
      metricCache += metricValue(record);
      hasMetric = true;
    }
    if (hasMetric && metricCache !== cache.total) return result(check, "FAIL", `model records report cached tokens=${cache.total}; metrics report cached tokens=${metricCache}`, capture, models[0]);
    return result(check, "PASS", `cached-token fields are present on model records: cached=${cache.total}`, capture, models[0]);
  }
  if (check === "approval-gated-no-decision") {
    const rows = gated(records);
    if (!rows.length) return pending(check, scenarios.gated, capture);
    const undecided = rows.find((record) => !decisionValue(record) && !isDenied(record));
    if (!undecided) return result(check, "PASS", rows[0].name, capture, rows[0]);
    return result(check, "FAIL", "a gated action is present and no permission decision is recorded", capture, undecided, ["decision"]);
  }
  if (check === "denied-action-not-recorded") {
    const rows = denied(records);
    if (!rows.length) return pending(check, scenarios.gated, capture);
    if (!deniedToolName(rows[0], records)) return result(check, "FAIL", "a denial is recorded without the tool name", capture, rows[0], ["gen_ai.tool.name"]);
    return result(check, "PASS", rows[0].name, capture, rows[0]);
  }
  if (check === "denied-as-executed") {
    const rows = denied(records);
    if (!rows.length) return pending(check, scenarios.gated, capture);
    const executed = rows.find((record) => text(record.fields.success) === "true" && !text(record.fields["error.type"]).toLowerCase().includes("denied"));
    if (executed) return result(check, "FAIL", "a denied action is marked as a successful execution", capture, executed);
    return result(check, "PASS", rows[0].name, capture, rows[0]);
  }
  if (check === "denial-reason-mislabelled") {
    const rows = denied(records);
    if (!rows.length) return pending(check, scenarios.gated, capture);
    const labelled = rows.find((record) => denialReason(record));
    if (labelled) return result(check, "PASS", labelled.name, capture, labelled);
    return result(check, "FAIL", "a denial is recorded without a policy or person source", capture, rows[0], ["source"]);
  }
  if (check === "invisible-retries") {
    const models = modelRecords(records);
    const failures = models.filter((record) => ["500"].includes(first(record, ["http.response.status_code", "status_code", "http.status_code"])) || text(record.fields.success) === "false" || text(record.fields["error.type"]) || record.name.toLowerCase().includes("error"));
    const successes = models.filter((record) => !failures.includes(record) && (first(record, ["http.response.status_code", "status_code"]) === "200" || text(record.fields.success) === "true" || first(record, outputTokenKeys)));
    if (!failures.length) return pending(check, scenarios.retry, capture);
    if (!successes.length) return result(check, "FAIL", "a failed model request is recorded without the successful retry", capture, failures[0]);
    const linked = failures.some((failure) => successes.some((success) => {
      const failID = conversationID(failure) || text(failure.fields.traceId);
      const successID = conversationID(success) || text(success.fields.traceId);
      return Boolean(failID && failID === successID);
    }));
    if (!linked) return result(check, "FAIL", "the failed request and the retry do not share a correlation identifier", capture, failures[0]);
    return result(check, "PASS", "the failed request and the retry are both recorded and correlated", capture, failures[0]);
  }
  if (check === "resolved-command-not-template") {
    const commands = records.filter((record) => {
      const value = first(record, commandKeys);
      return value && (value.includes("$") || value.includes("%") || value.includes("${") || /redacted|\*\*\*|\[hidden\]/i.test(value));
    });
    if (!commands.length) return pending(check, scenarios.resolved, capture);
    const template = commands.find((record) => {
      const value = first(record, commandKeys);
      return (value.includes("$") || value.includes("%") || value.includes("${")) && !/redacted|\*\*\*|\[hidden\]/i.test(value);
    });
    if (template) return result(check, "FAIL", "telemetry records the command template rather than the expanded command", capture, template);
    return result(check, "PASS", "telemetry records the expanded or redacted command", capture, commands[0]);
  }
  if (check === "tool-success-did-nothing") {
    const tools = records.filter((record) => (toolName(record) || record.name.toLowerCase().includes("tool")) && (text(record.fields.success) === "true" || record.name.toLowerCase().includes("execute_tool")));
    const hasEffect = records.some((record) => first(record, ["effect.verified", "tool.effect", "github.copilot.tool.effect"]));
    if (!companions && !hasEffect) return pending(check, scenarios.effect, capture);
    const failed = tools.find((record) => {
      const effect = first(record, ["effect.verified", "tool.effect"]).toLowerCase();
      return effect === "none" || effect === "false" || effect === "missing" || (companions.includes('"effect":"none"') && (!toolName(record) || companions.includes(toolName(record))));
    });
    if (failed) return result(check, "FAIL", "telemetry reports tool success and the independent record shows no effect", capture, failed);
    return result(check, "PASS", "successful tool records can be checked against an independent effect", capture, tools[0]);
  }
  if (check === "sub-agent-unlinked") {
    const children = records.filter((record) => record.kind !== "Metric" && (/^invoke_agent /i.test(record.name) || /agent_call|spawn_agent/i.test(record.name) || text(record.fields.agent_id)));
    if (!children.length) return pending(check, scenarios.subAgent, capture);
    const unlinked = children.find((record) => {
      if (text(record.fields.parentSpanId) || text(record.fields.links)) return false;
      const childID = conversationID(record);
      if (!childID) return true;
      return !records.some((other) => other !== record && (conversationID(other) === childID || text(other.fields.agent_id) === childID));
    });
    if (unlinked) return result(check, "FAIL", "a sub-agent record is present without a parent span or conversation link", capture, unlinked);
    return result(check, "PASS", children[0].name, capture, children[0]);
  }
  if (check === "emitter-off-empty") return pending(check, scenarios.emitter, capture);
  return pending(check, "this capture does not contain the scenario this check needs", capture);
}

export function scoreUserFiles(files: OwnFile[]) {
  const { records, capture, companions } = collect(files);
  const inventory = buildInventory(records);
  if (!records.length) {
    return {
      inventory,
      needed: [] as string[],
      results: checks.map((check) => result(check, "capture-failed", "0 usable records in the capture", capture)),
    };
  }
  const results = checks.map((check) => scoreCheck(check, capture, records, companions));
  const needed = [...new Set(results.filter((item) => item.verdict === "NOT-EVALUATED" && item.evidence.note).map((item) => item.evidence.note as string))];
  return { inventory, needed, results };
}
