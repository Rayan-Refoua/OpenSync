"""Run isolated synchronization ablations against a scored or real media corpus."""
import argparse
from contextlib import redirect_stdout
import json
from pathlib import Path
import shutil
import subprocess
import tempfile

from concert_stress import assess

ROOT = Path(__file__).resolve().parents[1]
PIPELINE = ROOT / "internal/autosync/native_pipeline.go"
CASES = ("full", "no-timing-profiles", "no-distributed-search", "no-late-refinement",
         "no-envelope-recovery", "no-long-window-retry")


def replace_once(source, original, replacement):
    if source.count(original) != 1:
        raise ValueError(f"ablation target changed: {original}")
    return source.replace(original, replacement, 1)


def variant(source, case, *, real=False):
    change = lambda old, new: replace_once(source, old, new)
    if case == "no-timing-profiles":
        source = change("profiles, err := analyzer.runProfiles(ctx, out, edges, nil)", "var profiles []NativeProfilePair")
        return replace_once(source, "profiles, err = analyzer.runProfiles(ctx, out, edges, profiles)", "profiles = nil")
    if case == "no-late-refinement":
        return change("profiles, err = analyzer.runProfiles(ctx, out, edges, profiles)", "// Research ablation: retain the initial timing profiles.")
    if case == "no-envelope-recovery":
        return change("recovery, err := analyzer.recover(ctx, edges, out)", "var recovery []NativePair")
    if case == "no-long-window-retry":
        return change("refined, err := analyzer.verify(ctx, retry, out, \"evidence-refined-v1\")", "var refined []*PairEvidence")
    if case == "no-distributed-search" and real:
        call = next(line.strip() for line in source.splitlines() if line.strip().startswith("distributed, err := runNativeDistributed("))
        return change(call, "var distributed *NativeDistributedReport")
    return source


def instrument(source):
    for start, end, label in (
        ('recovered, err := analyzer.verify(ctx, recovery, out, "evidence-recovery-v2", initial)',
         'replaced := map[[2]int]bool{}', 'envelope_verification_seconds'),
        ('validated, err := analyzer.validateEdges(edges, out, "initial-")',
         'accepted := map[[2]int]bool{}', 'initial_holdout_seconds'),
        ('refined, err := analyzer.verify(ctx, retry, out, "evidence-refined-v1")',
         'combined = append(validated, refined...)', 'long_window_retry_seconds'),
        ('edges, err = analyzer.validateEdges(combined, out, "")',
         'stages["recovery_and_validation_seconds"]', 'final_holdout_seconds'),
        ('distributed, err := runNativeDistributed(',
         'if o.Analysis.LateRefinement != "deferred" {', 'distributed_only_seconds'),
        ('profiles, err = analyzer.runProfiles(ctx, out, edges, profiles)',
         'stages["multilevel_and_distributed_seconds"]', 'late_profiles_seconds'),
    ):
        indent = '\n\t\t' if label == 'late_profiles_seconds' and '\n\t\t' + start in source else '\n\t'
        anchor = indent + start
        source = replace_once(source, anchor, '\n\tablationStage := time.Now()' + anchor) if label == 'envelope_verification_seconds' else replace_once(source, anchor, indent + 'ablationStage = time.Now()' + anchor)
        anchor = '\n\t' + end
        source = replace_once(source, anchor, f'\n\tstages["{label}"] = time.Since(ablationStage).Seconds()' + anchor)
    return source


def run_case(source, corpus, output, temp, case, files, real_baseline=None):
    folder = output / case
    folder.mkdir()
    if not real_baseline:
        shutil.copyfile(corpus / "truth.json", folder / "truth.json")
    project = folder / "project"
    replacement = temp / f"{case}.go"
    replacement.write_text(variant(instrument(source), case, real=bool(real_baseline)), encoding="utf-8")
    overlay = temp / f"{case}.json"
    overlay.write_text(json.dumps({"Replace": {str(PIPELINE): str(replacement)}}))
    exe = temp / f"{case}.exe"
    subprocess.run(["go", "build", "-overlay", str(overlay), "-o", str(exe), "./cmd/opensync"],
                   cwd=ROOT, check=True)
    cmd = [str(exe), "sync", "--files", *map(str, files), "--output", str(project)]
    if real_baseline:
        cmd.extend(["--mode", "chronological", "--original-audio"])
    else:
        cmd.extend(["--mode", "clips", "--reference", str(corpus / "media/main_reference.wav")])
    if case == "no-distributed-search" and not real_baseline:
        cmd.extend(["--recovery", "off"])
    with (folder / "sync.log").open("wb") as log:
        subprocess.run(cmd, cwd=ROOT, stdout=log, stderr=subprocess.STDOUT, check=True)
    if real_baseline:
        result = compare_real(real_baseline, project)
        (folder / "comparison.json").write_text(json.dumps(result, indent=2), encoding="utf-8")
        return result
    with (folder / "score.log").open("w", encoding="utf-8") as log, redirect_stdout(log):
        assess(folder, project / "OpenSync.opensync")
    return json.loads((folder / "assessment.json").read_text(encoding="utf-8"))


