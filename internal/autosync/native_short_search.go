package autosync

import (
	"math"
	"sort"
	"sync"
	"sync/atomic"

	"opensync/internal/researchmatch"
)

type shortPeak struct{ offset, score float64 }
type ShortWindowEvidence struct {
	Measurement      *Measurement `json:"measurement"`
	ReferenceSeconds float64      `json:"reference_seconds_searched"`
	Competitor       float64      `json:"strongest_distant_competitor"`
	PeakWidth        float64      `json:"near_peak_width_seconds"`
}

// Short recordings cannot supply twelve informative, non-overlapping regions.
// This fallback reserves two longer regions with a 40 ms guard, fits ONLY a
// constant offset on the first, and tests it on the second. Each region must
// independently beat every distant position in the reference, not just a few
// sampled negative controls. Discovery remains acoustics-only and unseeded.
func (a *NativeAnalyzer) shortPartitionProfile(ref, query int) (*NativeProfile, error) {
	d, rd := a.records[query].Duration, a.records[ref].Duration
	if d < 2 || d > 12 || rd < d+2 || rd > 3600 {
		return nil, nil
	}
	result := &NativeProfile{Prior: NativePrior{Method: "short_partition_global_waveform"}, VerificationMode: "two_guarded_regions_full_reference_competition", Status: "insufficient_short_partition_evidence", Overlap: d - .1}
	block := (d - .1) / 2
	starts := []float64{.05 + .02, .05 + block + .02}
	policy := analysisSettings(a.ctx)
	// Both windows must independently pass. On long references, defer the
	// audit scan until the fit qualifies. Keep joint scans for persistent
	// evidence, exhaustive analysis and small working sets to avoid rereads.
	ws := memoryWorkspace(a.ctx)
	if ws != nil && ws.audio != nil && rd >= 180 && roundFrame(rd*16000)*2 <= ws.audio.limit/4 &&
		!policy.DisableSearchShortcuts && policy.Recovery != "forensic" && policy.TimingProfiles != "dense" {
		first, err := a.shortGlobalWindow(ref, query, starts[0], block-.04)
		if err != nil {
			return nil, err
		}
		if first == nil {
			return result, nil
		}
		result.ShortWindows = append(result.ShortWindows, first)
		if !usableShortWindow(first, d, rd) {
			return result, nil
		}
		starts = starts[1:]
	}
	windows, err := a.shortGlobalWindows(ref, query, starts, block-.04)
	if err != nil {
		return nil, err
	}
	for _, window := range windows {
		if window == nil {
			return result, nil
		}
		result.ShortWindows = append(result.ShortWindows, window)
	}
	first, second := result.ShortWindows[0], result.ShortWindows[1]
	for _, w := range result.ShortWindows {
		m := w.Measurement
		if !usableShortWindow(w, d, rd) {
			return result, nil
		}
		m.Offset = math.Max(0, math.Min(rd-d, m.Offset))
		m.Precise = true
	}
	fit, audit := first.Measurement, second.Measurement
	model := &NativeRelationModel{Kind: "constant", Offset: fit.Offset}
	checked := judgeNative(model, []*Measurement{audit}, .025, 1)
	if !checked.Passes {
		result.Status = "inconsistent_short_partition_offsets"
		return result, nil
	}
	result.Prior.Offset = fit.Offset
	result.Training = []*Measurement{fit}
	result.Audit = []*Measurement{audit}
	result.Model = model
	result.AuditResult = &checked
	result.Confidence = math.Min(fit.Wave-fit.Control, audit.Wave-audit.Control)
	result.Range = []float64{fit.QueryTime - fit.Window/2, audit.QueryTime + audit.Window/2}
	result.Supported = 2
	result.Limit = .025
	result.Status = "validated_relation"
	return result, nil
}

func usableShortWindow(w *ShortWindowEvidence, d, rd float64) bool {
	m := w.Measurement
	return m.Supported && w.PeakWidth <= .025 && roundFrame(m.Offset*16000) >= 0 && roundFrame((m.Offset+d)*16000) <= roundFrame(rd*16000)
}

