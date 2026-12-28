import { useId, useState } from "react";
import type { Detail } from "./reference";
import type { MatrixRow } from "./types";

type Option = { label: string; description: string; choices?: string[] };

const exporters = ["otlp", "none", "console"];
const binary = ["1", "0"];
const boolean = ["true", "false"];
const codexExporters = ["otlp-http", "none"];

const options: Record<string, Option> = {
  CLAUDE_CODE_ENABLE_TELEMETRY: { label: "Enable telemetry", description: "Turn Claude Code's telemetry on or off.", choices: binary },
  CLAUDE_CODE_ENHANCED_TELEMETRY_BETA: { label: "Detailed traces", description: "Enable Claude Code's detailed tracing of model requests and tools.", choices: binary },
  OTEL_TRACES_EXPORTER: { label: "Traces", description: "Choose where to send traces.", choices: exporters },
  OTEL_LOGS_EXPORTER: { label: "Logs", description: "Choose where to send log events.", choices: exporters },
  OTEL_METRICS_EXPORTER: { label: "Metrics", description: "Choose where to send usage metrics.", choices: exporters },
  OTEL_LOG_TOOL_DETAILS: { label: "Tool details", description: "Include details about tool calls, which may contain sensitive information.", choices: binary },
  OTEL_LOG_TOOL_CONTENT: { label: "Tool content", description: "Include tool inputs and outputs, which may contain sensitive information.", choices: binary },
  OTEL_LOG_USER_PROMPTS: { label: "User prompts", description: "Include the text of user prompts.", choices: binary },
  "permission mode": { label: "Permission mode", description: "Controls how Claude Code approves tool calls.", choices: ["default", "acceptEdits", "plan", "dontAsk", "bypassPermissions"] },
  "otel.exporter": { label: "Logs", description: "Choose whether Codex sends log events to a collector.", choices: codexExporters },
  "otel.trace_exporter": { label: "Traces", description: "Choose whether Codex sends traces to a collector.", choices: codexExporters },
  "otel.metrics_exporter": { label: "Metrics", description: "Choose whether Codex sends metrics to a collector.", choices: codexExporters },
  "otel.log_user_prompt": { label: "User prompts", description: "Include the text of user prompts.", choices: boolean },
  approval_policy: { label: "Approval policy", description: "Controls when Codex asks for approval.", choices: ["never", "on-request", "untrusted"] },
  sandbox: { label: "Sandbox", description: "Controls which files Codex can change.", choices: ["read-only", "workspace-write", "danger-full-access"] },
  "features.multi_agent": { label: "Sub-agents", description: "Allow Codex to delegate work to other agents.", choices: boolean },
  GEMINI_TELEMETRY_ENABLED: { label: "Enable telemetry", description: "Turn Gemini CLI's telemetry on or off.", choices: boolean },
  GEMINI_TELEMETRY_OTLP_PROTOCOL: { label: "Export protocol", description: "Protocol used to send telemetry.", choices: ["http", "grpc"] },
  GEMINI_TELEMETRY_USE_COLLECTOR: { label: "Use a collector", description: "Send telemetry to an OpenTelemetry Collector.", choices: boolean },
  GEMINI_TELEMETRY_LOG_PROMPTS: { label: "User prompts", description: "Include the text of user prompts.", choices: boolean },
  "approval mode": { label: "Approval mode", description: "Controls how Gemini CLI approves tool calls.", choices: ["default", "auto_edit", "yolo", "plan"] },
  policy: { label: "Test policy", description: "The policy used to block a command during this test." },
  COPILOT_OTEL_ENABLED: { label: "Enable telemetry", description: "Turn GitHub Copilot CLI's telemetry on or off.", choices: boolean },
  COPILOT_OFFLINE: { label: "Offline mode", description: "The test enabled offline mode to use a local model. Turn it off when using your usual Copilot provider.", choices: boolean },
  COPILOT_OTEL_FILE_EXPORTER_PATH: { label: "Telemetry file", description: "Path of the file where Copilot writes telemetry." },
  OTEL_INSTRUMENTATION_GENAI_CAPTURE_CONTENT: { label: "Capture content", description: "Controls whether prompts and tool content are recorded.", choices: ["SPAN_ONLY", "NO_CONTENT", "EVENT_ONLY", "SPAN_AND_EVENT"] },
  permissions: { label: "Test permissions", description: "The permission flags used during this test." },
};