def compare_real(real_baseline, project):
    def read(path):
        return json.loads(path.read_text(encoding="utf-8"))

    previous = read(real_baseline)["payload"]
    current = read(project / "OpenSync.opensync")["payload"]
    # Map by source path rather than inventory index.
    def index(payload):
        return {payload["recordings"][m["recording"]]["source"]: m for m in payload["timing_models"]}
    before, after = index(previous), index(current)
    if before.keys() != after.keys():
        raise ValueError("ablation changed the recording inventory")
    result = {
        "runtime_seconds": read(project / "native-run-profile.json")["total_seconds"],
        "recordings": len(before),
        "baseline_resolved": sum(m["globally_resolved"] for m in before.values()),
        "variant_resolved": sum(m["globally_resolved"] for m in after.values()),
        "lost_resolved": [Path(path).name for path, m in before.items()
                          if m["globally_resolved"] and not after[path]["globally_resolved"]],
        "gained_resolved": [Path(path).name for path, m in after.items()
                            if m["globally_resolved"] and not before[path]["globally_resolved"]],
        "changed_models": [Path(path).name for path, m in before.items() if m != after[path]],
        "identical_relationships": previous["validated_relations"] == current["validated_relations"],
        "identical_xml": (real_baseline.with_name("OpenSync.xml").read_bytes()
                          == (project / "OpenSync.xml").read_bytes()),
        "review_proposals": len(current["graph"].get("provisional_placements") or []),
        "identical_proposals": (previous["graph"].get("provisional_placements")
                                == current["graph"].get("provisional_placements")),
    }
    return result


def summarize(runs):
    baseline = {r["name"]: r for r in runs["full"]["results"]}
    lines = ["# OpenSync stage ablation", "",
             "Each variant reads the same source files without persistent analysis caching. The full build and each ablation run sequentially.",
             "", "| Run | Seconds | Easy | Medium | Hard | False accepts | Lost correct placements | Changed scored errors | Gate |",
             "|---|---:|---:|---:|---:|---:|---|---:|---|"]
    for case, result in runs.items():
        tiers = result["tiers_passed_total"]
        scores = [f"{tiers[t][0]}/{tiers[t][1]}" for t in ("easy", "medium", "hard")]
        prior_correct = [r for r in result["results"] if r["tier"] != "negative" and baseline[r["name"]]["pass"]]
        lost = [r["name"] for r in prior_correct if not r["pass"]]
        changed = sum(r["pass"] and abs(r["max_acoustic_error_ms"] - baseline[r["name"]]["max_acoustic_error_ms"]) > .001
                      for r in prior_correct)
        lines.append(f"| {case} | {result['runtime_seconds']:.1f} | {' | '.join(scores)} | {result['false_accepts']} | "
                     f"{', '.join(lost) or '—'} | {changed} | {'PASS' if result['pass'] else 'FAIL'} |")
    return "\n".join(lines) + "\n"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("corpus", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--case", action="append", choices=CASES, help="limit variants; always includes full")
    parser.add_argument("--real-baseline", type=Path, help="compare real data against an existing full project, without assuming it is ground truth")
    parser.add_argument("--compare-only", action="store_true", help="refresh results from completed real runs")
    args = parser.parse_args()
    corpus, output = args.corpus.resolve(), args.output.resolve()
    baseline = args.real_baseline.resolve() if args.real_baseline else None
    if args.compare_only:
        if not baseline:
            parser.error("--compare-only requires --real-baseline")
        results = {}
        for case in CASES:
            folder = output / case
            if (folder / "project" / "native-run-profile.json").is_file():
                results[case] = compare_real(baseline, folder / "project")
                (folder / "comparison.json").write_text(json.dumps(results[case], indent=2), encoding="utf-8")
        (output / "comparison.json").write_text(json.dumps(results, indent=2), encoding="utf-8")
        return
    if baseline:
        manifest = json.loads(baseline.read_text(encoding="utf-8"))["payload"]
        files = [Path(r["source"]) for r in manifest["recordings"]]
    else:
        manifest = json.loads((corpus / "truth.json").read_text(encoding="utf-8"))
        files = [corpus / "media" / r["name"] for r in manifest["recordings"]]
    if not all(p.is_file() for p in files):
        parser.error("one or more manifest sources are missing")
    output.mkdir(parents=True, exist_ok=False)
    source = PIPELINE.read_text(encoding="utf-8")
    cases = [c for c in CASES if (not args.case or c == "full" or c in args.case) and not (baseline and c == "full")]
    with tempfile.TemporaryDirectory(prefix="opensync-ablation-") as scratch:
        runs = {}
        for case in cases:
            print(f"RUN {case}", flush=True)
            runs[case] = run_case(source, corpus, output, Path(scratch), case, files, baseline)
            if baseline:
                (output / "comparison.json").write_text(json.dumps(runs, indent=2), encoding="utf-8")
                print(json.dumps(runs[case]), flush=True)
                continue
            text = summarize(runs)
            (output / "comparison.md").write_text(text, encoding="utf-8")
            print(text.splitlines()[-1], flush=True)


if __name__ == "__main__":
    main()
