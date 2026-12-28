import { useEffect, useMemo, useState } from "react";
import { ArrowUpRight, FileUp, Moon, Sun } from "lucide-react";
import { checkCommand, detectedLabel, evaluateReport } from "./check";
import type { OwnReport } from "./check";
import { categories, useTheme, VerdictBadge } from "./shared";
import { checkTitle } from "./guide";
import type { OwnFile } from "./types";
import { unzip } from "./unzip";

const homePath = import.meta.env.BASE_URL;
const matrixPath = `${import.meta.env.BASE_URL}matrix`;
const exampleSets: Record<string, string[]> = {
  "codex-cli": [
    "smoke/otlp.json", "smoke/codex.jsonl",
    "emitter-off/result.json",
    "retry-fail-success/otlp.json", "retry-fail-success/meta.json",
    "resolved-command/otlp.json", "resolved-command/meta.json",
    "sub-agent/otlp.json", "sub-agent/meta.json",
    "decoy-tool/otlp.json", "decoy-tool/meta.json",
  ],
};

function decodeBytes(bytes: Uint8Array) {
  const encoding = bytes[0] === 0xff && bytes[1] === 0xfe ? "utf-16le"
    : bytes[0] === 0xfe && bytes[1] === 0xff ? "utf-16be" : "utf-8";
  return new TextDecoder(encoding).decode(bytes);
}

async function readFile(file: File, path = file.name): Promise<OwnFile> {
  if (file.size > 20 * 1024 * 1024) throw new Error("Choose a file smaller than 20 MB.");
  return { path, text: decodeBytes(new Uint8Array(await file.arrayBuffer())) };
}

async function readEntry(entry: FileSystemEntry, prefix = ""): Promise<OwnFile[]> {
  if (entry.isFile) {
    const file = await new Promise<File>((resolve, reject) => (entry as FileSystemFileEntry).file(resolve, reject));
    return [await readFile(file, `${prefix}${file.name}`)];
  }
  if (!entry.isDirectory) return [];
  const reader = (entry as FileSystemDirectoryEntry).createReader();
  const children: FileSystemEntry[] = [];
  for (;;) {
    const batch = await new Promise<FileSystemEntry[]>((resolve, reject) => reader.readEntries(resolve, reject));
    if (!batch.length) break;
    children.push(...batch);
  }
  const nested = await Promise.all(children.map((child) => readEntry(child, `${prefix}${entry.name}/`)));
  return nested.flat();
}

