import { auditionLevels, reasonFor, timelinePosition, reviewEffect, matchingPairs, nextPending, auditFacts } from "./match-queue.js";
import { addReviewActionHelp } from "./review-action-help.js";

const timingChecks = {
  timing_tolerance: (value, limit) => `The timing model passed with a ${value} ms allowance. Standalone verification requires ${limit} ms.`,
  selection_windows: (value, limit) => `Model selection had ${value} supporting window(s). Standalone verification requires ${limit}.`,
  precise_training_windows: (value, limit) => `Model fitting had ${value} precise window(s). Standalone verification requires ${limit} for this overlap.`,
};
const tuningLabels = {
  minWave: "Minimum waveform correlation",
  minFlux: "Minimum spectral flux correlation",
  controlRatio: "Minimum ratio over wrong-offset controls",
  controlMargin: "Minimum correlation lead over controls",
};
const otherReviewReasons = {
  event_supported_timing_unresolved: "Audio supported the event, but the timing model did not pass all independent checks.",
  competing_event_reference_coverage: "More than one event location had acoustic support. The reference coverage did not distinguish them.",
  retry_acoustic_candidate: "Retry found an acoustic candidate that needs human review before it can be used as a placement.",
  retry_timing_review_required: "Retry refined this timing lead and kept it for human review.",
  chronology_waveform_candidate: "Chronology supplied this location. Compare both recordings to confirm that the audio supports it.",
};

export function describeTimingReview(candidate) {
  if (candidate.status !== "corroboration_required" && !Object.hasOwn(otherReviewReasons, candidate.status)) return null;
  const reasons = (candidate.timingChecks || []).flatMap(({code, measured, threshold}) =>
    Object.hasOwn(timingChecks, code) ? [timingChecks[code](measured, threshold)] : []);
  const summary = reasons[0] || otherReviewReasons[candidate.status];
  if (!reasons.length) reasons.push(summary ||
    "The engine found a plausible timing model and asked for independent corroboration. This project did not save the specific gate.");
  const audit = candidate.timingAudit;
  if (audit) {
    const residual = Number.isFinite(audit.maximum_residual_seconds)
      ? `, maximum residual ${(audit.maximum_residual_seconds * 1000).toFixed(1)} ms` : "";
    reasons.push(`Independent audit ${audit.passes ? "passed" : "did not pass"} with ${audit.supported_windows} supporting window(s)${residual}.`);
  }
  const tuning = (candidate.timingTuning || []).flatMap(({code, measured, threshold}) =>
    Object.hasOwn(tuningLabels, code) ? [
      `${tuningLabels[code]} — a window scored ${measured.toFixed(4)}. This run required ${threshold.toFixed(4)}.`,
    ] : []);
  const advice = tuning.length
    ? "For future runs, find the listed setting under Synchronize → Engine settings → Verification. Lowering it can admit that window and can also admit false matches. The timing checks above still apply."
    : summary ? "The saved evidence does not identify an adjustable threshold that would help this pair."
      : "Run synchronization again with this version to capture the gate details and any relevant tuning evidence.";
  return {summary, lines: [...reasons, ...tuning], advice};
}

