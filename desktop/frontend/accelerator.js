export function setupAccelerator({state, api, stop}) {
  const $ = (id) => document.getElementById(id);
  const dialog = $("acceleratorDialog");
  const status = $("acceleratorState");
  const download = $("acceleratorDownload");
  const analyze = $("acceleratorAnalyze");
  const cancel = $("acceleratorCancel");
  const results = $("acceleratorResults");
  const close = $("acceleratorClose");
  let info = null;
  let busy = false;

  function controls() {
    download.hidden = !info?.supported || info.installed;
    download.disabled = busy;
    analyze.disabled = busy || !info?.installed || !state.project?.path;
    close.disabled = busy;
    cancel.hidden = !busy;
  }

  function updateStatus() {
    status.textContent = !info?.supported ? "Available on Windows x64."
      : info.installed ? `Accelerator ${info.version} installed. Analysis runs locally.`
      : `Optional download · ${Math.round(info.downloadBytes / 1e6)} MB · requires a DirectX 12 GPU.`;
  }

  async function run(text, action) {
    if (busy) return;
    busy = true;
    status.textContent = text;
    controls();
    try {
      await action();
    } catch (error) {
      status.textContent = String(error);
    } finally {
      busy = false;
      controls();
    }
  }

  function table(rows) {
    results.replaceChildren();
    if (!rows.length) {
      results.textContent = "This project has no displayed provisional placements.";
      return;
    }
    const element = document.createElement("table");
    const columnNames = ["Clip", "Reference", "Saved offset", "Best offset", "Saved score", "Rival offset", "Rival score"];
    const header = element.createTHead().insertRow();
    for (const name of columnNames) {
      const cell = document.createElement("th");
      cell.scope = "col";
      cell.textContent = name;
      header.append(cell);
    }
    const body = element.createTBody();
    const value = (n, precision) => n == null ? "—" : n.toFixed(precision);
    for (const row of rows) {
      const line = body.insertRow();
      for (const text of [row.query, row.reference, value(row.savedOffset, 3),
        value(row.bestOffset, 0), value(row.savedScore, 3), value(row.rivalOffset, 0), value(row.rivalScore, 3)]) {
        line.insertCell().textContent = text;
      }
    }
    results.append(element);
  }

  $("openAccelerator").onclick = () => {
    results.replaceChildren();
    dialog.showModal();
    run("Checking accelerator installation…", async () => {
      info = await api().AcceleratorStatus();
      updateStatus();
    });
  };
  download.onclick = () => run("Downloading and verifying the accelerator…", async () => {
    info = await api().InstallAccelerator();
    updateStatus();
  });
  analyze.onclick = () => run("Comparing saved offsets with competing audio…", async () => {
    stop();
    const rows = await api().AnalyzeAcceleratorReview();
    table(rows);
    status.textContent = `${rows.length} placements analyzed. Offsets are in seconds.`;
  });
  close.onclick = () => dialog.close();
  cancel.onclick = () => api().CancelSync();
  dialog.addEventListener("cancel", (event) => { if (busy) event.preventDefault(); });
  controls();
}
