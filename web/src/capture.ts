import type { MatrixRow } from "./types";

// Captured telemetry has several exporter-specific shapes.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type Json = any;

export type EvidenceRecord = {
  id: number;
  kind: "Span" | "Log" | "Metric";
  name: string;
  fields: Record<string, unknown>;
  time?: number;
  raw: Json;
};

export type Capture = {
  records: EvidenceRecord[];
  text: string;
  documents: Json[];
};

export type ModelRequest = {
  index: number;
  role?: string;
  status: number;
  response?: { tool?: string; args?: Record<string, unknown>; text?: string; error?: string };
  usage?: { input?: number; output?: number; cache_read?: number };
};

export type TestMeta = {
  requests?: ModelRequest[];
  endpoint?: {
    command?: string;
    files?: Record<string, string>;
    mcp_calls?: { tool: string; effect?: string; is_error?: boolean }[];
  };
};

const cache = new Map<string, Promise<string>>();

export function fileUrl(path: string) {
  return `${import.meta.env.BASE_URL}${path}`;
}

export function fetchText(path: string): Promise<string> {
  const existing = cache.get(path);
  if (existing) return existing;
  const promise = (async () => {
    const response = await fetch(fileUrl(path));
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    const bytes = new Uint8Array(await response.arrayBuffer());
    const encoding = bytes[0] === 0xff && bytes[1] === 0xfe ? "utf-16le"
      : bytes[0] === 0xfe && bytes[1] === 0xff ? "utf-16be" : "utf-8";
    const text = new TextDecoder(encoding).decode(bytes);
    if (/^\s*<!doctype html/i.test(text) || /^\s*<html/i.test(text)) {
      throw new Error("The capture file is unavailable.");
    }
    return text;
  })();
  cache.set(path, promise);
  promise.catch(() => cache.delete(path));
  return promise;
}

export function parseDocuments(text: string): Json[] {
  const trimmed = text.trim();
  if (!trimmed) return [];
  try {
    const value = JSON.parse(trimmed);
    return Array.isArray(value) ? value : [value];
  } catch {
    // Exporters can concatenate multiple JSON documents.
  }
  const documents: Json[] = [];
  let depth = 0;
  let start = -1;
  let quoted = false;
  let escaped = false;
  for (let i = 0; i < text.length; i++) {
    const char = text[i];
    if (start < 0) {
      if (char === "{" || char === "[") {
        start = i;
        depth = 1;
      }
      continue;
    }
    if (quoted) {
      if (escaped) escaped = false;
      else if (char === "\\") escaped = true;
      else if (char === '"') quoted = false;
      continue;
    }
    if (char === '"') quoted = true;
    else if (char === "{" || char === "[") depth++;
    else if (char === "}" || char === "]") {
      depth--;
      if (depth === 0) {
        try {
          documents.push(JSON.parse(text.slice(start, i + 1)));
        } catch {
          // Keep other readable records; the original file remains available.
        }
        start = -1;
      }
    }
  }
  return documents;
}

function decode(value: Json): unknown {
  if (!value || typeof value !== "object" || Array.isArray(value)) return value;
  if ("arrayValue" in value) return (value.arrayValue?.values ?? []).map(decode);
  if ("kvlistValue" in value) return attributes(value.kvlistValue?.values ?? []);
  for (const key of ["stringValue", "intValue", "boolValue", "doubleValue", "bytesValue"]) {
    if (key in value) return value[key];
  }
  if (Object.keys(value).length === 0) return "";
  return value;
}

export function attributes(value: Json): Record<string, unknown> {
  if (!value) return {};
  if (Array.isArray(value)) {
    return Object.fromEntries(value.map((item) => [String(item.key ?? ""), decode(item.value)]));
  }
  return typeof value === "object" ? { ...value } : {};
}

function timestamp(value: Json, nanos = false): number | undefined {
  if (value === undefined || value === null) return undefined;
  if (Array.isArray(value)) return Number(value[0]) * 1000 + Number(value[1] ?? 0) / 1e6;
  if (nanos) return Number(value) / 1e6;
  const parsed = Date.parse(String(value));
  return Number.isFinite(parsed) ? parsed : undefined;
}

