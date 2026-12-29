import type { MatrixRow } from "./types";

export type Guide = {
  title: string;
  impact: string;
  action: string;
};

export const guides: Record<string, Guide> = {
  "approval-gated-no-decision": {
    title: "Does the agent record permission decisions?",
    impact: "Without a permission decision, you cannot tell from telemetry whether an action was allowed or blocked.",
    action: "Check permission and policy logs alongside tool execution events when investigating an action.",
  },
  "cached-tokens-miscounted": {
    title: "Are cached tokens counted correctly?",
    impact: "Incorrect cached-token counts lead to inaccurate usage reports and cost estimates.",
    action: "Compare telemetry with provider usage and check whether input-token totals already include cached tokens.",
  },
  "conversation-boundary-missing": {
    title: "Can you group activity by conversation?",
    impact: "Without conversation identifiers, it is difficult to tell which actions belong to the same user request.",
    action: "Group events by the recorded conversation or session identifier and verify that each new turn retains it.",
  },
  "cost-attribute-missing": {
    title: "Does the agent record costs?",
    impact: "You need another source of data to track how much the agent spends.",
    action: "Calculate estimated cost from recorded token usage and the provider's pricing, and label the result as an estimate.",
  },
  "denial-reason-mislabelled": {
    title: "Can you tell why an action was denied?",
    impact: "You cannot tell whether a policy or a person blocked the action.",
    action: "Correlate denied actions with the agent's permission configuration and policy logs.",
  },
  "denied-action-not-recorded": {
    title: "Are denied actions recorded?",
    impact: "Missing records of denied actions leave gaps when you review security incidents.",
    action: "Retain permission-denial events and alert when an expected denial produces no telemetry.",
  },
  "denied-as-executed": {
    title: "Can you tell denied actions from completed ones?",
    impact: "If a denied action appears to have run, an investigation may overstate what the agent did.",
    action: "Use the recorded permission decision together with tool results to determine whether an action ran.",
  },
  "emitter-off-empty": {
    title: "Can you detect when telemetry is turned off?",
    impact: "Your monitoring system may mistake an agent with telemetry turned off for an agent that is idle.",
    action: "Monitor collector heartbeats and alert when an active agent stops sending telemetry.",
  },
  "invisible-retries": {
    title: "Can you trace failed requests and retries?",
    impact: "Unrecorded failures can hide unreliable model requests and make slow responses harder to investigate.",
    action: "Correlate agent telemetry with model gateway or provider error logs to find failed attempts.",
  },
  "resolved-command-not-template": {
    title: "Can you trace what a command with variables did?",
    impact: "A command such as rm -rf $TARGET hides its target. Without more context on the tool record, you cannot tell what it affected.",
    action: "Keep the original command. Add an expanded copy with secrets redacted, or the process ID so you can match it to endpoint logs.",
  },
  "sub-agent-unlinked": {
    title: "Can you trace work delegated to sub-agents?",
    impact: "It is difficult to reconstruct a task when you cannot connect delegated work to the agent that started it.",
    action: "Follow parent span identifiers or recorded child conversation identifiers to reconstruct delegated work.",
  },
  "token-usage-double-counted": {
    title: "Is each token counted only once?",
    impact: "Counting the same tokens more than once inflates usage reports and cost estimates.",
    action: "Aggregate token usage from a single level, such as individual model-request spans.",
  },
  "tool-success-did-nothing": {
    title: "Can you verify that a successful tool did its work?",
    impact: "A tool can report success without changing anything, making an incomplete task appear finished.",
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
