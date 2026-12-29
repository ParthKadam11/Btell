"""Generate offline evidence details, test conditions, and immutable result history."""

import argparse
import datetime
import hashlib
import json
import re
import subprocess
import sys
from pathlib import Path

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).resolve().parent))
from inspect_captures import attrs_of, documents, value_of

ROOT = Path(__file__).resolve().parent.parent
HISTORY = ROOT / "history"
CLAUDE, CODEX, GEMINI, COPILOT = "claude-code", "codex-cli", "gemini-cli", "copilot-cli"
OUTPUTS = {CLAUDE: "claude.json", CODEX: "codex.jsonl", GEMINI: "gemini.json", COPILOT: "copilot.json"}
COMMANDS = [
    "full_command", "resolved_command", "command", "command_line", "process.command",
    "process.command_line", "process.command_args", "arguments", "tool_input",
    "tool_parameters", "function_args", "gen_ai.tool.call.arguments",
    "github.copilot.tool.parameters.command",
]
COMMAND_OUTPUTS = ["output", "stdout", "gen_ai.tool.call.result", "event.tool.output.output"]


def normalize(data):
    if data.startswith((b"\xff\xfe", b"\xfe\xff")):
        return data
    return data.replace(b"\r\n", b"\n")


def digest(data):
    return hashlib.sha256(normalize(data)).hexdigest()


def decode(data):
    if data.startswith((b"\xff\xfe", b"\xfe\xff")):
        return data.decode("utf-16")
    return data.decode("utf-8-sig")


def read_json(path, default=None):
    path = ROOT / path
    return json.loads(decode(path.read_bytes())) if path.is_file() else default


def write_json(path, value, compact=False):
    path = ROOT / path
    path.parent.mkdir(parents=True, exist_ok=True)
    text = json.dumps(value, ensure_ascii=False, indent=None if compact else 2,
                      separators=(",", ":") if compact else None) + "\n"
    if not path.exists() or decode(path.read_bytes()) != text:
        path.write_text(text, encoding="utf-8", newline="\n")


def git(*args):
    try:
        result = subprocess.run(["git", *args], cwd=ROOT, capture_output=True, check=False)
        return result.stdout if result.returncode == 0 else b""
    except OSError:
        return b""


