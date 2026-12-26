import { descriptions } from "./settings-help.js";
import { syncSetupAnswers } from "./sync-setup.js";

const $ = id => document.getElementById(id);
function element(tag, text) {
  const node = document.createElement(tag);
  node.textContent = text;
  return node;
}
function button(text, action) {
  const node = element("button", text);
  node.type = "button";
  node.onclick = action;
  return node;
}
const choices = {
  structure: {
    chronological: ["Continuous event", "Use recording order for concerts, meetings or a continuous shoot."],
    clips: ["Separate takes", "Allow repeated performances and overlapping takes, regardless of recording date."],
  },
  confidence: {
    strict: ["Strict", "Reduce weak leads when repeated sounds create convincing false matches. Faint clips may stay unresolved."],
    balanced: ["Balanced", "Use standard acoustic checks. Start here for most shoots."],
    loose: ["Loose", "Investigate faint audio from distant microphones. Expect more candidates to inspect."],
    custom: ["Keep my values", "Retain the six verification values currently saved in Engine settings."],
  },
  effort: {
    off: ["Off", "Skip distributed recovery. Weak overlaps may be missed."],
    quick: ["Quick", "Limit follow-up searches when most recordings have clear audio."],
    balanced: ["Standard", "Use normal recovery coverage for unresolved clips."],
    deep: ["Deep", "Try more combinations for difficult material. Allow more processing time."],
    forensic: ["Forensic", "Search all eligible distributed pairs. Reserve this for difficult projects."],
  },
  timestamps: {
    estimate: ["Allow estimates", "Use calibrated dates to fill gaps. Inspect magenta clips before delivery."],
    audio: ["Audio only", "Avoid date-based placements when files were copied or clocks changed."],
  },
  review: {
    automatic: ["Automatic", "Continue without pausing for recorder grouping."],
    ambiguous: ["If ambiguous", "Check grouping when the engine finds conflicting source clues."],
    always: ["Always pause", "Inspect and adjust recorder groups before matching starts."],
  },
};
export function buildGuide() {
  const form = $("syncSetupForm");
  const groups = [];
  function bind(select, target, options) {
    const buttons = [];
    for (const [value,[title,detail]] of Object.entries(options)) {
      const item = button(title, () => {
        select.value = value;
        select.dispatchEvent(new Event("change", { bubbles:true }));
      });
      item.title = detail;
      if (select.name === "preset") item.append(element("small",detail));
      target.append(item);
      buttons.push([value,item]);
    }
    const note = element("small","");
    if (select.name !== "preset") target.after(note);
    groups.push(() => {
      for (const [value,item] of buttons)
        item.setAttribute("aria-pressed", String(value === select.value && !(select.name === "preset" && form.dataset.edited)));
      note.textContent = options[select.value]?.[1] || "";
    });
  }
  form.elements.preset.closest("label").hidden = true;
  bind(form.elements.preset,$("presetStrip"),{
    "":["Current settings","Restore saved matching choices"],
    event:["Continuous event","Dates allowed · balanced"],
    takes:["Repeated takes","Audio only · strict"],
    multicam:["Mixed cameras","Inspect groups · deep"],
    rush:["Fast assembly","Quick · audio only"],
    difficult:["Distant microphones","Loose screening · deep search"],
  });
  for (const select of $("questions").querySelectorAll("select")) {
    const label = select.parentElement;
    const field = document.createElement("div");
    if (label.id) field.id = label.id;
    label.replaceWith(field);
    label.removeAttribute("id");
    const strip = document.createElement("div");
    strip.className = "choiceStrip";
    strip.setAttribute("role","group");
    strip.setAttribute("aria-label",label.firstChild.textContent.trim());
    field.append(label,strip);
    select.hidden = true;
    bind(select,strip,choices[select.name]);
  }
  return () => groups.forEach(update => update());
}

