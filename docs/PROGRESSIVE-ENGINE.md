# Progressive Synchronization Engine

## December 16, 2026. Timing and recovery experiments

The Windows comparison used the engine at `7411fed` with the same local media-tool resolver for both builds. Runs used chronological mode, original audio export, no project cache, automatic workers and CPU profiling. The concert subset contains 13,438.65 seconds across 18 files, Araghi 2143–2147, C0556–C0567 and Hyperdeck 0002. These are regression comparisons against previous results. Real media lacks independent timing labels for most relationships.

| Test | Baseline | Updated | Result |
|---|---:|---:|---|
| Concert subset, warm run | 67.63 s | 52.45 s | Same project payload and byte-identical XML, 8 unresolved |
| Short recording project, 16 files | 9.78 s | 7.99 s | Same payload and XML, 0 unresolved |
| Easy project, 5 files | 1.36 s | 1.29 s | Same payload and XML, 0 unresolved |
| Synthetic 125 s reference and 5 s query, four workers | 159.35 ms | 71.86 ms | Identical timing profile digest, 502.5 MB vs 146.7 MB allocated per operation |

The first concert baseline took 81.19 s including 19.20 s for reading and fingerprinting. The warmed baseline and final comparison both took about 7 s for that step. Two other optimized trials took 54.41 s and 55.35 s. Peak Go process working set varied from 4.9 to 6.9 GB across full-rate runs. This excludes FFmpeg and does not establish a general peak-memory reduction. The last active-edge and duplicate-witness safeguards were covered by tests. None of the concert files were declared exclusive.

### Effects in order of expected benefit

1. **Short queries against long references.** Profiling attributed 32% of baseline sampled time to the short-window worker. Read each tile once for eight phases and reuse its transform across both guarded halves. Keep the best 128 bins in score and time order without sorting all bins. Compare narrow and wide searches before doing phase and stability checks for the winning radius. Initial and late timing combined fell from 38.42 s to 26.54 s. All 7,193 timing windows remained.
2. **Weak hypotheses.** The in-memory verifier skips controls and spectral work only below both the user's waveform gate and the raw timing-prior gate. It fills in any omitted measurements when a pair has support. Initial verification fell from 4.08 s to 1.64 s. The concert run screened 4,358 observations, performed 13,053 fewer negative controls and preserved 1,153 candidate evaluations. The timing-only variant before screening and scheduling ran in 55.46 s.
3. **Continuous recordings.** Three solved neighbors can guide a one-counter extension at either end. Clock agreement, audio holdouts and a free position are required. The synthetic four-camera-file fixture with one master recovered either endpoint within 1 ms when its initial edge was withheld. Conflicting evidence, rewritten dates, transcodes, unrelated audio and large gaps prevent early acceptance. Distributed search now follows separate corroborated intervals through recorder handoffs. The tests cover the free gap between disjoint intervals and overlapping evidence from one recorder. No speedup for these shortcuts is attributed to the transcoded concert set.
4. **Task order.** Queue long overlaps with strong landmark votes and long distributed conversions first. This changes dispatch order only. There is no separate wall-time claim for ordering.
5. **Mixed-rate discovery, rejected.** Using 8 kHz fingerprints above 60 s and 16 kHz below that limit reduced initial pair count from 124 to 122 and hypotheses from 847 to 836. Graph and validated relation data changed despite identical XML. Fingerprinting took 6.84 s and total runtime was 72.44 s in one trial. This experiment used a common hop and bin spacing and no fallback. It does not establish results for a second full-rate pass. Production keeps full-rate landmarks.

### Reproduce

Use fresh output directories. The scripts keep media read-only and use temporary Go overlays for the baseline and mixed-rate trials.

```powershell
python tools/benchmark_schedule.py before LargeSampleDataSet --concert --profile --baseline 7411fed --repeat 2
python tools/benchmark_schedule.py after LargeSampleDataSet --concert --profile --compare before --repeat 2
python tools/benchmark_schedule.py mixed LargeSampleDataSet --concert --profile --compare before --mixed
python tools/benchmark_short_timing.py 7411fed short-results
python tools/check_engine_windows.py --race
```