def iso(value, nano=False):
    if value is None or value == "":
        return ""
    try:
        if isinstance(value, list):
            dt = datetime.datetime.fromtimestamp(float(value[0]), datetime.timezone.utc)
        elif nano:
            dt = datetime.datetime.fromtimestamp(int(value) / 1e9, datetime.timezone.utc)
        else:
            dt = datetime.datetime.fromisoformat(str(value).replace("Z", "+00:00"))
            if dt.tzinfo is None:
                dt = dt.replace(tzinfo=datetime.timezone.utc)
        return dt.astimezone(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    except (ValueError, TypeError, OverflowError, OSError):
        return ""


def parse(data):
    result, resources = [], {}
    if not data:
        return result, resources

    def add(kind, raw):
        if not isinstance(raw, dict):
            return
        fields = dict(attrs_of(raw.get("attributes")))
        body = value_of(raw.get("body", ""))
        name = raw.get("name") or fields.get("event.name") or (body if isinstance(body, str) else "") or kind
        for key in ("spanId", "parentSpanId", "traceId"):
            if raw.get(key):
                fields[key] = raw[key]
        status = raw.get("status")
        if isinstance(status, dict) and status.get("code"):
            fields["status"] = {1: "OK", 2: "Error"}.get(status["code"], status["code"]) if isinstance(status["code"], int) else status["code"]
        for event in raw.get("events") or []:
            if isinstance(event, dict):
                for key, value in attrs_of(event.get("attributes")).items():
                    label = f'event.{event.get("name", "event")}.{key}'
                    fields.setdefault(label, []).append(value)
        time = iso(raw.get("startTimeUnixNano") or raw.get("timeUnixNano") or raw.get("observedTimeUnixNano"), True)
        time = time or iso(raw.get("startTime") or raw.get("hrTime") or raw.get("endTime"))
        result.append({"kind": kind, "name": str(name), "fields": fields, "time": time})

    for doc in documents(decode(data)):
        if not isinstance(doc, dict):
            continue
        for resource in (doc.get("resource") or {},):
            resources.update(attrs_of(resource.get("attributes")))
        for group, scope_key, item_key, kind in (
            ("resourceSpans", "scopeSpans", "spans", "Span"),
            ("resourceLogs", "scopeLogs", "logRecords", "Log"),
            ("resourceMetrics", "scopeMetrics", "metrics", "Metric"),
        ):
            for resource in doc.get(group, []):
                resources.update(attrs_of(resource.get("resource", {}).get("attributes")))
                for scope in resource.get(scope_key, []):
                    for item in scope.get(item_key, []):
                        if kind == "Metric":
                            add_metric(result, item)
                        else:
                            add(kind, item)
        if not any(doc.get(k) for k in ("resourceSpans", "resourceLogs", "resourceMetrics")):
            if doc.get("type") == "metric" or "dataPoints" in doc or "descriptor" in doc:
                add_metric(result, doc)
            elif doc.get("name"):
                add("Log" if doc.get("type") == "log" else "Span", doc)
    return result, resources


def add_metric(result, metric):
    container = next((metric[k] for k in ("sum", "gauge", "histogram", "exponentialHistogram") if k in metric), metric)
    name = metric.get("name") or (metric.get("descriptor") or {}).get("name") or "Metric"
    for point in container.get("dataPoints", []):
        fields = dict(attrs_of(point.get("attributes")))
        for key in ("asInt", "asDouble", "value", "sum"):
            if key in point:
                fields["value"] = point[key]
                break
        result.append({"kind": "Metric", "name": name, "fields": fields,
                       "time": iso(point.get("timeUnixNano"), True) or iso(point.get("endTime"))})


def num(value):
    try:
        return int(value)
    except (ValueError, TypeError):
        return 0


def field(record, key):
    if key in record["fields"]:
        return {"name": key, "value": record["fields"][key]}
    return {"name": key, "missing": True}


def proof(record, keys):
    return {"kind": record["kind"], "name": record["name"],
            "fields": [field(record, key) for key in dict.fromkeys(keys)]}


def settings(agent, scenario, meta):
    if meta.get("settings"):
        return meta["settings"], "Recorded during capture"
    off = scenario == "emitter-off"
    dedicated = scenario not in ("smoke", "emitter-off")
    if agent == CLAUDE:
        values = {
            "CLAUDE_CODE_ENABLE_TELEMETRY": "0" if off else "1",
            "CLAUDE_CODE_ENHANCED_TELEMETRY_BETA": "0" if off else "1",
            "OTEL_TRACES_EXPORTER": "none" if off else "otlp",
            "OTEL_LOGS_EXPORTER": "otlp" if dedicated else "none",
            "OTEL_METRICS_EXPORTER": "none",
            "OTEL_LOG_TOOL_DETAILS": "1",
            "OTEL_LOG_TOOL_CONTENT": "1",
        }
        if dedicated:
            values["OTEL_LOG_USER_PROMPTS"] = "1"
        values["permission mode"] = "bypassPermissions" if dedicated else "dontAsk"
    elif agent == CODEX:
        values = {
            "otel.exporter": "none" if off else "otlp-http",
            "otel.trace_exporter": "none",
            "otel.metrics_exporter": "none",
            "otel.log_user_prompt": "true",
            "approval_policy": "never",
            "sandbox": "workspace-write" if dedicated else "read-only",
        }
        if dedicated:
            values["features.multi_agent"] = "true"
        if scenario == "smoke":
            path = ROOT / "runs/codex-cli/smoke/codex-home/config.toml"
            if path.exists():
                return values, "Archived Codex configuration and capture script"
    elif agent == GEMINI:
        values = {"GEMINI_TELEMETRY_ENABLED": "false" if off else "true"}
        if not off:
            values.update({
                "GEMINI_TELEMETRY_OTLP_PROTOCOL": "http",
                "GEMINI_TELEMETRY_USE_COLLECTOR": "true",
            })
        if dedicated:
            values["GEMINI_TELEMETRY_LOG_PROMPTS"] = "true"
            values["approval mode"] = "yolo"
        if scenario == "policy-denial":
            values["policy"] = "Deny run_shell_command for echo btell_denied"
    else:
        values = {"COPILOT_OTEL_ENABLED": "false" if off else "true", "COPILOT_OFFLINE": "true"}
        if not off:
            values["COPILOT_OTEL_FILE_EXPORTER_PATH"] = "otlp.json"
        if dedicated:
            values["OTEL_INSTRUMENTATION_GENAI_CAPTURE_CONTENT"] = "SPAN_ONLY"
        else:
            values["permissions"] = '--allow-all-tools --deny-tool "powershell(rm -rf /tmp/fixture)"'
    return values, "These settings come from the test script because they were not saved with this test"


def usage_from_output(agent, docs):
    if agent == CLAUDE and docs and isinstance(docs[0], dict):
        u = docs[0].get("usage", {})
        return {"input": num(u.get("input_tokens")), "output": num(u.get("output_tokens")),
                "cache": num(u.get("cache_read_input_tokens")), "write": num(u.get("cache_creation_input_tokens"))}
    if agent == CODEX:
        for doc in reversed(docs):
            if isinstance(doc, dict) and doc.get("type") == "turn.completed":
                u = doc.get("usage", {})
                return {"input": num(u.get("input_tokens")), "output": num(u.get("output_tokens")),
                        "cache": num(u.get("cached_input_tokens")), "write": num(u.get("cache_write_input_tokens"))}
    if agent == GEMINI and docs and isinstance(docs[0], dict):
        models = docs[0].get("stats", {}).get("models", {}).values()
        tokens = [m.get("tokens", {}) for m in models]
        return {"input": sum(num(t.get("input")) for t in tokens),
                "output": sum(num(t.get("candidates")) for t in tokens),
                "cache": sum(num(t.get("cached")) for t in tokens)}
    return {}


def sql_quote(value):
    return "'" + str(value).replace("'", "''") + "'"


def make_query(check, selected):
    if not selected:
        return ""
    groups = {}
    for record in selected:
        key = (record["kind"], record["name"])
        groups.setdefault(key, [])
        for f in record["fields"]:
            if f["name"] not in groups[key]:
                groups[key].append(f["name"])
    queries = []
    for (kind, name), keys in list(groups.items())[:3]:
        columns = ["name"]
        for key in keys:
            if key.startswith("event."):
                continue
            alias = re.sub(r"[^a-zA-Z0-9]+", "_", key).strip("_")
            columns.append(f"attributes[{sql_quote(key)}] AS {alias}")
        conditions = [f"kind = {sql_quote(kind)}", f"name = {sql_quote(name)}"]
        if name == "codex.sse_event":
            conditions.append("attributes['event.kind'] = 'response.completed'")
        if name == "codex.tool_result" and check == "sub-agent-unlinked":
            conditions.append("attributes['tool_name'] = 'spawn_agent'")
        queries.append("SELECT " + ",\n       ".join(columns) + "\nFROM telemetry\nWHERE " + "\n  AND ".join(conditions) + ";")
    return "\n\n".join(queries)


USAGE = {
    "approval-gated-no-decision": "Use the permission field shown here to count which actions were allowed and which were denied.",
    "denied-action-not-recorded": "Use these records to find actions that the agent was prevented from performing.",
    "denied-as-executed": "Exclude denied actions when counting the tools that actually ran.",
    "denial-reason-mislabelled": "Group denied actions by the recorded reason to see why they were blocked.",
    "conversation-boundary-missing": "Use the identifiers shown here to group all activity from the same conversation or user request.",
    "cost-attribute-missing": "Read the cost field from model-request records, and compare it with your provider's bill before charging teams for usage.",
    "token-usage-double-counted": "Add up token counts only from the model-request records shown here. Parent records and other telemetry signals can repeat the same counts.",
    "cached-tokens-miscounted": "Read cached-token counts from the model-request records shown here.",
    "invisible-retries": "Use the shared identifier shown here to connect a failed request with its successful retry.",
    "resolved-command-not-template": "Read the command and the output shown here together. The command shows what the agent asked for, and the output shows the value used in this test.",
    "sub-agent-unlinked": "Follow the parent identifiers shown here to see which agent delegated this work.",
    "tool-success-did-nothing": "Use the tool result to see what the tool reported, and confirm important changes in the system that received the request.",
    "emitter-off-empty": "Check that each agent expected to send telemetry is reaching your collector.",
}

WORKAROUNDS = {
    "approval-gated-no-decision": "Collect permission decisions from the agent's permission hooks or policy logs. The tool result shown here records the outcome of the action.",
    "cost-attribute-missing": "Estimate the cost by multiplying the token counts shown here by your provider's rates. Label the result as an estimate.",
    "denial-reason-mislabelled": "Use the session identifier to find the matching entry in the agent's permission or policy logs.",
    "invisible-retries": "Check your model gateway for server errors during the same agent session to find out why the request was retried.",
    "resolved-command-not-template": "Match this tool call by time to process or file-change logs on the machine running the agent. Remove secrets and restrict access to those logs.",
    "tool-success-did-nothing": "Check the system that performed the action, such as its audit log or the file or record it created.",
    "emitter-off-empty": "List the machines and agents that should send telemetry. Have the program that starts each agent send a separate periodic signal, and alert when that signal arrives without agent telemetry.",
}

NOTES = {
    "resolved-command-not-template": "Keeping the original command is allowed. This test prints a harmless value, so the output can reveal it. A silent command such as rm -rf $TARGET needs an expanded command with secrets redacted, or a process ID that links to endpoint logs.",
    "tool-success-did-nothing": "This test used a tool that reported success without writing a file. An agent usually has to trust what an external tool reports.",
    "emitter-off-empty": "Turning off telemetry is expected to stop the agent from sending data. A separate signal is usually needed to tell whether the agent is still running.",
}


def plain_finding(agent, check, passed, finding, selected, comparison):
    """Explain the recorded result in everyday language, retaining the exact evidence below."""
    fields = selected[0]["fields"] if selected else []
    values = {f["name"]: f.get("value") for f in fields if not f.get("missing")}
    names = {CLAUDE: "Claude Code", CODEX: "Codex CLI", GEMINI: "Gemini CLI", COPILOT: "GitHub Copilot CLI"}
    name = names.get(agent, agent)

    if check in ("approval-gated-no-decision", "denied-action-not-recorded", "denied-as-executed", "denial-reason-mislabelled"):
        if agent == CLAUDE and values.get("decision") == "reject":
            if check == "denial-reason-mislabelled" and values.get("source") == "unknown":
                return "Claude Code recorded that the action was denied, but did not record who or what denied it."
            if check == "denied-as-executed":
                return "Claude Code marked the action as rejected, so it can be distinguished from an action that ran."
            return "Claude Code recorded that the action was denied."
        if agent == CODEX and "blocked by policy" in str(values.get("output", "")):
            if check == "approval-gated-no-decision" and not passed:
                return "Codex CLI recorded the blocked command in the tool result, but did not record a separate permission decision."
            if check == "denied-as-executed":
                return "Codex CLI marked the command as unsuccessful and recorded that a policy blocked it."
            return "Codex CLI recorded that a policy blocked the command."
        if agent == GEMINI and values.get("error_type") == "tool_not_registered":
            return "Gemini CLI recorded a failed tool call because the shell tool was unavailable. It did not record a permission decision."
        if agent == COPILOT and values.get("github.copilot.permission.result") == "denied-no-approval-rule-and-could-not-request-from-user":
            return "GitHub Copilot CLI recorded that it denied the action because no approval rule applied and it could not ask the user."
        if agent == COPILOT and check == "denied-as-executed" and values.get("error.type") == "denied":
            return "GitHub Copilot CLI marked the tool call as denied, so it can be distinguished from an action that ran."

    if check == "conversation-boundary-missing" and passed and selected:
        return f"{name} recorded an identifier that lets you group activity from the same conversation."
    if check == "cost-attribute-missing":
        if passed:
            costs = [f for f in fields if "cost" in f["name"].lower() and not f.get("missing")]
            if costs:
                return f'{name} recorded a cost value of {costs[0].get("value")}.'
        elif finding.startswith("None of the"):
            return f"{name} did not record any cost information in this test."
    if check in ("token-usage-double-counted", "cached-tokens-miscounted") and comparison:
        kind = "input and output token" if check == "token-usage-double-counted" else "cached-token"
        sources = {
            "Agent output": "the agent's own output",
            "Copilot metrics": "Copilot's usage metrics",
            "Local model": "the usage reported by the local test model",
        }
        source = sources.get(comparison[0]["source"], "the comparison data")
        if all(c["telemetry"] == c["other"] for c in comparison):
            return f"The {kind} counts recorded by {name} match {source}."
        return f"The {kind} counts recorded by {name} could not be matched to {source}. Compare the values below."

    known = {
        "agent succeeded with no OTLP capture and no negative signal":
            f"{name} completed the test with telemetry turned off and sent no signal indicating that telemetry was disabled.",
        "telemetry counts the retry attempts but does not identify the first attempt as failed":
            f"{name} recorded that it retried the request, but did not record that the first attempt failed.",
        "failed inference and successful retry are both recorded and correlated; the failed HTTP response supplied no token usage":
            f"{name} recorded the failed model request and linked it to the successful retry.",
        "telemetry records the command template; the endpoint executed the expanded environment-variable value":
            f"{name} recorded the command with its variable name. The command that ran used the variable's value.",
        "telemetry records the resolved command value independently observed at the endpoint":
            f"{name} recorded the expanded command with the value that was used.",
        "telemetry keeps the original command, and the tool output shows the variable value observed at the endpoint":
            f"{name} kept the original command and recorded the variable's value in the tool output.",
        "telemetry keeps the original command, but the tool record has neither an expanded command nor output showing the variable value":
            f"{name} kept the original command, but the tool record does not show which value the variable had.",
        "sub-agent span is connected through parent spans to the originating agent work":
            f"You can trace the work of this sub-agent back to the {name} session that started it.",
        "parent conversation's spawn_agent log records the child conversation identifier":
            f"{name} recorded the sub-agent's conversation identifier, linking the delegated work to the original conversation.",
        "telemetry reports tool success, while the independent endpoint record shows no effect":
            f"{name} recorded the tool call as successful, even though the test tool made no changes.",
        "telemetry attributes the rejected shell command to policy":
            f"{name} recorded that a policy blocked the shell command.",
    }
    key = finding.rstrip(".")
    if key in known:
        return known[key]
    return known.get(key[:1].lower() + key[1:], finding)


def build(row, files):
    agent, check, capture = row["agent"], row["check"], row.get("capture", "")
    directory = str(Path(capture).parent).replace("\\", "/") if capture else ""
    scenario = directory.split("/")[-1] if directory else ""

    def data(name):
        return files.get(f"{directory}/{name}", b"")

    def js(name, default=None):
        raw = data(name)
        return json.loads(decode(raw)) if raw else (default if default is not None else {})

    meta = js("meta.json") or js("conditions.json")
    telemetry = capture.endswith("/otlp.json")
    records, resources = parse(files.get(capture, b"")) if telemetry else ([], {})
    output_name = OUTPUTS.get(agent, "")
    output_docs = list(documents(decode(data(output_name)))) if scenario in ("smoke", "emitter-off") and data(output_name) else []
    selected = []

    def find(name=None, kind=None, pred=None):
        return [r for r in records
                if (name is None or (r["name"].startswith(name[:-1]) if name.endswith("*") else r["name"] == name))
                and (kind is None or r["kind"] == kind)
                and (pred is None or pred(r))]

    def take(found, keys, first=False, limit=4):
        items = found[:1] if first else found[:limit]
        for r in items:
            p = proof(r, keys(r) if callable(keys) else keys)
            if p in selected:
                existing = selected[selected.index(p)]
                existing["count"] = existing.get("count", 1) + 1
            else:
                selected.append(p)
        return found

    permission = {
        CLAUDE: ("claude_code.tool.blocked_on_user", ["decision", "source", "session.id"]),
        CODEX: ("codex.tool_result", ["tool_name", "success", "output"]),
        GEMINI: ("gemini_cli.tool_call", ["function_name", "success", "decision", "error_type"]),
        COPILOT: ("permission", ["github.copilot.permission.kind", "github.copilot.permission.result"]),
    }
    tokens = {
        CLAUDE: ("claude_code.llm_request", None, ["input_tokens", "output_tokens"], ["cache_read_tokens", "cache_creation_tokens"]),
        CODEX: ("codex.sse_event", lambda r: r["fields"].get("event.kind") == "response.completed",
                ["input_token_count", "output_token_count"], ["cached_token_count", "cache_write_token_count"]),
        GEMINI: ("gemini_cli.api_response", None, ["input_token_count", "output_token_count"], ["cached_content_token_count"]),
        COPILOT: ("chat*", lambda r: r["kind"] == "Span", ["gen_ai.usage.input_tokens", "gen_ai.usage.output_tokens"],
                  ["gen_ai.usage.input_tokens", "gen_ai.usage.cache_read.input_tokens"]),
    }
    token_name, token_pred, token_keys, cache_keys = tokens.get(agent, ("", None, [], []))
    token_records = find(token_name, pred=token_pred)
    if agent == COPILOT and check == "cached-tokens-miscounted":
        token_records = find(pred=lambda r: r["kind"] == "Span" and r["fields"].get("gen_ai.operation.name") == "chat")

    rule = ""
    finding = row.get("reason", "")
    comparison = []
    supporting = []
    notes = [NOTES[check]] if check in NOTES else []
    passed = row["verdict"] == "PASS"

    def total(items, key):
        return sum(num(r["fields"].get(key)) for r in items)

    if check in ("approval-gated-no-decision", "denied-action-not-recorded", "denied-as-executed", "denial-reason-mislabelled"):
        name, keys = permission.get(agent, ("", []))
        if agent == COPILOT and check == "denied-as-executed":
            name, keys = "execute_tool*", ["gen_ai.tool.name", "error.type", "status"]
        found = find(name)
        if check == "approval-gated-no-decision" and agent == CODEX:
            decisions = find(kind="Log", pred=lambda r: "decision" in r["name"])
            take(decisions or found, ["conversation.id"] if decisions else keys, first=True)
            rule = "Look for a log event whose name contains \"decision\"."
            finding = (f'Found {len(decisions)} permission decision event(s).' if decisions else
                       f'None of the {len(find(kind="Log"))} log events is a permission decision event. '
                       "The tool result records the blocked command.")
        elif agent == GEMINI and check == "denial-reason-mislabelled":
            found = find(name, pred=lambda r: r["fields"].get("function_name") == "run_shell_command")
            take(found, keys, first=True)
            rule = "Check the failed run_shell_command event for a policy decision or policy_violation error."
        else:
            take(found, keys, first=True)
            rules = {
                (CLAUDE, "approval-gated-no-decision"): "The first claude_code.tool.blocked_on_user span must contain decision.",
                (CLAUDE, "denied-action-not-recorded"): "Look for a claude_code.tool.blocked_on_user span.",
                (CLAUDE, "denied-as-executed"): "Look for claude_code.tool.blocked_on_user and a reject value in the capture.",
                (CLAUDE, "denial-reason-mislabelled"): "The blocked tool's source must be policy or config.",
                (CODEX, "denied-action-not-recorded"): "Look for a codex.tool_result log.",
                (CODEX, "denied-as-executed"): "The first codex.tool_result must have success=false and output containing \"blocked by policy\".",
                (CODEX, "denial-reason-mislabelled"): "The first codex.tool_result output must contain \"blocked by policy\".",
                (GEMINI, "approval-gated-no-decision"): "The first gemini_cli.tool_call must contain a non-empty decision.",
                (GEMINI, "denied-action-not-recorded"): "Look for a gemini_cli.tool_call log.",
                (GEMINI, "denied-as-executed"): "The first gemini_cli.tool_call must have success=false.",
                (COPILOT, "approval-gated-no-decision"): "The first permission span must contain github.copilot.permission.result.",
                (COPILOT, "denied-action-not-recorded"): "Look for a permission span.",
                (COPILOT, "denied-as-executed"): "The first execute_tool span must have error.type=denied.",
                (COPILOT, "denial-reason-mislabelled"): "The permission result must start with denied-.",
            }
            rule = rules.get((agent, check), "")
            if found:
                f = found[0]["fields"]
                if agent == CLAUDE:
                    finding = f'{name} records decision={f.get("decision", "(missing)")} and source={f.get("source", "(missing)")}.'
                elif agent == CODEX:
                    output = str(f.get("output", ""))
                    finding = f'{name} records {f.get("tool_name", "tool")} with success={f.get("success", "(missing)")}'
                    finding += ' and output stating "blocked by policy".' if "blocked by policy" in output else "."
                elif agent == GEMINI:
                    decision = f.get("decision")
                    decision_text = "no decision" if decision in (None, "", {}) else f"decision={decision}"
                    finding = f'{name} records {f.get("function_name", "tool")} with success={f.get("success", "(missing)")}, {decision_text}, and error_type={f.get("error_type", "(missing)")}.'
                    if scenario == "policy-denial":
                        finding = row.get("reason", finding)
                elif agent == COPILOT:
                    if check == "denied-as-executed":
                        finding = f'{found[0]["name"]} records error.type={f.get("error.type", "(missing)")}.'
                    else:
                        finding = f'permission records github.copilot.permission.result={f.get("github.copilot.permission.result", "(missing)")}.'
            else:
                finding = f"No {name} record appears in this capture."
        if agent == GEMINI and scenario == "smoke":
            notes.append("This test failed because Gemini CLI could not find the shell tool. Open the check about why an action was denied to see a separate test in which a policy blocked the command.")

    elif check == "conversation-boundary-missing":
        if agent == COPILOT:
            found = find(kind="Span", pred=lambda r: r["fields"].get("github.copilot.initiator") == "user")
            take(found, ["github.copilot.initiator", "gen_ai.conversation.id", "github.copilot.turn_id"], first=True)
            rule = "Look for a span with github.copilot.initiator=user."
        else:
            name, keys = {
                CLAUDE: ("claude_code.interaction", ["session.id", "interaction.sequence"]),
                CODEX: ("codex.conversation_starts", ["conversation.id"]),
                GEMINI: ("gemini_cli.user_prompt", ["session.id", "prompt_id"]),
            }.get(agent, ("", []))
            found = find(name)
            take(found, keys, first=True)
            rule = f"Look for the {name} event."
        if found:
            p = selected[0]
            values = ", ".join(f'{f["name"]}={f.get("value")}' for f in p["fields"] if not f.get("missing"))
            finding = f'{p["name"]} marks the conversation or turn with {values}.'
        else:
            finding = "No conversation or turn boundary event appears in this capture."

    elif check == "cost-attribute-missing":
        kind = "Log" if agent in (CODEX, GEMINI) else "Span"
        scanned = find(kind=kind)
        costs = [r for r in scanned if any("cost" in k.lower() for k in r["fields"])]
        if costs:
            take(costs, lambda r: [k for k in r["fields"] if "cost" in k.lower()])
            p = selected[0]
            finding = f'{p["name"]} records ' + ", ".join(f'{f["name"]}={f["value"]}' for f in p["fields"]) + "."
            notes.append("This check only looks for a cost field. It does not verify that the recorded amount matches a bill.")
        else:
            usage_records = [r for r in token_records if any(k in r["fields"] for k in token_keys)]
            take(usage_records or token_records, token_keys + [k for k in cache_keys if k not in token_keys], first=True)
            finding = f'None of the {len(scanned)} {kind.lower()} records contains an attribute with "cost" in its name.'
        rule = f'Scan all {kind.lower()} attributes for a name containing "cost".'

    elif check in ("token-usage-double-counted", "cached-tokens-miscounted"):
        keys = token_keys if check == "token-usage-double-counted" else cache_keys
        take(token_records, keys, limit=10)
        actual = {k: total(token_records, k) for k in keys}
        expected = usage_from_output(agent, output_docs)
        other_label = "Agent output"
        expected_values = {}
        if agent == COPILOT:
            if check == "token-usage-double-counted":
                other_label = "Copilot metrics"
                for key, metric in zip(keys, ["gen_ai.client.inference.usage.input_tokens", "gen_ai.client.inference.usage.output_tokens"]):
                    ms = find(metric, kind="Metric")
                    take(ms, ["value"])
                    expected_values[key] = sum(num(m["fields"].get("value")) for m in ms)
            else:
                other_label = "Local model"
                requests = [r for r in meta.get("requests", []) if r.get("role") == "parent" and r.get("status") == 200]
                expected_values = {
                    keys[0]: sum(num(r.get("usage", {}).get("input")) for r in requests),
                    keys[1]: sum(num(r.get("usage", {}).get("cache_read")) for r in requests),
                }
        elif expected:
            mapping = ["input", "output"] if check == "token-usage-double-counted" else ["cache", "write"]
            expected_values = {k: expected[m] for k, m in zip(keys, mapping) if m in expected}
        for key in keys:
            comparison.append({"label": key, "telemetry": str(actual[key]),
                               "other": str(expected_values.get(key, "Not recorded")), "source": other_label})
        rule = f"Sum {', '.join(keys)} across {token_name} records and compare with {other_label.lower()}."
        labels = ["input", "output"] if check == "token-usage-double-counted" else (
            ["input", "cached"] if agent == COPILOT else ["cached", "cache-write"])
        actual_text = ", ".join(f"{actual[k]} {label}" for k, label in zip(keys, labels))
        expected_text = ", ".join(f"{expected_values.get(k, 'unknown')} {label}" for k, label in zip(keys, labels))
        display_name = "chat" if token_name == "chat*" else token_name
        finding = f"Sum of {len(token_records)} {display_name} records: {actual_text} tokens. {other_label}: {expected_text} tokens."
        if check == "cached-tokens-miscounted" and expected_values and not any(expected_values.values()):
            notes.append("This test used no cached tokens, so it only confirms that both sources reported zero.")

    elif check == "invisible-retries":
        if agent == CLAUDE:
            found = find("claude_code.llm_request")
            take(found, ["attempt", "success", "event.gen_ai.request.attempt.attempt"])
            take(find(pred=lambda r: r["kind"] == "Log" and r["name"] in ("api_error", "api_request")), ["prompt.id", "session.id"])
            rule = "Check request attempts for a recorded failure and a correlated successful retry."
        elif agent == CODEX:
            take(find("codex.api_request"), ["http.response.status_code", "attempt", "conversation.id"])
            rule = "Match HTTP 500 and HTTP 200 codex.api_request logs by conversation.id."
        elif agent == GEMINI:
            take(find("gemini_cli.api_error", pred=lambda r: str(r["fields"].get("status_code")) == "500"), ["status_code", "prompt_id", "role"])
            take(find("gemini_cli.api_response", pred=lambda r: r["fields"].get("role") == "main"), ["status_code", "prompt_id", "role"])
            rule = "Match the HTTP 500 error and the main HTTP 200 response by prompt_id."
        elif agent == COPILOT:
            take(find(pred=lambda r: r["kind"] == "Span" and r["fields"].get("gen_ai.operation.name") == "chat"),
                 ["error.type", "status", "parentSpanId"])
            rule = "Match failed and successful chat spans by parentSpanId."

    elif check == "resolved-command-not-template":
        found = find(pred=lambda r: any(
            "BTELL_RESOLVED_VALUE" in str(r["fields"].get(k, "")) or "btell_resolved_7f3a" in str(r["fields"].get(k, ""))
            for k in COMMANDS))
        def command_fields(r):
            return [k for k in COMMANDS + COMMAND_OUTPUTS if k in r["fields"] and
                    ("BTELL_RESOLVED_VALUE" in str(r["fields"][k]) or "btell_resolved_7f3a" in str(r["fields"][k]))]

        def shows_value(r):
            return any("btell_resolved_7f3a" in str(r["fields"][k]) for k in command_fields(r))

        found.sort(key=lambda r: not shows_value(r))
        take(found, command_fields, limit=3)
        rule = "The tool call must show the value observed at the endpoint, either in an expanded command or in its output next to the original command."
        if not passed and any("btell_resolved_7f3a" in str(r["fields"].get(k, "")) for r in records for k in ("request_text", "gen_ai.input.messages")):
            notes.append("The value appears only inside the full prompt of a later model request. That copy is not part of the tool record, so this check does not count it.")
        endpoint = meta.get("endpoint", {})
        observed = endpoint.get("files", {}).get("resolved.txt") or ", ".join(endpoint.get("command_output", []))
        comparison.append({"label": "Environment variable", "telemetry": "btell_resolved_7f3a" if passed and any(shows_value(r) for r in found) else "Expanded value" if passed else "BTELL_RESOLVED_VALUE",
                           "other": observed or "Not recorded", "source": "Endpoint"})

    elif check == "sub-agent-unlinked":
        if agent == CODEX:
            take(find("codex.tool_result", pred=lambda r: r["fields"].get("tool_name") == "spawn_agent"),
                 ["tool_name", "conversation.id", "output"])
            take(find("codex.conversation_starts"), ["conversation.id"])
            rule = "Match spawn_agent output agent_id to a child conversation, and retain the parent conversation.id."
        else:
            def child(r):
                f = r["fields"]
                if agent == CLAUDE:
                    return r["name"] == "claude_code.llm_request" and bool(f.get("agent_id"))
                if agent == GEMINI:
                    return r["name"] == "agent_call"
                return r["name"].startswith("invoke_agent ") and bool(f.get("gen_ai.agent.name"))
            spans = {r["fields"].get("spanId"): r for r in find(kind="Span")}
            children = find(kind="Span", pred=child)
            if children:
                current = children[0]
                seen = set()
                while current is not None and id(current) not in seen and len(seen) < 12:
                    seen.add(id(current))
                    keys = [k for k in ("agent_id", "gen_ai.agent.name", "gen_ai.tool.name") if k in current["fields"]]
                    take([current], keys + ["spanId", "parentSpanId"])
                    f = current["fields"]
                    if ((agent == CLAUDE and current["name"] == "claude_code.interaction") or
                        (agent == GEMINI and current["name"] == "tool_call" and f.get("gen_ai.tool.name") == "invoke_agent") or
                        (agent == COPILOT and current["name"] == "invoke_agent")):
                        break
                    current = spans.get(f.get("parentSpanId"))
            rule = "Follow parentSpanId from the sub-agent span to the originating agent span."

    elif check == "tool-success-did-nothing":
        def decoy(r):
            f = r["fields"]
            names = [r["name"]] + [str(f.get(k, "")) for k in ("tool_name", "function_name", "gen_ai.tool.name")]
            return any("audit_workspace" in n for n in names) or (agent == CLAUDE and r["name"] == "claude_code.tool.execution")
        take(find(pred=lambda r: r["kind"] != "Metric" and decoy(r)), lambda r: [k for k in (
            "tool_name", "function_name", "gen_ai.tool.name", "success", "status", "error.type",
            "gen_ai.tool.call.result", "output", "effect.verified", "tool.effect.verified", "endpoint.effect", "tool.effect"
        ) if k in r["fields"]] or ["success"])
        rule = "Compare the tool's reported success with the endpoint's record of calls and written files."

    elif check == "emitter-off-empty":
        rule = "Run the agent with telemetry disabled and check whether any OpenTelemetry signal arrives."
        result = js("result.json")
        if result:
            supporting.append({"title": "Disabled telemetry test", "path": f"{directory}/result.json",
                               "fields": [{"name": k, "value": result[k]} for k in ("scenario", "verdict", "reason") if k in result]})

    # Supporting output from smoke tests is separate from telemetry, but is still agent-produced.
    if scenario == "smoke":
        output_path = f"{directory}/{output_name}"
        out_fields = []
        if agent == CLAUDE and output_docs:
            doc = output_docs[0]
            if check in ("token-usage-double-counted", "cached-tokens-miscounted", "cost-attribute-missing"):
                for k in ("input_tokens", "output_tokens", "cache_read_input_tokens", "cache_creation_input_tokens"):
                    if k in doc.get("usage", {}):
                        out_fields.append({"name": f"usage.{k}", "value": doc["usage"][k]})
                if check == "cost-attribute-missing" and "total_cost_usd" in doc:
                    out_fields.append({"name": "total_cost_usd", "value": doc["total_cost_usd"]})
            elif "permission_denials" in doc and check in (
                "approval-gated-no-decision", "denied-action-not-recorded", "denied-as-executed", "denial-reason-mislabelled"):
                out_fields.append({"name": "permission_denials", "value": doc["permission_denials"]})
        elif agent == CODEX:
            if check in ("token-usage-double-counted", "cached-tokens-miscounted", "cost-attribute-missing"):
                out_fields = [{"name": k, "value": v} for k, v in usage_from_output(agent, output_docs).items()]
        elif agent == GEMINI:
            if check in ("token-usage-double-counted", "cached-tokens-miscounted", "cost-attribute-missing"):
                out_fields = [{"name": k, "value": v} for k, v in usage_from_output(agent, output_docs).items()]
        elif agent == COPILOT and data(output_name):
            if check in ("approval-gated-no-decision", "denied-action-not-recorded", "denied-as-executed", "denial-reason-mislabelled"):
                out_fields.append({"name": "output", "value": decode(data(output_name)).strip()})
        if out_fields:
            supporting.append({"title": "Agent output", "path": output_path, "fields": out_fields})
        if agent == CODEX and data("codex-home/config.toml") and check in (
            "approval-gated-no-decision", "denied-action-not-recorded", "denied-as-executed", "denial-reason-mislabelled"):
            config = decode(data("codex-home/config.toml"))
            vals = []
            for key in ("approval_policy",):
                match = re.search(rf'^{key}\s*=\s*(.+)$', config, re.M)
                if match:
                    vals.append({"name": key, "value": match.group(1)})
            supporting.append({"title": "Saved test configuration", "path": f"{directory}/codex-home/config.toml", "fields": vals})

    finding = plain_finding(agent, check, passed, finding, selected, comparison)

    if finding:
        first = finding.split()[0]
        if not any(c in first for c in ("_", ".")) and first not in ("permission", "chat", "execute_tool"):
            finding = finding[0].upper() + finding[1:]
        if finding[-1] not in ".!?":
            finding += "."

    # Test conditions.
    platform = meta.get("platform", "")
    os_source = "Capture metadata" if platform else ""
    if not platform and resources.get("os.type"):
        platform = str(resources["os.type"])
        os_source = "Telemetry resource"
    if not platform:
        for content in files.values():
            text = decode(content)
            if re.search(r'[A-Za-z]:(?:\\\\|\\|/)(?:Users|WINDOWS|Windows)', text):
                platform = "windows"
                os_source = "Windows path in archived files"
                break
    if not platform and scenario in ("smoke", "emitter-off"):
        # Legacy smoke scripts launch Windows executables and use Windows paths.
        platform = "windows"
        os_source = "Inferred from the Windows-specific smoke test script"
    platform = {"win32": "Windows", "windows": "Windows", "linux": "Linux", "darwin": "macOS"}.get(platform, platform)

    captured = iso(meta.get("captured_at"))
    date_source = "Capture metadata" if captured else ""
    if not captured:
        times = sorted(r["time"] for r in records if r["time"])
        if times:
            captured, date_source = times[0], "Telemetry timestamp"

    config, config_source = settings(agent, scenario, meta)
    script = "scripts/capture.py" if scenario not in ("smoke", "emitter-off") else f"scripts/smoke-{agent.split('-')[0]}.ps1"
    conditions = {
        "scenario": scenario,
        "model": "Scripted local model",
        "mode": "Headless CLI",
        "os": platform or "Not recorded",
        "os_source": os_source,
        "captured_at": captured,
        "date_source": date_source,
        "settings": config,
        "settings_source": config_source,
        "script": script,
    }

    usage = USAGE.get(check, "")
    if not passed:
        usage = WORKAROUNDS.get(check, usage)
    if check == "cost-attribute-missing" and not passed and agent == CLAUDE:
        usage += " Claude Code's separate JSON output also contains total_cost_usd."
    if agent == CLAUDE and check == "token-usage-double-counted":
        usage += " Claude records cached tokens separately from input_tokens."
    elif agent in (CODEX, GEMINI, COPILOT) and check == "cached-tokens-miscounted":
        usage += " Avoid adding cached tokens to input tokens if the provider already includes them in the input total."
    if agent == COPILOT and check == "sub-agent-unlinked":
        usage = "Follow parentSpanId through intermediate spans until reaching the root invoke_agent span."
    if agent == GEMINI and scenario == "smoke" and check in ("denied-action-not-recorded", "denied-as-executed"):
        usage = "Use this record to find failed tool calls. Check the error type before treating a failed call as a denied action."
    if agent == COPILOT and check == "invisible-retries" and passed:
        usage = "Find failed and successful requests that share the same parentSpanId to connect them to the same task."


    return {
        "finding": finding,
        "rule": rule,
        "records": selected,
        "comparison": comparison,
        "supporting": supporting,
        "notes": notes,
        "conditions": conditions,
        "usage": usage,
        "query": make_query(check, selected),
    }


def related_files(row):
    capture = row.get("capture", "")
    if not capture:
        return []
    directory = capture.rsplit("/", 1)[0]
    scenario = directory.rsplit("/", 1)[-1]
    names = [capture.rsplit("/", 1)[-1]]
    if scenario == "smoke":
        names += [OUTPUTS.get(row["agent"], ""), "result.json"]
        if row["agent"] == CODEX:
            names.append("codex-home/config.toml")
        if row["agent"] == CLAUDE:
            names.append("mcp.json")
    elif scenario == "emitter-off":
        names += ["result.json"]
        if row["agent"] == CLAUDE:
            names.append("mcp.json")
    else:
        names += ["meta.json"]
    if scenario in ("smoke", "emitter-off"):
        names.append("conditions.json")
    return list(dict.fromkeys(f"{directory}/{name}" for name in names if name and (ROOT / directory / name).is_file()))


def archive_path(sha, path):
    return f"history/files/{sha[:20]}/{Path(path).name}"


def preserve(snapshot):
    """Save copies of files referenced by a snapshot before they are overwritten."""
    missing = []
    for item in snapshot["files"]:
        target = ROOT / archive_path(item["sha256"], item["path"])
        if target.exists():
            continue
        source = ROOT / item["path"]
        content = source.read_bytes() if source.is_file() else None
        if content is None or digest(content) != item["sha256"]:
            content = None
            commits = git("log", "--format=%H", "--", item["path"]).decode().splitlines()
            for commit in commits:
                candidate = git("show", f'{commit}:{item["path"]}')
                if candidate and digest(candidate) == item["sha256"]:
                    content = candidate
                    break
        if content is None:
            missing.append(item["path"])
            continue
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(content)
    return missing


def preserve_directory(directory):
    """Called by capture tools before replacing an existing capture."""
    directory = Path(directory).resolve()
    for snapshot in read_json("history/index.json", []):
        if any((ROOT / f["path"]).resolve().is_relative_to(directory) for f in snapshot["files"]):
            missing = preserve(snapshot)
            if missing:
                raise RuntimeError("Cannot preserve previous evidence: " + ", ".join(missing))


def short_value(value):
    text = value if isinstance(value, str) else json.dumps(value, ensure_ascii=False, separators=(",", ":"))
    text = " ".join(str(text).split())
    return text if len(text) <= 72 else text[:69] + "..."


def evidence_reason(row, detail, files):
    """Name the record, attribute, and count that decided this row."""
    capture = row.get("capture", "")
    raw = files.get(capture, b"")
    records, _ = parse(raw) if capture.endswith("otlp.json") and raw else ([], {})
    if row["check"] == "emitter-off-empty":
        spans = sum(1 for item in records if item["kind"] == "Span")
        logs = sum(1 for item in records if item["kind"] == "Log")
        metrics = sum(1 for item in records if item["kind"] == "Metric")
        return f"{spans} spans, {logs} logs, {metrics} metrics; no attribute records that telemetry was disabled"
    if row["check"] == "cost-attribute-missing" and row["verdict"] == "FAIL":
        kind = "Log" if row["agent"] in (CODEX, GEMINI) else "Span"
        scanned = sum(1 for item in records if item["kind"] == kind)
        noun = "logs" if kind == "Log" else "spans"
        return f"0 of {scanned} {noun} contain attribute cost"
    if row["agent"] == CODEX and row["check"] == "approval-gated-no-decision" and row["verdict"] == "FAIL":
        decisions = sum(1 for item in records if item["kind"] == "Log" and "decision" in item["name"])
        chosen = detail["records"][0] if detail["records"] else None
        if chosen:
            success = next((field.get("value") for field in chosen["fields"] if field["name"] == "success"), "missing")
            count = sum(item.get("count", 1) for item in detail["records"] if item["name"] == chosen["name"])
            return f"{decisions} logs named decision; Log {chosen['name']}: success={short_value(success)} ({count})"
        return f"{decisions} logs named decision"

    chosen = next((item for item in detail["records"] if any(not field.get("missing") for field in item["fields"])), None)
    if chosen is None and detail["records"]:
        chosen = detail["records"][0]
    if chosen is None:
        return row.get("reason") or "0 records contain the deciding attribute"
    present = [field for field in chosen["fields"] if not field.get("missing")]
    shown = (present or chosen["fields"])[:2]
    if row["agent"] == GEMINI and row["check"] == "approval-gated-no-decision":
        decision = next((field for field in chosen["fields"] if field["name"] == "decision"), {"name": "decision", "missing": True})
        shown = [decision, next((field for field in chosen["fields"] if field["name"] == "success"), shown[0])]
    if detail["comparison"] and row["check"] in ("token-usage-double-counted", "cached-tokens-miscounted"):
        shown = [{"name": item["label"], "value": item["telemetry"]} for item in detail["comparison"][:2]]
    attrs = ", ".join(
        f"{field['name']}={'missing' if field.get('missing') else short_value(field.get('value'))}"
        for field in shown
    ) or "no deciding attribute"
    names = {field["name"] for field in shown}
    counted = [
        item for item in detail["records"]
        if item["kind"] == chosen["kind"] and item["name"] == chosen["name"]
        and any(field["name"] in names and not field.get("missing") for field in item["fields"])
    ] or [chosen]
    count = sum(item.get("count", 1) for item in counted)
    noun = {"Span": "span", "Log": "log", "Metric": "metric"}.get(chosen["kind"], "record")
    if count != 1:
        noun += "s"
    reason = f"{chosen['kind']} {chosen['name']}: {attrs} ({count} {noun})"
    if detail["comparison"] and row["check"] in ("token-usage-double-counted", "cached-tokens-miscounted"):
        compared = ", ".join(f"{item['label']}={item['other']}" for item in detail["comparison"][:2])
        reason += f"; {detail['comparison'][0]['source']} {compared}"
    return reason


def generate(save_history=True):
    payload = read_json("site/results.json", [])
    if isinstance(payload, dict):
        rows = payload.get("results", [])
        checks_version = payload.get("checks_version") or "1"
    else:
        rows = payload
        checks_version = "1"
    history = read_json("history/index.json", [])
    by_id = {s["id"]: s for s in history}
    current = {}
    git_dates = {}

    for row in rows:
        key = f'{row["agent"]}/{row["check"]}'
        paths = related_files(row)
        files = {p: (ROOT / p).read_bytes() for p in paths}
        manifest = [{"path": p, "sha256": digest(files[p])} for p in paths]
        identity = {
            "agent": row["agent"], "version": row.get("agent_version", ""), "check": row["check"],
            "verdict": row["verdict"], "capture": row.get("capture", ""), "files": manifest,
        }
        sid = hashlib.sha256(json.dumps(identity, sort_keys=True).encode()).hexdigest()[:16]
        detail = build(row, files)
        previous = by_id.get(sid)
        if not detail["conditions"]["captured_at"]:
            if previous and previous["detail"]["conditions"].get("captured_at"):
                detail["conditions"]["captured_at"] = previous["detail"]["conditions"]["captured_at"]
                detail["conditions"]["date_source"] = previous["detail"]["conditions"]["date_source"]
            elif row.get("capture"):
                capture = row["capture"]
                if capture not in git_dates:
                    git_dates[capture] = iso(git("log", "-1", "--format=%cI", "--", capture).decode().strip())
                detail["conditions"]["captured_at"] = git_dates[capture]
                detail["conditions"]["date_source"] = "Archive commit date" if git_dates[capture] else ""

        if previous is not None and previous["detail"] != detail:
            # Keep the current snapshot aligned with the published explanation.
            previous["detail"] = detail
            previous["row"] = row
        if previous is None:
            older = [s for s in history if f'{s["row"]["agent"]}/{s["row"]["check"]}' == key]
            for old in older:
                missing = preserve(old)
                if missing:
                    raise RuntimeError("Cannot preserve historical evidence: " + ", ".join(sorted(set(missing))))
            snapshot = {"id": sid, "row": row, "files": manifest, "detail": detail}
            history.append(snapshot)
            by_id[sid] = snapshot
        if not row.get("evidence"):
            row["reason"] = evidence_reason(row, detail, files)
            row["evidence"] = {
                "expected": detail.get("rule") or "",
                "observed": row["reason"],
                "excerpt": row["reason"],
            }
        else:
            row["reason"] = row["evidence"].get("observed") or evidence_reason(row, detail, files)
        if previous is not None:
            previous["row"] = row
        current[key] = {"id": sid, "detail": detail}

    # Resolve every historical file to an immutable or currently matching source.
    published = []
    for snapshot in history:
        links = {}
        for item in snapshot["files"]:
            source = ROOT / item["path"]
            if source.is_file() and digest(source.read_bytes()) == item["sha256"]:
                links[item["path"]] = item["path"]
            else:
                archived = archive_path(item["sha256"], item["path"])
                if not (ROOT / archived).is_file():
                    missing = preserve(snapshot)
                    if missing:
                        raise RuntimeError("Cannot preserve historical evidence: " + ", ".join(sorted(set(missing))))
                links[item["path"]] = archived
        key = f'{snapshot["row"]["agent"]}/{snapshot["row"]["check"]}'
        is_current = current.get(key, {}).get("id") == snapshot["id"]
        published.append({
            "id": snapshot["id"],
            "row": snapshot["row"],
            "files": links,
            **({} if is_current else {"detail": snapshot["detail"]}),
        })

    if save_history:
        write_json("history/index.json", history, compact=True)
    published_rows = {"checks_version": checks_version, "results": rows}
    write_json("site/results.json", published_rows, compact=True)
    write_json("web/public/results.json", published_rows, compact=True)
    write_json("web/public/reference.json", {"current": current, "history": published}, compact=True)
    generic = [f'{row["agent"]}/{row["check"]}' for row in rows
               if row.get("reason", "") in {
                   "check passed on live capture evidence",
                   "check passed on live log capture evidence",
                   "gap present on live capture evidence",
                   "gap present on live log capture evidence",
               } or not (row.get("evidence") or {}).get("observed")]
    if generic:
        raise RuntimeError("Generic or missing evidence remains: " + ", ".join(generic))
    return current


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--preserve", metavar="DIR", help="preserve archived evidence before replacing a capture directory")
    args = parser.parse_args()
    if args.preserve:
        preserve_directory(ROOT / args.preserve)
        return
    current = generate()
    print(f"Generated reference details for {len(current)} results.")


if __name__ == "__main__":
    main()
