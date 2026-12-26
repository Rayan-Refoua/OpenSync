import { mapTime } from "./core.js";

const reasons = {
  corroboration_required: "Needs corroboration",
  event_supported_timing_unresolved: "Timing uncertain",
  competing_event_reference_coverage: "Competing locations",
  chronology_waveform_candidate: "File-time estimate",
  retry_timing_review_required: "Retry · timing",
  retry_acoustic_candidate: "Retry · audio",
};

export function reasonFor(c) {
  return c.auditOnly ? "Chronology + audio" : reasons[c.status] || c.status?.replaceAll("_", " ") || "Manual review";
}

export function timelinePosition(c, reference) {
  if (reference.state === "unresolved") return "Local group";
  const time = reference.mapping?.length >= 2 ? mapTime(reference.mapping,c.shift)
    : reference.start + c.shift * (reference.rate || 1);
  return Number.isFinite(time) ? "≈ " + time.toFixed(3) + " s" : "Unknown";
}

export function reviewEffect(c, r, q, decision) {
  if (decision) return {accepted:"Placement accepted",confirmed:"Match confirmed · position unchanged",rejected:"Offset rejected"}[decision] || "Reviewed";
  if (c.auditOnly) return "Inspection only. This chronology-guided pair already has acoustic support.";
  if (r.missing || q.missing) return "Media offline. Locate the originals before accepting.";
  if (!c.canAccept) return "Confirm records agreement and leaves the timeline unchanged.";
  if (r.state === "unresolved") return "Place B relative to A in a separate group. Its global time remains unknown.";
  return "Place B relative to A. Save & return commits the draft as one revision.";
}

export function matchingPairs(candidates, clips, decisionFor, filter, text) {
  const tokens = text.toLowerCase().trim().split(/\s+/).filter(Boolean);
  return candidates.filter(c => {
    const group = c.auditOnly ? "audit" : decisionFor(c.id) ? "done" : "pending";
    if (filter !== "all" && group !== filter) return false;
    if (!tokens.length) return true;
    const value = [clips[c.query].name, clips[c.reference].name, reasonFor(c), c.status, c.shift.toFixed(3),decisionFor(c.id)].join(" ").toLowerCase();
    return tokens.every(token => value.includes(token));
  });
}

export function nextPending(queue, current, eligible) {
  const at = queue.findIndex(c => c.id === current);
  for (let i=1;i<=queue.length;i++) {
    const c = queue[(at+i)%queue.length];
    if (c.id !== current && eligible(c)) return c;
  }
}

export function auditFacts(c, r, q) {
  const overlap = Math.min(q.duration,r.duration-c.shift)-Math.max(0,-c.shift);
  const a = c.timingAudit;
  const facts = [
    ["A − B", (c.shift >= 0 ? "+" : "") + c.shift.toFixed(3) + " s"],
    ["Overlap", Math.max(0,overlap).toFixed(2) + " s"],
    ["B on timeline", timelinePosition(c,r)],
    ["Independent audit", !a ? "Unavailable" : a.passes ? "Passed" : "Failed"],
  ];
  if (a?.supported_windows != null) facts.push(["Support windows", String(a.supported_windows)]);
  if (Number.isFinite(a?.maximum_residual_seconds)) facts.push(["Worst residual",(1000*a.maximum_residual_seconds).toFixed(1)+" ms"]);
  return facts;
}

// Match RMS between sources for audition only. Attenuate the louder buffer by
// at most 18 dB, avoiding extreme gain changes on nearly silent sections.
export function auditionLevels(buffers) {
  const rms = buffers.map(b => {
    let energy = 0;
    for (let ch=0;ch<b.numberOfChannels;ch++) {
      const samples = b.getChannelData(ch);
      for (let i=0;i<samples.length;i++) energy += samples[i]*samples[i];
    }
    return Math.sqrt(energy / (b.numberOfChannels*b.length));
  });
  const floor = Math.min(...rms);
  return rms.map(value => floor > 1e-5 ? Math.max(10**(-18/20),floor/value) : 1);
}