const dedicated = ["retry-fail-success", "resolved-command", "sub-agent", "decoy-tool", "cache-token-usage", "policy-denial"];

type Format = "powershell" | "bash" | "file";

function quote(value: string, format: Format) {
  return format === "powershell"
    ? `'${value.replace(/'/g, "''")}'`
    : `'${value.replace(/'/g, "'\\''")}'`;
}

export function downloadFile(name: string, text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: "text/plain;charset=utf-8" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 0);
}

function endpointError(value: string) {
  try {
    const url = new URL(value);
    if (!["http:", "https:"].includes(url.protocol) || url.username || url.password || url.search || url.hash) {
      return "Enter an HTTP or HTTPS collector address without credentials, query parameters, or a fragment.";
    }
    return "";
  } catch {
    return "Enter a collector address, for example http://127.0.0.1:4318.";
  }
}

function render(agent: string, values: Record<string, string>, endpoint: string, format: Format) {
  const base = endpoint.trim().replace(/\/+$/, "");
  if (agent === "codex-cli") {
    const lines = ["# Merge these settings into ~/.codex/config.toml (CODEX_HOME/config.toml)."];
    if (values.approval_policy) lines.push(`approval_policy = ${JSON.stringify(values.approval_policy)}`);
    if (values.sandbox) lines.push(`sandbox_mode = ${JSON.stringify(values.sandbox)}`);
    if (values["features.multi_agent"]) lines.push("", "[features]", `multi_agent = ${values["features.multi_agent"]}`);
    lines.push("", "[otel]");
    for (const [key, signal] of [["exporter", "logs"], ["trace_exporter", "traces"], ["metrics_exporter", "metrics"]]) {
      const value = values[`otel.${key}`];
      if (value === undefined) continue;
      lines.push(value === "otlp-http"
        ? `${key} = { otlp-http = { endpoint = ${JSON.stringify(`${base}/v1/${signal}`)}, protocol = "binary" } }`
        : `${key} = ${JSON.stringify(value)}`);
    }
    if (values["otel.log_user_prompt"] !== undefined) lines.push(`log_user_prompt = ${values["otel.log_user_prompt"]}`);
    return lines.join("\n") + "\n";
  }

  const env: Record<string, string> = {};
  for (const [key, value] of Object.entries(values)) {
    if (/^[A-Z][A-Z0-9_]*$/.test(key)) env[key] = value;
  }
  if (agent === "claude-code") {
    env.OTEL_EXPORTER_OTLP_ENDPOINT = base;
    env.OTEL_EXPORTER_OTLP_PROTOCOL = "http/protobuf";
  } else if (agent === "gemini-cli") {
    env.GEMINI_TELEMETRY_OTLP_ENDPOINT = base;
  }

  const lines = Object.entries(env).map(([key, value]) =>
    format === "powershell" ? `$env:${key} = ${quote(value, format)}` : `export ${key}=${quote(value, format)}`);
  lines.push("");
  if (agent === "claude-code") {
    lines.push(`claude${values["permission mode"] ? ` --permission-mode ${quote(values["permission mode"], format)}` : ""}`);
  } else if (agent === "gemini-cli") {
    if (values.policy) lines.push("# Add --policy <path> to load your own policy file.");
    lines.push(`gemini${values["approval mode"] ? ` --approval-mode ${quote(values["approval mode"], format)}` : ""}`);
  } else if (agent === "copilot-cli") {
    if (values.permissions) {
      lines.push("# Test permissions: " + values.permissions);
      lines.push("# The command below starts Copilot with your usual permissions.");
    }
    lines.push("copilot");
  }
  return lines.join("\n") + "\n";
}

