"""Re-run a full project with the current engine and compare the saved evidence."""
import argparse
import json
from pathlib import Path
import subprocess
import tempfile

from concert_ablation import ROOT, compare_real


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("baseline", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--mode", choices=["chronological", "clips"], default="chronological")
    parser.add_argument("--reference")
    args = parser.parse_args()
    baseline, output = args.baseline.resolve(), args.output.resolve()
    before = json.loads(baseline.read_text(encoding="utf-8"))["payload"]
    sources = [record["source"] for record in before["recordings"]]
    output.mkdir(parents=True, exist_ok=False)
    project = output / "project"
    with tempfile.TemporaryDirectory(prefix="opensync-profile-benchmark-") as scratch:
        exe = Path(scratch) / "timing-profile-benchmark.exe"
        subprocess.run(["go", "build", "-o", str(exe), "./cmd/opensync"], cwd=ROOT, check=True)
        cmd = [str(exe), "sync", "--files", *sources, "--output", str(project),
               "--mode", args.mode, "--original-audio", "--late-refinement", "full"]
        if args.reference:
            cmd.extend(["--reference", args.reference])
        with (output / "sync.log").open("wb") as log:
            subprocess.run(cmd, cwd=ROOT, stdout=log, stderr=subprocess.STDOUT, check=True)
    result = compare_real(baseline, project)
    after = json.loads((project / "OpenSync.opensync").read_text(encoding="utf-8"))["payload"]
    profile = json.loads((project / "native-run-profile.json").read_text(encoding="utf-8"))
    result["identical_hypotheses"] = (before["graph"].get("unresolved_timing_hypotheses")
                                    == after["graph"].get("unresolved_timing_hypotheses"))
    result["reused_timing_candidates"] = profile["verification_work"]["reused_timing_candidates"]
    result["late_timing_profiles_seconds"] = profile["stages"]["late_timing_profiles_seconds"]
    (output / "comparison.json").write_text(json.dumps(result, indent=2), encoding="utf-8")
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