export function projectWorkflow(h) {
  const tabs = [...document.querySelectorAll(".workflow [data-step]")];
  let step = "load", running = false, projectPath, count = -1, paths = [], epoch = 0;
  function show(next) {
    step = next;
    for (const tab of tabs) {
      if (tab.dataset.step === step) tab.setAttribute("aria-current","step");
      else tab.removeAttribute("aria-current");
    }
    for (const panel of document.querySelectorAll("[data-panel]"))
      panel.hidden = panel.dataset.panel !== step;
    const sources = (step === "load" || (!projectPath && step === "sync")) && !running;
    if (sources && $("sourceBoard").hidden) {
      h.stop();
      refresh();
    }
    $("sourceBoard").hidden = !sources;
    $("liveSwitch").hidden = running || !["load","sync"].includes(step);
    $("runActions").hidden = !running && !["sync","load"].includes(step);
    $("sync").hidden = running;
    $("cancel").hidden = !running;
    $("projectIdentity").hidden = !projectPath;
    $("counts").title = $("counts").textContent;
  }
  $("sourceBoard").addEventListener("keydown", e => {
    if (e.target.closest("button") && ["Enter"," "].includes(e.key)) e.stopPropagation();
  });
  for (const tab of tabs) tab.onclick = () => {
    show(tab.dataset.step);
    if (step === "sync" && !projectPath && !running) $("syncSetup").click();
  };
  for (const b of document.querySelectorAll("[data-trigger]"))
    b.onclick = () => $(b.dataset.trigger).click();
  function render() {
    const query = $("filterInputs").value.trim().toLowerCase();
    const list = $("inputList");
    const filtered = paths.filter(path => path.toLowerCase().includes(query));
    $("sourceHeading").textContent = paths.length ? "Selected files and folders" : "Build your recording set";
    $("noSources").hidden = paths.length > 0;
    list.hidden = $("filterInputs").hidden = !paths.length;
    $("sourceHint").textContent = paths.length
      ? filtered.length + " of " + paths.length + " paths · Folders expand at sync. Removing a path only changes the next run."
      : "Add original files or folders. OpenSync scans subfolders when synchronization starts.";
    list.replaceChildren();
    if (!filtered.length) list.append(element("p","No matching paths."));
    for (const path of filtered) {
      const row = element("div","");
      const split = Math.max(path.lastIndexOf("/"),path.lastIndexOf("\\"));
      const remove = button("×", () => h.action(async () => {
        await h.api().RemoveInput(path);
        refresh();
      }));
      remove.title = "Remove " + path + " from next sync";
      remove.setAttribute("aria-label",remove.title);
      row.title = path;
      row.append(element("strong",path.slice(split+1)),element("span",path.slice(0,split+1)),remove);
      list.append(row);
    }
  }
  function refresh() {
    const request = ++epoch;
    if (!h.api()?.SelectedInputs) return;
    h.action(async () => {
      const selected = await h.api().SelectedInputs();
      if (request !== epoch) return;
      paths = selected || [];
      if (!paths.length) $("filterInputs").value = "";
      render();
    });
  }
  $("filterInputs").oninput = render;
  function plan(config) {
    const a = syncSetupAnswers(config);
    const text = key => choices[key][a[key]]?.[0] || a[key];
    $("planTitle").textContent = text("structure");
    $("planHint").textContent = choices.structure[a.structure][1];
    $("syncRecipe").textContent = text("confidence")+" · "+text("effort")+" recovery";
    const policy = $("settingsForm").elements.unmatchedPolicy;
    const unmatched = [...policy.options].find(o => o.value === (config.unmatchedPolicy || "append"));
    $("deliveryPolicy").textContent = "Unmatched · " + unmatched?.textContent + (config.includeProvisional ? "  /  Includes provisional" : "  /  Excludes provisional");
    $("deliveryPolicy").title = $("deliveryPolicy").textContent;
    const facts = $("planFacts");
    facts.replaceChildren();
    const summary = {
      Matching:text("confidence"),Recovery:text("effort"),
      "Source review":text("review"),
      Placement:a.structure === "chronological" ? text("timestamps") : "Audio only",
      Reference:config.referenceSource?.split(/[\\/]/).pop() || "Automatic",
      "Drift correction":config.useOriginalAudio ? "Off" : "On if needed",
    };
    for (const [k,v] of Object.entries(summary)) {
      const dd = element("dd",v);
      dd.title = k === "Reference" && config.referenceSource || v;
      facts.append(element("dt",k),dd);
    }
  }
  function status(s) {
    const project = h.state.project;
    const changed = projectPath !== project?.path;
    projectPath = project?.path;
    const transition = running !== !!s.running;
    running = !!s.running;
    for (const tab of tabs) tab.disabled = tab.dataset.step === "load" ? running :
      tab.dataset.step !== "sync" && !projectPath;
    $("inputCount").textContent = s.inputs || 0;
    $("reviewCount").textContent = project?.manualCandidates?.length || 0;
    $("reviewCount").title = "Candidate placements available for inspection";
    $("applyRun").disabled = !!$("sync").disabled || running;
    $("clear").disabled = !s.inputs || running;
    $("syncRecipe").hidden = running;
    $("liveBadge").hidden = !(running && project?.live);
    if (!$("liveBadge").hidden) {
      const matched = project.clips.filter(c => c.state === "provisional" || c.status === "unresolved_disconnected_group").length;
      $("liveBadge").textContent = "LIVE DRAFT  ·  " + matched + "/" + project.clips.length + " linked";
      $("liveBadge").title = "Includes local groups. Positions may change until final verification.";
    }
    const exporting = s.stage?.startsWith("Exporting ");
    if (changed || transition || count < 0) {
      if (running) show(exporting ? "export" : s.stage === "Re-evaluating saved evidence" ? "history" : "sync");
      else if (projectPath) show(!changed && ["export","history"].includes(step) ? step : "review");
      else show(s.outcome === "failed" ? "sync" : "load");
    } else if (count !== s.inputs && !$("sourceBoard").hidden) refresh();
    if (running && (exporting || step === "history")) $("runActions").hidden = true;
    if (s.outcome === "failed" && step === "sync") $("sourceBoard").hidden = true;
    count = s.inputs;
  }
  return {status, plan};
}