See [Timing and chronology](guide/timing.md) for user controls and safeguards.

## November 27 performance baseline

- Landmark discovery filters out buckets below the existing minimum vote count before ranking. Bounded selection returns the same eight-or-fewer distinct peaks as the previous full sort, with the same tie order. A 32,000-bucket Go benchmark measured approximately 3.76 ms before and 0.49 ms after. This is a ranking benchmark, separate from end-to-end synchronization.
- Verification still checks every competing hypothesis. Shifted controls compute the same strongest correlation and skip the local runner-up calculation, which only direct waveform measurements use. Prepared correlations reuse their FFT reference buffer across comparisons.
- The run profile now records candidate volume, verification reuse, prepared waveform and control comparisons, and separate counts for timing training, selection, and audit windows.
- A 16-recording chronological project produced identical timing models, validated relations, graph, project payload, and Premiere XML. The repeat baseline took 17.42 seconds and the optimized build took 17.22 seconds. This does not establish a substantial total-runtime improvement.
- The original C0559/2144 pair produced identical output and remained unresolved in both builds. The synthetic quick benchmark reported identical check outcomes across 126 runs and three local timing fixtures, including seven pre-existing constant-offset failures at 4.5 ms against a 4 ms limit.

The chronological run executed 75,233 prepared negative controls and started 12,847 timing windows.

## Adaptive timing experiment

The sparse policy starts with 7 fitting, 6 model-selection, and 12 audit windows selected from the existing schedule for strong single-prior overlaps of at least 180 seconds. A constant model must pass the established gates, agree with the prior within 8 ms, and have every sampled observation be precise, within 8 ms of the model, and supported by the narrow search. The policy measures remaining windows in the original schedule when a check fails and restores dense evidence ordering before evaluation.

On a 360-second PCM fixture with a known 20-second offset, adaptive completed with 25 windows versus 141, a 5.64× reduction, and returned the same constant offset. A dropout and a 20 ms timing discontinuity in a sampled region each escalated to the same dense evidence using 141 total windows. Sparse runs have different evidence counts and can miss brief changes between measured windows.

Automatic mode uses dense timing unless the project has at least 1,024 potentially avoidable windows across eligible overlaps. Each automatically eligible pair also needs three passing disjoint holdouts within 8 ms of its constant timing prior, distributed over at least 65% of its overlap. Full-resolution landmark discovery is automatic. The previous sparse voting priority option added work without reducing extraction or changing search coverage.

Six 340-second excerpts cut from one concert recording at known 10-second intervals exercised Automatic end to end. It measured 375 timing windows across 15 pairs, versus 1,855 for Dense. Both runs recovered all expected offsets and produced byte-identical Premiere XML. The timing stage took 2.17 seconds versus 11.02 seconds, and the complete runs took 6.15 seconds versus 15.28 seconds. These excerpts use the same underlying audio. Cross-device performance on the historical corpus remains unverified. The 16-recording chronological project stayed dense and reproduced the previous timing, graph, and XML.

## Graph-aware holdout scheduling

The holdout worker queue prioritizes high-confidence potential bridges and reacts to completed disjoint-window checks. A failed bridge leaves its endpoints disconnected in the queue, while passing checks may move pending cycle edges later. Workers remain available for those cycle edges whenever there are no pending bridge checks. Completion order does not alter report ordering, accepted edges, ambiguity policy, or graph solving. The scheduler intentionally runs every check and does not establish a total-runtime speedup by itself.

## Full-resolution fingerprint extraction

The extractor computes the existing percentile before filtering local peaks. Only bins strictly above that percentile can become landmarks, so it tests the same frequency/time neighborhood for those bins and discards a candidate as soon as it finds a strictly stronger neighbor. Equal-strength peaks still go through the original numerical tie path. This removes two spectrum-sized scratch arrays without changing the PCM rate, FFT or hop, percentile, landmark hashes, or feature-cache format.

