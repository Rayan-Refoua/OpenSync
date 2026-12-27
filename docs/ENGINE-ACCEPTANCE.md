# Engine acceptance benchmark

The benchmark checks discovery, local timing and the native synchronization pipeline. It records distinct results for regression and release readiness. The current report schema is version 2.

## Run locally

Requires Go 1.23 or later. Install FFmpeg and FFprobe for the production sync and export checks. The benchmark runs offline.

```powershell
go test ./...
go vet ./...
go build -o build/opensync.exe ./cmd/opensync
./build/opensync.exe benchmark --output experiments/acceptance-new --profile full
```

The output directory must be new. `full` generates two-hour recordings and
requires several GB for fixtures, corrected audio and export verification. `quick` runs the same discovery
cases but uses 120-second timing fixtures. Both emit `report.html` and
`report.json`, checkpointed during execution, plus self-contained synthetic
PCM inputs and ground truth. Original recordings and projects are not edited.

The default `--gate readiness` returns a nonzero exit code if any primary
check fails OR required capabilities are missing. `--gate regression`
returns nonzero for measured failures; blocked capabilities remain clearly
reported but do not fail that narrower gate. An interrupted run stays
`running`/`incomplete`; it must not be interpreted as passing.

## Acceptance contract, version 2

- Three deterministic acoustic realizations: seeds 22026, 83021, 49157.
- Fourteen cases each: clean, microphone EQ/noise, gate/compression,
  250 ppm drift, unrelated noise, two additional triangle legs,
  repeated content with two valid alignments, 70% dropout, eight-second
  overlap, reversed offset, polarity reversal, sub-grid offset, silence.
- Three configurations run on identical PCM: 8 ms, 2 ms, 2 ms with
  8 ms integration. The preselected primary is `2ms-integrated-8ms`.
  Comparison failures remain visible but do not affect its regression gate.
- A fixed **4 ms** top-one error limit across all configurations. Recovering
  truth at a lower rank is insufficient. Every valid repeated alignment must
  be retained. Noise scores are not invented probabilities or rejections.
- The research matcher still reports its constant-offset error at both ends under `constant_offset_diagnostic`. The native pipeline is now responsible for the full-interval check. It receives the recordings and a reference selection without the true offset or rate. The saved relative timing map must stay within **4 ms** at both endpoints and every interior knot. A missing placement fails the test.
- Each seed also runs the native solver on independent noise, silence and repeated content. A committed placement on any of these fails. A three-recording project must preserve all three relative offsets and export the source ranges.
- The production timing tests use -250, 0 and +250 ppm with 10 ms lead and lag limits to exercise the renderer even on the short profile. The XML must reference the corrected WAV for drift and the original for zero drift. The harness decodes the rendered signal and independently measures start, middle and end against the reference. Each must be within **4 ms**. The pre-export model and audio tests are separate from frame rounding in an editor.
- Local timing component tests use -250, 0, +250 ppm clocks. Five one-second
  windows span the recording. Two early observations fit an affine predictor
  **in the harness**; three later observations assess it. Local measurement
  limit: **1 ms**. Prediction limit: **4 ms**. The initial search neighborhood
  is known fixture input. These component measurements are reported separately from native synchronization.
- Input SHA-256, source build metadata, platform, runtime and Go allocated
  bytes are recorded. Allocations are cumulative, not peak process memory.
  Runtime is observational until a hardware-specific budget is agreed.

The synthetic family is deliberately narrow, even with several seeds. These
published seeds are development regression fixtures, not a permanently blind
evaluation set. Do not tune thresholds to make a failing report green. A
future held-back release corpus needs diverse recordings, independently
measured truth, negative examples and a frozen candidate engine.

## Real pair manifest

```json
{
  "version": 1,
  "pairs": [{
    "name": "camera-a_camera-b",
    "reference": "path/to/reference.wav",
    "query": "path/to/query.wav",
    "label": "unreviewed"
  }]
}
```

Paths are absolute or relative to the manifest. Run:

```powershell
./build/opensync.exe benchmark --output experiments/acceptance-real-new --profile full --real-manifest real-pairs.json
python tools/prepare_review.py --manifest real-pairs.json --report experiments/acceptance-real-new/report.json --output experiments/review-new
```