export function parseCapture(text: string, telemetry: boolean): Capture {
  const documents = parseDocuments(text);
  const records: EvidenceRecord[] = [];
  if (!telemetry) return { records, text, documents };

  function add(kind: EvidenceRecord["kind"], raw: Json, resourceFields: Record<string, unknown> = {}) {
    if (!raw || typeof raw !== "object") return;
    const fields = { ...resourceFields, ...attributes(raw.resource?.attributes), ...attributes(raw.attributes) };
    const body = decode(raw.body);
    const name = String(raw.name || raw.descriptor?.name || fields["event.name"] || raw.eventName ||
      (typeof body === "string" && body) || kind);
    if (kind === "Span") {
      if (raw.spanId) fields.spanId = raw.spanId;
      if (raw.parentSpanId) fields.parentSpanId = raw.parentSpanId;
      if (raw.traceId) fields.traceId = raw.traceId;
    }
    if (Array.isArray(raw.links) && raw.links.length) {
      fields.links = raw.links.map((link: Json) => String(link?.spanId ?? "")).filter(Boolean).join(",");
    }
    if (raw.status?.code) {
      const code = raw.status.code;
      fields["status"] = code === 2 || code === "STATUS_CODE_ERROR" ? "Error"
        : code === 1 || code === "STATUS_CODE_OK" ? "OK" : String(code);
      if (raw.status.message) fields["status.message"] = raw.status.message;
    }
    if (kind === "Log" && body !== undefined && body !== "" && body !== name) fields.body = body;
    for (const [index, event] of (Array.isArray(raw.events) ? raw.events : []).entries()) {
      const eventAttrs = attributes(event.attributes);
      const prefix = `event.${event.name || index + 1}`;
      const entries = Object.entries(eventAttrs);
      if (entries.length === 0) fields[prefix] = event.name || "event";
      for (const [key, value] of entries) fields[`${prefix}.${key}`] = value;
    }
    records.push({
      id: records.length,
      kind,
      name,
      fields,
      time: timestamp(raw.startTimeUnixNano ?? raw.timeUnixNano, true) ??
        timestamp(raw.startTime ?? raw.hrTime) ??
        timestamp(fields["event.timestamp"]),
      raw,
    });
  }

  function addMetric(metric: Json, resourceFields: Record<string, unknown> = {}) {
    const container = metric.sum ?? metric.gauge ?? metric.histogram ?? metric.exponentialHistogram ?? metric;
    const points = container?.dataPoints ?? [];
    if (!points.length) {
      add("Metric", metric, resourceFields);
      return;
    }
    for (const point of points) {
      const fields = { ...resourceFields, ...attributes(point.attributes) };
      const value = point.asInt ?? point.asDouble ?? point.value;
      if (value !== undefined) {
        if (value && typeof value === "object") {
          if (value.sum !== undefined) fields.sum = value.sum;
          if (value.count !== undefined) fields.count = value.count;
        } else fields.value = value;
      } else {
        if (point.sum !== undefined) fields.sum = point.sum;
        if (point.count !== undefined) fields.count = point.count;
      }
      if (metric.unit) fields.unit = metric.unit;
      records.push({
        id: records.length,
        kind: "Metric",
        name: String(metric.name || metric.descriptor?.name || "Metric"),
        fields,
        time: timestamp(point.timeUnixNano, true) ?? timestamp(point.endTime),
        raw: { name: metric.name || metric.descriptor?.name, unit: metric.unit, dataPoint: point },
      });
    }
  }

  for (const doc of documents) {
    if (!doc || typeof doc !== "object") continue;
    for (const resource of doc.resourceSpans ?? []) {
      const resourceFields = attributes(resource.resource?.attributes);
      for (const scope of resource.scopeSpans ?? []) {
        for (const span of scope.spans ?? []) add("Span", span, resourceFields);
      }
    }
    for (const resource of doc.resourceLogs ?? []) {
      const resourceFields = attributes(resource.resource?.attributes);
      for (const scope of resource.scopeLogs ?? []) {
        for (const log of scope.logRecords ?? []) add("Log", log, resourceFields);
      }
    }
    for (const resource of doc.resourceMetrics ?? []) {
      const resourceFields = attributes(resource.resource?.attributes);
      for (const scope of resource.scopeMetrics ?? []) {
        for (const metric of scope.metrics ?? []) addMetric(metric, resourceFields);
      }
    }
    if (!doc.resourceSpans && !doc.resourceLogs && !doc.resourceMetrics && (doc.name || doc.descriptor)) {
      if (doc.type === "metric" || doc.dataPoints || doc.descriptor) addMetric(doc);
      else add(doc.type === "log" || (!doc.spanId && doc.type !== "span") ? "Log" : "Span", doc);
    }
  }
  records.sort((a, b) => {
    if (a.time === undefined && b.time === undefined) return a.id - b.id;
    if (a.time === undefined) return 1;
    if (b.time === undefined) return -1;
    return a.time - b.time;
  });
  return { records, text, documents };
}