// Search every valid lag at all eight PCM phases. Two-millisecond bins retain their actual strongest
// sample lag; they bound peak bookkeeping without changing the winning sample.
// The 100 ms event neighborhood is NOT the allowed timing residual.
func (a *NativeAnalyzer) shortGlobalWindow(ref, query int, start, length float64) (*ShortWindowEvidence, error) {
	windows, err := a.shortGlobalWindows(ref, query, []float64{start}, length)
	if err != nil {
		return nil, err
	}
	return windows[0], nil
}

// Both guarded windows need exactly the same reference PCM and lags. Read
// each tile once for all eight phases. Retire it when its last worker leaves.
func (a *NativeAnalyzer) shortGlobalWindows(ref, query int, starts []float64, length float64) ([]*ShortWindowEvidence, error) {
	duration := a.records[ref].Duration
	length = float64(roundFrame(length*16000)) / 16000
	positions := int(math.Floor((duration-length)*2000)) + 1
	results := make([]*ShortWindowEvidence, len(starts))
	if positions <= 0 {
		return results, nil
	}
	var windows []*preparedQuery
	var queries []*researchmatch.CorrelationQuery
	for _, start := range starts {
		p, err := a.prepareQuery(query, float64(roundFrame(start*16000))/16000, length)
		if err != nil {
			return nil, err
		}
		if p == nil || p.energy < 1e-10 {
			break
		}
		windows = append(windows, p)
		queries = append(queries, p.correlation)
	}
	if len(windows) == 0 {
		return results, nil
	}
	correlate := researchmatch.ParallelCorrelations(queries...)
	paired := queries[0].PairedValidDots()
	step := 1
	if len(queries) == 1 && memoryWorkspace(a.ctx) != nil && !analysisSettings(a.ctx).DisableSearchShortcuts {
		step = 2
	}
	const tile = 120000
	tiles := make([]struct {
		once    sync.Once
		samples []float32
		err     error
		done    atomic.Int32
	}, (positions+tile-1)/tile)
	count := 8 * len(tiles)
	peaks := make([][][]shortPeak, len(windows))
	for j := range windows {
		peaks[j] = make([][]shortPeak, count)
	}
	errs := make([]error, count)
	a.computeTasks(count/step, func(index int) {
		job := index * step
		t := &tiles[job/8]
		defer func() {
			if t.done.Add(int32(step)) == 8 {
				t.samples = nil
			}
		}()
		if err := a.ctx.Err(); err != nil {
			errs[job] = err
			return
		}
		first := job / 8 * tile
		last := min(positions, first+tile)
		t.once.Do(func() {
			t.samples, t.err = a.read(ref, float64(first)/2000, float64(last-first-1)/2000+length)
		})
		if t.err != nil {
			errs[job] = t.err
			return
		}
		phase := job % 8
		r := prepareWave(t.samples[phase:])
		n := len(windows[0].wave)
		if len(r) < n {
			return
		}
		if step == 2 {
			other := prepareWave(t.samples[phase+1:])
			x, y, err := paired(r, other)
			if err != nil {
				errs[job] = err
				return
			}
			peaks[0][job] = shortTilePeaks(r, x, windows[0], first, phase)
			if len(other) >= n {
				peaks[0][job+1] = shortTilePeaks(other, y, windows[0], first, phase+1)
			}
			return
		}
		dots, err := correlate(r)
		if err != nil {
			errs[job] = err
			return
		}
		for j, p := range windows {
			peaks[j][job] = shortTilePeaks(r, dots[j], p, first, phase)
		}
	})
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	for j, p := range windows {
		w, err := a.evaluateShortWindow(ref, p, peaks[j])
		if err != nil {
			return nil, err
		}
		if w == nil {
			break
		}
		results[j] = w
	}
	return results, nil
}