A 50-second PCM benchmark went from about 167 ms to 127 ms and from 49.3 MB to 23.6 MB allocated per extraction. The six long concert excerpts and the 16-recording chronological project produced identical project payloads, graph results and Premiere XML in before/after runs. A stable end-to-end speedup has not been established. A separate lower-cost extractor and changes to posting suppression remain research options with different coverage implications.

## Resumable recovery

Explicitly cached runs now checkpoint full-range envelope searches by ordered pair and PCM identity, including completed searches with no candidates. Distributed recovery accepts an optional project-wide budget in reference hours and reports budget exclusions as unsearched. It reuses the existing distributed pair checkpoints after budget or preset changes. The forensic preset removes the standard per-query distributed quotas and occupied-offset exclusions for its supported short-query range. Balanced remains the default.

On the C0559 and 2144 research proxies, a 0.01-hour cap deferred the eligible distributed search. Resuming at 0.2 hours ran it. Resuming again at 0.3 hours reused the same checkpoint without rewriting it. The recordings remained unresolved. Component-level budgets and the comparison of staged recovery recall against the full historical corpus remain open.

## Global affine audit

The audit reuses the robust joint fitter from the anchor solver. It fits only training measurements and compares the candidate with production piecewise timing on separate holdout windows. It checks maximum disagreement as well as median residual, skips timing with meaningful nonlinear knots, and caps work at 24 recordings and 512 training windows per component. Placement promotion is experimental and requires `--global-timing`. The promotion gate holds the production reference fixed, requires a median holdout improvement of at least 1 ms, limits movement to 20 ms, and rejects components with known graph conflicts or excessive per-edge residuals.

A synthetic three-recording cycle with known clock drift detected lower held-out timing error. An 80 ms conflicting holdout blocked improvement, and nonlinear timing knots required the piecewise model. End-to-end regressions on the 16-recording project and six concert excerpts reproduced the timing models, validated relations, and Premiere XML.

## Core principle

Every new match contributes evidence to a global model.
New evidence may trigger targeted reanalysis of previously
unmatched or ambiguous recordings.

Never equate a failed fast search with an impossible match.

## Matching policy

1. Sparse fingerprint candidate discovery.
2. Contextual candidate ranking using known timing,
   metadata, device sequence, and neighboring clips.
3. Selective dense fingerprints for unresolved material.
4. High-resolution spectral/transient/correlation matching.
5. Graph-informed retry using predicted search windows.
6. Escalate until confidence is sufficient or the
   configured computational budget is exhausted.

Do not repeatedly perform equivalent analysis without
new evidence or an explicit change in strategy.

## Evidence graph

Each recording is a timing node.
Each pairwise match is an evidence-bearing constraint.

Store:
- Source and destination recording IDs
- Offset estimate and timing convention
- Clock-rate estimate where available
- Measurement anchors and residuals
- Matching strategy and evidence provenance
- Confidence, ambiguity and competing hypotheses

Global constraints must be validated for consistency.
For constant offsets, closed graph cycles should sum
to approximately zero within measurement uncertainty.

For drift, compare composed timing transformations,
not merely additive start offsets.

## Progressive inference

When new evidence arrives:
1. Update affected timing relationships.
2. Reevaluate graph conflicts.
3. Propagate supported timing constraints.
4. Identify newly searchable candidate pairs.
5. Schedule only useful additional analyses.
6. Revalidate affected predictions.

Use bounded scheduling, caching, and convergence
criteria to avoid uncontrolled retry loops.

## Temporal priors

Potential evidence:
- Recording sequence and filename numbering
- Container/device metadata
- Media creation timestamps
- Filesystem dates (lower reliability)
- Timecode and known session relationships
- Previously synchronized neighboring clips

Do not treat these as infallible.
Copied files, incorrect clocks and repeated audio
can invalidate otherwise plausible assumptions.

## Short recordings

Prioritize dense temporal features and adaptive windows.
Use all informative channels where appropriate.
Try alternate signal representations when justified.
Reject confident false positives from repeated sounds.

