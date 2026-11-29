"""Compare distributed recovery with a saved Go revision and the current code."""
import argparse
import json
import os
from pathlib import Path
import re
import statistics
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
SOURCE = Path("internal/researchmatch/distributed.go")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("baseline")
    p.add_argument("output", type=Path)
    p.add_argument("--trials", type=int, default=3)
    p.add_argument("--media", nargs=2, metavar=("REFERENCE", "QUERY"),
                   help="prepare features once from these media files and benchmark their search")
    a = p.parse_args()
    if a.trials < 1:
        p.error("--trials must be positive")
    a.output.mkdir(parents=True, exist_ok=False)
    report = {}
    with tempfile.TemporaryDirectory(prefix="opensync-distributed-fft-") as temp:
        scratch = Path(temp)
        env = os.environ.copy()
        benchmark = "BenchmarkDistributedReferenceSections"
        if a.media:
            cli = scratch / "opensync.exe"
            subprocess.run(["go", "build", "-o", str(cli), "./cmd/opensync"], cwd=ROOT, check=True)
            for kind, media in zip(("REFERENCE", "QUERY"), a.media):
                features = scratch / f"{kind}.features"
                subprocess.run([str(cli), "distributed", "features", "-input", str(Path(media).resolve()),
                                "-output", str(features)], cwd=ROOT, check=True)
                env[f"OPENSYNC_BENCH_{kind}"] = str(features)
            benchmark = "BenchmarkDistributedRealPair"
        before = scratch / "baseline.go"
        before.write_bytes(subprocess.check_output(["git", "show", f"{a.baseline}:{SOURCE.as_posix()}"], cwd=ROOT))
        overlay = scratch / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(ROOT / SOURCE): str(before)}}))
        builds = {}
        for label in ("baseline", "reuse"):
            exe = scratch / f"{label}.exe"
            flags = ["-overlay", str(overlay)] if label == "baseline" else []
            subprocess.run(["go", "test", *flags, "-c", "-o", str(exe), "./internal/researchmatch"], cwd=ROOT, check=True)
            builds[label] = exe
            report[label] = []
        for trial in range(a.trials):
            order = ("baseline", "reuse") if trial % 2 == 0 else ("reuse", "baseline")
            for label in order:
                log = subprocess.check_output([str(builds[label]), "-test.run=^$", f"-test.bench={benchmark}$",
                                               "-test.benchtime=3x", "-test.cpu=1", "-test.v"], cwd=ROOT, env=env, text=True)
                (a.output / f"{label}-{trial+1}.log").write_text(log)
                nums = re.search(r"(\d+(?:\.\d+)?) ns/op\s+(\d+) B/op\s+(\d+) allocs/op", log)
                hashes = set(re.findall(r"candidate report SHA-256 ([a-f0-9]{64})", log))
                if not nums or len(hashes) != 1:
                    raise ValueError(f"incomplete benchmark for {label}, trial {trial+1}")
                report[label].append(dict(zip(("ns_per_op", "bytes_per_op", "allocations_per_op"), map(float, nums.groups()))) |
                                     {"candidate_report_sha256": hashes.pop()})
    hashes = {row["candidate_report_sha256"] for trials in report.values() for row in trials}
    summary = {label: {key: statistics.median(r[key] for r in trials)
                       for key in ("ns_per_op", "bytes_per_op", "allocations_per_op")} for label, trials in report.items()}
    (a.output / "comparison.json").write_text(json.dumps({"identical_reports": len(hashes) == 1,
                                                         "medians": summary, "trials": report}, indent=2))
    if len(hashes) != 1:
        raise SystemExit("candidate reports changed")


if __name__ == "__main__":
    main()