`unreviewed` pairs are observation-only: no expected offsets, accuracy claims
or rejection claims. Operational failure (e.g. unsupported recording length)
still fails `measurement_completed`. Labels `matched`, `ambiguous` and
`unrelated` require an independent evidence reference. Matched/ambiguous labels
also require `valid_offsets_ns` and `tolerance_ms` in (0,20]. Ambiguous
alignments must be distinct. The sign is:

`reference_local_time = query_local_time + offset`.

PluralEyes placements, discovery scores and graph agreement are not sufficient
independent truth. Listening review can identify useful or implausible content,
but cannot establish millisecond timing by itself. Measure distinctive events
at multiple separated times, retain uncertainty and drift, and record who
reviewed them. A changing offset must not be entered as a fixed-offset label.
Time-varying real labels are a future manifest extension.

The review tool verifies input hashes against the completed benchmark before
writing. It creates local eight-second stereo excerpts: reference left,
query right, unchanged channel levels. It collects distinct top-three
hypotheses from all successful configurations, shuffles presentation order,
and hides scores. For short overlaps excerpts can share acoustic material.
`review-notes.json` starts unreviewed and cannot authorize timeline changes.

## V2 regression results

The version 1 failure was a 4.500 ms endpoint error for seed 83021. The discovery peak was 4.376 s. The actual offset ran from 4.375 to 4.3805 s. The original constant-only diagnostic still reports that failure. In the native solver, two of the three drifting clips had constant placements and one was unresolved.

The revised engine uses phase timing when the fit improves on a constant offset across separate selection and audit windows. For clock corrections within 2,000 ppm, the renderer samples the inverse time map with a windowed sinc filter. The cache key distinguishes the corrected render from older tempo-filter output.

| Production check | Result |
| --- | --- |
| 22 seconds, three seeds | All placed, maximum error 0.391 ms |
| 120 seconds, both drift directions | Maximum model error 0.157 ms |
| Two hours, both drift directions | Maximum model error 0.066 ms |
| Corrected audio | Start, middle and end within 4 ms |
| Negative and repeated cases | Nine cases with no automatic placement |
| Two real camera sets | 21 recordings with identical statuses, starts and rates before and after the fix |

The two real sets are a parity check. Independent labels are still needed. The 70% dropout case remains unresolved in native sync even when discovery finds the offset. The regression gate measures discovery recall for this case.

## Release evidence

CI requires the quick regression checks. The default readiness gate stays blocked pending a reviewed real corpus and an independent Premiere round trip. The quick profile also lacks the two-hour run. Use the full profile for release evaluation. Preserve the report and the input hashes.

For the editor check, import the candidate's XML into Premiere, export the resulting sequence as Final Cut Pro XML, then run:

```powershell
opensync-cli.exe audit-import Original.xml Premiere-roundtrip.xml --output import-audit.json
```

Check the item count, any unchecked sequences, source and timeline ranges and frame-rounding differences. Use the real-pair manifest below to document independent event measurements. The current automatic report retains the external blockers for human review.

## Initial measured baseline (2026-11-08)

The initial full run evaluated 126 synthetic searches, 12 searches across four
unlabelled real pairs, and 15 local measurements across two-hour fixtures.

- All 33 primary-mode non-drift positive cases recovered their top alignment
  within 4 ms, including both repeated-content alternatives in each seed.
- One primary drift case (seed 83021) failed the full-interval limit:
  **4.5 ms** at an endpoint. The initial offset alone would conceal this.
- The real C3 2148 reference exceeds the **1,200,000 feature frame** limit
  of the 2 ms configurations. 8 ms processes it; this is an operational
  limitation, not an acoustic rejection.
- Local timing and the harness affine prediction stayed within **0.125 ms**
  on the two-hour constant-clock fixtures. This does not validate the
  application's drift correction, which remains unimplemented.
- The real pairs show large mode-dependent candidate disagreements. They
  have no reviewed ground truth and do not contribute an accuracy score.

These observations describe the original research benchmark. See the V2 results above for the current pipeline.
