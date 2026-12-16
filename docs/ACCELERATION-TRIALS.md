# CPU and FFT trials

The comparison uses Windows x64, an Intel Core i9-13900K and Go 1.23.0.
The portable production baseline is 517bc70. No external FFT code is
compiled into the shipped application. All binaries below are disposable
experiments. Do not distribute or use their projects for production.

## Concert subset

18 recordings, 13,438.65 seconds. One serial run per variant, no persistent
audio cache, chronological mode, original audio. Elapsed time is the CLI
profile total, excluding compilation. Small deltas may be run-to-run noise.
Each run produced the same timing models and byte-identical Premiere XML.

| Variant | Seconds | Saved evidence compared with v1 |
|---|---:|---|
| v1 | 22.70 | Baseline |
| v3 | 22.64 | Identical |
| pgo | 22.96 | Identical |
| fftw | 21.86 | Changed |
| fftw-large | 20.29 | Changed |
| fftw-large-smooth | 19.81 | Changed |
| fftw-plans | 24.88 | Changed |
| pffft | 28.53 | Changed |
| valid | 21.88 | Changed |
| fftw-valid | 21.43 | Changed |
| anchors | 23.17 | Identical |
| gate | 21.81 | Changed |
| narrow | 20.39 | Changed |
| fftw-large-gate-narrow | 17.02 | Changed |

The 1.5x throughput target requires 15.14 seconds or less. The fastest
combination dropped audit windows from 2,870 to 1,302 and selection
windows from 2,141 to 651. It is not an equivalent replacement.

## LargeSampleDataSet

The fastest library configuration with the full search schedule was
retested against the generic build on 90 recordings (39,678.97 seconds).
Both CLI builds had PGO and CPU profiling disabled. The baseline ran
first. These observations cannot rule out warm file-system cache effects.

| Metric | v1 | fftw-large-smooth |
|---|---:|---:|
| Total seconds | 139.16 | 102.36 |
| Reading and fingerprints s | 19.84 | 19.69 |
| Initial timing s | 43.77 | 22.16 |
| Late timing s | 19.80 | 11.90 |
| Peak process working set GiB | 8.57 | 8.85 |
| Discovery pairs | 1,725 | 1,725 |
| Evaluated hypotheses | 17,483 | 17,483 |
| Negative control comparisons | 285,709 | 285,709 |

Elapsed time fell 26.4%, equivalent to 1.36x throughput. The 1.5x
target requires 92.77 s. All 90 timing models and XML bytes matched.
The same 60 relation IDs were present. There were 31 main-component
supported placements, 18 disconnected and 41 without a supported link.
This tests reproducibility, not independent correctness.

Matching windows by pair, role, query time, length and occurrence
yielded 7,350 common observations with unchanged support, precision
and pass flags. Six phase-agreement flags and 126 search radii changed.
Three audit window keys disappeared and three appeared. Two validation
windows disappeared. Positional JSON differences substantially overcount
changes when any list shifts. Use matched_windows in delta.json.

Decision: retain the portable backend. Neither the speed target nor
strict evidence parity was achieved. Investigate deterministic handling
of close competing peaks before considering a different numerical backend.
Do not silently reuse persistent evidence across experimental backends.

## What the experiments isolate

- **v3** raises the AMD64 instruction baseline. **pgo** uses a Go CPU
  profile from the 90-recording workload, which includes this subset.
  See [Go PGO](https://go.dev/doc/pgo).
- **fftw** redirects power-of-two transforms of at least 256 complex
  values to FFTW. **large** raises that boundary to 4,096. **smooth**
  also bypasses chirp convolution for arbitrary non-power-of-two
  lengths of at least 256. **plans** includes repeated small FFTPlan
  calls, where DLL crossings can dominate. The smooth variant changed
  38 search-radius values, seven phase distinctness flags and four
  phase agreement flags on this subset. Equality of XML alone cannot
  certify equivalence of match decisions on other recordings.
- **pffft** tests double-precision ordered complex transforms at 4,096
  or larger. Its wrapper pays aligned allocation and copy costs per
  call. The timing applies to this integration, not the library in
  isolation. GCC 5.1.0, -O3, AVX2 and FMA. Requires a compatible CPU.
- **valid** shortens FFT padding for prepared comparisons that only
  inspect full-overlap lags. It changed two evidence array lengths.
- **anchors** profiles positive-strength candidate pairs first and
  allows the remainder in late refinement. Initial timing fell from
  4.59 to 1.69 s but late timing grew from 2.77 to 6.00 s.
- **gate** evaluates training first and skips selection and audit
  windows if too few precise training observations remain. These
  observations can still help a reviewer or a later graph pass.
- **narrow** limits full-reference short-clip fallback to pairs with a
  positive-strength prior. It changed 82 evidence list lengths.

## Reproduction

Use fresh output directories outside the source tree. The tool writes
Go overlays, logs, metrics and separate projects there. It never replaces
the installed application. Supply a representative Go CPU profile for PGO.
The prior full-set profile can also be generated by benchmark_schedule.py.

```powershell
python tools/benchmark_schedule.py PROFILE MEDIA --profile
python tools/benchmark_acceleration.py RUN MEDIA v1 v3 pgo --pgo PROFILE/0.pprof
python tools/benchmark_acceleration.py RUN MEDIA fftw fftw-large fftw-large-smooth fftw-plans pffft
python tools/benchmark_acceleration.py RUN MEDIA valid fftw-valid anchors gate narrow fftw-large-gate-narrow
python tools/benchmark_acceleration.py FULL MEDIA --full v1 fftw-large-smooth
python tools/test_benchmark_acceleration.py
```

Inspect 0.json for timing, peak process working set, workload counts,
changed payload fields and XML comparison. delta.json compares project
values by structural position. Numeric differences at most 1e-8 are
counted separately for reporting. This is not a solver tolerance.
Reordered records can cause multiple downstream differences.

The tool downloads [FFTW 3.3.5 for Windows](https://www.fftw.org/install/windows.html)
only for FFTW tests. The pinned archive includes COPYRIGHT and COPYING
(GPL-2.0-or-later). Planning is serialized and plans are keyed by
length and address alignment for [new-array execution](https://www.fftw.org/fftw3_doc/New_002darray-Execute-Functions.html).
The test CLI exits after one project and does not implement long-lived
plan disposal. The second test builds [PFFFT at 4d219e1](https://github.com/marton78/pffft/tree/4d219e1fa29609b74b6026aa41b902b91d67db1c)
from source under its [redistribution terms](https://github.com/marton78/pffft/blob/4d219e1fa29609b74b6026aa41b902b91d67db1c/LICENSE.txt).
No third-party source archives or binaries are committed.
