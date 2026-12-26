"""Controlled multi-input matching tests. Every run writes a fresh project."""
import argparse
import json
from pathlib import Path
import subprocess
import time

def ff(*args):
    subprocess.run(["ffmpeg", "-nostdin", "-v", "error", "-n", *args], check=True)

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cli", type=Path)
    parser.add_argument("root", type=Path)
    parser.add_argument("--baseline", action="store_true")
    parser.add_argument("--cache", action="store_true")
    args = parser.parse_args()
    args.root.mkdir(parents=True, exist_ok=True)
    ref = args.root / "master.wav"
    if not ref.exists():
        ff("-f", "lavfi", "-i", "anoisesrc=r=48000:d=112:seed=743:c=pink",
           "-af", "volume='0.25+0.18*sin(5*t)+0.06*sin(17*t)':eval=frame", ref)
    failures = []
    for name, sources in {"live": [0, 1], "hidden": [1, 0], "conflict": [1, 0, 2],
                          "unrelated": [1, 4], "cancel": [], "buried": [], "single": [1],
                          "late": [1, 5]}.items():
        video = args.root / (name + ".mov")
        if not video.exists():
            maps = [arg for s in sources for arg in ("-map", f"{s}:a")]
            if not sources:
                other = "[0:a]asplit=2[a][b];[b]volume=-1[c];[a][c]" if name == "cancel" else "[0:a]volume=0.005[a];[1:a][a]"
                maps = ["-filter_complex", other+"join=inputs=2:channel_layout=stereo[m]", "-map", "[m]"]
            ff("-ss", "13.25", "-i", ref, "-f", "lavfi", "-i", "anoisesrc=r=48000:seed=21",
               "-ss", "62.5", "-i", ref, "-f", "lavfi", "-i", "color=s=160x90:r=25",
               "-f", "lavfi", "-i", "anoisesrc=r=48000:seed=77",
               "-itsoffset", "2", "-ss", "13.25", "-i", ref, "-map", "3:v", *maps,
               "-t", "32", "-c:v", "mpeg4", "-c:a", "pcm_s16le", video)
        out = args.root / f"{args.cli.stem}-{name}-{time.time_ns()}"
        start = time.perf_counter()
        run = subprocess.run([args.cli, "sync", "--files", ref, video,
                              "--output", out, *(["--cache"] if args.cache else [])],
                             stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        log = run.stdout.decode(errors="replace")
        if run.returncode:
            raise RuntimeError(log[-1000:])
        data = json.loads((out / "OpenSync.opensync").read_text(encoding="utf-8"))["payload"]
        camera = next(i for i, r in enumerate(data["recordings"]) if r["name"] == video.name)
        models = {m["recording"]: m for m in data["timing_models"]}
        cam, master = models[camera], models[1-camera]
        matched = cam["component"] == master["component"]
        delta = cam["component_offset_seconds"] - master["component_offset_seconds"]
        expected = name == "live" or (not args.baseline and name in ("hidden", "cancel", "buried"))
        extra = [s for s in log.splitlines() if s.startswith("INPUT RETRY")]
        print(name, round(time.perf_counter()-start, 3), round(delta, 6) if matched else "-", extra, flush=True)
        if expected != matched or (matched and abs(delta-13.25) > .001) or (extra and name in ("live","single","late")):
            failures.append(name)
        if not args.baseline and name in ("hidden", "buried", "cancel"):
            recovered = data["recordings"][camera].get("recovery_input", {})
            if name == "hidden" and recovered.get("stream") != 1:
                failures.append("saved stream")
            if name != "hidden" and recovered.get("channel") not in (1, 2):
                failures.append("saved channel")
            subprocess.run([args.cli, "export", out / "OpenSync.opensync", "--output",
                            out / "reopened"], stdout=subprocess.PIPE, check=True)

    def group(tag, clips, *options):
        out = args.root / f"{args.cli.stem}-{tag}-{time.time_ns()}"
        run = subprocess.run([args.cli, "sync", "--files", ref, *clips, "--output", out,
                              *(["--cache"] if args.cache else []), *options],
                             stdout=subprocess.PIPE, stderr=subprocess.STDOUT, check=True)
        data = json.loads((out / "OpenSync.opensync").read_text(encoding="utf-8"))["payload"]
        starts = {data["recordings"][m["recording"]]["name"]: (m["component"],m["component_offset_seconds"])
                  for m in data["timing_models"]}
        print(tag, starts)
        return starts, run.stdout
    # A separate, longer camera is already aligned with the master.
    anchor = args.root / "anchor.mov"
    if not anchor.exists():
        ff("-ss", "4", "-i", ref, "-f", "lavfi", "-i", "color=s=160x90:r=25",
           "-map", "1:v", "-map", "0:a", "-t", "96", "-c:v", "mpeg4", "-c:a", "pcm_s16le", anchor)
    starts, log = group("group", [anchor, args.root / "hidden.mov"])
    base, zero = starts["master.wav"]
    for clip, expected in (("anchor.mov", 4), ("hidden.mov", 13.25)):
        component, pos = starts[clip]
        if args.baseline and clip == "hidden.mov":
            if component == base:
                failures.append("group baseline")
        elif component != base or abs(pos-zero-expected) > .001:
            failures.append("group "+clip)
    starts, log = group("disabled", [args.root / "hidden.mov"], "--recovery", "off")
    if b"INPUT RETRY" in log or starts["master.wav"][0] == starts["hidden.mov"][0]:
        failures.append("recovery off")
    if failures:
        raise ValueError(f"Unexpected results for {failures}")

if __name__ == "__main__":
    main()
