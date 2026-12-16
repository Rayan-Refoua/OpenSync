function size(bytes) {
  if (bytes >= 1048576) return `${(bytes / 1048576).toFixed(1)} MiB`;
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(0)} KiB`;
  return `${bytes || 0} B`;
}

function remaining(seconds) {
  if (!seconds) return "—";
  if (seconds < 60) return `${seconds}s`;
  return `${Math.floor(seconds / 60)}m ${seconds % 60}s`;
}

export function setupMediaTools({api, onInstalled}) {
  const $ = (id) => document.getElementById(id);
  const dialog = $("mediaSetupDialog"), reopen = $("openMediaSetup");
  const install = $("installMediaTools"), cancel = $("cancelMediaTools");
  const close = $("closeMediaSetup"), refreshButton = $("refreshMediaTools");
  const bar = $("mediaTransferProgress"), status = $("mediaSetupStage");
  const firstAttempt = "opensync.media-tools-setup-attempted";
  let value, started = false, busy = false, timer;

  function show() {
    if (!dialog.open) dialog.showModal();
  }
  function draw() {
    const active = busy || !!value?.running;
    reopen.hidden = !value || value.ready;
    install.hidden = !value?.supported || value.ready || active;
    install.textContent = value?.error ? "Retry download" : "Download and install";
    cancel.hidden = !value?.running;
    cancel.disabled = busy;
    refreshButton.hidden = active || value?.ready;
    close.disabled = active;
    close.textContent = value?.ready ? "Done" : "Continue without media tools";
    $("mediaFFmpegPath").textContent = value?.ffmpeg || "Missing";
    $("mediaFFprobePath").textContent = value?.ffprobe || "Missing";
    $("mediaSetupError").textContent = value?.error || "";
    $("mediaSetupDescription").textContent = value?.ready
      ? "The workstation and CLI can now use FFmpeg and FFprobe."
      : value?.supported
        ? "OpenSync uses aria2c to download FFmpeg and FFprobe for this Windows account. The downloads total about 116 MiB."
        : "Install FFmpeg and FFprobe and make both available on PATH, then check again.";
    const p = value?.progress;
    status.textContent = value?.ready ? "Media tools ready"
      : p?.stage || "FFmpeg and FFprobe are required for media processing";
    if (p?.total) {
      bar.max = p.total;
      bar.value = p.bytes;
    } else if (active) {
      bar.removeAttribute("value");
    } else {
      bar.max = 1;
      bar.value = Number(!!value?.ready);
    }
    $("mediaTransferFile").textContent = p?.file || "—";
    $("mediaTransferBytes").textContent = p?.total ? `${size(p.bytes)} / ${size(p.total)}` : "—";
    $("mediaTransferRate").textContent = p?.rate ? `${size(p.rate)}/s` : "—";
    $("mediaTransferETA").textContent = remaining(p?.eta);
    $("mediaTransferConnections").textContent = p?.connections || "—";
  }
  async function refresh() {
    clearTimeout(timer);
    try {
      const previous = value;
      value = await api().MediaToolsSetupStatus();
      if (value.ready && previous && !previous.ready && !value.running) onInstalled();
    } catch (error) {
      value = {...value, running: false, error: String(error.message || error)};
    }
    draw();
    if (value.running) timer = setTimeout(refresh, 300);
  }
  async function begin() {
    busy = true;
    draw();
    localStorage.setItem(firstAttempt, "1");
    try {
      await api().InstallMediaTools();
    } catch (error) {
      value = {...value, running: false, error: String(error.message || error)};
      busy = false;
      draw();
      return;
    }
    busy = false;
    await refresh();
  }
  reopen.onclick = async () => { show(); await refresh(); };
  install.onclick = begin;
  cancel.onclick = async () => {
    cancel.disabled = true;
    try {
      await api().CancelMediaToolsSetup();
    } catch (error) {
      $("mediaSetupError").textContent = String(error.message || error);
    }
  };
  refreshButton.onclick = refresh;
  close.onclick = () => { if (!busy && !value?.running) dialog.close(); };
  dialog.addEventListener("cancel", (event) => {
    if (busy || value?.running) event.preventDefault();
  });
  return {
    async startup() {
      if (started || !api()?.MediaToolsSetupStatus) return;
      started = true;
      await refresh();
      if (value.ready) return;
      show();
      if (value.supported && !value.running && !localStorage.getItem(firstAttempt)) void begin();
    },
  };
}
