"""Isolated Windows compiler / FFT experiments. Never installs the CLI."""

import argparse
import hashlib
import json
import os
import subprocess
import sys
import urllib.request
import zipfile
from collections import Counter
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def audit_windows(payload):
    """Keep distinct observation roles and repeated windows separate."""
    windows = {}
    seen = Counter()
    for pair in payload.get("validated_relations", []):
        prefix = pair["reference"], pair["query"]
        profile = pair.get("multilevel_profile") or {}
        validation = pair.get("validation") or {}
        for role in ("audit", "selection", "training", "validation"):
            group = (
                validation.get("observations")
                if role == "validation"
                else profile.get(role)
            )
            for m in group or []:
                if m is None:
                    continue
                key = (*prefix, role, m["query_time"], m["window"])
                seen[key] += 1
                windows[(*key, seen[key])] = m
    return windows


def compare_windows(a, b):
    left, right = audit_windows(a), audit_windows(b)
    counters = Counter()
    for key in left.keys() & right.keys():
        role = key[2]
        counters[role + ".common"] += 1
        for field in (
            "supported",
            "passes",
            "precise",
            "phase_agrees",
            "search_radius",
        ):
            if left[key].get(field) != right[key].get(field):
                counters[role + "." + field] += 1
    for key in left.keys() - right.keys():
        counters[key[2] + ".removed"] += 1
    for key in right.keys() - left.keys():
        counters[key[2] + ".added"] += 1
    return dict(sorted(counters.items()))


def compare_projects(base, trial):
    def payload(directory):
        return json.loads(
            (directory / "0/OpenSync.opensync").read_text(encoding="utf-8")
        )["payload"]

    a, b = payload(base), payload(trial)
    if [r["id"] for r in a.get("recordings", [])] != [
        r["id"] for r in b.get("recordings", [])
    ]:
        raise ValueError("recording identities or ordering differ")
    changed = Counter()
    worst = [0.0, ""]
    categories = Counter()
    samples = []

    def visit(x, y, path):
        if x == y:
            return
        if isinstance(x, dict) and isinstance(y, dict):
            for key in sorted(x.keys() | y.keys()):
                if key not in x or key not in y:
                    changed["keys"] += 1
                else:
                    visit(x[key], y[key], path + "/" + key)
        elif isinstance(x, list) and isinstance(y, list):
            if len(x) != len(y):
                changed["length"] += 1
            for i, (l, r) in enumerate(zip(x, y)):
                visit(l, r, path + "/" + str(i))
        elif type(x) in (int, float) and type(y) in (int, float):
            gap = abs(x - y)
            changed["roundoff" if gap <= 1e-8 else "numeric"] += 1
            if gap > 1e-8:
                categories[path.split("/")[-1]] += 1
            if gap > worst[0]:
                worst[:] = gap, path
        else:
            changed["other"] += 1
            categories[path.split("/")[-1]] += 1
            if len(samples) < 4:
                samples.append([path, str(x)[:60], str(y)[:60]])

    visit(a, b, "")

    def changes(rows, keys):
        def index(payload):
            return {tuple(row[k] for k in keys): row for row in payload.get(rows, [])}

        before, after = index(a), index(b)
        return {
            "added": sorted(after.keys() - before.keys()),
            "removed": sorted(before.keys() - after.keys()),
            "modified": sorted(
                k for k in before.keys() & after.keys() if before[k] != after[k]
            ),
        }

    report = {
        "counts": dict(changed),
        "largest": worst,
        "models_equal": a["timing_models"] == b["timing_models"],
        "matched_windows": compare_windows(a, b),
        "timing_models": changes("timing_models", ["recording"]),
        "validated_relations": changes("validated_relations", ["reference", "query"]),
        "fields": categories.most_common(12),
        "examples": samples,
    }
    (trial / "delta.json").write_text(json.dumps(report, indent=2))
    print(
        trial.name,
        report["counts"],
        "timing models identical:",
        report["models_equal"],
        flush=True,
    )


