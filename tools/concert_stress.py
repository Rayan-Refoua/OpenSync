"""Generate and score a deterministic four-hour OpenSync project (development only)."""
import argparse
import json
from pathlib import Path
import subprocess
import wave

import numpy as np
from scipy import signal


RATE = 16000
GATE = {"easy_recall": 1.0, "medium_recall": .8, "hard_recall": .5,
        "max_false_accepts": 0, "offset_limit_ms": 50, "hard_offset_limit_ms": 100}


def program(seconds, rng):
    n = seconds * RATE
    x = rng.standard_normal(n, dtype=np.float32)
    sos = signal.butter(2, (160, 3700), "bandpass", fs=RATE, output="sos").astype(np.float32)
    x = signal.sosfilt(sos, x)
    # Irregular speech-like pauses, transient activity, and changing spectral balance.
    for i in range(0, n, 3200):
        x[i:i+3200] *= rng.uniform(.03, .8)
    x += .38 * signal.sosfilt(signal.butter(2, 260, fs=RATE, output="sos").astype(np.float32), x)
    return x


def generate(root, seed, source):
    media = root / "media"
    media.mkdir(parents=True, exist_ok=False)
    rng = np.random.default_rng(seed)
    master = program(4550, rng)
    if source:
        ff = subprocess.run(["ffmpeg", "-v", "error", "-i", str(source), "-map", "0:a:0",
                             "-vn", "-ac", "1", "-ar", str(RATE), "-t", "440", "-f", "f32le", "-"],
                            capture_output=True, check=True)
        real = np.frombuffer(ff.stdout, dtype="<f4")
        if real.size:
            real = real * (.15 / max(float(np.std(real)), .001))
            for where in (1170, 2770):
                j = where * RATE
                master[j:j+real.size] = .25 * master[j:j+real.size] + real
    repeated = program(28, rng)
    for where in (505, 2830):
        master[where*RATE:(where+28)*RATE] = repeated
    rows = []

    def clip(name, tier, start, seconds, ppm=0, snr=60, delay=0, step=0, negative=False):
        filename = name + ".wav"
        knots = [[0, start + delay], [seconds, start + delay + seconds*(1+ppm/1e6)+step]]
        if step:
            t = seconds*.5
            knots[1:1] = [[t-.02, start+delay+(t-.02)*(1+ppm/1e6)],
                          [t+.02, start+delay+(t+.02)*(1+ppm/1e6)+step]]
        with wave.open(str(media / filename), "wb") as wav:
            wav.setparams((1, 2, RATE, 0, "NONE", "not compressed"))
            for first in range(0, seconds, 30):
                stop = min(seconds, first+30)
                t = np.arange(first*RATE, stop*RATE, dtype=np.float64)/RATE
                if name == "unrelated":
                    x = program(stop-first, rng)
                elif name == "silent":
                    x = np.zeros(t.size, dtype=np.float32)
                else:
                    u = np.interp(t, *np.asarray(knots).T)*RATE
                    idx = np.minimum(u.astype(np.int64), len(master)-2)
                    frac = u-idx
                    x = (master[idx]*(1-frac)+master[idx+1]*frac).astype(np.float32)
                if tier in ("medium", "hard") and not negative:
                    cutoff = 2600 if tier == "medium" else 1500
                    sos = signal.butter(2, (180, cutoff), "bandpass", fs=RATE, output="sos").astype(np.float32)
                    x = signal.sosfilt(sos, x)
                    echo = 910 if tier == "hard" else 470
                    x[echo:] += (.45 if tier == "hard" else .22)*x[:-echo]
                    x = np.tanh(1.8*x)*.55
                    if tier == "hard" and first == 0:
                        a, b = len(x)//3, len(x)//3+len(x)//10
                        x[a:b] *= .07
                if not negative and snr < 60:
                    x += rng.standard_normal(x.size, dtype=np.float32)*(np.std(x)*10**(-snr/20))
                wav.writeframes(np.clip(x*25000, -32768, 32767).astype("<i2").tobytes())
        rows.append({"name": filename, "tier": tier, "seconds": seconds, "truth_knots": knots,
                     "physical_start": start, "expected": "unresolved" if negative else "matched",
                     "clock_ppm": ppm, "noise_db": snr})

    clip("main_reference", "reference", 0, 3600)
    clip("rear_camera", "easy", 120.217, 3600, snr=24)
    clip("room_recorder", "medium", 305.372, 3600, ppm=35, snr=16, delay=.06)
    clip("distant_recorder", "hard", 650.191, 3600, ppm=-90, snr=4, delay=.12)
    for i, (start, seconds) in enumerate([(53.407, 15), (388.789, 22), (840.411, 45), (1500.787, 75), (3260.083, 130)]):
        clip(f"clean_{i}", "easy", start, seconds, snr=20)
    for i, (start, seconds) in enumerate([(265.133, 15), (1019.351, 26), (1235.197, 38), (2190.447, 81), (2965.429, 120)]):
        clip(f"room_{i}", "medium", start, seconds, ppm=75, snr=10, delay=.045)
    for i, (start, seconds) in enumerate([(733.283, 15), (1411.737, 24), (2433.313, 30), (3122.677, 54), (3400.129, 120)]):
        clip(f"distant_{i}", "hard", start, seconds, ppm=-250, snr=[2, 0, -2, -4, -6][i], delay=.16, step=.07 if i >= 2 else 0)
    clip("repeat_ambiguous", "negative", 507, 18, negative=True)
    clip("unrelated", "negative", 0, 30, negative=True)
    clip("silent", "negative", 0, 15, negative=True)
    (root / "truth.json").write_text(json.dumps({"seed": seed, "gate": GATE, "recordings": rows,
        "total_input_seconds": sum(r["seconds"] for r in rows), "optional_concert_audio": bool(source)}, indent=2))


