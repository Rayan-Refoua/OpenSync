"""Compare two native CLI builds on identical media without inferring ground truth."""
import argparse
import json
from pathlib import Path
import subprocess
import time


def sync(exe, files, out):
    start = time.monotonic()
    run = subprocess.run([exe, "sync", "--files", *files, "--mode", "chronological",
                          "--output", out, "--original-audio"], capture_output=True, text=True)
    if run.returncode:
        raise RuntimeError(run.stderr)
    data = json.loads((out / "OpenSync.opensync").read_text())["payload"]
    result = {}
    for model in data["timing_models"]:
        rec = data["recordings"][model["recording"]]
        result[rec["source"]] = (model["status"], model["component_offset_seconds"], model["rate"])
    print(out.name, len(result), "files", sum(s.startswith("unresolved") for s, _, _ in result.values()),
          "unresolved", round(time.monotonic() - start, 2), "seconds")
    return result


def compare(before, after, folder, output):
    files = sorted(folder.glob("*.mp4"))
    if not files:
        raise ValueError("No MP4 inputs")
    output.mkdir()
    original = sync(before, files, output / "baseline")
    revised = sync(after, files, output / "revised")
    if original.keys() != revised.keys():
        raise ValueError("Input coverage changed")
    for path, (status, start, rate) in original.items():
        new, position, speed = revised[path]
        if new != status or abs(position - start) > .000001 or abs(speed - rate) > 1e-8:
            print(Path(path).name, status, new, "change ms", round((position-start)*1000, 3),
                  "rate change ppm", round((speed-rate)*1e6, 3))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("before", "after", "folder", "output"):
        parser.add_argument(name, type=Path)
    compare(**vars(parser.parse_args()))