export const requirements: Record<string, string> = {
  "approval-gated-no-decision": "Whether each action that needed approval was allowed or denied.",
  "cached-tokens-miscounted": "Cached-token counts that match the usage reported for the same request.",
  "conversation-boundary-missing": "An identifier for the conversation or the user's request.",
  "cost-attribute-missing": "The cost of using the model.",
  "denial-reason-mislabelled": "Why the action was denied, such as a policy or a person's decision.",
  "denied-action-not-recorded": "Every action that the agent was prevented from performing.",
  "denied-as-executed": "A clear indication that a denied action was blocked.",
  "emitter-off-empty": "A signal that lets monitoring distinguish turned-off telemetry from an idle agent.",
  "invisible-retries": "Failed model requests and the retries that followed them.",
  "resolved-command-not-template": "Enough context on the tool record to trace what a command with variables did, without exposing secrets.",
  "sub-agent-unlinked": "A link between delegated work and the agent that started it.",
  "token-usage-double-counted": "Token counts that match the actual usage of each request.",
  "tool-success-did-nothing": "Whether the tool produced the change it reported.",
};

const fieldPatterns: Record<string, RegExp> = {
  "approval-gated-no-decision": /decision|permission|approval_policy|^tool_name$|^function_name$|gen_ai\.tool\.name$/i,
  "cached-tokens-miscounted": /cach|input.*token|token.*input/i,
  "conversation-boundary-missing": /conversation|prompt_id|interaction\.sequence|initiator|turn_id|turn\.id|session\.id$/i,
  "cost-attribute-missing": /cost|price|estimate/i,
  "denial-reason-mislabelled": /decision|^source$|denial|denied|policy|permission|^output$|^error$|error\.type$|error_type$/i,
  "denied-action-not-recorded": /decision|permission|denial|denied|^success$|^output$|^error$|error\.type$/i,
  "denied-as-executed": /decision|permission|denied|^success$|^output$|^error$|error\.type$|^status$/i,
  "emitter-off-empty": /$^/,
  "invisible-retries": /attempt|retry|retries|status_code|status\.code|^status$|^success$|^error$|error\.type$|error\.message$/i,
  "resolved-command-not-template": /command|arguments|function_args|tool\.parameters|^output$|\.output$|tool\.call\.result|^tool_name$|^function_name$|gen_ai\.tool\.name$/i,
  "sub-agent-unlinked": /sub.?agent|child|parent|spawn|agent\.name|agent_name|agent_id|conversation\.id|^spanId$|^traceId$|^tool_name$|gen_ai\.tool\.name$|^output$/i,
  "token-usage-double-counted": /token/i,
  "tool-success-did-nothing": /^success$|^status$|^output$|tool\.call\.result|^tool_name$|^function_name$|gen_ai\.tool\.name$/i,
};

const excluded = /system_instructions|request_text|response_text|tool\.definitions|tool\.description|session\.timing|^auth\.|^user\.id$|^host\.|^os\.|^process\.|installation|organization|decision_model|decision_source/i;

export function formatValue(value: unknown): string {
  if (value === null || value === undefined) return "null";
  if (typeof value === "string") return value;
  if (typeof value === "object" && !Array.isArray(value) && Object.keys(value).length === 0) return "{}";
  return JSON.stringify(value);
}

function isEmpty(value: unknown) {
  return value === undefined || value === null || value === "" ||
    (typeof value === "object" && Object.keys(value as object).length === 0);
}

export function relevantFields(record: EvidenceRecord, check: string): [string, unknown][] {
  const pattern = fieldPatterns[check];
  if (!pattern) return [];
  return Object.entries(record.fields).filter(([key]) => pattern.test(key) && !excluded.test(key));
}

