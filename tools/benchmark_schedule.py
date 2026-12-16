"""Run OpenSync sync comparisons in isolated directories. No edits to sources."""
import argparse
import hashlib
import json
import os
import re
from pathlib import Path
import subprocess
import tempfile
from collections import Counter
from benchmark_sampling import ROOT, FINGERPRINT, eight_khz, run_profiled, read

def mixed_rate(base, replacements):
    """Experimental only. A 64 ms window and 8 ms hop keep both hash grids comparable."""
    original = FINGERPRINT.read_text()
    half = eight_khz(original)
    front = half[half.index("var halfBand"):half.index("func extractNativeFingerprints")]
    for symbol in ("fpPlan", "fpWindow", "selectFloat", "fingerprintSpectrum", "rankedSpectrum",
                   "fingerprintPreciseMagnitude", "FingerprintSamples", "fingerprintVariants",
                   "fingerprintFromSpectrum", "isFingerprintMaximum"):
        front = re.sub(r"\b" + symbol + r"\b", symbol + "Half", front)
    (base / FINGERPRINT.name).write_text(original + "\n" + front, encoding="utf-8")
    replacements[str(FINGERPRINT)] = str(base / FINGERPRINT.name)
    direct = FINGERPRINT.with_name("native_direct_fingerprint.go")
    marker = "h, alt, m := fingerprintVariants(j.samples,"
    source = direct.read_text()
    assert source.count(marker) == 1
    source = source.replace(marker, """extract := fingerprintVariants
                if records[j.record].Duration >= 60 {extract = fingerprintVariantsHalf}
                h, alt, m := extract(j.samples,""")
    (base / direct.name).write_text(source, encoding="utf-8")
    replacements[str(direct)] = str(base / direct.name)


def build(exe, profile, baseline, mixed):
    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp)
        replacements = {}
        if profile:
            main = ROOT / "cmd/opensync/main.go"
            source = main.read_text().replace('import (', 'import (\n "runtime/pprof"', 1)
            source = source.replace("func main() {", """func main() {
    f, errProfile := os.Create(os.Getenv("OPENSYNC_PROFILE"))
    if errProfile != nil { panic(errProfile) }
    defer f.Close()
    if errProfile = pprof.StartCPUProfile(f); errProfile != nil { panic(errProfile) }
    defer pprof.StopCPUProfile()""", 1)
            (base / main.name).write_text(source, encoding="utf-8")
            replacements[str(main)] = str(base / main.name)
        if baseline:
            for name in (
                "native_chronology_first", "native_distributed", "native_measure",
                "native_occupied_search", "native_pipeline", "native_profiles",
                "native_refinement", "native_short_search", "native_verify",
                "prepared_correlation", "native_fingerprint", "native_recovery",
                "native_direct_fingerprint", "native_direct_distributed", "observer", "distributed",
            ):
                package = "researchmatch" if name in {"prepared_correlation", "distributed"} else "autosync"
                rel = f"internal/{package}/{name}.go"
                local = base / f"{name}.go"
                local.write_bytes(subprocess.check_output(
                    ["git", "show", f"{baseline}:{rel}"], cwd=ROOT))
                replacements[str(ROOT / rel)] = str(local)
        if mixed:
            mixed_rate(base, replacements)
        path = base / "overlay.json"
        path.write_text(json.dumps({"Replace": replacements}))
        subprocess.run(["go","build","-overlay",path,"-o",exe,"./cmd/opensync"],cwd=ROOT,check=True)

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory",type=Path)
    parser.add_argument("media", type=Path)
    parser.add_argument("--files", type=Path, help="JSON array of absolute paths instead of directory scan")
    parser.add_argument("--concert", action="store_true", help="select the 18-recording concert subset")
    parser.add_argument("--profile",action="store_true")
    parser.add_argument("--mixed",action="store_true",help="test 8 kHz landmarks on long files, 16 kHz on short")
    parser.add_argument("--baseline",help="restore the changed engine files from this local git revision for the test")
    parser.add_argument("--exe",type=Path)
    parser.add_argument("--compare",type=Path)
    parser.add_argument("--repeat",type=int,default=1)
    args = parser.parse_args()
    if args.repeat < 1 or sum(bool(x) for x in (args.baseline, args.mixed, args.exe)) > 1:
        parser.error("use a positive repeat count and only one of --baseline, --mixed or --exe")
    root = args.directory.resolve()
    root.mkdir(parents=True,exist_ok=False)
    files = read(args.files) if args.files else sorted(str(p.resolve()) for p in args.media.iterdir()
              if p.suffix.lower() in {".mp4",".wav",".mp3",".mov",".mxf",".m4a"})
    if args.concert:
        pattern = re.compile(r"(Araghi C3 214[3-7]|C05(5[6-9]|6[0-7])|Hyperdeck 0002)\.mp4$", re.I)
        files = [p for p in files if pattern.search(Path(p).name)]
        if len(files) != 18:
            parser.error("the concert subset requires exactly 18 matching recordings")
    if not files:
        parser.error("no media selected")
    (root/"files.json").write_text(json.dumps(files))
    exe = args.exe or root/"engine.exe"
    if not args.exe:
        build(exe,args.profile,args.baseline,args.mixed)
    for i in range(args.repeat):
        out = root/str(i)
        env = dict(os.environ, OPENSYNC_PROFILE=str(root/f"{i}.pprof"))
        with (root/f"{i}.log").open("w") as log:
            peak = run_profiled([exe,"sync","--file-list",root/"files.json","--mode","chronological",
                                 "--original-audio","--output",out],log,env)
        metrics = read(out/"native-run-profile.json")
        payload = read(out/"OpenSync.opensync")["payload"]
        result = dict(peak_bytes=peak, seconds=metrics["total_seconds"], stages=metrics["stages"],
                      placements=dict(Counter(m["status"] for m in payload["timing_models"])),
                      work=metrics["verification_work"], discovery=metrics["discovery_work"],
                      xml=hashlib.sha256((out/"OpenSync.xml").read_bytes()).hexdigest())
        if args.compare:
            base = args.compare/"0"
            prior = read(base/"OpenSync.opensync")["payload"]
            result["changed_fields"] = sorted(k for k in set(prior)|set(payload) if prior.get(k)!=payload.get(k))
            result["xml_equal"] = (out/"OpenSync.xml").read_bytes()==(base/"OpenSync.xml").read_bytes()
        (root/f"{i}.json").write_text(json.dumps(result, indent=2))
        print(json.dumps(result),flush=True)

if __name__ == "__main__":
    main()