export function Configuration({ row, detail }: { row: MatrixRow; detail: Detail }) {
  const id = useId();
  const original = Object.fromEntries(Object.entries(detail.conditions.settings).map(([key, value]) => [key, String(value)]));
  const initialEndpoint = detail.conditions.scenario === "smoke" || detail.conditions.scenario === "emitter-off"
    ? `http://127.0.0.1:${row.agent === "codex-cli" ? 4319 : row.agent === "gemini-cli" ? 4321 : 4318}`
    : "http://127.0.0.1:4318";
  const [values, setValues] = useState<Record<string, string>>(original);
  const [endpoint, setEndpoint] = useState(initialEndpoint);
  const [format, setFormat] = useState<Format>(row.agent === "codex-cli" ? "file" : "powershell");
  const [manual, setManual] = useState<string | null>(null);
  const [status, setStatus] = useState("");

  const generated = render(row.agent, values, endpoint, format);
  const output = manual ?? generated;
  const changed = Object.keys(original).filter((key) => values[key] !== original[key]);
  const error = row.agent === "copilot-cli" ? "" : endpointError(endpoint.trim());
  const modified = changed.length > 0 || endpoint !== initialEndpoint || manual !== null;
  const scenario = detail.conditions.scenario;
  const testScenario = dedicated.includes(scenario) ? scenario : "sub-agent";
  const testFile = `btell-${row.agent}-config.json`;

  function update(key: string, value: string) {
    setValues((previous) => ({ ...previous, [key]: value }));
    setManual(null);
    setStatus("");
  }

  function reset() {
    setValues(original);
    setEndpoint(initialEndpoint);
    setManual(null);
    setStatus("Test settings restored.");
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(output);
      setStatus("Configuration copied.");
    } catch {
      setStatus("Couldn’t copy automatically. Select the configuration and copy it manually.");
    }
  }

  const filename = row.agent === "codex-cli" ? "config.toml"
    : `btell-${row.agent}.${format === "powershell" ? "ps1" : "sh"}`;

  return (
    <section className="config-section" aria-labelledby={`${id}-title`} tabIndex={-1}>
      <div className="config-heading">
        <h3 id={`${id}-title`}>Configure this agent</h3>
        {modified && <button type="button" className="text-button" onClick={reset}>Reset to test settings</button>}
      </div>
      <p className="small-note">
        Adjust the settings used in this test, then copy or download the configuration for your own environment.
      </p>
      <details className="reproduce config-details">
        <summary>Edit agent settings{changed.length > 0 ? ` (${changed.length} changed)` : ""}</summary>
        <div className="config-grid">
          {Object.keys(original).map((key, index) => {
            const option = options[key];
            const fieldId = `${id}-${index}`;
            const isChanged = values[key] !== original[key];
            const choices = option?.choices
              ? [...new Set([original[key], ...option.choices])]
              : undefined;
            return (
              <div className={`config-field${isChanged ? " config-changed" : ""}`} key={key}>
                <label htmlFor={fieldId}>{option?.label ?? key}</label>
                <code>{key}</code>
                {key === "policy" || key === "permissions" ? (
                  <input id={fieldId} value={values[key]} readOnly aria-describedby={`${fieldId}-help`} />
                ) : choices ? (
                  <select id={fieldId} value={values[key]} onChange={(event) => update(key, event.target.value)}
                    aria-describedby={`${fieldId}-help`}>
                    {choices.map((choice) => <option key={choice} value={choice}>{choice}</option>)}
                  </select>
                ) : (
                  <input id={fieldId} value={values[key]} onChange={(event) => update(key, event.target.value)}
                    aria-describedby={`${fieldId}-help`} />
                )}
                <span id={`${fieldId}-help`} className="small-note">
                  {option?.description}
                  {isChanged && <strong> Tested value: {original[key]}.</strong>}
                </span>
              </div>
            );
          })}
          {row.agent !== "copilot-cli" && (
            <div className={`config-field${endpoint !== initialEndpoint ? " config-changed" : ""}`}>
              <label htmlFor={`${id}-endpoint`}>Collector address</label>
              <code>{row.agent === "claude-code" ? "OTEL_EXPORTER_OTLP_ENDPOINT"
                : row.agent === "gemini-cli" ? "GEMINI_TELEMETRY_OTLP_ENDPOINT" : "otel endpoint"}</code>
              <input id={`${id}-endpoint`} type="url" value={endpoint} aria-invalid={Boolean(error)}
                aria-describedby={`${id}-endpoint-help`}
                onChange={(event) => { setEndpoint(event.target.value); setManual(null); setStatus(""); }} />
              <span id={`${id}-endpoint-help`} className={error ? "config-error" : "small-note"}>
                {error || (row.agent === "gemini-cli" && values.GEMINI_TELEMETRY_OTLP_PROTOCOL === "grpc"
                  ? "Use your collector's gRPC address, usually http://127.0.0.1:4317."
                  : "Use the base address of your collector.")}
              </span>
            </div>
          )}
        </div>
      </details>

      {row.agent !== "codex-cli" && (
        <div className="segmented config-formats" role="group" aria-label="Configuration format">
          <button type="button" aria-pressed={format === "powershell"} onClick={() => { setFormat("powershell"); setManual(null); setStatus(""); }}>PowerShell</button>
          <button type="button" aria-pressed={format === "bash"} onClick={() => { setFormat("bash"); setManual(null); setStatus(""); }}>Bash</button>
        </div>
      )}
      <label className="config-output-label" htmlFor={`${id}-output`}>
        {row.agent === "codex-cli" ? "Codex configuration (config.toml)" : "Configuration for your terminal"}
      </label>
      <textarea id={`${id}-output`} className="config-code" dir="ltr" spellCheck={false}
        rows={Math.min(16, output.split("\n").length + 1)} value={output}
        onChange={(event) => { setManual(event.target.value); setStatus(""); }} />
      <p className="small-note">
        {manual !== null
          ? "You edited this configuration directly. Changing a setting above will replace your direct edits."
          : "You can also edit the configuration text directly."}
        {" "}Published test results remain unchanged.
      </p>
      <div className="config-actions">
        <button type="button" className="button button-small button-primary" disabled={Boolean(error) && manual === null} onClick={() => void copy()}>Copy configuration</button>
        <button type="button" className="button button-small" disabled={Boolean(error) && manual === null}
          onClick={() => { downloadFile(filename, output); setStatus(`Downloaded ${filename}.`); }}>Download configuration</button>
      </div>

      <details className="reproduce">
        <summary>Run a local test with these settings</summary>
        <p className="small-note">
          Download the settings selected above and run them with Btell's local test model.
          The test saves its output in a separate temporary folder.
          {testScenario !== scenario && ` This will run the sub-agent test because the original ${scenario === "emitter-off" ? "disabled-telemetry" : "basic"} test uses a separate script.`}
          {manual !== null && " Direct edits to the configuration text are excluded from this test file."}
        </p>
        <button type="button" className="button button-small" onClick={() => {
          downloadFile(testFile, JSON.stringify({ agent: row.agent, scenario: testScenario, settings: values }, null, 2) + "\n");
          setStatus(`Downloaded ${testFile}.`);
        }}>Download test settings</button>
        <pre className="config-command" dir="ltr"><code>{`python scripts/capture.py --config ${testFile}`}</code></pre>
      </details>
      <p className="small-note config-status" role="status">{status}</p>
    </section>
  );
}

