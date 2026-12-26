# Selective audio input recovery

The baseline is 4fc8065. Its silent-primary fallback cannot recover a recording whose primary input contains unrelated sound or whose stereo mix cancels. The new pass runs during full sync when recovery is enabled. No Python dependency is added to the application.

## Scope and safeguards

- Only unresolved singletons are queries. Skip blocked recordings, manual pair rejections, connected components, pending chronological placements, displayed provisional placements and clips already carrying fitted hypotheses. Short queries go first. A rescued reference can skip its own retry.
- Use timestamp-compatible alternate streams and check individual stereo channels. A non-primary stream must report the same start, duration and sample rate. Unknown or different timing is excluded. Channel count alone does not establish a common clock.
- Retain primary fingerprints when inputs might be eligible. Build an inverted index only on demand. Resume can reload the existing fingerprint files after checking digests and versions. Missing or stale features skip this optional pass. No additional primary fingerprint extraction is requested.
- Fingerprint up to the first 50 seconds of each alternative. Read left and right together and reuse the PCM for timing checks. Run normal timing profiles across the proposed overlap, including control, model selection and audit windows. Longer recordings may require additional reads. Only profiles reaching validated_relation enter selection.
- Check at most eight ranked hypotheses per input. Require compatible component and mapped start, midpoint and end within 25 ms for competing validated hits. Do not treat agreement as independent certification. Preserve all prior edges and pass the new evidence through graph selection. Saving a project records the winning input and evidence provenance. Audition and preview peaks use that input. NLE channel mappings and original analysis digests stay unchanged.

## Measurements

Controlled 32-second fragments from a seeded 112-second recording, with a known offset of 13.250 seconds. Each test starts a new CLI process. Both fresh cached and direct runs gave the same decisions.

| Case | Baseline | Updated |
| --- | --- | --- |
| Correct primary and louder distractor | 13.250 | 13.250, no retry |
| Unrelated primary and correct second stream | unresolved | 13.250 |
| Opposite polarity L/R | unresolved | 13.250 |
| Quiet right channel under loud unrelated left | unresolved | 13.250 |
| Two separate valid excerpts on competing inputs | unresolved | unresolved |
| Two unrelated inputs | unresolved | unresolved |
| Single unrelated mono input | unresolved | unresolved, no retry |
| Alternate starting two seconds late | unresolved | unresolved, no retry |

The three-recording test retained the established +4 s camera and added the hidden +13.250 s camera. Recovery off preserved the unresolved result. Saved projects were opened by the CLI and exported again. These tests cover known failure classes, not general false-positive rates.

On a separate five-recording chronological project the placements and statuses stayed unchanged with no alternate-input probes. One run took 1.210 s before and 1.285 s after. A constructed 42-second video with a filtered concert recording behind an unrelated mic went from unresolved to supported at the intended +89.750 s audio offset (+89.770 s video start including the source origin). The run increased from 1.002 to 1.882 s. Single-run times include process startup. No overall speedup is claimed.

The retry can miss overlaps that begin after the probe, matches found only between two alternative inputs, and weak matches outside the shortlist. The index and retained hashes cost memory, and checking reference windows can require I/O. There is no full large-corpus performance result yet.

## Reproduction

Build baseline.exe from 4fc8065 in a separate worktree. FFmpeg and ffprobe must be available. The fixture script refuses to overwrite media and creates unique project directories.

~~~powershell
go test ./...
$env:OPENSYNC_INTEGRATION = "1"
go test ./internal/desktop -run TestAlternateAudition
go build -o updated.exe ./cmd/opensync
python tools/benchmark_selective_inputs.py .\baseline.exe "$env:TEMP/input-fixtures" --baseline
python tools/benchmark_selective_inputs.py .\updated.exe "$env:TEMP/input-fixtures"
python tools/benchmark_selective_inputs.py .\updated.exe "$env:TEMP/input-fixtures" --cache
~~~

## Further research

[SyncSink](https://github.com/JorenSix/SyncSink) describes rough fingerprint retrieval and local waveform refinement. [ChronoSync](https://github.com/Eureka175/ChronoSync) documents regularized phase correlation and clock maps. OpenSync already has these broad mechanisms, including magnitude weighting with exponent 0.8, a spectral floor, model selection and piecewise mappings. This change uses those paths.

The [2015 multimodal alignment paper](https://0110.be/publications/Synchronizing_Multimodal_Recordings_Using_Audio-To-Audio_Alignment) makes dropped samples an especially useful next benchmark. Compare constant drift and an abrupt sample loss using separate holdouts on both sides of the break. Do not fit a smooth clock through a missing interval. No additional DSP library or time warping method was adopted on the strength of the paper alone.
