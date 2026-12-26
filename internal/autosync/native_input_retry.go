package autosync

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
)

// Stream is the zero-based FFmpeg audio ordinal. Channel is one-based, or zero for a mix.
type RecoveryInput struct {
	Stream  int `json:"stream"`
	Channel int `json:"channel"`
}

// AuditionInput selects the signal behind the placement without changing
// the source metadata, primary cache digest or NLE channel mapping.
func (r MediaRecord) AuditionInput() RecoveryInput {
	if r.RecoveryInput != nil {
		return *r.RecoveryInput
	}
	return RecoveryInput{Stream: r.AnalysisStream}
}

func retryInputs(r MediaRecord) []RecoveryInput {
	if r.Audio == nil || r.Duration < 2 {
		return nil
	}
	var result []RecoveryInput
	for i, s := range r.AudioStreams {
		if i != r.AnalysisStream {
			if !alignedInput(r.Audio, s) {
				continue
			}
			result = append(result, RecoveryInput{i, 0})
		}
		if number(s["channels"]) == 2 {
			result = append(result, RecoveryInput{i, 1}, RecoveryInput{i, 2})
		}
	}
	return result
}

type inputTrial struct {
	index  int
	record MediaRecord
	audio  *directAudio
}

func (t *inputTrial) read(ctx context.Context, start, length float64) ([]int16, error) {
	first, count := pcmWindowFrames(start, length, roundFrame(t.record.Duration*16000))
	return t.audio.read(ctx, t.record, first, count)
}

type inputHit struct {
	pair  NativeProfilePair
	input *RecoveryInput
}

func preservesEdges(before, after []*PairEvidence) bool {
	seen := map[*PairEvidence]bool{}
	for _, e := range after {
		seen[e] = true
	}
	for _, e := range before {
		if !seen[e] {
			return false
		}
	}
	return true
}

func (a *NativeAnalyzer) retryUnresolved(layout []NativeLayout, profiles []NativeProfilePair, distributed *NativeDistributedReport, blocked map[int]bool, rejected map[ReviewPair]bool, predictions map[int]recorderPrediction, o NativeSyncOptions) ([]inputHit, error) {
	if len(layout) < 2 || (len(a.primaryHashes) == 0 && !o.CacheEnabled) {
		return nil, nil
	}
	positions := make([]NativeLayout, len(layout))
	eligible := false
	for _, m := range layout {
		positions[m.Recording] = m
		if m.ComponentSize == 1 && !blocked[m.Recording] && len(retryInputs(a.records[m.Recording])) > 0 {
			eligible = true
		}
	}
	if !eligible {
		return nil, nil
	}
	skip := map[int]bool{}
	// Chronology is finalized after the graph. Exclude its pending placements
	// without running the waveform refinement pass twice.
	if o.Mode == "chronological" && (o.FileTimePlacement == nil || *o.FileTimePlacement) {
		planned := chronologicalPlacements(a.records, layout, blocked)
		planned = append(planned, trailingFilenamePlacements(a.records, layout, blocked, planned)...)
		for _, p := range planned {
			skip[p.Recording] = true
		}
	}
	usedAsQuery := map[int]bool{}
	for _, p := range profiles {
		for _, v := range p.Profiles {
			if v.Model != nil {
				skip[p.Query] = true
				skip[p.Reference] = true
			}
		}
	}
	for _, p := range nativeComparisonPlacements(a.records, layout, profiles, distributed) {
		skip[int(number(p["recording"]))] = true
	}
	var index landmarkIndex
	var found []inputHit
	trial := NewNativeAnalyzer(a.records)
	trial.ctx = a.ctx
	defer trial.Close()
	// Resolve short queries before probing the longer references they can rescue.
	order := append([]NativeLayout(nil), layout...)
	sort.SliceStable(order, func(i, j int) bool {
		return a.records[order[i].Recording].Duration < a.records[order[j].Recording].Duration
	})
	for _, m := range order {
		if err := a.ctx.Err(); err != nil {
			return nil, err
		}
		q := m.Recording
		_, estimated := predictions[q]
		if m.ComponentSize != 1 || !strings.HasPrefix(m.Status, "unresolved") || estimated || blocked[q] || skip[q] {
			continue
		}
		inputs := retryInputs(a.records[q])
		if len(inputs) == 0 {
			continue
		}
		if index == nil {
			hashes := a.primaryHashes
			if len(hashes) == 0 {
				hashes = make([][]Fingerprint, len(a.records))
				for i, r := range a.records {
					data, err := workspaceRead(a.ctx, filepath.Join(o.Output, "features-native", r.ID+".json"))
					var cached fingerprintCache
					if err != nil || json.Unmarshal(data, &cached) != nil || cached.Digest != r.CacheSHA || cached.Version != fingerprintVersion {
						return nil, a.ctx.Err()
					}
					hashes[i] = cached.Hashes
				}
			}
			index = indexLandmarks(hashes)
		}
		detail := fmt.Sprintf("INPUT RETRY %s: %d alternate audio inputs", a.records[q].Name, len(inputs))
		fmt.Println(detail)
		observe(a.ctx, ProgressEvent{Kind: "source", Detail: detail})
		var winner *inputHit
		var stereo [2][]int16
		conflict := false
		for _, in := range inputs {
			var seed []int16
			if in.Channel > 0 {
				if in.Channel == 1 {
					var err error
					stereo, err = readStereoProbe(a.ctx, a.records[q], in.Stream)
					if err != nil {
						if a.ctx.Err() != nil {
							return nil, a.ctx.Err()
						}
						fmt.Printf("INPUT RETRY skipped %s: %v\n", a.records[q].Name, err)
						conflict = true
						break
					}
				}
				seed = stereo[in.Channel-1]
			}
			hits, err := trial.tryInput(index, q, in, blocked, rejected, seed)
			if a.ctx.Err() != nil {
				return nil, a.ctx.Err()
			}
			if err != nil {
				fmt.Printf("INPUT RETRY skipped %s: %v\n", a.records[q].Name, err)
				conflict = true
				break
			}
			for _, hit := range hits {
				// Do not use a primary mic as an anchor if that clip now relies
				// on an alternate input. The two signals may describe different events.
				if usedAsQuery[hit.pair.Reference] {
					conflict = true
					break
				}
				if winner != nil {
					if !sameInputPlacement(*winner, hit, a.records[q].Duration, positions) {
						conflict = true
						break
					}
					if winner.pair.Profiles[0].Confidence >= hit.pair.Profiles[0].Confidence {
						continue
					}
				}
				winner = &hit
			}
			if conflict {
				break
			}
		}
		if err := checkSource(a.records[q]); err != nil {
			return nil, err
		}
		if conflict || winner == nil {
			continue
		}
		usedAsQuery[q] = true
		found = append(found, *winner)
		skip[winner.pair.Reference] = true
	}
	return found, a.ctx.Err()
}

