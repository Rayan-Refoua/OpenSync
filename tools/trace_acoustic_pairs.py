"""Export run-local candidate and holdout evidence for named pairs without enabling caching."""
import argparse
import json
from pathlib import Path
import subprocess
import tempfile

from concert_ablation import PIPELINE, ROOT, replace_once


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("baseline", type=Path)
    p.add_argument("output", type=Path)
    p.add_argument("--pair", nargs=2, action="append", default=[])
    p.add_argument("--mode", choices=["chronological", "clips"], default="chronological")
    p.add_argument("--reference")
    p.add_argument("--all-against-reference", action="store_true")
    args = p.parse_args()
    baseline, out = args.baseline.resolve(), args.output.resolve()
    records = json.loads(baseline.read_text(encoding="utf-8"))["payload"]["recordings"]
    files = [r["source"] for r in records]
    targets = list(args.pair)
    if args.all_against_reference:
        if not args.reference:
            p.error("--all-against-reference requires --reference")
        reference = Path(args.reference).name
        targets.extend((reference, r["name"]) for r in records if r["name"] != reference)
    if not targets:
        p.error("specify --pair or --all-against-reference")
    names = ["{" + ", ".join(json.dumps(name, ensure_ascii=False) for name in pair) + "}" for pair in targets]
    probe = r'''
    for i, target := range [][2]string{TARGETS} {
        ids := [2]int{-1, -1}
        for j, r := range records {
            for k, name := range target {
                if r.Name == name { ids[k] = j }
            }
        }
        if ids[0] < 0 || ids[1] < 0 { return fmt.Errorf("trace recording not found: %v", target) }
        same := func(r, q int) bool { return [2]int{r,q} == ids || [2]int{q,r} == ids }
        report := map[string]any{"names":target, "recording_indices":ids}
        for label, candidates := range map[string][]NativePair{"landmark_discovery":pairs, "envelope_recovery":recovery, "long_window_retry":retry} {
            matching := []NativePair{}
            for _, p := range candidates {
                if same(p.Reference, p.Query) { matching = append(matching,p) }
            }
            report[label] = matching
        }
        for _, namespace := range []string{"evidence-v2", "evidence-recovery-v2", "evidence-refined-v1", "date-guided-v1"} {
            for _, order := range [][2]int{ids, {ids[1],ids[0]}} {
                name := records[order[0]].ID+"_"+records[order[1]].ID+".json"
                raw, err := workspaceRead(ctx, filepath.Join(out, namespace, name))
                if err == nil { report[namespace+fmt.Sprint(order)] = json.RawMessage(raw) } else if !os.IsNotExist(err) { return err }
            }
        }
        for _, file := range []string{"initial-holdout-validation.json", "holdout-validation.json"} {
            var saved struct { Pairs []HoldoutReport }
            raw, err := workspaceRead(ctx, filepath.Join(out, file))
            if err != nil { return err }
            if err := json.Unmarshal(raw, &saved); err != nil { return err }
            matches := []HoldoutReport{}
            for _, h := range saved.Pairs { if same(h.Reference,h.Query) { matches = append(matches,h) } }
            report[file] = matches
        }
        matches := []NativeDistributedPair{}
        for _, p := range distributed.Pairs { if same(p.Reference,p.Query) { matches = append(matches,p) } }
        report["distributed_search"] = matches
        report["distributed_deferrals"] = distributed.Deferred
        matchingProfiles := []NativeProfilePair{}
        for _, p := range profiles { if same(p.Reference,p.Query) { matchingProfiles = append(matchingProfiles,p) } }
        report["timing_profiles"] = matchingProfiles
        if err := writeJSON(filepath.Join(o.Output, fmt.Sprintf("pair-%d.json", i+1)),report); err != nil { return err }
    }
'''
    source = PIPELINE.read_text(encoding="utf-8")
    source = replace_once(source, '\n\tif o.Stage == "verify" {',
                          probe.replace("TARGETS", ", ".join(names)) + '\n\tif o.Stage == "verify" {')
    out.mkdir(parents=True, exist_ok=False)
    with tempfile.TemporaryDirectory(prefix="opensync-pair-trace-") as temp:
        temp = Path(temp)
        replacement, overlay, exe = temp / "pipeline.go", temp / "overlay.json", temp / "trace-acoustic-pairs.exe"
        replacement.write_text(source, encoding="utf-8")
        overlay.write_text(json.dumps({"Replace": {str(PIPELINE): str(replacement)}}))
        subprocess.run(["go", "build", "-overlay", str(overlay), "-o", str(exe), "./cmd/opensync"], cwd=ROOT, check=True)
        cmd = [str(exe), "sync", "--files", *files, "--output", str(out / "run"),
               "--mode", args.mode, "--original-audio"]
        if args.reference:
            cmd.extend(["--reference", args.reference])
        with (out / "sync.log").open("wb") as log:
            subprocess.run(cmd, cwd=ROOT, stdout=log, stderr=subprocess.STDOUT, check=True)


if __name__ == "__main__":
    main()
