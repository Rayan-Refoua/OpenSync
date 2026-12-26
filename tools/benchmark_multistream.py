"""Run an OpenSync CLI against controlled multistream video fixtures."""
import argparse
import json
import pathlib
import subprocess
import time

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cli", type=pathlib.Path)
    parser.add_argument("root", type=pathlib.Path)
    parser.add_argument("--cache", action="store_true")
    parser.add_argument("--baseline", action="store_true", help="Expect old stream-zero behavior")
    args = parser.parse_args()
    args.root.mkdir(parents=True, exist_ok=True)
    ref = args.root / "master.wav"
    def ff(*opts):
        subprocess.run(["ffmpeg", "-v", "error", "-nostdin", "-n", *opts], check=True)

    if not ref.exists():
        ff("-f", "lavfi", "-i", "anoisesrc=r=48000:d=64:seed=743:c=pink",
           "-af", "volume='0.25+0.18*sin(5*t)+0.06*sin(17*t)':eval=frame", ref)
    for name, streams in {"dead": [1, 1, 0], "live": [0, 2],
                          "unrelated": [1, 2], "silent": [1, 1],
                          "single": [0]}.items():
        video = args.root / (name + ".mov")
        if not video.exists():
            ff("-ss", "13.25", "-i", ref, "-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono",
               "-f", "lavfi", "-i", "anoisesrc=r=48000:seed=21", "-f", "lavfi",
               "-i", "color=s=160x90:r=25", "-map", "3:v",
               *(arg for s in streams for arg in ("-map", f"{s}:a")),
               "-t", "32", "-c:v", "mpeg4", "-c:a", "pcm_s16le", video)
        out = args.root / f"{args.cli.stem}-{name}-{time.time_ns()}"
        start = time.perf_counter()
        run = subprocess.run([args.cli, "sync", "--files", ref, video,
                              "--output", out, *(["--cache"] if args.cache else [])],
                             stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        log = run.stdout.decode(errors="replace")
        print(name, round(time.perf_counter()-start, 3), out.name,
              [s for s in log.splitlines() if "UNRESOLVED" in s or "VERIFY" in s], flush=True)
        if run.returncode:
            raise RuntimeError(log[-1000:])
        payload = json.loads((out / "OpenSync.opensync").read_text(encoding="utf-8"))["payload"]
        recordings = payload["recordings"]
        camera = next(i for i, r in enumerate(recordings) if r["name"] == video.name)
        models = {m["recording"]: m for m in payload["timing_models"]}
        cam, master = models[camera], models[1-camera]
        expected = name in ("live", "single") or (name == "dead" and not args.baseline)
        if (cam["component"] == master["component"]) != expected:
            raise ValueError(f"{name}: unexpected grouping")
        if expected:
            delta = cam["component_offset_seconds"] - master["component_offset_seconds"]
            if abs(delta - 13.25) > .001:
                raise ValueError(f"{name}: wrong alignment {delta}")
        stream = recordings[camera].get("analysis_stream", 0)
        if stream != (0 if args.baseline else {"dead": 2, "unrelated": 1}.get(name, 0)):
            raise ValueError(f"{name}: unexpected stream {stream}")

if __name__ == "__main__":
    main()
