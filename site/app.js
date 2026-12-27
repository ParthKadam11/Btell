const verdicts = ["PASS", "FAIL", "NOT-EVALUATED", "EMITTER-OFF", "capture-failed"];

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
}

function renderMatrix(rows) {
  const matrix = document.getElementById("matrix");
  matrix.innerHTML = rows.map((row) => {
    const capture = row.capture
      ? `<a class="capture-link" href="../${escapeHtml(row.capture)}">Raw capture</a>`
      : `<span class="reason">No capture</span>`;
    const reason = row.reason ? `<div class="reason">${escapeHtml(row.reason)}</div>` : "";

    const reproduce = row.reproduce
      ? `<code>${escapeHtml(row.reproduce)}</code>`
      : `<span class="reason">Pending live capture</span>`;

    return `
      <tr>
        <td>${escapeHtml(row.agent)}</td>
        <td>${escapeHtml(row.agent_version || "unversioned")}</td>
        <td><code>${escapeHtml(row.check)}</code>${reason}</td>
        <td><span class="verdict verdict-${escapeHtml(row.verdict)}">${escapeHtml(row.verdict)}</span></td>
        <td>${capture}</td>
        <td>${reproduce}</td>
      </tr>
    `;
  }).join("");
}

loadMatrix()
  .then((rows) => {
    renderSummary(rows);
    renderMatrix(rows);
  })
  .catch((error) => {
    document.getElementById("summary").innerHTML = `<p class="reason">Could not load matrix: ${escapeHtml(error.message)}</p>`;
  });
