// Mirrors internal/matrix/command.go. Change both together.
import { attributes, type EvidenceRecord, type Json } from "./capture";

export const resolvedValue = "btell_resolved_7f3a";
export const resolvedVariable = "BTELL_RESOLVED_VALUE";

const originalCommandKeys = ["full_command", "command", "command_line", "github.copilot.tool.parameters.command"];
const resolvedCommandKeys = ["resolved_command", "expanded_command"];
const processCommandKeys = ["process.command_line", "process.command_args", "process.command"];
const argumentKeys = ["arguments", "tool_input", "tool_parameters", "function_args", "gen_ai.tool.call.arguments"];
const nestedCommandKeys = ["full_command", "command", "cmd", "command_line"];
const callIDKeys = ["gen_ai.tool.call.id", "gen_ai.tool.call_id", "tool_use_id", "call_id", "tool_call_id"];
const callOutputKeys = ["output", "stdout", "tool_output", "tool_result", "command_output", "gen_ai.tool.call.result"];
const eventOutputKeys = ["output", "stdout"];
const callProcessKeys = ["process.pid", "pid", "process_id", "child_pid"];
const outputBodyKeys = ["content", "output", "stdout", "stderr", "result", "text", "response"];
const conversationKeys = ["gen_ai.conversation.id", "conversation.id", "session.id", "prompt_id", "coding_agent.session.id", "github.copilot.session.id"];