func sameInputPlacement(a, b inputHit, duration float64, positions []NativeLayout) bool {
	left, right := positions[a.pair.Reference], positions[b.pair.Reference]
	if left.Component != right.Component || len(left.Knots) < 2 || len(right.Knots) < 2 {
		return false
	}
	for _, t := range []float64{0, duration / 2, duration} {
		if math.Abs(MapTime(left.Knots, t+a.pair.Profiles[0].Model.predict(t))-MapTime(right.Knots, t+b.pair.Profiles[0].Model.predict(t))) > .025 {
			return false
		}
	}
	return true
}

func (a *NativeAnalyzer) tryInput(index landmarkIndex, q int, in RecoveryInput, blocked map[int]bool, rejected map[ReviewPair]bool, seed []int16) ([]inputHit, error) {
	r := a.records[q]
	r.AnalysisStream = in.Stream
	r.trialChannel = in.Channel
	audio := newDirectAudio()
	audio.limit = 32 << 20
	defer audio.Close()
	// Never route a selected channel through the native whole-file mono reader.
	audio.pcmChecked[r.ID] = true
	if len(seed) > 0 {
		audio.retain(audioWindowKey(r.ID, 0), seed)
	}
	a.trial = &inputTrial{q, r, audio}
	defer func() { a.trial = nil }()
	pcm, err := a.trial.read(a.ctx, 0, math.Min(50, r.Duration))
	if err != nil {
		return nil, err
	}
	hashes, _ := FingerprintSamples(pcm, 0)
	pairs := index.search(a.records, q, uniqueFingerprints(hashes), true)
	type lead struct {
		ref int
		c   NativeCandidate
	}
	var leads []lead
	for _, p := range pairs {
		if blocked[p.Reference] || rejected[orderedReviewPair(a.records[p.Reference].ID, r.ID)] {
			continue
		}
		for _, c := range p.Candidates {
			leads = append(leads, lead{p.Reference, c})
		}
	}
	sort.SliceStable(leads, func(i, j int) bool { return leads[i].c.Votes > leads[j].c.Votes })
	var hits []inputHit
	for i, l := range leads {
		if i >= 8 {
			// Abstain if an untested alternative ties the strongest lead.
			if l.c.Votes == leads[0].c.Votes {
				return nil, fmt.Errorf("too many equally strong alternatives")
			}
			break
		}
		prior := NativePrior{Method: fmt.Sprintf("alternate_audio_stream_%d_channel_%d", in.Stream, in.Channel), Offset: l.c.Offset, Score: float64(l.c.Votes)}
		profile, err := a.profileCandidate(l.ref, q, prior)
		if err != nil {
			return nil, err
		}
		if profile.Status != "validated_relation" {
			continue
		}
		pair := NativeProfilePair{Reference: l.ref, Query: q, Profiles: []*NativeProfile{profile}}
		hits = append(hits, inputHit{pair, &in})
	}
	return hits, nil
}

// Decode the two channels together. The same 50-second block feeds both
// fingerprinting and the ordinary profile reader, even for cached projects.
func readStereoProbe(ctx context.Context, r MediaRecord, stream int) ([2][]int16, error) {
	var pcm [2][]int16
	if err := checkSource(r); err != nil {
		return pcm, err
	}
	tool, err := mediaTool("ffmpeg")
	if err != nil {
		return pcm, err
	}
	r.AnalysisStream = stream
	args := analysisMediaArgs(ctx, r)
	args = append(args, "-ac", "2", "-ar", "16000", "-t", "50", "-f", "s16le", "-")
	data, err := mediaCommandContext(ctx, tool, args...).Output()
	if err != nil {
		return pcm, err
	}
	n := int(roundFrame(math.Min(50, r.Duration) * 16000))
	if len(data) < 4*n {
		return pcm, fmt.Errorf("incomplete stereo input")
	}
	for ch := range pcm {
		pcm[ch] = make([]int16, n)
		for i := range pcm[ch] {
			pcm[ch][i] = int16(binary.LittleEndian.Uint16(data[4*i+2*ch:]))
		}
	}
	return pcm, checkSource(r)
}
