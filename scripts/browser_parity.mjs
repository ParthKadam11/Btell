import { spawnSync } from "node:child_process";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const check = await import(pathToFileURL(join(root, "web/src/check.ts")).href);
const published = JSON.parse(readFileSync(join(root, "site/results.json"), "utf8"));
const publishedRows = new Map(published.results.map((row) => [`${row.agent}|${row.check}`, row.verdict]));
const agents = ["claude-code", "codex-cli", "gemini-cli", "copilot-cli"];

function decode(path) {
  const bytes = readFileSync(path);
  if (bytes[0] === 0xff && bytes[1] === 0xfe) return new TextDecoder("utf-16le").decode(bytes);
  if (bytes[0] === 0xfe && bytes[1] === 0xff) return new TextDecoder("utf-16be").decode(bytes);
  return bytes.toString("utf8");
}

function walk(dir, files = []) {
  for (const name of readdirSync(dir)) {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) walk(path, files);
    else files.push(path);
  }
  return files;
}

function loadAgent(agent) {
  const base = join(root, "runs", agent);
  return walk(base)
    .filter((path) => /\.(json|jsonl|ndjson)$/i.test(path))
    .map((path) => ({
      path: relative(base, path).replaceAll("\\", "/"),
      text: decode(path),
    }));
}

function goVerdicts(capture) {
  const proc = spawnSync("go", ["run", "./cmd/btell", "check", "--capture", capture, "--json"], {
    cwd: root,
    encoding: "utf8",
  });
  if (proc.status !== 0) {
    throw new Error(proc.stderr || `btell check failed for ${capture}`);
  }
  const report = JSON.parse(proc.stdout);
  return Object.fromEntries(report.results.map((item) => [item.check, item.verdict]));
}

let drift = 0;
for (const agent of agents) {
  const report = check.evaluateReport(loadAgent(agent));
  if (report.checksVersion !== published.checks_version) {
    console.error(agent, "checks_version", report.checksVersion, "published", published.checks_version);
    drift += 1;
  }
  for (const item of report.results) {
    const want = publishedRows.get(`${agent}|${item.check}`);
    if (item.verdict !== want) {
      console.error("ARCHIVE", agent, item.check, item.verdict, "published", want);
      drift += 1;
    }
  }
}

for (const agent of agents) {
  const capture = `runs/${agent}/smoke/otlp.json`;
  const browser = check.evaluateReport([{ path: "otlp.json", text: decode(join(root, capture)) }]);
  const golang = goVerdicts(capture);
  for (const item of browser.results) {
    if (item.verdict !== golang[item.check]) {
      console.error("SMOKE", agent, item.check, "browser", item.verdict, "go", golang[item.check]);
      drift += 1;
    }
  }
}

// The same archived captures, scored without knowing the expected value.
for (const agent of agents) {
  const capture = `runs/${agent}/resolved-command/otlp.json`;
  const browser = check.evaluateReport([{ path: "otlp.json", text: decode(join(root, capture)) }]);
  const item = browser.results.find((row) => row.check === "resolved-command-not-template");
  const want = goVerdicts(capture)[item.check];
  if (item.verdict !== want || want !== publishedRows.get(`${agent}|${item.check}`)) {
    console.error("GENERIC", agent, "browser", item.verdict, "go", want);
    drift += 1;
  }
}

const exposed = "gh" + "p_" + "a1B2".repeat(9);
const jwt = "ey" + "JhbGciOiJIUzI1NiJ9." + "ey" + "JzdWIiOiIxMjM0NTY3ODkwIn0." + "Zx9".repeat(5);
const cases = JSON.parse(readFileSync(join(root, "internal/matrix/testdata/command_cases.json"), "utf8").replaceAll("{{CREDENTIAL}}", exposed).replaceAll("{{JWT}}", jwt));
for (const item of cases) {
  const text = JSON.stringify({ resourceSpans: [{ resource: { attributes: item.resource ?? {} }, scopeSpans: [{ spans: item.records }] }] });
  const { results } = check.evaluateReport([{ path: "otlp.json", text }]);
  const row = results.find((result) => result.check === "resolved-command-not-template");
  const shown = JSON.stringify(results);
  if (row.verdict !== item.want || ["hunter2", exposed, jwt].some((hidden) => shown.includes(hidden))) {
    console.error("CASE", item.name, "browser", row.verdict, "want", item.want, row.evidence.observed);
    drift += 1;
  }
}

if (drift) {
  console.error("parity drift", drift);
  process.exit(1);
}
console.log("browser and Go verdicts match published archives and generic smoke captures");
