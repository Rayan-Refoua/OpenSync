# OpenSync sampling and alignment research

## Decision

Keep the 16 kHz production engine. The 8 kHz landmark prototype made synthetic fingerprint extraction cheaper but increased total runtime in its full run. A partial-whitening correlation variant improved local consistency on C0561 and warrants a broader independent verifier benchmark. Neither experiment qualifies for production integration on these results.

## Baseline and source check

The baseline is commit `939933c`, the GPU Review branch build, in a dedicated worktree. OpenSync already uses frequency-peak constellations, timestamped landmark hashes, and inverted-index offset voting. It verifies candidates with local waveform, spectral and phase evidence, negative controls, and independent waveform holdouts. The native graph builds low-error timing paths, checks other edges for residual contradictions, and keeps separate components. Guarded global affine timing already exists as an option. Constant and affine relationships are supported, with piecewise mappings available when window evidence justifies them. This engine version should be distinguished from later uncommitted coverage and ambiguity fixes in other checkouts.

The synthetic corpus has 22 recordings and 4h14m33s of input, including 18 known positives, a repeated-event ambiguity, unrelated audio, and silence. The real corpus has 90 recordings and 11h01m19s of input. The saved media paths were stale. All 90 were relocated by unique basename under the same media root and matched the file sizes in the saved project. The 60 saved real relationships measure agreement with prior placements. They are not independent labels. The operator-reviewed C0561 match is a separate case.

## Measured sampling A/B

The research overlay decimates the decoded 16 kHz PCM with a centered 31-tap low-pass FIR. It halves the FFT from 1024 to 512 and keeps the 64 ms window, 8 ms hop and frequency-bin spacing. Its frequency cap is approximately 3.75 kHz. All later DSP, holdouts, and graph checks remain the same within the A/B. Audio is read once per discovery arm. Each arm writes its own candidate list, engine profile and project when appropriate.

| Dataset and metric | 16 kHz | 8 kHz |
|---|---:|---:|
| Synthetic initial discovery recall at 1 / 5 / 10, ±500 ms | 18 / 18 / 18 | 18 / 18 / 18 |
| Synthetic fingerprint extraction | 4.73 s | 2.27 s |
| Synthetic proposed hypotheses | 527 | 532 |
| Synthetic full sync | 52.26 s | 56.68 s |
| Synthetic correct placements | 17/18 | 17/18 |
| Synthetic false accepted negatives | 1/3 | 1/3 |
| Synthetic worst accepted timing error | 34.31 ms | 34.31 ms |
| Real discovery agreement at 1 / 5 / 10, ±500 ms | 60 / 60 / 60 | 60 / 60 / 60 |
| Real discovery wall time including read and indexing | 22.60 s | 22.09 s |
| Real fingerprint extraction | 19.33 s | 18.95 s |
| Real proposed hypotheses | 9,568 | 9,421 |
| Real discovery repeat, instrumented | 25.34 s | 22.13 s |
| Peak Go process working set in instrumented repeat | 3.46 GiB | 3.48 GiB |

Both full synthetic runs left distant_3 unresolved and accepted repeat_ambiguous on this baseline. Each produced one provisional placement. Both real runs also ranked C0561 and C0559’s known candidate regions first on their respective recording pairs. These results isolate the effect of changing the discovery front end. They do not measure a selective full-rate fallback or a full real-project solve at 8 kHz. The data did not justify the additional engineering required to implement that fallback.

The repeat samples Windows peak working set for the Go process. Other processes, including FFmpeg, are outside that figure. The real discovery timing difference varied from 0.51 to 3.21 seconds over the two trials on this workstation. These CPU experiments did not measure GPU use or performance at thousands of recordings.

## Local alignment experiment

The separate NumPy probe used 123 nonoverlapping four-second windows from gold positive recordings. Each local search was given a starting region within ±350 ms of the known offset. This tests refinement after discovery. It also compared eight nonoverlapping C0561 windows around the previously established lead. Their spread measures agreement between windows. The real case has no sample-accurate timing label.

| Method | Synthetic median error | Synthetic P95 | Synthetic worst | C0561 median offset | C0561 window spread |
|---|---:|---:|---:|---:|---:|
| Normalized waveform correlation | 0.067 ms | 1.06 ms | 34.66 ms | 1116.291481 s | 13.37 ms |
| GCC exponent 0.5 | 0.062 ms | 0.92 ms | 34.90 ms | 1116.291664 s | 13.60 ms |
| GCC exponent 0.75 | 0.061 ms | 0.94 ms | 34.90 ms | 1116.293665 s | 1.38 ms |
| GCC-PHAT | 0.063 ms | 0.92 ms | 34.88 ms | 1116.247462 s | 112.82 ms |

