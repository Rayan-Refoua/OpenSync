"""A/B the native landmark front end at 16 and 8 kHz using Go overlays."""
import argparse
import ctypes
from ctypes import wintypes
import json
import os
import re
from pathlib import Path
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
FINGERPRINT = ROOT / "internal/autosync/native_fingerprint.go"
PIPELINE = ROOT / "internal/autosync/native_pipeline.go"

DECIMATE = r"""
var halfBand = func() [31]float64 {
    var kernel [31]float64
    var total float64
    for i := range kernel {
        k := float64(i-15)
        weight := .46
        if k != 0 { weight = math.Sin(.46*math.Pi*k)/(math.Pi*k) }
        kernel[i] = weight*(.54-.46*math.Cos(2*math.Pi*float64(i)/30))
        total += kernel[i]
    }
    for i := range kernel { kernel[i] /= total }
    return kernel
}()

func decimateFingerprintPCM(input []int16) []int16 {
    output := make([]int16,len(input)/2)
    for i := range output {
        var sample float64
        for k, w := range halfBand {
            at := 2*i + k - 15
            if at >= 0 && at < len(input) { sample += float64(input[at])*w }
        }
        output[i] = int16(math.Round(max(-32768,min(32767,sample))))
    }
    return output
}
"""


def eight_khz(source):
    first = source.index("var fpPlan,")
    end = source.index("func extractNativeFingerprints")
    front = source[first:end]
    # Keep the original 64 ms window, 8 ms hop, and frequency bin spacing.
    front = front.replace(" / 512)", " / 256)")
    constants = {"1024": "512", "513": "257", "128": "64", "16000": "8000", "385": "241", "384": "240"}
    front = re.sub(r"\b(?:1024|513|128|16000|385|384)\b", lambda match: constants[match[0]], front)
    call = "func fingerprintVariants(samples []int16, startSeconds float64) ([]Fingerprint, []Fingerprint, FingerprintMetrics) {"
    assert front.count(call) == 1
    front = front.replace(call, call + "\n\tsamples = decimateFingerprintPCM(samples)")
    return (source[:first] + DECIMATE + front + source[end:]).replace("native-fingerprint-v2", "research-fingerprint-8k-v1")


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def run_profiled(cmd, log, env):
    peak = None
    with subprocess.Popen(cmd, cwd=ROOT, env=env, stdout=log, stderr=subprocess.STDOUT) as process:
        if os.name == "nt":
            class Counters(ctypes.Structure):
                _fields_ = [("size", wintypes.DWORD), ("faults", wintypes.DWORD)] + [
                    (name, ctypes.c_size_t) for name in ("peak_rss", "rss", "peak_paged", "paged",
                                                        "peak_nonpaged", "nonpaged", "pagefile", "peak_pagefile")]
            open_process = ctypes.windll.kernel32.OpenProcess
            open_process.argtypes = [wintypes.DWORD, wintypes.BOOL, wintypes.DWORD]
            open_process.restype = wintypes.HANDLE
            close_handle = ctypes.windll.kernel32.CloseHandle
            close_handle.argtypes = [wintypes.HANDLE]
            measure = ctypes.windll.psapi.GetProcessMemoryInfo
            measure.argtypes = [wintypes.HANDLE, ctypes.POINTER(Counters), wintypes.DWORD]
            handle = open_process(0x0410, False, process.pid)
            if handle:
                try:
                    counters = Counters()
                    counters.size = ctypes.sizeof(counters)
                    while process.poll() is None:
                        if measure(handle, ctypes.byref(counters), counters.size):
                            peak = max(peak or 0, counters.peak_rss)
                        time.sleep(.2)
                finally:
                    close_handle(handle)
        if process.wait():
            raise RuntimeError(f"{Path(cmd[0]).name} exited {process.returncode}, see {log.name}")
    return peak