// At most 101 two-ms bins fit inside the excluded +/-100 ms neighborhood.
// Retain the same best 128 bins as a full sort, with earlier lags winning ties.
func shortTilePeaks(r, dots []float64, p *preparedQuery, first, phase int) []shortPeak {
	n := len(p.wave)
	peaks := make([]shortPeak, 0, 128)
	sum, squares := 0., 0.
	for _, v := range r[:n] {
		sum += v
		squares += v * v
	}
	var best shortPeak
	for i := 0; i <= len(r)-n; i++ {
		if i > 0 {
			old, new := r[i-1], r[i+n-1]
			sum += new - old
			squares += new*new - old*old
		}
		variance := squares - sum*sum/float64(n)
		score := 0.
		if variance > 1e-10 {
			score = math.Min(1, math.Abs(dots[i+n-1])/math.Sqrt(variance*p.energy))
		}
		if i%4 == 0 || score > best.score {
			best = shortPeak{float64(first+i)/2000 + float64(phase)/16000 - p.start, score}
		}
		if i%4 != 3 && i < len(r)-n {
			continue
		}
		if len(peaks) == cap(peaks) && best.score <= peaks[len(peaks)-1].score {
			continue
		}
		at := sort.Search(len(peaks), func(k int) bool { return peaks[k].score < best.score })
		if len(peaks) < cap(peaks) {
			peaks = peaks[:len(peaks)+1]
		}
		copy(peaks[at+1:], peaks[at:])
		peaks[at] = best
	}
	return peaks
}

func (a *NativeAnalyzer) evaluateShortWindow(ref int, prepared *preparedQuery, peaks [][]shortPeak) (*ShortWindowEvidence, error) {
	start, length, duration := prepared.start, prepared.length, a.records[ref].Duration
	best := shortPeak{score: -1}
	for _, ps := range peaks {
		for _, p := range ps {
			if p.score > best.score {
				best = p
			}
		}
	}
	if best.score <= 0 {
		return nil, nil
	}
	competitor, lo, hi := 0., best.offset, best.offset
	for _, ps := range peaks {
		for _, p := range ps {
			if math.Abs(p.offset-best.offset) > .1 {
				competitor = math.Max(competitor, p.score)
			} else if p.score >= .9*best.score {
				lo = math.Min(lo, p.offset)
				hi = math.Max(hi, p.offset)
			}
		}
	}
	controls := max(0, int((duration-length-.2)/length))
	// No lower local peak can pass the existing waveform gates if the global
	// maximum fails them. Avoid expensive feature checks for these negatives.
	if controls < 2 || best.score < .1 || best.score < 1.5*competitor || best.score-competitor < .035 {
		return &ShortWindowEvidence{&Measurement{QueryTime: start + length/2, Window: length, Offset: best.offset, Wave: best.score, Controls: controls, Control: competitor, Competing: competitor}, duration, competitor, hi - lo}, nil
	}
	near := []shortPeak{}
	for _, ps := range peaks {
		for _, p := range ps {
			if math.Abs(p.offset-best.offset) <= .025 {
				near = append(near, p)
			}
		}
	}
	sort.Slice(near, func(i, j int) bool {
		if near[i].score != near[j].score {
			return near[i].score > near[j].score
		}
		return near[i].offset < near[j].offset
	})
	var m *Measurement
	var tried []float64
	for _, p := range near {
		duplicate := false
		for _, offset := range tried {
			if math.Abs(p.offset-offset) < .002 {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		tried = append(tried, p.offset)
		flux, err := a.fluxPrepared(ref, prepared, p.offset)
		if err != nil {
			return nil, err
		}
		candidate := &Measurement{QueryTime: start + length/2, Window: length, Offset: p.offset, Wave: p.score, Flux: flux, Controls: controls, Control: competitor, Competing: competitor, Distinct: p.score >= 1.5*competitor && p.score-competitor >= .035}
		candidate.Supported = a.signalSupported(candidate, controls, competitor, flux)
		if m == nil || candidate.Supported {
			m = candidate
		}
		if candidate.Supported || len(tried) >= 16 {
			break
		}
	}
	return &ShortWindowEvidence{m, duration, competitor, hi - lo}, nil
}