def overlay(work, flags):
    replacements = {}

    def replace(name, src):
        if (ROOT / name).exists() and src == (ROOT / name).read_text():
            raise RuntimeError("overlay no longer matches " + name)
        file = work / Path(name).name
        file.write_text(src, encoding="utf-8")
        replacements[str(ROOT / name)] = str(file)

    if "pffft" in flags:
        repo = work.parent / "pffft-src"
        pin = "4d219e1fa29609b74b6026aa41b902b91d67db1c"
        if not repo.exists():
            subprocess.run(
                ["git", "clone", "https://github.com/marton78/pffft.git", repo],
                check=True,
            )
            subprocess.run(["git", "checkout", "--detach", pin], cwd=repo, check=True)
        if subprocess.check_output(
            ["git", "rev-parse", "HEAD"], cwd=repo, text=True
        ).strip() != pin or subprocess.check_output(
            ["git", "status", "--porcelain"], cwd=repo
        ):
            raise ValueError("unexpected PFFFT revision or edits")
        subprocess.run(
            [
                "gcc",
                "-O3",
                "-DNDEBUG",
                "-mavx2",
                "-mfma",
                "-DPFFFT_STATIC_DEFINE",
                "-shared",
                "-Iinclude/pffft",
                "-Isrc",
                "src/pffft_double.c",
                "src/pffft_common.c",
                "src/pffft.c",
                "-x",
                "c",
                ROOT / "tools/pffft_adapter.c.txt",
                "-o",
                work / "pf.dll",
            ],
            cwd=repo,
            check=True,
        )
        file = "internal/dsp/fft.go"
        replace(
            file, (ROOT / file).read_text().replace("func FFT(", "func portableFFT(")
        )
        src = (
            (ROOT / "tools/fftw_windows.go.txt")
            .read_text()
            .replace("libfftw3-3.dll", "pf.dll")
            .replace("fftw_plan_dft_1d", "bench_plan_new")
            .replace("fftw_execute_dft", "bench_exec")
            .replace(
                "uintptr(n),uintptr(ptr),uintptr(ptr),^uintptr(0),64", "uintptr(n)"
            )
            .replace("MIN_FFT", "4096")
        )
        replace("internal/dsp/bench_pffft_windows.go", src)
    if "fftw" in flags:
        archive = work.parent / "fftw.zip"
        if not archive.exists():
            urllib.request.urlretrieve(
                "https://fftw.org/pub/fftw/fftw-3.3.5-dll64.zip", archive
            )
        if (
            hashlib.sha256(archive.read_bytes()).hexdigest()
            != "cfd88dc0e8d7001115ea79e069a2c695d52c8947f5b4f3b7ac54a192756f439f"
        ):
            raise ValueError("unexpected FFTW archive")
        with zipfile.ZipFile(archive) as z:
            for name in ("libfftw3-3.dll", "COPYING", "COPYRIGHT"):
                (work / name).write_bytes(z.read(name))
        file = "internal/dsp/fft.go"
        replace(
            file, (ROOT / file).read_text().replace("func FFT(", "func portableFFT(")
        )
        backend = (
            (ROOT / "tools/fftw_windows.go.txt")
            .read_text()
            .replace("MIN_FFT", "4096" if "large" in flags else "256")
        )
        if "smooth" in flags:
            file = "internal/dsp/fft_arbitrary.go"
            src = (
                (ROOT / file)
                .read_text()
                .replace("if n&(n-1) == 0 {", "if n>=256 || n&(n-1) == 0 {")
            )
            replace(file, src)
            backend = backend.replace(
                "n<4096 || n&(n-1)!=0", "n<256 || (n<4096 && n&(n-1)==0)"
            )
        replace("internal/dsp/bench_fftw_windows.go", backend)
    if "plans" in flags:
        file = "internal/dsp/fft_plan.go"
        replace(
            file,
            (ROOT / file)
            .read_text()
            .replace(
                "for i, j := range p.reverse {",
                "if len(data)>=256 {return FFT(data)}\n\tfor i, j := range p.reverse {",
            ),
        )
    if "valid" in flags:
        file = "internal/researchmatch/prepared_correlation.go"
        src = (ROOT / file).read_text()
        src = src.replace(
            "nextPow2(len(reference) + len(q.query) - 1)",
            "nextPow2(max(len(reference),len(q.query)))",
        )
        src = src.replace(
            "inverseProduct(a, spectrum, a, len(reference)+queryLength-1)",
            "inverseProduct(a, spectrum, a, len(reference))",
        )
        replace(file, src)
    if "gate" in flags:
        file = "internal/autosync/native_refinement.go"
        marker = "a.computeTasks(len(jobs), measureJob)"
        src = (ROOT / file).read_text()
        assert src.count(marker) == 1
        replace(
            file,
            src.replace(
                marker,
                """n:=len(schedules[0])
        a.computeTasks(n,measureJob)
        precise:=0
        for _,m:=range measurements[:n]{if m!=nil && m.Precise {precise++}}
        required:=2
        if overlap>=30 {required=3}
        if precise>=required { a.computeTasks(len(jobs)-n,func(i int){measureJob(i+n)}) }""",
            ),
        )
    if "anchors" in flags:
        # Counterfactual: use strong independent priors before distributed
        # recovery. Retain every prior during the final pass.
        file = "internal/autosync/native_profiles.go"
        marker = 'folder := filepath.Join(out, "multilevel-profile-native-v2")'
        src = (ROOT / file).read_text()
        assert src.count(marker) == 1
        replace(
            file,
            src.replace(
                marker,
                """if earlier==nil {
            anchored:=pairs[:0]
            for _,p:=range pairs {
                for _,c:=range p.Candidates {
                    if c.Strength>0 {anchored=append(anchored,p);break}
                }
            }
            pairs=anchored
        }
        """
                + marker,
            ),
        )
    if "narrow" in flags:
        # Ablation only: quantify the cost and lost evidence of limiting
        # full-reference fallback to corroborated short priors.
        file = "internal/autosync/native_profiles.go"
        src = (ROOT / file).read_text()
        marker = "if !validated {"
        assert src.count(marker) == 1
        replace(
            file,
            src.replace(
                marker,
                """strong:=false
            for _,c:=range pair.Candidates {if c.Strength>0 {strong=true}}
            if !validated && strong {""",
            ),
        )
    path = work / "overlay.json"
    path.write_text(json.dumps({"Replace": replacements}))
    return path


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("out", type=Path)
    p.add_argument("media", type=Path)
    p.add_argument(
        "variants",
        nargs="+",
        help="e.g. v1 v3 pgo fftw-large-smooth pffft gate anchors narrow",
    )
    p.add_argument("--pgo", type=Path)
    p.add_argument("--full", action="store_true")
    p.add_argument("--report", action="store_true")
    p.add_argument("--base", default="v1")
    args = p.parse_args()
    out = args.out.resolve()
    for variant in args.variants:
        if not variant.replace("-", "").isalnum():
            p.error("expected a variant name")
        flags = variant.split("-")
        allowed = {
            "v1",
            "v2",
            "v3",
            "v4",
            "pgo",
            "fftw",
            "pffft",
            "large",
            "valid",
            "smooth",
            "plans",
            "anchors",
            "gate",
            "narrow",
        }
        if (
            set(flags) - allowed
            or {"anchors", "narrow"} <= set(flags)
            or {"fftw", "pffft"} <= set(flags)
            or len(set(flags) & {"v1", "v2", "v3", "v4"}) > 1
        ):
            p.error("unknown or conflicting settings: " + variant)
        if set(flags) & {"plans", "large"} and "fftw" not in flags:
            p.error("plans and large require fftw")
        if "smooth" in flags and not {"fftw", "large"} <= set(flags):
            p.error("smooth requires fftw-large")
        if "pgo" in flags and not (args.pgo or args.report):
            p.error("pgo requires --pgo FILE")
        if args.report:
            compare_projects(out / args.base, out / variant)
            continue
        if variant != args.base:
            manifest = json.loads((out / args.base / "0.json").read_text())
            expected = manifest["discovery"]
            if not (out / args.base / "files.json").exists() or not expected:
                p.error("baseline input manifest or discovery data missing")
        work = out / (variant + "-build")
        work.mkdir(parents=True, exist_ok=False)
        env = dict(
            os.environ,
            GOAMD64=next((v for v in flags if v in ("v1", "v2", "v3", "v4")), "v1"),
        )
        exe = work / "engine.exe"
        cmd = [
            "go",
            "build",
            "-pgo=" + (str(args.pgo.resolve()) if "pgo" in flags else "off"),
        ]
        cmd.append("-overlay=" + str(overlay(work, flags)))
        subprocess.run(
            cmd + ["-o", exe, "./cmd/opensync"], cwd=ROOT, env=env, check=True
        )
        run = [
            sys.executable,
            ROOT / "tools/benchmark_schedule.py",
            out / variant,
            args.media.resolve(),
            "--exe",
            exe,
        ]
        if not args.full:
            run.append("--concert")
        if variant != args.base:
            run.extend(
                [
                    "--compare",
                    out / args.base,
                    "--files",
                    out / args.base / "files.json",
                ]
            )
        subprocess.run(run, check=True, stdout=subprocess.DEVNULL)
        result = json.loads((out / variant / "0.json").read_text())
        if variant != args.base:
            compare_projects(out / args.base, out / variant)
        print(
            variant,
            round(result["seconds"], 3),
            result["peak_bytes"],
            result.get("changed_fields"),
            result.get("xml_equal"),
            flush=True,
        )


if __name__ == "__main__":
    main()