// Audition a bounded overlap, independently of the main timeline transport.
export function setupMatchReview(h) {
  const $ = (id) => document.getElementById(id);
  const dialog = $("matchReviewDialog"), list = $("matchCandidates");
  const position = $("matchPosition"), windowLength = $("matchDuration"), status = $("matchReviewStatus");
  const canvas = $("matchWaveforms"), plot = canvas.getContext("2d");
  const plotFrame = $("matchPlot");
  const videos = [$("matchVideoA"), $("matchVideoB")];
  const videoStates = [$("matchVideoStateA"), $("matchVideoStateB")];
  const previews = [null, null];
  let candidates = [], active, request, context, voices = [], audio, start, end;
  let listening = 0, lastSolo = 0, frame = 0, playing = false, saving = false;
  let draft = null, batchPreview = [];
  let visible = [], filter = "all", loop = false, fitWaves = false, cursor = 0;
  let sectionStart = 0, sectionDuration = 0, levelMatch = false, levels = [1,1];
  let lastBuffers = [];
  function volume(i) {
    return (levelMatch ? levels[i] : 1) * (listening===2 ? .5 : +(listening===i));
  }
  const search = $("mrSearch");
  const node = (tag,text) => {
    const el = document.createElement(tag);
    el.textContent = text;
    return el;
  };
  function tools(batch) {
    $("matchBatch").hidden = !batch;
    $("mrEvidence").hidden = batch;
    $("mrEvidenceTab").setAttribute("aria-pressed", String(!batch));
    $("mrBatchTab").setAttribute("aria-pressed", String(batch));
  }
  $("mrEvidenceTab").onclick = () => tools(false);
  $("mrBatchTab").onclick = () => tools(true);

  const sectionsByCandidate = new Map();
  const decisionFor = (id) => draft ? draft.decisions?.[id] : h.state.project?.graph?.manual_candidate_decisions?.[id];
  const waveformFor = (id) => draft ? draft.waveforms?.[id] : h.state.project?.graph?.automatic_waveform_matches?.[id];
  const pendingEdits = () => draft?.pending || 0;
  function notice(text) {
    $("mrNotice").textContent = text;
    $("mrNotice").hidden = !text;
  }
  const reviewedLabels = {accepted: "Accepted placement", confirmed: "Manually confirmed", rejected: "Rejected"};
  windowLength.value = localStorage.getItem("matchReviewWindow") || "4";
  if (!windowLength.value) windowLength.value = "4";
  const length = () => Number(windowLength.value);
  const sectionKey = () => `${active.id}/${length()}`;

  function updateShuffle() {
    const remaining = sectionsByCandidate.get(sectionKey()).remaining.length;
    const shuffle = $("matchShuffle");
    shuffle.disabled = remaining === 0;
    shuffle.firstChild.textContent = remaining ? `Shuffle · ${remaining} ` : "Visited all ";
  }

  function setSections() {
    const key = sectionKey();
    position.min = start;
    position.max = Math.max(start, end - length());
    if (!sectionsByCandidate.has(key)) {
      const remaining = [];
      for (let at = start + length(); at < end; at += length()) {
        const section = Math.min(at, Number(position.max));
        if (section > start + 1e-6 && section - (remaining.at(-1) ?? start) > 1e-6) remaining.push(section);
      }
      for (let i = remaining.length - 1; i > 0; i--) {
        const j = Math.floor(Math.random() * (i + 1));
        [remaining[i], remaining[j]] = [remaining[j], remaining[i]];
      }
      sectionsByCandidate.set(key, {at: start, remaining});
    }
    position.value = sectionsByCandidate.get(key).at;
    position.disabled = Number(position.max) <= start;
    $("mrFrom").textContent = start.toFixed(2) + "s";
    $("mrTo").textContent = end.toFixed(2) + "s";
    updateShuffle();
  }

  function audioMode(mode) {
    listening = mode;
    $("mrSoloA").setAttribute("aria-pressed",String(mode !== 1));
    $("mrSoloB").setAttribute("aria-pressed",String(mode !== 0));
    if (mode !== 2) lastSolo = mode;
    $("matchAB").firstChild.textContent = mode === 2 ? "Solo A/B " : `Audio ${mode ? "B" : "A"} `;
    $("matchBoth").setAttribute("aria-pressed", String(mode === 2));
    voices.forEach(({gain}, i) => gain.gain.setTargetAtTime(volume(i), context.currentTime, .008));
  }

  function showCursor(seconds) {
    cursor = Math.max(0,Math.min(seconds,sectionDuration));
    plotFrame.style.setProperty("--match-playhead", sectionDuration ? 100*cursor/sectionDuration+"%" : "-1%");
    if (!active) return;
    $("mrClockA").textContent = (sectionStart + active.shift + cursor).toFixed(3)+" s";
    $("mrClockB").textContent = (sectionStart + cursor).toFixed(3)+" s";
  }
  function cue(seconds) {
    showCursor(seconds);
    videos.forEach((v,i) => {
      if (previews[i] && v.readyState >= 1) v.currentTime = previews[i].start + cursor;
    });
  }
  function stop() {
    playing = false; $("matchPlay").dataset.playing = "false";
    cancelAnimationFrame(frame);
    for (const {voice} of voices) {
      try { voice.stop(); } catch {}
    }
    for (const video of videos) video.pause();
    voices = [];
    $("matchPlay").firstChild.textContent = "Play ";
    cue(0);
  }
  function clearVideo(i) {
    const video = videos[i];
    video.onloadedmetadata = video.onloadeddata = video.onerror = null;
    video.removeAttribute("src");
    video.load();
    if (previews[i]) URL.revokeObjectURL(previews[i].url);
    previews[i] = null;
  }
  async function loadVideo(job, lane, clip, at, generation, duration) {
    clearVideo(lane);
    const video = videos[lane], label = videoStates[lane];
    const c = h.state.project.clips[clip];
    label.textContent = c.missing ? "Source offline" : c.video ? "Preparing picture…" : "Audio only";
    if (!c.video || c.missing) return;
    try {
      const query = new URLSearchParams({g: generation, clip, start: at, reviewDuration: duration});
      const response = await fetch(`/media/segment?${query}`, {signal: job.signal});
      if (!response.ok) throw Error(await response.text());
      const origin = Number(response.headers.get("X-OpenSync-Segment-Origin"));
      const blob = await response.blob();
      if (job.signal.aborted) return;
      const url = URL.createObjectURL(blob);
      previews[lane] = { url, start: Math.max(0, at - origin) };
      video.onloadedmetadata = () => { if (previews[lane]?.url === url) video.currentTime = previews[lane].start + cursor; };
      video.onloadeddata = () => { label.textContent = ""; };
      video.onerror = () => { label.textContent = "Picture unavailable · audio still works"; };
      video.src = url;
    } catch (error) {
      if (!job.signal.aborted) label.textContent = "Picture unavailable · audio still works";
    }
  }
  function available() {
    const project = h.state.project;
    const queue = draft ? draft.candidates : project?.manualCandidates;
    return (queue || []).filter((c) => !c.auditOnly && !decisionFor(c.id));
  }
  function draw() {
    const scale = Math.min(2,window.devicePixelRatio || 1);
    const width = canvas.width = Math.max(2,Math.round(plotFrame.clientWidth*scale));
    const height = canvas.height = Math.max(2,Math.round(plotFrame.clientHeight*scale));
    plot.fillStyle = "#141a20";
    plot.fillRect(0, 0, width, height);
    plot.fillStyle = "#26333e";
    for (let i=1;i<10;i++) plot.fillRect(Math.floor(i*width/10),0,1,height);
    plot.fillRect(0,height/2,width,1);
    for (let lane = 0; lane < 2; lane++) {
      const middle = height * (lane ? .75 : .25);
      plot.strokeStyle = lane ? "#d9a570" : "#7bc8d8";
      plot.beginPath();
      const pcm = audio?.[lane]?.getChannelData(0);
      const right = audio?.[lane]?.getChannelData(1);
      let gain = 1;
      if (fitWaves && pcm) {
        let peak = 0;
        for (let i=0;i<pcm.length;i++) peak=Math.max(peak,Math.abs(pcm[i]),Math.abs(right[i]));
        gain = 1/Math.max(.001,peak);
      }
      for (let x = 0; x < width; x++) {
        let lo = 0, hi = 0;
        if (pcm) {
          for (let i = Math.floor(x * pcm.length / width); i < Math.min(pcm.length,Math.ceil((x+1)*pcm.length/width)); i++) {
            lo = Math.min(lo, pcm[i],right[i]);
            hi = Math.max(hi, pcm[i],right[i]);
          }
        }
        plot.moveTo(x, middle - hi * gain * height * .21);
        plot.lineTo(x, middle - lo * gain * height * .21 + 1);
      }
      plot.stroke();
    }
  }
  new ResizeObserver(() => { if (dialog.open) draw(); }).observe(plotFrame);
  async function load() {
    stop();
    request?.abort();
    const job = new AbortController();
    request = job;
    audio = null;
    videos.forEach((_, i) => { clearVideo(i); videoStates[i].textContent = "Waiting for audio…"; });
    $("matchPlay").disabled = true;
    draw();
    if (!active) return;
    const at = Number(position.value), duration = Math.min(length(), end - at);
    sectionStart = at;
    sectionDuration = duration;
    showCursor(0);
    $("matchWindow").textContent = at.toFixed(3)+" – "+(at+duration).toFixed(3)+" s";
    $("matchWindow").title = "Candidate source time in the audition window";
    status.textContent = "Reading audio…";
    try {
      context ??= new AudioContext({ sampleRate: 48000 });
      const generation = h.state.generation;
      const options = [[active.reference, Math.max(0, at + active.shift)], [active.query, at]];
      const result = await Promise.all(options.map(async ([clip, start]) => {
        const query = new URLSearchParams({g: generation, clip, start, duration});
        const existing = lastBuffers.find(item => item.key === query.toString());
        if (existing) return existing;
        const response = await fetch(`/media/review-audio?${query}`, {signal: job.signal});
        if (!response.ok) throw Error(await response.text());
        const pcm = new Float32Array(await response.arrayBuffer());
        const buffer = context.createBuffer(2, pcm.length / 2, 48000);
        for (let channel = 0; channel < 2; channel++) {
          const output = buffer.getChannelData(channel);
          for (let i = 0; i < output.length; i++) output[i] = pcm[i * 2 + channel];
        }
        return {key:query.toString(),buffer};
      }));
      if (request !== job || job.signal.aborted) return;
      lastBuffers = result;
      audio = result.map(item=>item.buffer);
      levels = auditionLevels(audio);
      $("mrLevels").title = "Reduce the louder side for this audition only. " + levels.map((g,i)=>(i?"B ":"A ")+(20*Math.log10(g)).toFixed(1)+" dB").join(" · ");
      $("matchPlay").disabled = false;
      draw();
      status.textContent = "Ready to audition";
      options.forEach(([clip, source], lane) => void loadVideo(job, lane, clip, source, generation, duration));
    } catch (error) {
      if (!job.signal.aborted) status.textContent = error.message;
    }
  }
  function choose(id) {
    if (saving) return;
    const previousQuery = active?.query, previousTime = Number(position.value);
    active = candidates.find((candidate) => candidate.id === id);
    const review = active && describeTimingReview(active);
    if (!active) {
      request?.abort();
      stop();
      audio = null;
      videos.forEach((_,i)=>clearVideo(i));
      $("matchAccept").disabled = $("matchRejectNext").disabled = $("matchPlay").disabled = true;
      $("mrEffect").textContent = "No pair selected";
      status.textContent = "";
      return;
    }
    const { reference, query, shift } = active;
    for (const card of list.children) {
      if (card.dataset.candidate === id) card.setAttribute("aria-current", "true");
      else card.removeAttribute("aria-current");
    }
    for (let i = 0; i < 2; i++) {
      clearVideo(i);
      videoStates[i].textContent = "";
    }
    const clips = h.state.project.clips, r = clips[reference], q = clips[query];
    dialog.classList.toggle("mrAudioOnly", !r.video && !q.video && !r.missing && !q.missing);
    start = Math.max(0, -shift);
    end = Math.min(q.duration, r.duration - shift);
    setSections();
    if (previousQuery === query && previousTime >= start && previousTime <= Number(position.max)) {
      position.value = previousTime;
      const section = sectionsByCandidate.get(sectionKey());
      section.at = previousTime;
      section.remaining = section.remaining.filter(at=>Math.abs(at-previousTime)>=length()/2);
      updateShuffle();
    }
    $("mrEvidence").scrollTop = 0;
    $("matchReference").textContent = "A";
    $("matchQuery").textContent = "B";
    $("matchReference").title = r.name;
    $("matchQuery").title = q.name;
    for (const [clip,lane] of [[r,"A"],[q,"B"]]) {
      const video = clip.metadata?.video, sound = clip.metadata?.audio;
      $("matchMeta"+lane).textContent = clip.name;
      $("matchMeta"+lane).title = clip.source || clip.name;
      $("mrSpec"+lane).textContent = [clip.duration.toFixed(2)+" s",
        video?.width && video.width+"×"+video.height,video?.codec_name,
        sound?.sample_rate && Number(sound.sample_rate)/1000+" kHz",
        sound?.channels && sound.channels+" ch"].filter(Boolean).join(" · ");
    }
    $("mrReason").textContent = reasonFor(active);
    $("mrMetrics").replaceChildren(...auditFacts(active,r,q).flatMap(([label,value]) => [node("dt",label),node("dd",value)]));
    const lines = review?.lines || [active.auditOnly ? "Recorder chronology guided this acoustic match. Listen here to check it without changing the placement." : "This offset was retained for manual inspection. Check the same event at several points across the overlap."];
    $("matchTimingChecks").replaceChildren(...lines.map(line=>node("li",line)));
    $("matchTimingAdvice").textContent = review?.advice || "";
    const others = candidates.filter(c=>c.query===query && c.id!==active.id);
    $("mrAlternatives").hidden = !others.length;
    $("mrOffsets").replaceChildren(...others.map(c=>{
      const ref = clips[c.reference];
      const b = node("button","");
      b.append(node("strong",ref.name),node("small",timelinePosition(c,ref)+" · Δ "+c.shift.toFixed(3)+"s"),
        node("small",reviewedLabels[decisionFor(c.id)] || reasonFor(c)));
      b.onclick = () => {
        if (!visible.includes(c)) { search.value="";filter="all";renderQueue(); }
        selectCard(c);
      };
      return b;
    }));
    const accept = $("matchAccept"), shortcut = document.createElement("kbd");
    shortcut.textContent = "F";
    const decision = decisionFor(id);
    $("mrEffect").textContent = reviewEffect(active,r,q,decision);
    accept.replaceChildren(!active.canAccept ? "Confirm & next " :
      r.state === "unresolved" ? "Place in group & next " : "Place & next ", shortcut);
    if (decision) accept.textContent = reviewedLabels[decision] || "Reviewed";
    accept.disabled = !!decision || active.auditOnly || r.missing || q.missing;
    $("matchAccept").title = !active.canAccept
      ? "Save human confirmation in project history. The existing placement stays in place."
      : r.state === "unresolved" ? "Save relative timing in a group separate from the main timeline." : "Place the query at this offset in a new revision";
    $("matchRejectNext").disabled = !!decision || active.auditOnly;
    if (active.auditOnly) {
      accept.textContent = "Audit only";
      accept.title = "Review the chronology-guided acoustic match";
    }
    void load();
  }
  const pendingPair = c => !c.auditOnly && !decisionFor(c.id);
  function selectCard(c, focus = true) {
    if (saving) return;
    if (c !== active || !c) choose(c?.id);
    const at = visible.indexOf(c);
    $("mrPrev").disabled = at <= 0;
    $("mrNext").disabled = at < 0 || at >= visible.length-1;
    $("mrSkip").disabled = !nextPending(visible,c?.id,pendingPair);
    const card = list.children[at];
    if (focus) (card || $(pendingEdits() ? "matchUndo" : "closeMatchReview")).focus({preventScroll:true});
    card?.scrollIntoView({block:"nearest"});
  }
  function renderQueue(preferredID = active?.id, focus = false) {
    const clips = h.state.project.clips;
    visible = matchingPairs(candidates,clips,decisionFor,filter,search.value);
    $("mrFound").textContent = visible.length+" / "+candidates.length;
    $("mrEmpty").hidden = !!visible.length;
    dialog.classList.toggle("mrNoPair", !visible.length);
    dialog.querySelector(".matchComparison").inert = !visible.length;
    for (const b of $("mrFilters").children) b.setAttribute("aria-pressed",String(b.dataset.filter===filter));
    list.replaceChildren(...visible.map(c => {
      const card = node("button","");
      const ref = clips[c.reference];
      card.className = "matchCard";
      card.dataset.candidate = c.id;
      card.dataset.evidence = c.status;
      const decision = decisionFor(c.id);
      if (decision) card.dataset.reviewed = decision;
      const label = decision ? (waveformFor(c.id) ? "✓ Waveform accepted" : (decision==="rejected" ? "× " : "✓ ")+reviewedLabels[decision]) : reasonFor(c);
      card.append(node("small",label),node("strong",clips[c.query].name),node("span","↳ "+ref.name),
        node("small",timelinePosition(c,ref)+" · Δ "+c.shift.toFixed(3)+"s"));
      card.title = clips[c.query].name+" ↔ "+ref.name+" · "+label;
      if (active?.id===c.id) card.setAttribute("aria-current","true");
      card.onclick = () => selectCard(c);
      return card;
    }));
    selectCard(visible.find(c=>c.id===preferredID) || visible.find(pendingPair) || visible[0],focus);
  }
  function open(index = h.state.selected, preferredID) {
    h.stop();
    const first = !dialog.open;
    if (first) {
      notice("");
      filter="all"; search.value=""; tools(false); sectionsByCandidate.clear();
      active = null;
    }
    const previous = candidates;
    candidates = [...((draft ? draft.candidates : h.state.project?.manualCandidates) || [])];
    if (!first && draft) {
      const ids = new Set(candidates.map(c=>c.id));
      for (const c of previous) if (decisionFor(c.id) && !ids.has(c.id)) candidates.push(c);
    }
    if (first && !candidates.length) {
      h.message("No saved match candidates to review");
      return;
    }
    const pending = available();
    const total = candidates.filter(c => !c.auditOnly).length;
    $("verifyReviewMatches").disabled = !pending.some(c=>c.canAccept);
    $("matchQueueCount").textContent = pending.length+" pending · "+(total-pending.length)+" decided · "+(candidates.length-total)+" audit";
    $("matchProgress").max = total || 1;
    $("matchProgress").value = total-pending.length;
    $("matchUndo").disabled = !pendingEdits();
    $("matchDraftCount").textContent = pendingEdits() ? pendingEdits()+" unsaved "+(pendingEdits()===1?"edit":"edits") : "No draft edits";
    $("closeMatchReview").textContent = pendingEdits() ? "Save & return" : "Return to timeline";
    const selected = candidates.find(c=>c.id===preferredID) || pending.find(c=>c.query===index) || pending[0] || candidates[0];
    if (first) dialog.showModal();
    active = null;
    renderQueue(selected?.id,true);
  }
  search.oninput = () => renderQueue();
  for (const b of $("mrFilters").children) b.onclick = () => { filter=b.dataset.filter; renderQueue(); };
  function step(delta) {
    const next = visible[visible.indexOf(active)+delta];
    if (next) selectCard(next);
  }
  $("mrPrev").onclick = () => step(-1);
  $("mrNext").onclick = () => step(1);
  $("mrSkip").onclick = () => {
    const next = nextPending(visible,active?.id,pendingPair);
    if (next) selectCard(next);
  };
  $("openMatchReview").onclick = () => open();
  $("closeMatchReview").onclick = async () => {
    if (saving) return;
    setBusy(true);
    request?.abort();
    stop();
    try {
      if (pendingEdits()) status.textContent = "Saving review revision…";
      const project = await h.api().SaveMatchReview();
      if (project) {
        h.setProject(project, false);
        const clip = project.clips[active?.query];
        if (clip) { h.inspect(clip); h.pan(clip.start); }
        h.message("Match Review decisions saved");
      }
      dialog.close();
    } catch (error) {
      notice(error.message || String(error));
    } finally {
      setBusy(false);
    }
  };
  dialog.addEventListener("cancel", (event) => {
    event.preventDefault();
    if (saving) return;
    if (pendingEdits()) {
      notice("Use Save & return to commit the draft or undo the pending decisions.");
      $("closeMatchReview").focus();
    } else {
      $("closeMatchReview").click();
    }
  });
  dialog.addEventListener("close", () => {
    request?.abort();
    stop();
    videos.forEach((_, i) => clearVideo(i));
    draft = null;
    lastBuffers = []; audio = null;
    resetBatchPreview();
  });
  position.oninput = () => {
    stop();
    const at = Number(position.value);
    $("matchWindow").textContent = at.toFixed(3)+" – "+Math.min(end,at+length()).toFixed(3)+" s";
  };
  position.onchange = () => {
    if (!active) return;
    const sections = sectionsByCandidate.get(sectionKey());
    sections.at = Number(position.value);
    sections.remaining = sections.remaining.filter(at => Math.abs(at - sections.at) >= length() / 2);
    updateShuffle();
    void load();
  };
  windowLength.onchange = () => {
    if (!active) return;
    localStorage.setItem("matchReviewWindow", windowLength.value);
    setSections();
    void load();
  };
  $("matchShuffle").onclick = () => {
    if (!active) return;
    const sections = sectionsByCandidate.get(sectionKey());
    sections.at = sections.remaining.pop();
    position.value = sections.at;
    updateShuffle();
    void load();
    list.querySelector('[aria-current="true"]')?.focus();
  };
  $("matchPlay").onclick = async () => {
    if (playing) {
      const current = cursor;
      stop();
      cue(current);
      return;
    }
    if (!audio) return;
    const bufferSet = audio;
    await context.resume();
    if (!dialog.open || bufferSet !== audio || playing) return;
    const when = context.currentTime + .04;
    const offset = cursor >= sectionDuration-.001 ? 0 : cursor;
    playing = true; $("matchPlay").dataset.playing = "true";
    $("matchPlay").firstChild.textContent = "Pause ";
    for (let i = 0; i < 2; i++) {
      const voice = context.createBufferSource(), gain = context.createGain();
      voice.buffer = audio[i];
      gain.gain.value = volume(i);
      voice.connect(gain).connect(context.destination);
      voice.loop = loop;
      voice.start(when,offset);
      voices.push({voice, gain});
    }
    audioMode(listening);
    function tick() {
      if (!playing) return;
      const total = context.currentTime - when + offset;
      const elapsed = loop ? total % audio[0].duration : total;
      if (elapsed >= audio[0].duration) { stop(); return; }
      if (elapsed >= 0) {
        showCursor(elapsed);
        videos.forEach((video, i) => {
          if (!previews[i] || video.readyState < 2) return;
          const expected = previews[i].start + elapsed;
          if (expected >= video.duration) { video.pause(); return; }
          if (Math.abs(video.currentTime - expected) > .12 && !video.seeking) video.currentTime = expected;
          if (video.paused && !video.seeking) video.play().catch(() => {});
        });
      }
      frame = requestAnimationFrame(tick);
    }
    frame = requestAnimationFrame(tick);
  };
  $("matchStop").onclick = stop;
  $("mrSoloA").onclick = () => audioMode(0);
  $("mrSoloB").onclick = () => audioMode(1);
  audioMode(0);
  $("mrLevels").onclick = () => {
    levelMatch = !levelMatch;
    $("mrLevels").setAttribute("aria-pressed",String(levelMatch));
    audioMode(listening);
  };
  $("mrScale").onclick = () => {
    fitWaves = !fitWaves;
    $("mrScale").setAttribute("aria-pressed",String(fitWaves));
    draw();
  };
  $("mrLoop").onclick = () => {
    const resume = playing, at = cursor;
    if (resume) stop();
    loop = !loop;
    $("mrLoop").setAttribute("aria-pressed",String(loop));
    if (resume) { cue(at); $("matchPlay").click(); }
  };
  canvas.onclick = event => {
    if (!active || !audio || saving) return;
    const resume = playing;
    stop();
    cue(sectionDuration * event.offsetX / canvas.clientWidth);
    if (resume) $("matchPlay").click();
  };
  $("matchAB").onclick = () => audioMode(lastSolo === 0 ? 1 : 0);
  $("matchBoth").onclick = () => audioMode(listening === 2 ? lastSolo : 2);
  dialog.addEventListener("keydown", (event) => {
    const key = event.key.toLowerCase();
    if ($("matchBatchForm").contains(event.target)) return;
    if (event.target === search) {
      if (key === "enter" && active) { event.preventDefault();selectCard(active); }
      return;
    }
    if ((event.ctrlKey && key === "f") || key === "/") {
      event.preventDefault(); event.stopPropagation(); search.select(); search.focus(); return;
    }
    if (event.ctrlKey && key === "z" && !event.shiftKey && !event.repeat) {
      event.preventDefault();
      event.stopPropagation();
      $("matchUndo").click();
      return;
    }
    if (event.key === "Escape" && !pendingEdits()) return;
    if (event.ctrlKey || event.altKey || event.metaKey || event.shiftKey || event.repeat || saving || event.target === windowLength) return;
    if (!active) return;
    const buttons = {q:"mrSkip",r:"mrLoop"," ": "matchPlay", s: "matchAB", w: "matchBoth", e: "matchShuffle", f: "matchAccept", x: "matchRejectNext"};
    if (buttons[key]) {
      event.preventDefault();
      event.stopPropagation();
      $(buttons[key]).click();
    } else if (["a","d","arrowup","arrowdown"].includes(key) && !(event.target === position && key.startsWith("arrow"))) {
      event.preventDefault();
      step(["a","arrowup"].includes(key) ? -1 : 1);
    }
  });
  function setBusy(value) {
    saving = value;
    if (value) notice("");
    list.inert = value;
    search.disabled = value;
    $("mrFilters").inert = value;
    $("mrOffsets").inert = value;
    $("mrSkip").disabled = value || !nextPending(visible,active?.id,pendingPair);
    dialog.querySelector(".matchComparison").inert = value || !active;
    $("matchBatchForm").inert = value;
    $("closeMatchReview").disabled = value;
    $("matchUndo").disabled = value || !pendingEdits();
    if (value) {
      $("matchAccept").disabled = $("matchRejectNext").disabled = $("verifyReviewMatches").disabled = true;
    } else if (dialog.open) {
      const clips = h.state.project.clips;
      const decided = !active || !!decisionFor(active.id) || active.auditOnly;
      $("matchAccept").disabled = decided || !!(active && (clips[active.reference]?.missing || clips[active.query]?.missing));
      $("matchRejectNext").disabled = decided;
      $("verifyReviewMatches").disabled = !available().some((c) => c.canAccept);
    }
  }
  function resetBatchPreview() {
    batchPreview = [];
    $("matchBatchApply").disabled = true;
    $("matchBatchApply").textContent = "Stage batch";
    $("matchBatchStatus").textContent = "";
    $("matchBatchCandidates").replaceChildren();
    $("matchBatchCandidates").hidden = true;
  }
  function useDraft(view) {
    draft = view;
    resetBatchPreview();
  }
  async function decide(kind) {
    if (saving || (!active && kind!=="undo")) return;
    const candidate = active || {id:"",query:-1};
    const oldIndex = visible.indexOf(candidate);
    const priorPending = new Set(available().map(c => c.id));
    request?.abort();
    stop();
    setBusy(true);
    try {
      useDraft(await h.api().StageMatchReview(kind, candidate.id));
      const remaining = available();
      setBusy(false);
      if (dialog.open) {
        const byID = new Map(remaining.map(c => [c.id, c]));
        const previousOrder = [...visible.slice(oldIndex + 1), ...visible.slice(0, oldIndex)];
        const restored = kind === "undo" && remaining.find(c => !priorPending.has(c.id));
        const order = previousOrder.map(c=>byID.get(c.id)).filter(Boolean);
        const preferred = restored || order.find(c=>c.query===candidate.query) || order[0] || remaining[0];
        if (restored) {filter="all";search.value="";}
        open(candidate.query, preferred?.id || candidate.id);
      }
    } catch (error) {
      setBusy(false);
      if (active) choose(candidate.id);
      list.querySelector('[aria-current="true"]')?.focus();
      notice(error.message || String(error));
    } finally { setBusy(false); }
  }
  $("verifyReviewMatches").onclick = async () => {
    if (saving) return;
    request?.abort();
    stop();
    setBusy(true);
    status.textContent = "Verifying pending matches…";
    try {
      const result = await h.api().VerifyDraftMatches();
      useDraft(result.view);
      setBusy(false);
      open();
      $("matchBatchStatus").textContent = result.added ? "Staged "+result.added+" waveform placements" : "No pending matches passed automatic waveform verification";

    } catch (error) {
      notice(error.message || String(error));
    } finally {
      setBusy(false);
    }
  };
  const batchRules = () => ({
    minAuditWindows: $("matchBatchWindows").valueAsNumber,
    maxResidualMS: $("matchBatchResidual").valueAsNumber,
    applyPlacements: $("matchBatchPlace").checked,
  });
  $("matchBatchForm").addEventListener("input", resetBatchPreview);
  $("matchBatchForm").onsubmit = async (event) => {
    event.preventDefault();
    if (saving) return;
    resetBatchPreview();
    setBusy(true);
    try {
      const rules = batchRules();
      const matches = await h.api().PreviewMatchBatch(rules) || [];
      batchPreview = matches.map(c => c.id);
      const places = rules.applyPlacements ? matches.filter(c => c.batchCanPlace).length : 0;
      $("matchBatchStatus").textContent = matches.length
        ? `${matches.length} eligible · ${places} placements · ${matches.length - places} confirmations only`
        : "No pending pairs meet these rules.";
      const preview = $("matchBatchCandidates");
      preview.hidden = !matches.length;
      preview.replaceChildren(...matches.map(c => {
        const row = document.createElement("li");
        const clips = h.state.project.clips;
        row.textContent = `${clips[c.query].name} ↔ ${clips[c.reference].name} · ${c.timingAudit.supported_windows} windows · ${(c.timingAudit.maximum_residual_seconds * 1000).toFixed(1)} ms`;
        return row;
      }));
      $("matchBatchApply").disabled = !matches.length;
      if (matches.length) $("matchBatchApply").textContent = `Stage ${matches.length} matches`;
    } catch (error) {
      $("matchBatchStatus").textContent = error.message || String(error);
    } finally {
      setBusy(false);
      if (batchPreview.length) $("matchBatchApply").focus();
    }
  };
  $("matchBatchApply").onclick = async () => {
    if (saving || !batchPreview.length) return;
    setBusy(true);
    request?.abort();
    stop();
    try {
      const result = await h.api().StageMatchBatch(batchRules(), batchPreview);
      useDraft(result.view);
      setBusy(false);
      open();
      $("matchBatchStatus").textContent = `Staged ${result.added} decisions. Ctrl+Z undoes the batch.`;
    } catch (error) {
      resetBatchPreview();
      $("matchBatchStatus").textContent = error.message || String(error);
    } finally {
      setBusy(false);
    }
  };
  $("matchAccept").onclick = () => decide("accept_candidate");
  $("matchUndo").onclick = () => decide("undo");
  $("matchRejectNext").onclick = () => decide("reject_candidate");
  addReviewActionHelp({
    verifyReviewMatches: ["Verify matches with waveform",
      "Tests pending candidates against the source audio and independent audit windows. Qualifying placements appear in your draft. Use Save & return to save the session."],
    matchUndo: ["Undo draft edit",
      "Reverses the last pending decision or the last batch. Use Solution history on the timeline to revisit saved sessions."],
    matchRejectNext: ["Reject & next",
      "Stages a rejection for this candidate offset and advances to the next pending candidate. Alternative offsets stay available."],
    matchAccept: ["Accept or confirm & next",
      "Stages the placement when the candidate can move on the timeline. Otherwise, records your confirmation. Save & return commits the decision."],
  }, stop);
  return { open, available, isOpen: () => dialog.open };
}
