"""Compare local GCC weights on gold synthetic audio and a reported real lead."""
import argparse
import json
from pathlib import Path
import time
import wave

import numpy as np

RATE = 16000


def samples(f, first, count):
    f.setpos(first)
    return np.frombuffer(f.readframes(count), dtype="<i2").astype(np.float64)


def measures(r, q):
    q -= q.mean()
    n = 1 << (len(r) + len(q) - 2).bit_length()
    cross = np.fft.rfft(r, n) * np.fft.rfft(q, n).conj()
    lags = len(r) - len(q) + 1
    integral = np.r_[0, r.cumsum()]
    squares = np.r_[0, np.square(r).cumsum()]
    means = integral[len(q):] - integral[:-len(q)]
    energy = squares[len(q):] - squares[:-len(q)] - means**2 / len(q)
    scale = np.sqrt(np.maximum(1, energy * np.dot(q, q)))
    mag = abs(cross)
    floor = max(1, mag.max() * 1e-8)
    for name, power in (("ncc", 0), ("gcc_0.5", .5), ("gcc_0.75", .75), ("phat", 1)):
        score = abs(np.fft.irfft(cross / np.maximum(mag, floor)**power, n)[:lags])
        if power == 0:
            score /= scale
        best = int(score.argmax())
        offset = float(best)
        if 0 < best < len(score)-1:
            left, center, right = score[best-1:best+2]
            curvature = left - 2*center + right
            if curvature < 0:
                offset += .5*(left-right)/curvature
        rest = np.r_[score[:max(0, best-160)], score[best+161:]]
        margin = score[best]/max(rest.max(), 1e-12)
        yield name, offset/RATE, float(margin)


def pair(reference, query, knots, gold):
    rows = []
    xs, ys = np.array(knots).T
    with wave.open(str(reference), "rb") as ref, wave.open(str(query), "rb") as clip:
        for f in (ref, clip):
            assert (f.getframerate(), f.getnchannels(), f.getsampwidth()) == (RATE, 1, 2)
        end = min(clip.getnframes()/RATE, xs[-1])-2.5
        points = np.linspace(2.5, end, min(9, max(1, int((end-2.5)/4.5)+1)))
        for center in points:
            q0 = round((center-2)*RATE)
            center = q0/RATE+2
            expected = float(np.interp(center, xs, ys)-center)
            r0 = round((q0/RATE + expected - .35)*RATE)
            count = round(4.7*RATE)
            if r0 < 0 or r0+count > ref.getnframes() or q0 < 0:
                continue
            q = samples(clip, q0, 4*RATE)
            measured = {}
            for name, lag, margin in measures(samples(ref, r0, count), q):
                found = (r0-q0)/RATE + lag
                measured[name] = {"offset": found, "peak_to_rival": margin,
                                  "absolute_error_ms": abs(found-expected)*1000 if gold else None}
            rows.append({"time": center, "expected_offset": expected if gold else None, "methods": measured})
    return rows


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("synthetic", type=Path)
    p.add_argument("output", type=Path)
    p.add_argument("--real-pcm", type=Path)
    a = p.parse_args()
    t = time.perf_counter()
    truth = json.loads((a.synthetic/"truth.json").read_text(encoding="utf-8"))
    media = a.synthetic/"media"
    rows = {}
    for r in truth["recordings"]:
        if r["tier"] != "reference" and r["expected"] == "matched":
            rows[r["name"]] = pair(media/"main_reference.wav", media/r["name"], r["truth_knots"], True)
    stats, clock = {}, {}
    for name in ("ncc", "gcc_0.5", "gcc_0.75", "phat"):
        values = [r["methods"][name]["absolute_error_ms"] for clip in rows.values() for r in clip]
        stats[name] = {"windows": len(values), "median_ms": float(np.median(values)),
                       "p95_ms": float(np.percentile(values,95)), "worst_ms": max(values),
                       "within_50ms": int(sum(v <= 50 for v in values))}
        errors = {}
        for item in truth["recordings"]:
            name_key = item["name"]
            gold = item.get("truth_knots", [])
            if name_key not in rows or len(gold) != 2 or len(rows[name_key]) < 3:
                continue
            x = np.array([r["time"] for r in rows[name_key]])
            y = np.array([r["methods"][name]["offset"] for r in rows[name_key]])
            # Report an affine fit error only when the observations span meaningful time.
            if np.ptp(x) >= 30:
                slope = np.polyfit(x-x[0], y, deg=1)[0]
                target = (gold[1][1]-gold[0][1])/(gold[1][0]-gold[0][0])-1
                errors[name_key] = float(abs(slope-target)*1e6)
        clock[name] = errors
    report = {"synthetic":stats,"windows":rows,"clock_absolute_error_ppm":clock}
    controls = {}
    for name, offset, duration in [("repeat_ambiguous.wav", 507, 18), ("repeat_ambiguous.wav", 2832, 18),
                                    ("unrelated.wav", 700, 30)]:
        controls[f"{name} at {offset}"] = pair(media/"main_reference.wav",media/name,
                                               [(0,offset),(duration,offset+duration)],False)
    report["controls"] = controls
    if a.real_pcm:
        report["real_C0561"] = pair(a.real_pcm/"hyperdeck_full.wav", a.real_pcm/"c0561.wav",
                                    [(0,1116.27),(37.4,1153.67)], False)
    report["runtime_seconds"] = time.perf_counter()-t
    a.output.write_text(json.dumps(report, indent=2), encoding="utf-8")


if __name__ == "__main__":
    main()
