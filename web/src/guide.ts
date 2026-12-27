import type { MatrixRow } from "./types";

export type Guide = {
  title: string;
  impact: string;
  action: string;
};

export const guides: Record<string, Guide> = {
  "approval-gated-no-decision": {
    title: "Record permission decisions",
    impact: "Without a decision record, an audit cannot tell whether an action was approved or blocked.",
    action: "Check permission and policy logs alongside tool execution events when investigating an action.",
  },
  "cached-tokens-miscounted": {
    title: "Count cached tokens correctly",
    impact: "Inconsistent cache accounting leads to incorrect usage reports and cost estimates.",
    action: "Compare telemetry with provider usage and check whether input-token totals already include cached tokens.",
  },
  "conversation-boundary-missing": {
    title: "Identify conversations and turns",
    impact: "Missing conversation identifiers make it difficult to group events from the same user request.",
    action: "Group events by the recorded conversation or session identifier and verify that each new turn retains it.",
  },
  "cost-attribute-missing": {
    title: "Report cost information",
    impact: "Without cost data, teams need another source to monitor spending.",
    action: "Calculate estimated cost from recorded token usage and the provider's pricing, and label the result as an estimate.",
  },
  "denial-reason-mislabelled": {
    title: "Explain why an action was denied",
    impact: "An incorrect or unknown denial source hides whether a policy or a person blocked the action.",
    action: "Correlate denied actions with the agent's permission configuration and policy logs.",
  },
  "denied-action-not-recorded": {
    title: "Record denied actions",
    impact: "Unrecorded denials leave gaps in security and compliance audits.",
    action: "Retain permission-denial events and alert when an expected denial produces no telemetry.",
  },
  "denied-as-executed": {
    title: "Distinguish denied actions from executed ones",
    impact: "If a denied action looks executed, incident reviews can overstate what the agent did.",
    action: "Use the recorded permission decision together with tool results to determine whether an action ran.",
  },
  "emitter-off-empty": {
    title: "Detect disabled telemetry",
    impact: "When disabled telemetry produces no signal, a monitoring system can mistake missing data for inactivity.",
    action: "Monitor collector heartbeats and alert when an active agent stops sending telemetry.",
  },
  "invisible-retries": {
    title: "Trace failed requests and retries",
    impact: "Hidden failures make unreliable model requests appear healthy and obscure the cause of latency.",
    action: "Correlate agent telemetry with model gateway or provider error logs to find failed attempts.",
  },
  "resolved-command-not-template": {
    title: "Record the command that actually ran",
    impact: "A command containing variables does not show the values used when it executed.",
    action: "Correlate tool events with endpoint process logs, and redact sensitive values before storing expanded commands.",
  },
  "sub-agent-unlinked": {
    title: "Link sub-agents to their parent",
    impact: "Unlinked child activity makes it hard to reconstruct a complete task.",
    action: "Follow parent span identifiers or recorded child conversation identifiers to reconstruct delegated work.",
  },
  "token-usage-double-counted": {
    title: "Avoid counting tokens more than once",
    impact: "Adding totals from both parent and child spans can inflate usage and cost.",
    action: "Aggregate token usage from a single level, such as individual model-request spans.",
  },
  "tool-success-did-nothing": {
    title: "Verify that successful tools had an effect",
    impact: "A tool can report success even when it changed nothing, leaving monitoring with a false impression of completion.",
    action: "Verify important actions against an independent record, such as a changed file, database entry, or service audit log.",
  },
};

const agentNames: Record<string, string> = {
  "claude-code": "Claude Code",
  "codex-cli": "Codex CLI",
  "gemini-cli": "Gemini CLI",
  "copilot-cli": "GitHub Copilot CLI",
};

export function agentName(agent: string) {
  return agentNames[agent] ?? agent;
}

export function checkTitle(check: string) {
  return guides[check]?.title ?? check;
}

function csvCell(value: string) {
  const safe = /^[=+\-@\t\r]/.test(value) ? `'${value}` : value;
  return `"${safe.replaceAll('"', '""')}"`;
}

export function downloadRows(rows: MatrixRow[], format: "csv" | "json") {
  const columns = ["agent", "agent_version", "check", "verdict", "reason", "capture", "reproduce"] as const;
  const content = format === "json"
    ? JSON.stringify(rows, null, 2)
    : [
        columns.join(","),
        ...rows.map((row) => columns.map((column) => csvCell(row[column] ?? "")).join(",")),
      ].join("\r\n");
  const blob = new Blob([content], {
    type: format === "json" ? "application/json" : "text/csv;charset=utf-8",
  });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = `agent-telemetry-matrix.${format}`;
  document.body.appendChild(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 0);
}
