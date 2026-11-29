"""Compare the exhaustive short-clip timing search against a baseline revision."""

import argparse
import json
import os
from pathlib import Path
import re
import statistics
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[1]
HOT_PATH = (
    "internal/autosync/native_short_search.go",
    "internal/researchmatch/prepared_correlation.go",
)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("baseline", help="revision for the two hot-path source files")
    parser.add_argument("output", type=Path)
    parser.add_argument("--media", nargs=2, metavar=("REFERENCE", "QUERY"))
    parser.add_argument("--cpus", type=int, default=4)
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=False)
    results = {"baseline": [], "optimized": []}
    with tempfile.TemporaryDirectory(prefix="opensync-short-timing-") as folder:
        scratch = Path(folder)
        env = os.environ.copy()
        if args.media:
            for label, source in zip(("REFERENCE", "QUERY"), args.media):
                wav = scratch / f"{label}.wav"
                subprocess.run(["ffmpeg", "-nostdin", "-v", "error", "-i", source,
                                "-map", "0:a:0", "-ac", "1", "-ar", "16000",
                                "-c:a", "pcm_s16le", str(wav)], check=True)
                env[f"OPENSYNC_BENCH_{label}"] = str(wav)
        replacements = {}
        for name in HOT_PATH:
            source = scratch / Path(name).name
            source.write_bytes(subprocess.check_output(
                ["git", "show", f"{args.baseline}:{name}"], cwd=ROOT))
            replacements[str(ROOT / name)] = str(source)
        overlay = scratch / "overlay.json"
        overlay.write_text(json.dumps({"Replace": replacements}), encoding="utf-8")
        builds = {}
        for label in results:
            exe = scratch / f"{label}.exe"
            # Go vet may read the on-disk source instead of the baseline overlay.
            flags = ["-vet=off", "-overlay", str(overlay)] if label == "baseline" else []
            subprocess.run(["go", "test", *flags, "-c", "-o", str(exe),
                            "./internal/autosync"], cwd=ROOT, check=True)
            builds[label] = exe
        for iteration in range(3):
            order = list(results) if iteration % 2 == 0 else list(reversed(results))
            for label in order:
                log = subprocess.check_output(
                    [str(builds[label]), "-test.run=^$", "-test.bench=^BenchmarkShortPartitionSearch$",
                     "-test.benchtime=3x", f"-test.cpu={args.cpus}", "-test.v"],
                    cwd=ROOT, env=env, text=True)
                (args.output / f"{label}-{iteration + 1}.log").write_text(log, encoding="utf-8")
                measurements = re.findall(r"([0-9.]+) ns/op\s+(\d+) B/op\s+(\d+) allocs/op", log)
                digests = set(re.findall(r"profile SHA-256 ([a-f0-9]{64})", log))
                if len(measurements) != 1 or len(digests) != 1:
                    raise ValueError(f"incomplete benchmark in {label} trial {iteration + 1}")
                ns, allocated, allocations = measurements[0]
                results[label].append({"ms": float(ns) / 1e6, "allocated_bytes": int(allocated),
                                       "allocations": int(allocations), "digest": digests.pop()})
    identical = len({sample["digest"] for batch in results.values() for sample in batch}) == 1
    report = {"identical_profiles": identical, "cpus": args.cpus, "trials": results,
              "medians": {label: {key: statistics.median(sample[key] for sample in batch)
                                  for key in ("ms", "allocated_bytes", "allocations")}
                          for label, batch in results.items()}}
    data = json.dumps(report, indent=2) + "\n"
    (args.output / "comparison.json").write_text(data, encoding="utf-8")
    print(json.dumps({"identical_profiles": identical, "medians": report["medians"]}, indent=2))
    if not identical:
        raise SystemExit("timing evidence changed")


if __name__ == "__main__":
    main()