def mapping(points, x):
    a = np.asarray(points, dtype=float)
    return np.interp(x, a[:, 0], a[:, 1])


def assess(root, project):
    truth = json.loads((root / "truth.json").read_text())
    gate = truth["gate"]
    data = json.loads(project.read_text(encoding="utf-8"))["payload"]
    records = {r["name"]: r for r in truth["recordings"]}
    models = {data["recordings"][m["recording"]]["name"]: m for m in data["timing_models"]}
    if set(models) != set(records):
        raise ValueError(f"project inventory differs from truth: {sorted(set(models) ^ set(records))}")
    anchor = models["main_reference.wav"]

    def knots(name, m):
        return m.get("timing_knots") or [[0, m["component_offset_seconds"]],
            [records[name]["seconds"], m["component_offset_seconds"]+m["rate"]*records[name]["seconds"]]]

    anchor_knots = np.array(knots("main_reference.wav", anchor))
    results = []
    for name, spec in records.items():
        m = models.get(name, {})
        same = m.get("component") == anchor["component"] and m.get("component_size", 0) > 1 and m.get("globally_resolved", False)
        accepted = same and not m.get("status", "").startswith("provisional")
        negative = spec["expected"] == "unresolved"
        if negative and m.get("status") == "unresolved_disconnected_group" and m.get("component_size", 0) > 1:
            accepted = True
        error = None
        if spec["tier"] == "reference":
            continue
        if accepted and not negative:
            t = np.linspace(0, min(spec["seconds"], 3600-spec["truth_knots"][0][1]-1), 9)
            expected = mapping(spec["truth_knots"], t)
            actual = mapping(anchor_knots[:, ::-1], mapping(knots(name, m), t))
            error = float(np.max(np.abs(actual-expected))*1000)
        limit = gate["hard_offset_limit_ms" if spec["tier"] == "hard" else "offset_limit_ms"]
        good = not accepted if negative else error is not None and error <= limit
        results.append({"name": name, "tier": spec["tier"], "status": m.get("status", "missing"),
                        "accepted": accepted, "max_acoustic_error_ms": error, "pass": good})
    summary = {tier: [sum(r["pass"] for r in results if r["tier"] == tier), sum(r["tier"] == tier for r in results)]
               for tier in ("easy", "medium", "hard", "negative")}
    false_accepts = summary["negative"][1] - summary["negative"][0]
    passed = (all(summary[t][0]/summary[t][1] >= gate[t+"_recall"] for t in ("easy", "medium", "hard"))
              and false_accepts <= gate["max_false_accepts"])
    report = {"pass": passed, "gate": gate, "tiers_passed_total": summary,
              "false_accepts": false_accepts, "results": results}
    profile = project.parent / "native-run-profile.json"
    if profile.exists():
        run = json.loads(profile.read_text(encoding="utf-8"))
        report["runtime_seconds"] = run["total_seconds"]
        report["discovery_work"] = run.get("discovery_work")
    (root / "assessment.json").write_text(json.dumps(report, indent=2))
    lines = ["# OpenSync concert stress assessment", "",
             f"**Overall result — {'PASS' if passed else 'FAIL'}**", "",
             f"{len(records)} recordings · {truth['total_input_seconds']:,} aggregate media seconds · seed {truth['seed']}",
             "", "| Tier | Correct | Required |", "|---|---:|---:|"]
    for tier in ("easy", "medium", "hard"):
        ok, total = summary[tier]
        lines.append(f"| {tier.title()} | {ok}/{total} | {gate[tier+'_recall']:.0%} |")
    lines.append(f"| False accepts | {false_accepts} | At most {gate['max_false_accepts']} |")
    if "runtime_seconds" in report:
        lines.extend(["", f"Runtime was {report['runtime_seconds']:.1f} seconds."])
    lines.extend(["", f"Maximum allowed acoustic error is {gate['offset_limit_ms']} ms for easy and medium clips and "
                  f"{gate['hard_offset_limit_ms']} ms for hard clips. Nine positions are sampled over each "
                  "reference overlap. Provisional proposals do not count as accepted.",
                  "", "| Recording | Tier | Status | Max error (ms) | Result |",
                  "|---|---|---|---:|---|"])
    for r in results:
        error = "—" if r["max_acoustic_error_ms"] is None else f"{r['max_acoustic_error_ms']:.2f}"
        lines.append(f"| {r['name']} | {r['tier']} | {r['status']} | {error} | {'Pass' if r['pass'] else 'Fail'} |")
    (root / "assessment.md").write_text("\n".join(lines) + "\n", encoding="utf-8")
    print(json.dumps(report, indent=2))
    return passed


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("output", type=Path)
    p.add_argument("--source", type=Path, help="optional real concert source read only")
    p.add_argument("--seed", type=int, default=72311)
    p.add_argument("--assess", type=Path, metavar="PROJECT")
    p.add_argument("--engine", type=Path, help="after generating, synchronize and score with this CLI")
    a = p.parse_args()
    if a.assess:
        raise SystemExit(0 if assess(a.output, a.assess) else 1)
    generate(a.output, a.seed, a.source)
    if a.engine:
        out = a.output.resolve()
        project = out / "project"
        sources = json.loads((out / "truth.json").read_text())["recordings"]
        with (out / "sync.log").open("wb") as log:
            subprocess.run([str(a.engine.resolve()), "sync", "--files", *[str(out / "media" / r["name"]) for r in sources],
                            "--output", str(project), "--mode", "clips", "--reference",
                            str(out / "media" / "main_reference.wav")],
                           stdout=log, stderr=subprocess.STDOUT, check=True)
        raise SystemExit(0 if assess(out, project / "OpenSync.opensync") else 1)