const categories = {
  sync: {
    "Recorder grouping": "livePreview sourceReview fileTimePlacement searchShortcuts",
    "Search depth": "recovery longReferenceHours recoveryReferenceHours",
    "Verification": "minWave minFlux controlRatio controlMargin ambiguityRatio eventToleranceMS",
    "Timing models": "timingProfiles lateRefinement globalTiming",
    "CPU, RAM & disk": "workers memoryMiB readMode readers",
  },
  export: {
    "Timeline layout": "trackLayout reverseTrackOrder projectSummaryMarker maxResidualMS",
    "Uncertain clips": "includeProvisional unmatchedPolicy",
    "Audio drift": "correctDrift audioEarlyMS audioLateMS",
  },
  workstation: {
    "Playback & monitor": "maxVideoFeeds monitorPosition monitorRows monitorColumns autoAudioFallback",
    "Background jobs": "background decodeWorkers thumbnailWorkers",
    "Keyboard": "key",
    "Maintenance": "resetWorkstation restartDebugUI",
  },
};

export function organizeSettings(scope) {
  const panel = $("settingRows"), search = $("settingsSearch"), modified = $("modifiedOnly");
  const groups = categories[scope];
  let category = Object.keys(groups)[0], changes = false;
  const rows = [...panel.querySelectorAll('[data-settings="'+scope+'"] .settingWithHelp, [data-settings="'+scope+'"] > button')];
  search.value = "";
  for (const row of rows) {
    const field = row.querySelector("select,input") || row;
    const key = field.dataset.action ? "key" : field.name || field.id;
    row.dataset.group = Object.keys(groups).find(name => groups[name].split(" ").includes(key)) || category;
    const label = row.querySelector("label");
    if (label && descriptions[key] && !label.querySelector("small")) {
      const note = element("small",descriptions[key][0]);
      label.append(note);
    }
  }
  function filter() {
    const query = search.value.trim().toLowerCase();
    let shown = 0;
    for (const row of rows) {
      row.hidden = (query ? !(row.dataset.group+" "+row.textContent).toLowerCase().includes(query)
        : !changes && row.dataset.group !== category) || (changes && !row.classList.contains("changedSetting"));
      if (!row.hidden) shown++;
    }
    for (const tab of $("categories").children)
      tab.setAttribute("aria-pressed", String(!query && !changes && tab.textContent === category));
    $("noSettings").hidden = !!shown;
    const keyboard = !!panel.querySelector('#shortcutSettings .settingWithHelp:not([hidden])') && scope === "workstation";
    $("resetShortcuts").hidden = panel.querySelector("h3").hidden = !keyboard;
    panel.querySelector("p.muted").hidden = scope !== "workstation" || category !== "Background jobs" || !!query || changes;
    for (const fieldset of panel.querySelectorAll("fieldset"))
      fieldset.hidden = !fieldset.querySelector(".settingWithHelp:not([hidden])");
    modified.setAttribute("aria-pressed",String(changes));
    modified.textContent = "Modified only · "+rows.filter(r => r.classList.contains("changedSetting")).length;
    const f = $("settingsForm").elements;
    f.audioEarlyMS.disabled = f.audioLateMS.disabled = !f.correctDrift.checked;
  }
  function choose(name) {
    category = name;
    changes = false;
    search.value = "";
    filter();
    panel.scrollTop = 0;
  }
  $("categories").replaceChildren(...Object.keys(groups).map(name => button(name,()=>choose(name))));
  search.oninput = () => { filter(); panel.scrollTop = 0; };
  modified.onclick = () => { changes = !changes; filter(); };
  panel.oninput = filter;
  panel.onclick = e => { if (e.target.closest(".resetSetting")) filter(); };
  panel.scrollTop = 0;
  // Reveal invalid controls even after a category change or search.
  for (const row of rows) {
    const field = row.querySelector("select,input");
    if (field) field.oninvalid = () => choose(row.dataset.group);
  }
  filter();
}
