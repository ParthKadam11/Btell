import { useEffect, useMemo, useRef, useState } from "react";
import { loadRows } from "./data";
import { agentName, checkTitle, downloadRows, guides } from "./guide";
import type { MatrixRow, Verdict } from "./types";

const verdictLabels: Verdict[] = ["PASS", "FAIL", "NOT-EVALUATED", "EMITTER-OFF", "capture-failed"];

function verdictClass(verdict: Verdict) {
  return verdict.toLowerCase().replace(/[^a-z-]/g, "-");
}

function rowKey(row: MatrixRow) {
  return `${row.agent}/${row.check}`;
}

function App() {
  const [rows, setRows] = useState<MatrixRow[]>([]);
  const [agent, setAgent] = useState("all");
  const [verdict, setVerdict] = useState<"all" | Verdict>("all");
  const [query, setQuery] = useState("");
  const [view, setView] = useState<"compare" | "list">("compare");
  const [selected, setSelected] = useState<MatrixRow | null>(null);
  const [error, setError] = useState("");
  const [copyStatus, setCopyStatus] = useState("");
  const closeButton = useRef<HTMLButtonElement>(null);
  const drawer = useRef<HTMLElement>(null);

  useEffect(() => {
    loadRows().then((loaded) => {
      setRows(loaded);
      const hash = window.location.hash;
      if (hash.startsWith("#evidence=")) {
        const key = hash.slice("#evidence=".length);
        setSelected(loaded.find((row) => rowKey(row) === key) ?? null);
      }
    }).catch((loadError: unknown) => {
      setError(loadError instanceof Error ? loadError.message : "Could not load matrix");
    });
  }, []);

  useEffect(() => {
    if (!selected) return;
    const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    closeButton.current?.focus();
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setSelected(null);
      if (event.key === "Tab" && drawer.current) {
        const focusable = Array.from(drawer.current.querySelectorAll<HTMLElement>(
          'button, a[href], input, select, [tabindex]:not([tabindex="-1"])',
        ));
        if (focusable.length === 0) return;
        const first = focusable[0];
        const last = focusable[focusable.length - 1];
        if (event.shiftKey && document.activeElement === first) {
          event.preventDefault();
          last.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault();
          first.focus();
        }
      }
    };
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("keydown", onKeyDown);
      previous?.focus();
    };
  }, [selected]);

  const agents = useMemo(() => [...new Set(rows.map((row) => row.agent))].sort(), [rows]);
  const visibleAgents = agent === "all" ? agents : agents.filter((name) => name === agent);

  const filtered = useMemo(() => rows.filter((row) => {
    const matchesAgent = agent === "all" || row.agent === agent;
    const matchesVerdict = verdict === "all" || row.verdict === verdict;
    const guide = guides[row.check];
    const haystack = `${row.agent} ${agentName(row.agent)} ${row.agent_version ?? ""} ${row.check} ${row.verdict} ${row.reason ?? ""} ${guide?.title ?? ""} ${guide?.impact ?? ""}`.toLowerCase();
    const matchesQuery = query.trim() === "" || haystack.includes(query.trim().toLowerCase());
    return matchesAgent && matchesVerdict && matchesQuery;
  }), [rows, agent, verdict, query]);

  const checks = useMemo(() => [...new Set(filtered.map((row) => row.check))], [filtered]);

  const counts = useMemo(() => {
    const result: Record<Verdict, number> = {
      PASS: 0,
      FAIL: 0,
      "NOT-EVALUATED": 0,
      "EMITTER-OFF": 0,
      "capture-failed": 0,
    };
    for (const row of rows) result[row.verdict]++;
    return result;
  }, [rows]);

  const evaluated = counts.PASS + counts.FAIL;

  function openRow(row: MatrixRow) {
    setCopyStatus("");
    setSelected(row);
  }

  async function copy(text: string, success: string) {
    try {
      await navigator.clipboard.writeText(text);
      setCopyStatus(success);
    } catch {
      setCopyStatus("Copy failed. Select and copy the text manually.");
    }
  }

  const selectedGuide = selected ? guides[selected.check] : undefined;
  const supportingEvidence = selected?.capture?.endsWith("/otlp.json") &&
    !selected.capture.includes("/smoke/") && !selected.capture.includes("/emitter-off/")
    ? selected.capture.replace(/otlp\.json$/, "meta.json")
    : "";

  return (
    <div className="app-shell">
      <header className="topbar">
        <a className="brand" href="#top" aria-label="Agent Telemetry Matrix home">
          <span className="brand-mark" aria-hidden="true">AT</span>
          <span>Agent Telemetry Matrix</span>
        </a>
        <a className="source-link" href="https://github.com/ParthKadam11/Btell" target="_blank" rel="noreferrer">
          Source and captures
          <span aria-hidden="true">↗</span>
        </a>
      </header>

      <main id="top">
        <section className="hero-section" aria-labelledby="page-title">
          <div>
            <p className="kicker">Evidence matrix / OpenTelemetry</p>
            <h1 id="page-title">Did the agent’s telemetry record what happened?</h1>
            <p className="lede">Compare coding agents, understand their monitoring gaps, and see how to work around them. Every verdict links to the capture behind it.</p>
          </div>
          <aside className="prior-card">
            <p className="prior-label">Prior work</p>
            <p>Kovrr compared five agents in August 2026. Origin compared network, OTel and endpoint layers for Claude Code.</p>
          </aside>
        </section>

        <section className="coverage-section" aria-labelledby="coverage-title">
          <div className="coverage-heading">
            <p className="kicker">Current coverage</p>
            <h2 id="coverage-title">Evidence by verdict</h2>
          </div>
          <div className="coverage-body">
            <div className="metric-grid">
              {verdictLabels.map((label) => (
                <button
                  className={`metric-card ${verdict === label ? "metric-card-active" : ""}`}
                  key={label}
                  type="button"
                  aria-pressed={verdict === label}
                  onClick={() => setVerdict(verdict === label ? "all" : label)}
                >
                  <strong>{counts[label]}</strong>
                  <span>{label}</span>
                </button>
              ))}
            </div>
            <p className="coverage-note">
              <strong>{evaluated}</strong> of {rows.length} rows evaluated.
              {counts["NOT-EVALUATED"] > 0
                ? <> <strong>{counts["NOT-EVALUATED"]}</strong> remain NOT-EVALUATED until a dedicated capture exists.</>
                : rows.length > 0 ? " PASS means the captured telemetry met the check; FAIL identifies an observed gap." : ""}
            </p>
          </div>
        </section>

        <section className="toolbar" aria-label="Matrix filters">
          <label className="search-field">
            <span>Search</span>
            <input
              type="search"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder="Agent, gap, or impact"
            />
          </label>
          <label>
            <span>Agent</span>
            <select value={agent} onChange={(event) => setAgent(event.target.value)}>
              <option value="all">All agents</option>
              {agents.map((name) => <option key={name} value={name}>{agentName(name)}</option>)}
            </select>
          </label>
          <label>
            <span>Verdict</span>
            <select value={verdict} onChange={(event) => setVerdict(event.target.value as "all" | Verdict)}>
              <option value="all">All verdicts</option>
              {verdictLabels.map((name) => <option key={name} value={name}>{name}</option>)}
            </select>
          </label>
          <button
            className="clear-button"
            type="button"
            onClick={() => { setAgent("all"); setVerdict("all"); setQuery(""); }}
          >
            Clear
          </button>
        </section>

        {error ? (
          <div className="error-state" role="alert">Unable to load the matrix. {error}</div>
        ) : (
          <section className="matrix-panel" aria-labelledby="matrix-title">
            <div className="matrix-heading">
              <div>
                <p className="kicker">Gap register</p>
                <h2 id="matrix-title">Agent results</h2>
              </div>
              <div className="matrix-actions">
                <p className="result-count" aria-live="polite">{filtered.length} rows</p>
                <div className="view-switch" role="group" aria-label="Display view">
                  <button type="button" className="clear-button" aria-pressed={view === "compare"} onClick={() => setView("compare")}>Compare</button>
                  <button type="button" className="clear-button" aria-pressed={view === "list"} onClick={() => setView("list")}>List</button>
                </div>
                <button type="button" className="clear-button" disabled={filtered.length === 0} onClick={() => downloadRows(filtered, "csv")}>Download CSV</button>
                <button type="button" className="clear-button" disabled={filtered.length === 0} onClick={() => downloadRows(filtered, "json")}>Download JSON</button>
              </div>
            </div>

            {filtered.length === 0 ? (
              <p className="empty-state">{rows.length === 0 ? "Loading results…" : "No results match these filters. Clear the filters to see all results."}</p>
            ) : view === "compare" ? (
              <div className="comparison-scroll">
                <table className="comparison-table">
                  <thead>
                    <tr>
                      <th scope="col">What was checked</th>
                      {visibleAgents.map((name) => {
                        const version = rows.find((row) => row.agent === name && row.agent_version)?.agent_version;
                        return (
                          <th scope="col" key={name}>
                            {agentName(name)}
                            {version ? <small>{version}</small> : null}
                          </th>
                        );
                      })}
                    </tr>
                  </thead>
                  <tbody>
                    {checks.map((check) => (
                      <tr key={check}>
                        <th scope="row">
                          <strong>{checkTitle(check)}</strong>
                          <small>{check}</small>
                        </th>
                        {visibleAgents.map((name) => {
                          const row = filtered.find((item) => item.agent === name && item.check === check);
                          return (
                            <td key={name}>
                              {row ? (
                                <button
                                  type="button"
                                  className="comparison-cell"
                                  onClick={() => openRow(row)}
                                  aria-label={`${agentName(name)}: ${checkTitle(check)}, ${row.verdict}. View details`}
                                >
                                  <span className={`verdict verdict-${verdictClass(row.verdict)}`}>{row.verdict}</span>
                                </button>
                              ) : <span className="no-match" aria-label="No matching result">—</span>}
                            </td>
                          );
                        })}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <div className="matrix-table" role="table" aria-label="Agent telemetry gap matrix">
                <div className="matrix-header" role="row">
                  <span role="columnheader">Agent</span>
                  <span role="columnheader">Gap check</span>
                  <span role="columnheader">Verdict</span>
                </div>
                <div role="rowgroup">
                  {filtered.map((row) => (
                    <button
                      className="matrix-row"
                      role="row"
                      type="button"
                      key={rowKey(row)}
                      onClick={() => openRow(row)}
                    >
                      <span role="cell" className="agent-cell">
                        <strong>{agentName(row.agent)}</strong>
                        <small>{row.agent_version || "unversioned"}</small>
                      </span>
                      <span role="cell" className="check-cell">{checkTitle(row.check)}</span>
                      <span role="cell"><span className={`verdict verdict-${verdictClass(row.verdict)}`}>{row.verdict}</span></span>
                    </button>
                  ))}
                </div>
              </div>
            )}
          </section>
        )}
      </main>

      {selected ? (
        <div className="drawer-backdrop" onMouseDown={(event) => {
          if (event.target === event.currentTarget) setSelected(null);
        }}>
          <aside ref={drawer} className="detail-drawer" aria-label="Row evidence" role="dialog" aria-modal="true">
            <button ref={closeButton} className="drawer-close" type="button" onClick={() => setSelected(null)} aria-label="Close row evidence">×</button>
            <p className="kicker">Evidence row</p>
            <h2>{checkTitle(selected.check)}</h2>
            <p className="drawer-agent">{agentName(selected.agent)} · {selected.agent_version || "unversioned"}</p>
            <span className={`verdict verdict-${verdictClass(selected.verdict)}`}>{selected.verdict}</span>
            <div className="detail-block">
              <p className="detail-label">What was observed</p>
              <p>{selected.reason || "No reason recorded."}</p>
            </div>
            {selectedGuide ? (
              <>
                <div className="detail-block">
                  <p className="detail-label">Why it matters</p>
                  <p>{selectedGuide.impact}</p>
                </div>
                <div className="detail-block">
                  <p className="detail-label">What to do</p>
                  <p>{selectedGuide.action}</p>
                </div>
              </>
            ) : null}
            {selected.capture ? (
              <div className="detail-block">
                <p className="detail-label">Capture</p>
                <div className="detail-links">
                  <a className="detail-link" href={`${import.meta.env.BASE_URL}${selected.capture}`} target="_blank" rel="noreferrer">Open raw evidence <span aria-hidden="true">↗</span></a>
                  {supportingEvidence ? (
                    <a className="detail-link" href={`${import.meta.env.BASE_URL}${supportingEvidence}`} target="_blank" rel="noreferrer">Open test observations <span aria-hidden="true">↗</span></a>
                  ) : null}
                </div>
              </div>
            ) : null}
            {selected.reproduce ? (
              <div className="detail-block">
                <p className="detail-label">Reproduce</p>
                <code className="command">{selected.reproduce}</code>
                <button type="button" className="clear-button copy-button" onClick={() => void copy(selected.reproduce ?? "", "Command copied.")}>Copy command</button>
              </div>
            ) : null}
            <div className="detail-block">
              <a className="detail-link" href={`#evidence=${rowKey(selected)}`} onClick={(event) => {
                event.preventDefault();
                const url = new URL(window.location.href);
                url.hash = `evidence=${rowKey(selected)}`;
                window.history.replaceState(null, "", url);
                void copy(url.toString(), "Link copied.");
              }}>Copy link to this result</a>
              <p className="copy-status" role="status">{copyStatus}</p>
            </div>
          </aside>
        </div>
      ) : null}
    </div>
  );
}

export default App;