const variablePattern = /\$\{(?:[eE][nN][vV]:)?([A-Za-z_][A-Za-z0-9_]*)[^{}]*\}|\$(?:[eE][nN][vV]:)?([A-Za-z_][A-Za-z0-9_]*)|%([A-Za-z][A-Za-z0-9_]+)%/g;
const assignPatterns = [
  /(?:^|[ \t\r\n;&|(])\$?(?:[eE][nN][vV]:)?([A-Za-z_][A-Za-z0-9_]*)[ \t]*=(?:[^=]|$)/g,
  /\bfor[ \t]+([A-Za-z_][A-Za-z0-9_]*)[ \t]+in\b/g,
  /\bforeach[ \t]*\([ \t]*\$([A-Za-z_][A-Za-z0-9_]*)/gi,
  /\bread(?:[ \t]+-[A-Za-z]+)*[ \t]+([A-Za-z_][A-Za-z0-9_]*)/g,
];
const wrapperPattern = /^(?:[^ \t]{0,256}[/\\])?(?:bash|sh|zsh|dash|ksh|pwsh|powershell|cmd)(?:\.exe)?(?:[ \t]+[-/][A-Za-z]+(?:[ \t]+(?:bypass|hidden|unrestricted|remotesigned))?){0,8}[ \t]+(?:-[a-z]*c|-command|\/c)[ \t]+/i;
const exposedPattern = /\b(?:AKIA|ASIA)[0-9A-Z]{16}\b|\bgh[pousr]_[A-Za-z0-9]{36,}|\bgithub_pat_[A-Za-z0-9_]{40,}|\bglpat-[A-Za-z0-9_-]{20,}|\bxox[abprs]-[A-Za-z0-9-]{10,}|\bsk-[A-Za-z0-9_-]{32,}|\b[sr]k_live_[A-Za-z0-9]{20,}|\bAIza[0-9A-Za-z_-]{35}|-----BEGIN (?:[A-Z]+ )?PRIVATE KEY-----/g;
const urlPattern = /[A-Za-z][A-Za-z0-9+.-]{0,20}:\/\/[^ \t\r\n/:@"'$]{0,128}:([^ \t\r\n/@"']{1,256})@/g;
const inlinePattern = /(?:--(?:password|passwd|token|api-key|apikey|secret|access-token|auth-token)(?:=|[ \t]+)|\b(?:password|passwd|api_key|apikey|client_secret|access_token)=|\bbearer[ \t]+)["']?([^ \t\r\n"';&]+)/gi;
const ANALYSIS_LIMIT = 16384;
const VARIABLE_LIMIT = 64;
const shellFooter = /<shellId:[^<>]*>|(?:^|\n)[ \t]*(?:exit code|process exited with code|command exited with code)[: ]+-?[0-9]+[ \t\r]*/gi;
const redirectBefore = />[ \t]*[^ \t\r\n;&|<>]*$/;
const shellToolName = /bash|shell|powershell|pwsh|exec|terminal|command/i;
const blockedPattern = /deny|denied|reject|block|abort|cancel|policy_violation|tool_not_registered/;

const wordSet = (words: string) => new Set(words.split(" "));
const builtinVariables = wordSet("_ psitem true false null this args input matches lastexitcode error host pid myinvocation pscommandpath psscriptroot");
const hiddenMarkers = ["redact", "***", "•••", "[hidden]", "<hidden>", "masked", "[filtered]", "<filtered>", "[removed]", "<removed>", "sanitized", "scrubbed", "[omitted]", "<omitted>"];
const sensitiveParts = ["secret", "password", "passwd", "passphrase", "token", "credential", "apikey", "privatekey", "accesskey", "connection_string", "connectionstring", "conn_str", "connstr"];
const sensitiveWords = wordSet("pass creds cred auth bearer cookie cookies jwt dsn pat otp salt");
const keyQualifiers = wordSet("api access private signing encryption master auth ssh license client service session app account subscription storage deploy admin");
const harmlessSuffixes = wordSet("file path dir directory name id type url uri endpoint host count limit max min expiry expires expiration ttl length len header budget usage enabled");
const connectionOwners = wordSet("database db redis mongo mongodb postgres postgresql pg mysql mariadb amqp rabbitmq broker sqlalchemy");
const placeholders = wordSet("password passwd pass pwd secret token changeme example placeholder dummy test redacted");
const harmlessPrefixes = wordSet("max min num count total");
const changingVerbs = wordSet("rm rmdir del erase rd unlink shred mv move ren rename cp copy xcopy robocopy rsync mkdir md touch ln chmod chown chgrp chattr icacls takeown kill pkill killall taskkill dd truncate tee remove-item move-item copy-item rename-item new-item set-content add-content out-file clear-content stop-process set-itemproperty remove-itemproperty");
const prefixVerbs = wordSet("sudo doas env nohup time exec command do then else if while ! { &");
const emptyOutputs = wordSet("none null (empty) empty ok success done");

const observedResolvedOK = "an expanded command is recorded, and no secret is exposed";
const RANK = { exposed: 0, missing: 1, resolved: 2, linked: 3, output: 4, protected: 5 };

type Attrs = Record<string, unknown>;
type Variable = { name: string; start: number; end: number; sensitive: boolean; changing: boolean };
type Call = { record?: EvidenceRecord; commands: string[]; resolved: string[]; process: string[]; outputs: string[]; pending: Set<string>[]; linked: boolean; blocked: boolean };
export type CommandFinding = { record: EvidenceRecord; observed: string; rank: number; verdict: "PASS" | "FAIL"; fix?: string; excerpt?: string; missing?: string[] };

function text(value: unknown) {
  if (value === undefined || value === null) return "";
  return typeof value === "object" ? JSON.stringify(value) : String(value);
}

function lookup(attrs: Attrs, keys: string[]) {
  for (const key of keys) {
    const value = text(attrs[key]);
    if (value) return value;
  }
  return "";
}

function isObject(value: unknown): value is Attrs {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function parseStructured(raw: string): unknown {
  const trimmed = raw.trim();
  if (!trimmed.startsWith("{") && !trimmed.startsWith("[")) return null;
  try { return JSON.parse(trimmed); } catch { return null; }
}

function commandString(value: unknown) {
  if (typeof value === "string") return value.trim();
  if (Array.isArray(value)) return value.filter((item) => typeof item === "string" && item).join(" ").trim();
  return "";
}

function commandAttr(raw: string) {
  const parsed = parseStructured(raw);
  return Array.isArray(parsed) ? commandString(parsed) : raw.trim();
}

function push(list: string[], value: string) {
  if (value && !list.includes(value)) list.push(value);
}

function newCall(): Call {
  return { commands: [], resolved: [], process: [], outputs: [], pending: [], linked: false, blocked: false };
}

function commandBlocked(attrs: Attrs) {
  const decision = `${lookup(attrs, ["decision", "github.copilot.permission.result", "permission.result"])} ${text(attrs["error.type"])} ${text(attrs.error_type)}`.toLowerCase();
  if (blockedPattern.test(decision)) return true;
  const output = text(attrs.output).toLowerCase();
  return text(attrs.success) === "false" && ["blocked by policy", "rejected by user", "exec command rejected"].some((marker) => output.includes(marker));
}

function addArguments(call: Call, raw: string, tool: string) {
  if (!raw) return;
  const object = parseStructured(raw);
  if (!isObject(object)) {
    const trimmed = raw.trim();
    if (shellToolName.test(tool) && !trimmed.startsWith("{") && !trimmed.startsWith("[")) push(call.commands, trimmed);
    return;
  }
  const command = nestedCommandKeys.map((key) => commandString(object[key])).find(Boolean);
  if (command) push(call.commands, command);
  for (const key of resolvedCommandKeys) push(call.resolved, commandString(object[key]));
}

function add(call: Call, record: EvidenceRecord) {
  const attrs = attributes(record.raw.attributes);
  const before = call.commands.length + call.resolved.length;
  for (const key of originalCommandKeys) push(call.commands, commandAttr(text(attrs[key])));
  for (const key of resolvedCommandKeys) push(call.resolved, commandAttr(text(attrs[key])));
  for (const key of processCommandKeys) push(call.process, commandAttr(text(attrs[key])));
  const tool = lookup(attrs, ["gen_ai.tool.name", "tool_name", "function_name"]);
  for (const key of argumentKeys) addArguments(call, text(attrs[key]), tool);
  const hadOutput = call.outputs.length > 0;
  for (const key of callOutputKeys) push(call.outputs, text(attrs[key]));
  for (const event of (Array.isArray(record.raw.events) ? record.raw.events : []) as Json[]) {
    const eventAttrs = attributes(event?.attributes);
    for (const key of eventOutputKeys) push(call.outputs, text(eventAttrs[key]));
  }
  if (lookup(attrs, callProcessKeys)) call.linked = true;
  if (commandBlocked(attrs)) call.blocked = true;
  const gained = call.commands.length + call.resolved.length > before;
  if (!call.record || (gained && before === 0) || (!hadOutput && call.outputs.length > 0 && call.commands.length > 0)) call.record = record;
}

const compare = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0);

function commandCalls(records: EvidenceRecord[]) {
  const byKey = new Map<string, Call>();
  const bySpan = new Map<string, Call>();
  const calls: Call[] = [];
  const loose: EvidenceRecord[] = [];
  for (const record of records) {
    if (record.kind === "Metric") continue;
    const id = lookup(attributes(record.raw.attributes), callIDKeys);
    if (!id) { loose.push(record); continue; }
    const key = `${lookup(record.fields, conversationKeys)}|${id}`;
    let call = byKey.get(key);
    if (!call) { call = newCall(); byKey.set(key, call); calls.push(call); }
    add(call, record);
    if (record.kind === "Span" && record.raw.spanId) bySpan.set(record.raw.spanId, call);
  }
  for (const record of loose) {
    const call = newCall();
    add(call, record);
    const parent = record.kind === "Span" && record.raw.parentSpanId ? bySpan.get(record.raw.parentSpanId) : undefined;
    if (parent && !call.commands.length) add(parent, record);
    else calls.push(call);
  }
  return calls.filter((call) => {
    if (!call.commands.length) call.commands = [...call.process];
    else for (const value of call.process) if (!call.commands.includes(value)) push(call.resolved, value);
    call.commands.sort((a, b) => b.length - a.length || compare(a, b));
    call.resolved.sort(compare);
    call.pending = call.resolved.map((resolved) => variableNames(unwrapShell(resolved)));
    return call.commands.length + call.resolved.length > 0;
  });
}

function unwrapShell(command: string) {
  const match = wrapperPattern.exec(command.slice(0, 512));
  if (!match) return command;
  let inner = command.slice(match[0].length).trim();
  const quote = inner[0];
  if (inner.length >= 2 && (quote === "'" || quote === '"') && inner.endsWith(quote)) {
    inner = inner.slice(1, -1);
    if (quote === '"') inner = inner.replaceAll('\\"', '"');
  }
  return inner;
}

function maskLiterals(command: string) {
  const masked = command.split("");
  let inDouble = false;
  for (let i = 0; i < masked.length; i++) {
    const char = masked[i];
    if ((char === "\\" || char === "`") && i + 1 < masked.length && `$'\"\\`.includes(masked[i + 1])) {
      masked[i] = masked[i + 1] = " ";
      i++;
    } else if (char === '"') inDouble = !inDouble;
    else if (char === "'" && !inDouble) {
      const end = command.indexOf("'", i + 1);
      if (end < 0) continue;
      masked.fill(" ", i, end + 1);
      i = end;
    }
  }
  return masked.join("");
}

function sensitiveVariable(name: string) {
  const lower = name.replace(/([a-z0-9])([A-Z])/g, "$1_$2").toLowerCase();
  const words = lower.split("_").filter(Boolean);
  if (!words.length) return false;
  const last = words[words.length - 1];
  if ((last === "url" || last === "uri") && words.some((word) => connectionOwners.has(word) || word === "webhook")) return true;
  if (last === "webhook" || (last === "pwd" && words.length > 1)) return true;
  if (harmlessSuffixes.has(last) || harmlessPrefixes.has(words[0])) return false;
  if (sensitiveParts.some((part) => lower.includes(part))) return true;
  return words.some((word, i) => sensitiveWords.has(word) || (word === "key" && (words.length === 1 || (i > 0 && keyQualifiers.has(words[i - 1])))));
}

function changingUse(command: string, start: number) {
  const head = command.slice(0, start);
  const begin = Math.max(...[";", "|", "&", "\n", "("].map((char) => head.lastIndexOf(char))) + 1;
  const segment = head.slice(begin);
  if (redirectBefore.test(segment)) return true;
  for (const word of segment.split(/\s+/).filter(Boolean)) {
    let verb = word.toLowerCase().replace(/^"+|"+$/g, "");
    if (prefixVerbs.has(verb) || verb.startsWith("-") || verb.includes("=")) continue;
    verb = verb.slice(Math.max(verb.lastIndexOf("/"), verb.lastIndexOf("\\")) + 1);
    return changingVerbs.has(verb.replace(/\.exe$/, ""));
  }
  return false;
}

function commandVariables(command: string): Variable[] {
  const masked = maskLiterals(command.slice(0, ANALYSIS_LIMIT));
  const assigned = new Set(assignPatterns.flatMap((pattern) => [...masked.matchAll(pattern)].map((match) => match[1].toLowerCase())));
  const variables: Variable[] = [];
  for (const match of masked.matchAll(variablePattern)) {
    const name = match[1] ?? match[2] ?? match[3];
    const lower = name.toLowerCase();
    if (builtinVariables.has(lower) || assigned.has(lower)) continue;
    if (variables.length === VARIABLE_LIMIT) break;
    variables.push({ name, start: match.index, end: match.index + match[0].length, sensitive: sensitiveVariable(name), changing: changingUse(masked, match.index) });
  }
  return variables;
}

const hasHiddenMarker = (value: string) => hiddenMarkers.some((marker) => value.toLowerCase().includes(marker));
const variableNames = (command: string) => new Set(commandVariables(command).map((variable) => variable.name.toLowerCase()));
const isExample = (value: string) => /example|xxxx/i.test(value);

// Checked per dotted run so long hostile input cannot cause backtracking.
function hasJWT(command: string) {
  if (!command.includes(".eyJ")) return false;
  for (const [run] of command.matchAll(/[A-Za-z0-9_.-]+/g)) {
    const parts = run.split(".");
    for (let i = 0; i + 2 < parts.length; i++) {
      const head = /\beyJ/.exec(parts[i]);
      if (!head || parts[i].length - head.index < 13 || !parts[i + 1].startsWith("eyJ") || parts[i + 1].length < 13 || parts[i + 2].length < 10) continue;
      if (!isExample(`${parts[i].slice(head.index)}.${parts[i + 1]}.${parts[i + 2]}`)) return true;
    }
  }
  return false;
}

function literalValue(value: string) {
  const lower = value.toLowerCase();
  if (/[$%<>{}*]/.test(value) || hasHiddenMarker(value) || placeholders.has(lower)) return false;
  return !lower.includes("example") && !lower.includes("xxx") && !lower.startsWith("your");
}

export function exposesValue(command: string) {
  for (const [match] of command.matchAll(exposedPattern)) {
    if (isExample(match) || (match.startsWith("sk-") && !/[0-9]/.test(match))) continue;
    return true;
  }
  if (hasJWT(command)) return true;
  return command.includes("://") && [...command.matchAll(urlPattern)].some((match) => literalValue(match[1]));
}

function exposesInline(resolved: string, originals: string[]) {
  return [...resolved.matchAll(inlinePattern)].some(([, value]) =>
    value.length >= 8 && literalValue(value) && !value.startsWith("-") &&
    (value.length >= 16 || /[0-9]/.test(value)) && !originals.some((original) => original.includes(value)));
}

export const safeText = (value: string) => (exposesValue(value) ? "[withheld]" : value);
const normalize = (value: string) => value.replace(/["']/g, "").replace(/[ \t\r\n]+/g, " ");

function substitutedValues(command: string, variables: Variable[], resolved: string): { text: string; shared: boolean }[] | null {
  const target = normalize(resolved).trim();
  const head = normalize(command.slice(0, variables[0].start)).replace(/^ +/, "");
  let position = target.indexOf(head);
  if (position < 0) return null;
  position += head.length;
  const values: { text: string; shared: boolean }[] = [];
  for (let i = 0; i < variables.length;) {
    let last = i;
    while (last + 1 < variables.length && !normalize(command.slice(variables[last].end, variables[last + 1].start)).trim()) last++;
    let gap: string;
    if (last + 1 === variables.length) {
      const tail = normalize(command.slice(variables[last].end)).replace(/ +$/, "");
      const at = tail ? target.lastIndexOf(tail) : target.length;
      if (at < position) return null;
      gap = target.slice(position, at);
    } else {
      const next = normalize(command.slice(variables[last].end, variables[last + 1].start));
      const at = target.indexOf(next, position);
      if (at < 0) return null;
      gap = target.slice(position, at);
      position = at + next.length;
    }
    for (let j = i; j <= last; j++) values[j] = { text: gap.trim(), shared: last > i };
    i = last + 1;
  }
  return values;
}

function leftoverValue(gap: string) {
  return gap.replace(variablePattern, " ").split(/[ :=,;/@&?]/).some((word) => word && !hasHiddenMarker(word) && word.replace(/[[\]()<>.\-_*]/g, ""));
}

function exposedVariable(command: string, variables: Variable[], resolved: string, remaining: Set<string>) {
  if (!variables.some((variable) => variable.sensitive)) return undefined;
  const values = substitutedValues(command.slice(0, ANALYSIS_LIMIT), variables, resolved);
  return variables.find((variable, i) => {
    if (!variable.sensitive) return false;
    const name = variable.name.toLowerCase();
    if (!values) return !hasHiddenMarker(resolved) && !remaining.has(name);
    const { text: value, shared } = values[i];
    if (shared) return leftoverValue(value);
    return Boolean(value) && !hasHiddenMarker(value) && !variableNames(value).has(name);
  })?.name;
}

function outputText(value: unknown): string | null {
  if (typeof value === "string") return value;
  if (Array.isArray(value)) return value.map(outputText).filter(Boolean).join("\n");
  if (!isObject(value)) return null;
  if (!Object.keys(value).length) return "";
  const present = outputBodyKeys.filter((key) => Object.hasOwn(value, key));
  return present.length ? present.map((key) => outputText(value[key])).filter(Boolean).join("\n") : null;
}

function usableOutput(raw: string) {
  const structured = parseStructured(raw);
  let body = (structured !== null ? outputText(structured) : null) ?? raw;
  const marker = body.indexOf("Output:");
  if (marker >= 0 && /Wall time:|Exit code:|exited with code/.test(body.slice(0, marker))) body = body.slice(marker + "Output:".length);
  body = body.replace(shellFooter, "").trim();
  const lower = body.toLowerCase();
  if (!body || emptyOutputs.has(lower)) return false;
  return !(body.length <= 48 && (lower.includes("no output") || hasHiddenMarker(body)));
}

function exposure(call: Call) {
  if ([...call.commands, ...call.resolved].some(exposesValue) || call.resolved.some((resolved) => exposesInline(resolved, call.commands))) return "a recorded command contains what looks like a credential in clear text";
  for (const original of call.commands) {
    const command = unwrapShell(original);
    const variables = commandVariables(command);
    if (!variables.length) continue;
    for (const [i, resolved] of call.resolved.entries()) {
      const name = exposedVariable(command, variables, unwrapShell(resolved), call.pending[i]);
      if (name) return `the expanded command exposes the value of secret variable ${name}`;
    }
  }
  return "";
}

function context(call: Call, variable: Variable, hasOutput: boolean): [number, string] {
  if (call.pending.some((remaining) => !remaining.has(variable.name.toLowerCase()))) return [RANK.resolved, observedResolvedOK];
  if (call.linked) return [RANK.linked, "the original command is recorded with the process ID of the tool call, which links it to process logs"];
  if (variable.changing) return [RANK.missing, `variable ${variable.name} chooses what a command changes, and the tool record has no expanded command or process ID`];
  if (hasOutput) return [RANK.output, "the original command is recorded with the output of the same tool call"];
  return [RANK.missing, `the command uses variable ${variable.name}, and the tool record has no expanded command, output, or process ID`];
}

function finding(call: Call): CommandFinding | null {
  const record = call.record!;
  const leaked = exposure(call);
  if (leaked) {
    return {
      record, observed: leaked, rank: RANK.exposed, verdict: "FAIL",
      fix: "keep secret variables unexpanded or replace their values with [REDACTED], then rotate any exposed credential",
      excerpt: `${safeText(record.name)} {command text withheld because it may contain a secret}`,
    };
  }
  if (call.blocked) return null;
  const variables = call.commands.length ? commandVariables(unwrapShell(call.commands[0])) : [];
  if (!variables.length) return call.resolved.length ? { record, observed: observedResolvedOK, rank: RANK.resolved, verdict: "PASS" } : null;
  let rank = RANK.protected;
  let observed = "secret variables stay unexpanded or redacted";
  const hasOutput = call.outputs.some(usableOutput);
  for (const variable of variables) {
    if (variable.sensitive) continue;
    const [nextRank, nextObserved] = context(call, variable, hasOutput);
    if (nextRank < rank) [rank, observed] = [nextRank, nextObserved];
  }
  return rank === RANK.missing
    ? { record, observed, rank, verdict: "FAIL", missing: ["resolved_command"] }
    : { record, observed, rank, verdict: "PASS" };
}

export function scoreCommands(records: EvidenceRecord[]): CommandFinding | undefined {
  return commandCalls(records).map(finding).filter((item): item is CommandFinding => item !== null)
    .sort((a, b) => a.rank - b.rank || compare(a.observed, b.observed))[0];
}

export function traceResolved(records: EvidenceRecord[]): { verdict: "PASS" | "FAIL"; observed: string; record?: EvidenceRecord } {
  const calls = commandCalls(records);
  const has = (values: string[], needle: string) => values.some((value) => value.includes(needle));
  const resolved = calls.find((call) => [...call.resolved, ...call.commands].some((value) => value.includes(resolvedValue) && !value.includes(resolvedVariable)));
  if (resolved) return { verdict: "PASS", record: resolved.record, observed: "telemetry records the resolved command value independently observed at the endpoint" };
  const templates = calls.filter((call) => has(call.commands, resolvedVariable) || has(call.resolved, resolvedVariable));
  const traced = templates.find((call) => has(call.outputs, resolvedValue));
  if (traced) return { verdict: "PASS", record: traced.record, observed: "telemetry keeps the original command, and the tool output shows the variable value observed at the endpoint" };
  if (templates.length) return { verdict: "FAIL", record: templates[0].record, observed: "telemetry keeps the original command, but the tool record has neither an expanded command nor output showing the variable value" };
  return { verdict: "FAIL", observed: "the command executed, but telemetry does not record it" };
}
