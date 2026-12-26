# Multi-input camera matching

Compared [PolySync 8202021](https://github.com/jianshuo/polysync/tree/8202021c0dda20d57a43b5558aa9d9829aec0dcf/src/polysync) (MIT) with OpenSync c2de3b6. No upstream source or runtime dependency was added.

## Decision

Keep OpenSync's multiband recovery, acoustic verification and timing models. PolySync uses full-length 100 Hz high-passed log RMS correlation followed by 60-second probes starting at 60 seconds. Short clips cannot supply those probes. Its partial mode can return a coarse peak alone, which cannot support an OpenSync placement.

PolySync also looks for an active camera input by comparing loudness at 300 seconds. A louder signal can be unrelated, and short clips never reach that point. Instead OpenSync preserves any nonzero primary analysis PCM. For a video with multiple audio streams it tries alternatives only after digital silence, requiring equal known start, duration and sample rate. The first compatible input with 1,600 samples above 32 absolute PCM units in the first 15 seconds wins. This activity check only chooses a signal for the normal matcher. It grants no match confidence.

The zero-based audio ordinal is saved as analysis_stream (absent means zero). Fresh cached and direct analysis, decoder reopens, desktop audition and waveform identities follow the choice. Export channel mapping stays unchanged. Existing saved PCM caches keep their previous choice. Use fresh analysis to reconsider an old silent cache.

The primary probe exits on the first nonzero sample, but proving silence requires reading the whole primary. Alternative probes stop after sufficient signal or 15 seconds. Single-stream recordings skip probing. Quiet noise on the primary, unknown stream timing, and late-starting alternatives can still prevent recovery.

## Measured results

Synthetic 32-second MOV inside a 64-second seeded reference, expected offset +13.250 s. Single Windows CLI runs in seconds, including process startup and export. Small differences are timing noise.

| Fixture | Baseline | Updated | Updated with fresh cache |
| --- | ---: | ---: | ---: |
| Two silent inputs then matching mic | unresolved 0.352 | supported 0.618 | supported 0.661 |
| Live first mic and louder unrelated input | supported 0.469 | supported 0.472 | supported 0.565 |
| Silent then unrelated | unresolved 0.383 | unresolved 0.528 | unresolved 0.646 |
| All silent | unresolved 0.350 | unresolved 0.439 | unresolved 0.471 |
| One live input | supported 0.433 | supported 0.425 | supported 0.536 |

All supported offsets were within 1 ms. This is a coverage improvement with additional work on multi-input files. No general speedup was demonstrated.

On isolated LargeSampleDataSet pairs, both OpenSync versions left both pairs unresolved. PolySync partial mode returned 2347.730 s for C0561 against Hyperdeck 0002 (previously user-verified near 1116.293 s), and 52.890 s for C0559 against 2144 (earlier research candidate near 262.130 s, exact truth unknown). Both had zero refinement probes. Neither warrants automatic placement.

## Reproduce

Build the baseline from c2de3b6 separately as baseline.exe. Use the same fixture folder for all runs. Each run creates new project folders. The optional upstream comparison requires a separately reviewed PolySync checkout, NumPy and SciPy.

~~~powershell
go test ./...
go build -o updated.exe ./cmd/opensync
python tools/benchmark_multistream.py .\baseline.exe "$env:TEMP/opensync-inputs" --baseline
python tools/benchmark_multistream.py .\updated.exe "$env:TEMP/opensync-inputs"
python tools/benchmark_multistream.py .\updated.exe "$env:TEMP/opensync-inputs" --cache
$env:PYTHONPATH = "path/to/polysync/src"
python tools/benchmark_polysync.py "Hyperdeck 0002.mp4" "C0561.mp4"
python tools/benchmark_polysync.py "03.11.22 Araghi C3 2144.mp4" "C0559.mp4"
~~~