## Device and track organization

Source identification is separate from timing estimation.
Combine multiple device attributes with calibrated
confidence where sufficient test data exists.

Create an additional track if apparent source identity
conflicts with irreconcilable recording constraints.
Avoid unnecessary tracks but prioritize correct output.

## Drift

Estimate multiple synchronization anchors.
Fit robust relative clock models.
Check residual timing error throughout recordings.
Use piecewise models only where supported by evidence.
Revalidate after correction.

## Success criteria

- Ground-truth offset and drift accuracy
- False-positive and false-negative rates
- Short-clip recovery rate
- Graph consistency and error detection
- Runtime, memory and preprocessing cost
- Number of unnecessary retries
- Performance on real-world editing projects

## Next technical milestone

Build reproducible M1 benchmark data and evaluation
harness before choosing the production matching stack.

## Mandatory precision refinement

A successful draft match is NEVER the final timing result.

Every proposed synchronization must pass:
1. Candidate discovery or graph-supported prediction.
2. Independent overlap verification.
3. High-resolution offset refinement.
4. Multi-anchor drift and residual analysis, where feasible.
5. Global graph-consistency validation.

Precision refinement is mandatory even when the draft
match has high confidence.

Use fractional-sample peak interpolation or other
validated fine-timing estimators where justified.

Do not confuse numerical resolution with measured accuracy.
Report uncertainty when signal quality prevents a
reliable subframe estimate.

For a defined video frame rate, evaluate final residual
errors as fractions of one frame.

A provisional match may be shown early, but the UI must
distinguish provisional, refined, verified and unresolved
states. Never silently represent draft timing as final.

The expensive matching stage may be skipped when a fast
draft is independently verified, but fine timing refinement
must not be skipped.

## December 16 acceleration experiment

The distributed mono extractor schedules up to 32 blocks of 128 hops
per batch. Repeating one input frame preserves the temporal difference
at each boundary. Output is written in order, even if workers finish
out of order.

For 2–12 second queries against references of at least 180 seconds,
the direct path can defer the second global waveform scan until the
first passes all mandatory checks. Both scans still compete against
every valid lag before acceptance. A failed fit can now retain only
one diagnostic window. A successful fit costs an extra reference
pass, so references exceeding a quarter of the PCM budget use joint
scans. Persistent evidence, dense timing, forensic recovery and
--no-search-shortcuts also retain joint scans.

Run from the repository root in separate checkouts at c580b3c and
the research revision, sequentially with fresh output paths:

    python tools/benchmark_schedule.py BASE MEDIA --concert --profile
    python tools/benchmark_schedule.py TRIAL MEDIA --concert --profile --compare BASE

LargeSampleDataSet concert subset, 18 recordings, 13,438.65 seconds.
Single paired observation on the same workstation, instrumented CLI.

| Metric | Baseline | Trial |
|---|---:|---:|
| Initial and late timing combined | 28.56 s | 18.88 s |
| Distributed remainder of multilevel stage | 15.94 s | 9.41 s |
| Total | 56.48 s | 40.60 s |
| Peak memory | 6.24 GiB | 4.18 GiB |

Both runs discovered 124 pairs and evaluated 1,153 hypotheses.
The comparator found no changed project payload fields and identical
Premiere XML. This measures preservation on the subset, not ground
truth or performance on projects dominated by successful short fits.

### Paired transforms and final PCM block reuse

Using the same commands and subset, the next experiments produced:

| Revision / experiment | Total | Timing passes | Distributed remainder | Peak GiB |
|---|---:|---:|---:|---:|
| c580b3c | 56.48 s | 28.56 s | 15.94 s | 6.24 |
| 3f84b0a | 40.60 s | 18.88 s | 9.41 s | 4.18 |
| Paired FFT | 29.61 s | 7.79 s | 9.67 s | 3.30 |
| Paired FFT with speculative master preparation (discarded) | 29.67 s | 7.54 s | 8.59 s | 3.72 |
| Paired FFT with final PCM block reuse | 23.96 s | 7.89 s | 3.74 s | 2.87 |