All four methods landed within 50 ms on all 123 gold windows. Local affine slope estimates are saved for nine sufficiently long affine cases. Both repeated-event positions gave the same strong local confidence. The 0.75 exponent had a median peak-to-largest-rival ratio of about 120 at each occurrence. This ratio is distinct from DAEDAL’s reported PSR. A local peak can help refine a lead, but a geographically or temporally separated competitor still needs explicit evaluation.

## Literature and implementation shortlist

| Candidate | Operating principle and cost | OpenSync decision |
|---|---|---|
| Audfprint, MIT | Sparse spectral peaks form landmark pairs, hashed by frequency and separation. Index cost grows with the number of stored landmarks. Match cost depends on collisions and how many offsets must be voted. Python reference implementation. | Existing Go discovery is already in this family. Benchmark alternative window scales or quotas only when there is a demonstrated recall gap. Repetitive events and weak far-field landmarks remain difficult. [Audfprint](https://github.com/dpwe/audfprint) |
| Panako, AGPL-3.0 repository metadata | Uses fingerprints designed to tolerate time-scale and pitch changes. More search dimensions require more work than simple offset voting. Java reference. | Candidate for known high clock-skew or resampling failures. Compare through its research executable before considering an integration. GPL/AGPL combination and distribution obligations need separate review before any code reuse. [Panako source](https://github.com/JorenSix/Panako) · [2014 paper](https://backoffice.biblio.ugent.be/download/5754913/5754915) |
| LAION, Apache-2.0 | 128-dimensional embeddings of 16 kHz one-second windows. GPU can batch extraction. Exact scoring increases with the number of query and reference windows. ANN can reduce retrieval work with memory and recall tradeoffs. | Existing OpenSync pilots already justify ranking and review research. The 90-file hybrid reduced reference searches from 337 to 150 with identical XML but a smaller hypothesis archive. ANN remains untested, and dense scoring of the existing project was inexpensive relative to acoustic verification. Repeated content still produces high scores. [Model card](https://huggingface.co/laion/neural-audio-fingerprint) |
| GCC, multiband weighting, sub-sample peak refinement | Cross-spectral weighting and FFT correlation cost approximately N log N in time and N in working storage per window. Hard PHAT weighting can overemphasize weak or reverberant bins. Spectral corroboration and windows separated in time help guard against unstable peaks. | Exponent 0.75 is a candidate for opt-in refinement experiments with separate holdout and competing-offset checks. The experiment used independent code and no production dependency. Multiband weights and adaptive band selection remain untested here. [Knapp and Carter](https://www.ee.iitb.ac.in/course/~sachinnayak/finalpaper2.pdf) |
| BEATsCA and BioDCASE alignment | Confidence-weighted cross-attention over learned representations. Model inference and pair attention add compute and memory. Challenge recordings are autonomous bioacoustic units. | Interesting research for far-field recovery. The reported challenge scores do not establish gains on this corpus. No license was confirmed for the referenced code repository. [BEATsCA paper](https://arxiv.org/abs/2509.16926) · [Challenge results](https://biodcase.github.io/challenge2025/task1-results) |
| Robust global affine and graph optimization | Anchored sparse equations can estimate offsets and clock rates jointly. Robust losses can downweight inconsistent edges when redundant paths constrain their residuals. A tree bridge or common repeated event may remain ambiguous under any loss. | Compare against guarded global affine already present. Independent holdout improvement is required before switching timelines. Sparse Huber, Tukey, RANSAC and factor-graph variants were reviewed conceptually and have no new measured comparison in this batch. [Kammerl et al., ICASSP 2014](https://research.google/pubs/temporal-synchronization-of-multiple-audio-signals/) |

DAEDAL Sync informed the 0.75 weighting trial and the review of global drift. Its observed implementation remains a behavioral reference. The research scripts contain no DAEDAL or third-party algorithm source.

## Reproduction

```powershell
python tools/benchmark_sampling.py <synthetic-directory> <fresh-output> --real-project <saved-project> --real-media <media-root>
python tools/benchmark_sampling.py <synthetic-directory> <fresh-repeat-output> --only-real --real-project <saved-project> --real-media <media-root>
python tools/score_sampling.py <synthetic-directory>/truth.json <output>
python tools/benchmark_alignment.py <synthetic-directory> <output>/alignment-guarded.json --real-pcm <prepared-PCM-directory>
go test ./internal/autosync ./internal/researchmatch ./internal/syncgraph
```

Python and NumPy are research tools. The A/B runs compiled Go binaries with temporary overlays. Each output directory is explicitly allocated, and `--resume` retains completed arms and failed logs. No production code, source media, or previous benchmark outputs are altered by the experiment.
