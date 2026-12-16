import assert from "node:assert/strict";
import { test } from "node:test";
import { setImmediate } from "node:timers/promises";
import { setupMediaTools } from "./media-setup.js";

function fixture(value, attempted = false) {
  const elements = new Map(), storage = new Map();
  globalThis.document = {
    getElementById(id) {
      if (!elements.has(id)) elements.set(id, {
        open: false, hidden: false, value: 0,
        showModal() { this.open = true; },
        close() { this.open = false; },
        addEventListener() {},
        removeAttribute(name) { delete this[name]; },
      });
      return elements.get(id);
    },
  };
  Object.defineProperty(globalThis, "localStorage", {
    configurable: true,
    value: {
      getItem: (key) => storage.get(key) || (attempted ? "1" : null),
      setItem: (key, next) => storage.set(key, next),
    },
  });
  let installs = 0, refreshed = 0;
  const app = setupMediaTools({
    api: () => ({
      MediaToolsSetupStatus: async () => ({...value}),
      InstallMediaTools: async () => { installs++; },
    }),
    onInstalled: () => { refreshed++; },
  });
  return {app, elements, installs: () => installs, refreshed: () => refreshed};
}

test("first launch keeps setup closed when both tools are ready", async () => {
  const state = fixture({ready: true, supported: true, ffmpeg: "ffmpeg.exe", ffprobe: "ffprobe.exe"});
  await state.app.startup();
  assert.equal(state.installs(), 0);
  assert.equal(state.elements.get("mediaSetupDialog").open, false);
  assert.equal(state.elements.get("openMediaSetup").hidden, true);
});

test("first missing-tool launch starts setup and shows live progress", async () => {
  const value = {ready: false, supported: true};
  const state = fixture(value);
  await state.app.startup();
  await setImmediate();
  assert.equal(state.installs(), 1);
  assert.equal(state.elements.get("mediaSetupDialog").open, true);
  // Exercise the same refresh used by the progress timer.
  value.running = true;
  value.progress = {file: "ffmpeg.zip", bytes: 2048, total: 4096, rate: 1024, eta: 2, connections: 4};
  await state.elements.get("refreshMediaTools").onclick();
  assert.equal(state.elements.get("mediaTransferProgress").value, 2048);
  assert.equal(state.elements.get("mediaTransferRate").textContent, "1 KiB/s");
  assert.equal(state.elements.get("mediaTransferETA").textContent, "2s");
  assert.equal(state.elements.get("mediaTransferConnections").textContent, 4);
  assert.equal(state.elements.get("cancelMediaTools").hidden, false);
  value.ready = true;
  value.running = false;
  await state.elements.get("refreshMediaTools").onclick();
  assert.equal(state.refreshed(), 1);
  assert.equal(state.elements.get("closeMediaSetup").textContent, "Done");
});

test("later launch offers retry instead of restarting a cancelled download", async () => {
  const state = fixture({ready: false, supported: true}, true);
  await state.app.startup();
  assert.equal(state.installs(), 0);
  assert.equal(state.elements.get("mediaSetupDialog").open, true);
  assert.equal(state.elements.get("installMediaTools").hidden, false);
});