def ranked(pair_rows, names, expected):
    ref, query, offset = expected
    matches = []
    for p in pair_rows:
        r, q = names[p["reference"]], names[p["query"]]
        scale = 1 if (r, q) == (ref, query) else -1 if (q, r) == (ref, query) else 0
        if scale:
            matches.extend(i for i, c in enumerate(p["candidates"], 1) if abs(scale*c["offset"]-offset) <= .5)
    return min(matches, default=None)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("synthetic", type=Path)
    ap.add_argument("output", type=Path)
    ap.add_argument("--real-project", type=Path)
    ap.add_argument("--real-media", type=Path, help="relocate missing project sources by unique basename")
    ap.add_argument("--only-real", action="store_true")
    ap.add_argument("--resume", action="store_true", help="reuse completed comparison rows and keep failed logs")
    a = ap.parse_args()
    a.output = a.output.resolve()
    a.output.mkdir(parents=True, exist_ok=a.resume)
    truth = read(a.synthetic / "truth.json")
    files = [str((a.synthetic / "media" / r["name"]).resolve()) for r in truth["recordings"]]
    targets = [("main_reference.wav", r["name"], r["truth_knots"][0][1])
               for r in truth["recordings"] if r["tier"] != "reference" and r["expected"] == "matched"]
    corpora = [("synthetic", files, targets, ["--mode", "clips", "--reference", files[0]])]
    if a.real_project:
        p = read(a.real_project)["payload"]
        records = p["recordings"]
        anchors = [(records[e["reference"]]["name"], records[e["query"]]["name"], e["selected"]["offset"])
                   for e in p["validated_relations"] if e and e["selected"]]
        media = [Path(r["source"]) for r in records]
        if a.real_media:
            matches = {}
            for file in a.real_media.rglob("*"):
                if file.is_file():
                    matches.setdefault(file.name.casefold(), []).append(file.resolve())
            media = [path if path.is_file() else (matches[path.name.casefold()][0]
                     if len(matches.get(path.name.casefold(), [])) == 1 else path) for path in media]
        missing = [path.name for path in media if not path.is_file()]
        if missing:
            ap.error(f"{len(missing)} saved real sources could not be resolved: {', '.join(missing[:6])}")
        if any(r.get("source_bytes") and r["source_bytes"] != path.stat().st_size for r, path in zip(records, media)):
            ap.error("real recording size differs from saved project")
        corpora.append(("real", [str(path) for path in media], anchors,
                        ["--mode", "chronological"]))
    if a.only_real:
        if not a.real_project:
            ap.error("--only-real requires --real-project")
        corpora = corpora[1:]

    pipeline = PIPELINE.read_text(encoding="utf-8")
    anchor = '\n\tstages["candidate_discovery_seconds"] = time.Since(stage).Seconds()'
    assert pipeline.count(anchor) == 1
    pipeline = pipeline.replace(anchor, anchor + '''
    names := make([]string,len(records))
    for i,r := range records { names[i] = r.Name }
    if err := writeJSON(filepath.Join(o.Output,"research-discovery.json"),map[string]any{"names":names,"pairs":pairs}); err != nil { return err }
''')
    marker = 'if o.Stage == "discover" {'
    assert pipeline.count(marker) == 1
    pipeline = pipeline.replace(marker, 'if o.Stage == "discover" || os.Getenv("OPENSYNC_RESEARCH_DISCOVERY_ONLY") == "1" {')
    results = a.output / "comparison.json"
    summary = read(results) if a.resume and results.exists() else {}
    with tempfile.TemporaryDirectory(prefix="opensync-sampling-") as tmp:
        root = Path(tmp)
        for kind in ("16k", "8k"):
            replacement = root / "pipeline.go"
            replacement.write_text(pipeline, encoding="utf-8")
            files_map = {str(PIPELINE): str(replacement)}
            if kind == "8k":
                fp = root / "fingerprint.go"
                fp.write_text(eight_khz(FINGERPRINT.read_text(encoding="utf-8")), encoding="utf-8")
                files_map[str(FINGERPRINT)] = str(fp)
            overlay, exe = root / "overlay.json", root / f"sampling-{kind}.exe"
            overlay.write_text(json.dumps({"Replace": files_map}), encoding="utf-8")
            subprocess.run(["go", "build", "-overlay", str(overlay), "-o", str(exe), "./cmd/opensync"], cwd=ROOT, check=True)
            for name, media, expected, flags in corpora:
                key = f"{name}-{kind}"
                if key in summary:
                    continue
                run = a.output / key
                attempt = 1
                while run.exists():
                    attempt += 1
                    run = a.output / f"{key}-attempt{attempt}"
                run.mkdir()
                print(f"Running {run.name}", flush=True)
                with (run / "sync.log").open("wb") as log:
                    peak = run_profiled([str(exe), "sync", "--files", *media, "--output", str(run / "project"),
                                         "--original-audio", *flags], log,
                                        os.environ | {"OPENSYNC_RESEARCH_DISCOVERY_ONLY": "1" if name == "real" else "0"})
                profile = read(run / "project/native-run-profile.json")
                rows = read(run / "project/research-discovery.json")
                ranks = [ranked(rows["pairs"], rows["names"], item) for item in expected]
                summary[key] = {
                    "artifact_folder": run.name,
                    "targets": len(expected), "recall_counts": {k: sum(r is not None and r <= k for r in ranks)
                                                                for k in (1, 5, 10)},
                    "missed": [q for (_, q, _), r in zip(expected, ranks) if r is None],
                    "discovery_work": profile["discovery_work"], "stages": profile["stages"],
                    "total_seconds": profile["total_seconds"],
                    "peak_process_working_set_bytes": peak,
                }
                results.write_text(json.dumps(summary, indent=2), encoding="utf-8")


if __name__ == "__main__":
    main()