export function CollectorEditor({ initial }: { initial: string }) {
  const id = useId();
  const [value, setValue] = useState(initial);
  const [status, setStatus] = useState("");
  return (
    <details className="reproduce">
      <summary>Collect this data</summary>
      <p className="small-note">Edit this OpenTelemetry Collector configuration to change where telemetry is received and sent.</p>
      <label className="sr-only" htmlFor={id}>Collector configuration</label>
      <textarea id={id} className="config-code" dir="ltr" spellCheck={false} rows={14}
        value={value} onChange={(event) => { setValue(event.target.value); setStatus(""); }} />
      <div className="config-actions">
        <button type="button" className="button button-small" onClick={async () => {
          try {
            await navigator.clipboard.writeText(value);
            setStatus("Collector configuration copied.");
          } catch {
            setStatus("Couldn’t copy automatically. Select the configuration and copy it manually.");
          }
        }}>Copy collector configuration</button>
        <button type="button" className="button button-small" onClick={() => {
          downloadFile("btell-collector.yaml", value);
          setStatus("Downloaded btell-collector.yaml.");
        }}>Download collector configuration</button>
        {value !== initial && <button type="button" className="text-button" onClick={() => { setValue(initial); setStatus(""); }}>Reset collector configuration</button>}
      </div>
      <p className="small-note" role="status">{status}</p>
      <p className="small-note">Save the file as <code>btell-collector.yaml</code> and run <code>otelcol-contrib --config btell-collector.yaml</code>.</p>
    </details>
  );
}