Two real reference phases share the real and imaginary parts of a
complex transform. The query kernel is real. Only fully overlapped
lags are consumed, so circular wrap cannot reach any used score.
All eight phases are evaluated. Arithmetic can differ at floating
point roundoff level. The direct single-window path uses this
optimization unless --no-search-shortcuts is set.

Fingerprinting advances 50 s per 60 s window. When the stream ends
inside the final 10 s overlap, retain that suffix under the next PCM
block key in the bounded working set, without adding a fingerprint.
The benchmark went from one additional window decode to zero. This
benefit depends on source duration, decoder seek cost and available
memory. No persistent media cache is required.

All rows preserved the project comparison and XML hash on this subset.
These are individual measurements, not estimates of typical speedup.

### Shared spectra, progressive previews and landmark ranking

The recovery queue groups jobs by reference and query length, then
consumes results in the original order. Immutable reference intervals
share a transform only for the same source slice, interval length and
FFT size. The envelope cache is scoped to one recovery pass and limited
to the smaller of 64 MiB or 1/64 of available memory. Distributed
searches reuse centered query spectra across compatible reference tiles
with a 16 MiB retention budget per search. These budgets exclude live
worker scratch buffers and operating system overhead. No new disk cache.

The GUI receives an acoustic draft after initial verification and a
recovery draft before timing profiles. Both exclude ambiguous and
contradicted edges. Runs with correction files or review ledger entries
skip these early drafts. The standard preliminary and final solutions
still follow. Drafts are read-only views. The chronological prediction
and full-range recovery paths continue to operate on their own evidence.

The fingerprint hierarchy uses coarse magnitude bins, then exact
ranking in the upper bins. It preserves 16 kHz PCM, the 1024-sample
window, 128-sample hop and all frequency bins. Monotonic compression
allows skipping the logarithm below the bin containing the lower
percentile order statistic. Both interpolation endpoints and ties
remain available. This is a magnitude hierarchy, not sample-rate
decimation. The experimental --mixed benchmark remains separate.

For a full comparison, use new empty output paths that do not yet exist:

    python tools/benchmark_schedule.py BEFORE MEDIA --baseline e926640 --profile
    python tools/benchmark_schedule.py AFTER MEDIA --profile --compare BEFORE
    python tools/check_engine_windows.py --race

The CLI scopes a soft Go runtime memory target to sync. Automatic sizing
uses twice the PCM budget with a 1 GiB floor. An explicit --memory-mib
sets the target instead. A stricter runtime limit takes precedence.
The GUI continues to supply its own runtime limit. Peak process RSS can
exceed the Go target, especially with concurrent workers and media tools.

Full LargeSampleDataSet, chronological mode, 90 recordings, 39,678.97 s
of audio, no persistent cache. The prior executable was the profiled
build from the final PCM overlap experiment. Each row is a single run.

| Metric | e926640 | New scheduling | With memory changes |
|---|---:|---:|---:|
| Total seconds | 144.93 | 141.39 | 140.08 |
| Peak working set GiB | 9.90 | 11.17 | 8.67 |
| Reading and fingerprints s | 19.67 | 19.77 | 19.82 |
| Recovery discovery s | 5.98 | 4.39 | 4.22 |
| Timing profiles combined s | 64.61 | 64.99 | 63.79 |
| Distributed remainder s | 25.92 | 24.27 | 24.37 |

Sampled CPU seconds for fingerprintVariants fell from 175.89 to 128.20.
This did not reduce wall time for the combined read and fingerprint
stage. The overall 3.3% difference needs repeated measurement before
generalizing. All runs produced the same project payload and identical
XML, 1,725 discovery pairs, 17,483 hypotheses evaluated and no additional
window decodes. There were 31 supported main-component recordings, 18
in disconnected groups and 41 without a supported relation. These are
engine classifications, not ground truth. CLI measurements exclude GUI
draft rendering. FFT accounted for 43.1% of final sampled CPU time
including callees.
