const verdicts = ["PASS", "FAIL", "NOT-EVALUATED", "EMITTER-OFF", "capture-failed"];
let allRows = [];

function escapeHtml(value) {
  const element = document.createElement("span");
  element.textContent = value == null ? "" : String(value);
  return element.innerHTML;
}

async function loadMatrix() {
  const response = await fetch("results.json");
  if (!response.ok) {
    throw new Error(`results.json returned ${response.status}`);
  }
  return response.json();
}

function renderSummary(rows) {
  const counts = Object.fromEntries(verdicts.map((verdict) => [verdict, 0]));
  for (const row of rows) {
    if (Object.hasOwn(counts, row.verdict)) counts[row.verdict]++;
  }

  document.getElementById("summary").innerHTML = verdicts.map((verdict) => `
    <article class="summary-card">
      <strong>${counts[verdict]}</strong>
      <span>${escapeHtml(verdict)}</span>
    </article>
  `).join("");

  const evaluated = counts.PASS + counts.FAIL;
  const unevaluated = counts["NOT-EVALUATED"];
  document.getElementById("coverage-note").textContent =
    `${evaluated} of ${rows.length} rows evaluated; ${unevaluated} remain NOT-EVALUATED because no dedicated capture exists yet.`;
}

function captureLink(row) {
  if (!row.capture) return `<span class="reason">No live capture</span>`;
  const capturePath = row.capture.replace(/^\.?\//, "");
  return `<a class="capture-link" href="../${escapeHtml(capturePath)}">Open capture</a>`;
}

function reproduceText(row) {
  if (!row.reproduce) return `<span class="reason">Dedicated live scenario pending</span>`;
  return `<code class="reproduce">${escapeHtml(row.reproduce)}</code>`;
}

function renderMatrix(rows) {
  const matrix = document.getElementById("matrix");
  const cards = document.getElementById("cards");

  matrix.innerHTML = rows.map((row) => {
    const reason = row.reason ? `<div class="reason">${escapeHtml(row.reason)}</div>` : "";
    return `
      <tr>
        <td>${escapeHtml(row.agent)}</td>
        <td>${escapeHtml(row.agent_version || "unversioned")}</td>
        <td><code>${escapeHtml(row.check)}</code>${reason}</td>
        <td><span class="verdict verdict-${escapeHtml(row.verdict)}">${escapeHtml(row.verdict)}</span></td>
        <td>${captureLink(row)}</td>
        <td>${reproduceText(row)}</td>
      </tr>
    `;
  }).join("");

  cards.innerHTML = rows.map((row) => `
    <article class="matrix-card">
      <div class="matrix-card-header">
        <strong>${escapeHtml(row.agent)} <span class="reason">${escapeHtml(row.agent_version || "unversioned")}</span></strong>
        <span class="verdict verdict-${escapeHtml(row.verdict)}">${escapeHtml(row.verdict)}</span>
      </div>
      <dl>
        <dt>Gap check</dt><dd><code>${escapeHtml(row.check)}</code></dd>
        <dt>Why this verdict</dt><dd class="reason">${escapeHtml(row.reason || "No reason recorded")}</dd>
        <dt>Evidence</dt><dd>${captureLink(row)}</dd>
        <dt>Reproduce</dt><dd>${reproduceText(row)}</dd>
      </dl>
    </article>
  `).join("");
}

function populateAgentFilter(rows) {
  const agentFilter = document.getElementById("agent-filter");
  const agents = [...new Set(rows.map((row) => row.agent))].sort();
  agentFilter.innerHTML = `<option value="all">All agents</option>` + agents
    .map((agent) => `<option value="${escapeHtml(agent)}">${escapeHtml(agent)}</option>`)
    .join("");
}

function applyFilters() {
  const agent = document.getElementById("agent-filter").value;
  const verdict = document.getElementById("verdict-filter").value;
  const filtered = allRows.filter((row) =>
    (agent === "all" || row.agent === agent) &&
    (verdict === "all" || row.verdict === verdict)
  );
  renderSummary(filtered);
  renderMatrix(filtered);
}

loadMatrix()
  .then((rows) => {
    allRows = rows;
    populateAgentFilter(rows);
    renderSummary(rows);
    renderMatrix(rows);

    document.getElementById("agent-filter").addEventListener("change", applyFilters);
    document.getElementById("verdict-filter").addEventListener("change", applyFilters);
    document.getElementById("clear-filters").addEventListener("click", () => {
      document.getElementById("agent-filter").value = "all";
      document.getElementById("verdict-filter").value = "all";
      applyFilters();
    });
  })
  .catch((error) => {
    document.getElementById("summary").innerHTML = `<p class="reason">Could not load matrix: ${escapeHtml(error.message)}</p>`;
  });
