"""Repeat native engine and desktop regressions, including FFmpeg integration."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--race", action="store_true", help="requires CGO and a race-enabled Go toolchain")
    parser.add_argument("--race-only", action="store_true")
    args = parser.parse_args()
    env = dict(os.environ, OPENSYNC_INTEGRATION="1")
    if args.race or args.race_only:
        race_tests()
    if args.race_only:
        return
    for folder in (ROOT, ROOT / "desktop"):
        for action in ("test", "vet"):
            subprocess.run(["go", action, "./..."], cwd=folder, env=env, check=True)
    tests = sorted((ROOT / "desktop/frontend").glob("*.test.js"))
    subprocess.run(["node", "--test", *tests], cwd=ROOT, check=True)
    subprocess.run(["git", "diff", "--check"], cwd=ROOT, check=True)


def race_tests():
    with tempfile.TemporaryDirectory() as work:
        flags = []
        # Older TDM GCC lacks three Windows imports needed by the race
        # detector. Generate an import library in GNU format for tests only.
        if os.name == "nt" and shutil.which("dlltool") and "tdm-gcc" in (shutil.which("gcc") or "").lower():
            spec = Path(work) / "sync.def"
            lib = Path(work) / "libsync.a"
            spec.write_text("LIBRARY api-ms-win-core-synch-l1-2-0.dll\nEXPORTS\n"
                            "WaitOnAddress\nWakeByAddressAll\nWakeByAddressSingle\n")
            subprocess.run(["dlltool", "-d", spec, "-l", lib], cwd=work, check=True)
            flags = ["-ldflags", f"-extldflags={lib.as_posix()}"]
        subprocess.run([
            "go", "test", "-race", *flags, "./internal/autosync", "./internal/researchmatch",
            "-run", "ChronologyEndpoints|ShortPartition|ScreenPreserves|SharedReference|Occupancy|RankedSpectrum|ProgressiveDraft|EnvelopeBuckets|Distributed",
        ], cwd=ROOT, check=True)


if __name__ == "__main__":
    main()