function score(record: EvidenceRecord, row: MatrixRow): number {
  const name = record.name.toLowerCase();
  const fields = relevantFields(record, row.check);
  const present = fields.filter(([, value]) => !isEmpty(value));
  if (/session\.timing|session\.provisioning|startup|ripgrep_fallback|model_routing|schedule_tool_calls/.test(name)) return 0;
  const tool = /tool|permission|blocked|denied|decision/.test(name);
  const request = /llm|chat |^chat|api_request|api_response|api_error|response|sse_event/.test(name);

  switch (row.check) {
    case "approval-gated-no-decision":
    case "denial-reason-mislabelled":
    case "denied-action-not-recorded":
    case "denied-as-executed":
      if (!tool) return 0;
      return 2 + present.length + (/blocked|permission|decision|tool_result|tool_call|execute_tool/.test(name) ? 5 : 0);
    case "cached-tokens-miscounted":
      return present.some(([key]) => /cach/i.test(key)) ? (record.kind === "Metric" ? 2 : 5) : 0;
    case "conversation-boundary-missing":
      if (/conversation_starts|user_prompt|interaction$|first_turn|invoke_agent/.test(name)) return 10;
      if (record.fields["github.copilot.initiator"] === "user") return 8;
      return 0;
    case "cost-attribute-missing":
      if (present.length) return 10;
      return /llm_request|llm_call|^chat|api_response|api_request/.test(name) && record.kind !== "Metric" ? 2 : 0;
    case "invisible-retries": {
      if (record.kind === "Metric") return 0;
      const failed = present.some(([key, value]) =>
        (/status/.test(key) && (/^[45]\d\d$/.test(String(value)) || value === "Error")) ||
        (/error/.test(key) && !isEmpty(value)));
      if (failed) return 12;
      if (/retry/.test(name)) return 11;
      if (request && present.length) return 5;
      return 0;
    }
    case "resolved-command-not-template":
      if (present.some(([, value]) => formatValue(value).includes("btell_resolved"))) return 14;
      if (present.some(([, value]) => formatValue(value).includes("BTELL_RESOLVED_VALUE"))) return 12;
      return tool && present.some(([key]) => /command|arguments|function_args/.test(key)) ? 8 : 0;
    case "sub-agent-unlinked": {
      if (record.kind === "Metric") return 0;
      const content = `${name} ${present.map(([key, value]) => `${key}=${formatValue(value)}`).join(" ")}`;
      if (/sub.?agent|child|spawn|invoke_agent|complete_task|execute_tool task|agent_call|\.agent\.(start|finish)/.test(content.replace(/parentSpanId=\S+/g, ""))) return 10;
      if (/interaction$/.test(name)) return 4;
      return 0;
    }
    case "token-usage-double-counted":
      if (!present.some(([key]) => /token/i.test(key))) return 0;
      if (record.kind === "Metric") return /token/.test(name) ? 3 : 0;
      return request ? 6 : 2;
    case "tool-success-did-nothing":
      if (!tool || record.kind === "Metric") return 0;
      return 2 + present.length + (/execution|tool_result|tool_call|execute_tool/.test(name) ? 5 : 0);
    default:
      return 0;
  }
}

export function selectEvidence(records: EvidenceRecord[], row: MatrixRow) {
  return records
    .map((record) => ({ record, score: score(record, row) }))
    .filter((item) => item.score > 0)
    .sort((a, b) => b.score - a.score || a.record.id - b.record.id)
    .map((item) => item.record);
}

export function finding(row: MatrixRow): string {
  const reason = row.reason ?? "";
  const generic = /^(check passed|gap present) on live (log )?capture evidence$/.test(reason);
  if (!generic && reason) {
    if (reason === "live denial capture verified: tool blocked_on_user with decision reject") {
      return "The tool span records that the action was rejected.";
    }
    const text = reason.charAt(0).toUpperCase() + reason.slice(1);
    return /[.!?]$/.test(text) ? text : `${text}.`;
  }
  const pass = row.verdict === "PASS";
  const fail = row.verdict === "FAIL";
  if (!pass && !fail) return reason || "No finding was recorded.";

  const messages: Record<string, [string, string]> = {
    "approval-gated-no-decision": ["The capture includes an explicit permission decision.", "The capture contains no explicit permission decision."],
    "cached-tokens-miscounted": ["Cached token counts match the agent’s reported usage.", "Cached token counts differ from the agent’s reported usage."],
    "conversation-boundary-missing": ["The capture marks the conversation or user turn.", "The capture has no conversation or turn marker."],
    "cost-attribute-missing": ["The capture includes a cost attribute.", "The capture contains no cost attribute."],
    "denial-reason-mislabelled": ["The capture identifies the source of the denial.", "The capture does not clearly identify the source of the denial."],
    "denied-action-not-recorded": ["The capture records the denied action.", "The capture does not record the denied action."],
    "denied-as-executed": ["The capture distinguishes the denied action from an executed one.", "The capture does not distinguish the denied action from an executed one."],
    "token-usage-double-counted": ["Recorded token totals match the independent usage totals.", "Recorded token totals differ from the independent usage totals."],
  };
  return messages[row.check]?.[pass ? 0 : 1] ?? (pass ? "The capture meets this requirement." : "The capture does not meet this requirement.");
}