export default function Drop() {
  const { setTheme, resolved } = useTheme();
  useEffect(() => { document.title = "Btell · Test your harness"; }, []);
  const [report, setReport] = useState<OwnReport | null>(null);
  const [label, setLabel] = useState("");
  const [error, setError] = useState("");
  const [dragging, setDragging] = useState(false);
  const [copied, setCopied] = useState("");

  async function publishedArchive(files: OwnFile[]) {
    if (files.length !== 1) return files;
    const dropped = files[0].text;
    for (const [agent, paths] of Object.entries(exampleSets)) {
      const response = await fetch(`${import.meta.env.BASE_URL}runs/${agent}/smoke/otlp.json`);
      if (!response.ok) continue;
      const published = decodeBytes(new Uint8Array(await response.arrayBuffer()));
      if (published !== dropped) continue;
      return Promise.all(paths.map(async (path) => {
        const file = await fetch(`${import.meta.env.BASE_URL}runs/${agent}/${path}`);
        if (!file.ok) throw new Error("The matching published capture set is unavailable.");
        return { path, text: decodeBytes(new Uint8Array(await file.arrayBuffer())) };
      }));
    }
    return files;
  }

  async function run(files: OwnFile[], name: string) {
    setError("");
    setReport(null);
    setLabel(name);
    try {
      if (!files.length) throw new Error("No OpenTelemetry files were found.");
      const expanded = await publishedArchive(files);
      const next = evaluateReport(expanded);
      if (!next.results.length) throw new Error("The checks could not read this capture.");
      if (expanded !== files) setLabel(`${name} · published Codex CLI capture set`);
      setReport(next);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not read this capture.");
    }
  }

  async function importList(list: FileList | File[] | undefined) {
    if (!list || list.length === 0) return;
    const files = [...list];
    try {
      if (files.length === 1 && files[0].name.toLowerCase().endsWith(".zip")) {
        const unpacked = await unzip(await files[0].arrayBuffer());
        await run(unpacked.map((file) => ({ path: file.path, text: decodeBytes(file.bytes) })), files[0].name);
        return;
      }
      await run(await Promise.all(files.map((file) => readFile(file, file.webkitRelativePath || file.name))), files.length === 1 ? files[0].name : `${files.length} files`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not read this capture.");
    }
  }

  async function loadExample() {
    setError("");
    try {
      const files = await Promise.all(exampleSets["codex-cli"].map(async (path) => {
        const response = await fetch(`${import.meta.env.BASE_URL}runs/codex-cli/${path}`);
        if (!response.ok) throw new Error("The example capture is unavailable.");
        return { path, text: decodeBytes(new Uint8Array(await response.arrayBuffer())) };
      }));
      await run(files, "Codex CLI example");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not load the example capture.");
    }
  }

  const results = report?.results ?? null;
  const failed = results?.filter((item) => item.verdict === "FAIL").length ?? 0;
  const passed = results?.filter((item) => item.verdict === "PASS").length ?? 0;
  const pending = results?.filter((item) => item.verdict === "NOT-EVALUATED").length ?? 0;
  const groups = useMemo(() => categories.map((category) => ({
    title: category.title,
    rows: (results ?? []).filter((item) => category.checks.includes(item.check)),
  })), [results]);

  return (
    <div className="app-shell">
      <a className="skip-link" href="#main" onClick={(event) => {
        event.preventDefault();
        document.getElementById("main")?.focus();
      }}>Skip to main content</a>
      <header className="masthead">
        <div className="container masthead-inner">
          <a className="wordmark" href={homePath}>Btell</a>
          <div className="header-actions">
            <a className="button" href={matrixPath}>Published matrix</a>
            <button type="button" className="icon-button theme-button"
              aria-label={resolved === "dark" ? "Switch to light theme" : "Switch to dark theme"}
              title={resolved === "dark" ? "Switch to light theme" : "Switch to dark theme"}
              onClick={() => setTheme(resolved === "dark" ? "light" : "dark")}>
              {resolved === "dark" ? <Sun size={18} aria-hidden="true" /> : <Moon size={18} aria-hidden="true" />}
            </button>
          </div>
        </div>
      </header>
      <main id="main" className="container drop-main" tabIndex={-1}>
        <section className="drop-hero">
          <h1>Test your harness</h1>
          <p>Drop an OpenTelemetry capture from any coding agent. Btell runs the 13 checks in your browser and names the record that decided each one.</p>
        </section>
        <label
          className={`drop-zone${dragging ? " drop-zone-active" : ""}`}
          onDragOver={(event) => { event.preventDefault(); setDragging(true); }}
          onDragLeave={() => setDragging(false)}
          onDrop={(event) => {
            event.preventDefault();
            setDragging(false);
            const items = [...event.dataTransfer.items];
            const entries = items.map((item) => item.webkitGetAsEntry?.()).filter(Boolean) as FileSystemEntry[];
            if (entries.length) {
              void Promise.all(entries.map((entry) => readEntry(entry))).then((files) => run(files.flat(), entries[0].name));
              return;
            }
            void importList(event.dataTransfer.files);
          }}
        >
          <FileUp size={28} aria-hidden="true" />
          <span className="drop-zone-title">Drop a capture here</span>
          <span className="drop-zone-copy">OTLP JSON, a zip, or a folder of captures. The file stays in your browser.</span>
          <span className="button button-primary">Choose a file</span>
          <input className="sr-only" type="file" multiple accept=".json,.jsonl,.ndjson,.zip,application/json,application/zip" onChange={(event) => {
            void importList(event.target.files ?? undefined);
            event.target.value = "";
          }} />
        </label>
        <div className="drop-actions">
          <label className="button">
            Choose a folder
            <input className="sr-only" type="file" multiple {...{ webkitdirectory: "", directory: "" }} onChange={(event) => {
              void importList(event.target.files ?? undefined);
              event.target.value = "";
            }} />
          </label>
          <button type="button" className="button" onClick={() => { void loadExample(); }}>Try the Codex CLI example</button>
        </div>
        {!results && (
          <ol className="drop-steps">
            <li className="drop-step"><strong>1. Export telemetry</strong><span>Save the collector output as OTLP JSON, or use a folder of scenario captures.</span></li>
            <li className="drop-step"><strong>2. Drop the file</strong><span>The checks run in this browser. Nothing is uploaded.</span></li>
            <li className="drop-step"><strong>3. Read the report</strong><span>Each card names the verdict, the deciding record, and a suggested fix.</span></li>
          </ol>
        )}
        {error && <p className="evidence-error" role="alert">{error}</p>}
        {results && report && (
          <section className="drop-results" aria-live="polite">
            <p className="report-meta">Checks version {report.checksVersion} · Detected {detectedLabel(report.detected)}</p>
            {report.banner && <p className="convention-banner" role="status">{report.banner}</p>}
            <h2>{report.banner ? "This capture cannot be scored yet" : `${failed} of 13 checks failed on your capture`}</h2>
            <div className="report-summary">
              <span className="report-stat">{failed} failed</span>
              <span className="report-stat">{passed} passed</span>
              <span className="report-stat">{pending} pending</span>
            </div>
            <p>{label}. Failed checks name the span or log, the excerpt, and the fix. Checks the capture cannot decide stay unevaluated.</p>
            <section className="report-inventory">
              <h3>Fields in this capture</h3>
              <p className="small-note">{report.inventory.records} records, {report.inventory.operation_records} operation records.</p>
              {report.inventory.missing.length > 0 && <p>Missing: {report.inventory.missing.join(", ")}</p>}
              {report.inventory.found.length > 0 && <p className="small-note">Found: {report.inventory.found.map((item) => `${item.name} (${item.records})`).join(", ")}</p>}
            </section>
            {report.neededScenarios.length > 0 && (
              <section className="report-inventory">
                <h3>Captures still needed</h3>
                <ul>
                  {report.neededScenarios.map((scenario) => <li key={scenario}>{scenario}</li>)}
                </ul>
              </section>
            )}
            {groups.map((group) => (
              <section key={group.title} className="report-group">
                <h3>{group.title}</h3>
                {group.rows.map((row) => (
                  <article className="report-card" key={row.check}>
                    <div className="report-card-head">
                      <h4>{checkTitle(row.check)}</h4>
                      <VerdictBadge verdict={row.verdict} />
                    </div>
                    <p className="evidence-reason"><code dir="ltr">{row.evidence.observed}</code></p>
                    {row.evidence.excerpt && row.evidence.excerpt !== row.evidence.observed && (
                      <p className="small-note"><code dir="ltr">{row.evidence.excerpt}</code></p>
                    )}
                    {row.evidence.span_name && <p className="small-note">Record: <code dir="ltr">{row.evidence.span_name}</code>{row.evidence.span_id ? <> · <code dir="ltr">{row.evidence.span_id}</code></> : null}</p>}
                    <p>{row.fix}</p>
                    <div className="report-command">
                      <code dir="ltr">{checkCommand(label.endsWith(".json") ? label : "otlp.json", row.check)}</code>
                      <button type="button" className="button button-small" onClick={() => {
                        const command = checkCommand(label.endsWith(".json") ? label : "otlp.json", row.check);
                        void navigator.clipboard.writeText(command).then(() => setCopied(row.check));
                      }}>{copied === row.check ? "Copied" : "Copy command"}</button>
                    </div>
                  </article>
                ))}
              </section>
            ))}
            <p className="drop-next">
              The published results for the four tested agents are in the <a href={matrixPath}>worked example matrix</a>.
            </p>
          </section>
        )}
      </main>
      <footer className="container footer">
        <a href="https://github.com/ParthKadam11/Btell" target="_blank" rel="noreferrer">
          Source code and test data<ArrowUpRight size={14} aria-hidden="true" />
          <span className="sr-only"> (opens in a new tab)</span>
        </a>
      </footer>
    </div>
  );
}
