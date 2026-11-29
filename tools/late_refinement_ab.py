"""Compare eager and deferred late timing on the same real discovery run."""
import argparse
import json
from pathlib import Path
import subprocess
import tempfile

from concert_ablation import ROOT, PIPELINE, replace_once


def compare(output):
    def load(path):
        return json.loads(path.read_text(encoding="utf-8"))

    full, deferred = [load(output / p / "OpenSync.opensync")["payload"] for p in (".", "deferred")]
    names = {i: r["name"] for i, r in enumerate(full["recordings"])}
    models = [{m["recording"]: m for m in p["timing_models"]} for p in (full, deferred)]
    changed = [names[i] for i in models[0] if models[0][i] != models[1][i]]
    lost = [names[i] for i, m in models[0].items() if m["globally_resolved"] and not models[1][i]["globally_resolved"]]
    gained = [names[i] for i, m in models[1].items() if m["globally_resolved"] and not models[0][i]["globally_resolved"]]
    proposals = [[{"name": names[prop["recording"]], "status": prop["status"], "start_seconds": prop["start_seconds"]}
                  for prop in p["graph"].get("provisional_placements") or []] for p in (full, deferred)]
    evidence = []
    for payload in (full, deferred):
        pairs = payload["graph"].get("unresolved_timing_hypotheses") or []
        evidence.append({
            "globally_resolved": sum(m["globally_resolved"] for m in payload["timing_models"]),
            "validated_relationships": len(payload["validated_relations"] or []),
            "provisional_placements": len(payload["graph"].get("provisional_placements") or []),
            "timing_hypothesis_pairs": len(pairs),
            "timing_hypotheses": sum(len(pair["hypotheses"]) for pair in pairs),
        })
    report = {"recordings": len(names), "changed_models": changed, "lost_resolved": lost,
              "gained_resolved": gained, "identical_relationships": full["validated_relations"] == deferred["validated_relations"],
              "identical_xml": (output / "OpenSync.xml").read_bytes() == (output / "deferred/OpenSync.xml").read_bytes(),
              "eager_proposals": proposals[0], "deferred_proposals": proposals[1],
              "eager_evidence": evidence[0], "deferred_evidence": evidence[1],
              **load(output / "late-ablation-timing.json")}
    (output / "comparison.json").write_text(json.dumps(report, indent=2), encoding="utf-8")
    print(json.dumps(report, indent=2))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("media", type=Path)
    p.add_argument("output", type=Path)
    p.add_argument("--mode", choices=["clips", "chronological"], default="chronological")
    p.add_argument("--compare-only", action="store_true", help="refresh the comparison from saved projects")
    a = p.parse_args()
    media, output = a.media.resolve(), a.output.resolve()
    if a.compare_only:
        compare(output / "project")
        return
    output.mkdir(parents=True, exist_ok=False)
    source = PIPELINE.read_text(encoding="utf-8")
    source = replace_once(source, 'if o.Analysis.LateRefinement != "deferred" {',
                          'ablationEarlier := profiles\n\tablationStart := time.Now()\n\tif o.Analysis.LateRefinement != "deferred" {')
    source = replace_once(source, 'stages["multilevel_and_distributed_seconds"]',
                          'ablationLateSeconds := time.Since(ablationStart).Seconds()\n\tstages["multilevel_and_distributed_seconds"]')
    after = 'stages["graph_and_export_seconds"] = time.Since(stage).Seconds()\n\treturn profile()'
    source = replace_once(source, after, '''stages["graph_and_export_seconds"] = time.Since(stage).Seconds()
    if err := profile(); err != nil { return err }
    originalSeconds := time.Since(start).Seconds()
    shadow := o
    shadow.Output = filepath.Join(o.Output, "deferred")
    shadow.Analysis.LateRefinement = "deferred"
    if err := os.MkdirAll(shadow.Output, 0755); err != nil { return err }
    if err := nativeFinish(records, edges, ablationEarlier, distributed, shadow, analyzer); err != nil { return err }
    return writeJSON(filepath.Join(o.Output, "late-ablation-timing.json"), map[string]any{
        "eager_run_seconds":originalSeconds, "measured_late_stage_seconds":ablationLateSeconds,
    })''')
    with tempfile.TemporaryDirectory(prefix="opensync-late-ablation-") as temp:
        root = Path(temp)
        replacement, overlay, exe = root / "pipeline.go", root / "overlay.json", root / "opensync.exe"
        replacement.write_text(source, encoding="utf-8")
        overlay.write_text(json.dumps({"Replace": {str(PIPELINE): str(replacement)}}))
        subprocess.run(["go", "build", "-overlay", str(overlay), "-o", str(exe), "./cmd/opensync"], cwd=ROOT, check=True)
        with (output / "sync.log").open("wb") as log:
            subprocess.run([str(exe), "sync", "--folders", str(media), "--output", str(output / "project"),
                            "--mode", a.mode, "--original-audio"], cwd=ROOT, stdout=log, stderr=subprocess.STDOUT, check=True)
    compare(output / "project")


if __name__ == "__main__":
    main()
