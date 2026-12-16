package autosync

import (
	"context"
	"fmt"
	"math"
)

func (a *NativeAnalyzer) chronologyFirst(ctx context.Context, edges []*PairEvidence, discovery []NativePair, out string, progress *nativeProgress, fileTime bool) ([]*PairEvidence, error) {
	if len(edges) == 0 {
		return nil, nil
	}
	layout, _, err := nativeSolve(a.records, edges)
	if err != nil {
		return nil, err
	}
	// Avoid early holdout work when we do not have a plausible neighbor.
	orderHint := analysisSettings(ctx).GuideRecorderOrder
	if len(earlyChronologyEstimates(a.records, layout, orderHint, fileTime)) == 0 {
		return nil, nil
	}
	progress.set("Checking likely chronological matches")
	anchors, err := a.validateEdges(edges, out, "chronology-first-anchors-")
	if err != nil {
		return nil, err
	}
	verified := make(map[[2]int]*HoldoutReport, len(anchors))
	for _, edge := range anchors {
		verified[[2]int{edge.Reference, edge.Query}] = edge.Validation
	}
	for _, edge := range edges {
		edge.Validation = verified[[2]int{edge.Reference, edge.Query}]
	}
	layout, graph, err := nativeSolve(a.records, anchors)
	if err != nil {
		return nil, err
	}

	estimates := earlyChronologyEstimates(a.records, layout, orderHint, fileTime)
	conflicts, _ := graph["rejected_edges"].([]map[string]any)
	blocked := map[int]bool{}
	for _, e := range edges {
		// Previously supported local or competing placements get broad recovery.
		blocked[e.Query], blocked[e.Reference] = true, true
	}
	targets := estimates[:0]
	for _, estimate := range estimates {
		if len(estimate.Anchors) == 3 {
			uncertain := len(conflicts) > 0
			for _, id := range estimate.Anchors {
				uncertain = uncertain || a.competingRecordings[id]
			}
			if uncertain {
				continue
			}
		}
		if !blocked[estimate.Recording] && !a.competingRecordings[estimate.Recording] {
			targets = append(targets, estimate)
		}
	}
	pairs := dateGuidedPairsForEstimates(a.records, layout, nil, discovery, targets, true)
	if len(pairs) == 0 {
		return nil, nil
	}
	found, err := a.verify(ctx, pairs, out, "chronology-first-v1")
	if err != nil {
		return nil, err
	}
	seed := map[[2]int]float64{}
	for _, pair := range pairs {
		seed[[2]int{pair.Reference, pair.Query}] = pair.Candidates[0].Offset
	}
	candidates := found[:0]
	for _, edge := range found {
		selected := edge.Selected
		rival := false
		for _, c := range edge.Candidates {
			if c.Status == "acoustically_supported_not_certified" && math.Abs(c.Offset-selected.Offset) > analysisSettings(ctx).Verification.EventToleranceMS/1000 {
				rival = true
				break
			}
		}
		if !rival && selected.Method == "calibrated_chronology_audio_search" && math.Abs(selected.Offset-seed[[2]int{edge.Reference, edge.Query}]) <= .5 {
			candidates = append(candidates, edge)
		}
	}
	checked, err := a.validateEdges(candidates, out, "chronology-first-")
	if err != nil {
		return nil, err
	}
	strong := checked[:0]
	for _, edge := range checked {
		v := edge.Validation
		if v.Excluded && v.Passed >= 3 && v.Contradictory == 0 && v.Coverage >= .6 && v.Maximum != nil && *v.Maximum <= .05 {
			strong = append(strong, edge)
		}
	}
	solved, _, err := nativeSolve(a.records, append(append([]*PairEvidence(nil), anchors...), strong...))
	if err != nil {
		return nil, err
	}
	starts := map[int]ChronologicalPlacement{}
	for _, p := range targets {
		starts[p.Recording] = p
	}
	confirmed := map[int]bool{}
	for _, m := range solved {
		p, ok := starts[m.Recording]
		if !ok || !chronologyEarlyAnchor(m) {
			continue
		}
		start := MapTime(m.Knots, -sourceOrigin(a.records[m.Recording]))
		if len(p.Anchors) == 3 {
			// A new leading clip can translate the whole component. Compare
			// relative to the adjacent anchor, never the old timeline origin.
			neighbor := p.Anchors[0]
			prior, now := recordingLayout(layout, neighbor), recordingLayout(solved, neighbor)
			if !chronologyEarlyAnchor(prior) || !chronologyEarlyAnchor(now) || occupiedByPeer(a.records, solved, m) {
				continue
			}
			p.Start += MapTime(now.Knots, 0) - MapTime(prior.Knots, 0)
		}
		if math.Abs(start-p.Start) <= .75 {
			confirmed[m.Recording] = true
		}
	}
	outcome := strong[:0]
	for _, edge := range strong {
		if confirmed[edge.Query] {
			outcome = append(outcome, edge)
		}
	}
	detail := fmt.Sprintf("Chronology-first recovery checked %d predicted matches. %d joined the main component before broad recovery.", len(pairs), len(outcome))
	fmt.Println(detail)
	observe(ctx, ProgressEvent{Kind: "source", Detail: detail})
	return outcome, nil
}

func earlyChronologyEstimates(records []MediaRecord, layout []NativeLayout, orderHint, fileTime bool) []ChronologicalPlacement {
	models := map[int]NativeLayout{}
	for _, m := range layout {
		models[m.Recording] = m
	}
	start := func(i int) float64 {
		return MapTime(models[i].Knots, -sourceOrigin(records[i]))
	}
	groups, keys := continuitySeries(records)
	var estimates []ChronologicalPlacement
	for _, key := range keys {
		series := groups[key]
		unique := true
		for i := 1; i < len(series); i++ {
			if series[i].sequence <= series[i-1].sequence {
				unique = false
				break
			}
		}
		if !unique {
			continue
		}
		for i, entry := range series {
			if !fileTime || models[entry.id].Status != "unresolved_no_supported_relation" {
				continue
			}
			// Leave interior gaps with two anchors to the bracketed search.
			if i > 0 && i+1 < len(series) && chronologyEarlyAnchor(models[series[i-1].id]) && chronologyEarlyAnchor(models[series[i+1].id]) {
				continue
			}
			for _, step := range []int{-1, 1} {
				if p, ok := adjacentEstimate(records, models, series, i, step); ok {
					estimates = append(estimates, p)
					break
				}
			}
		}
		for i := 1; i+1 < len(series); i++ {
			a, b, c := series[i-1], series[i], series[i+1]
			if a.sequence+1 != b.sequence || b.sequence+1 != c.sequence {
				continue
			}
			left, target, right := models[a.id], models[b.id], models[c.id]
			if !chronologyEarlyAnchor(left) || !chronologyEarlyAnchor(right) || target.ComponentSize != 1 ||
				target.Status != "unresolved_no_supported_relation" || records[b.id].Audio == nil {
				continue
			}

			group, _ := SourceTrackGroup(records[b.id])
			ag, _ := SourceTrackGroup(records[a.id])
			cg, _ := SourceTrackGroup(records[c.id])
			if group != ag || group != cg {
				continue
			}
			ids := [3]int{a.id, b.id, c.id}
			suspect := false
			for _, id := range ids {
				_, _, basis := detectSourceTrack(records[id])
				suspect = suspect || basis == "transcoded"
			}
			if suspect {
				continue
			}
			lo := MapTime(left.Knots, records[a.id].Duration)
			hi := start(c.id) - records[b.id].Duration
			if hi < lo {
				continue
			}
			predicted, ok := corroborateSearchDates(records, ids, start(a.id), start(c.id))
			ok = ok && fileTime
			basis := "corroborated_bracketing_dates"
			if (!ok || predicted < lo-.25 || predicted > hi+.25) && orderHint && hi-lo <= .5 {
				predicted, ok = (lo+hi)/2, true
				basis = "tight_recorder_order_acoustic_search_only"
			}
			if !ok || predicted < lo-.25 || predicted > hi+.25 {
				continue
			}
			estimates = append(estimates, ChronologicalPlacement{
				Recording: b.id, Start: math.Max(lo, math.Min(hi, predicted)), Uncertainty: 1,
				Basis: basis, Anchors: []int{a.id, c.id},
			})
		}
	}
	return estimates
}

func chronologyEarlyAnchor(m NativeLayout) bool {
	return m.Component == 1 && m.ComponentSize > 1 && m.Status == "acoustically_supported_not_certified" &&
		len(m.Knots) >= 2 && m.Error <= .05
}

func recordingLayout(layout []NativeLayout, id int) NativeLayout {
	for _, m := range layout {
		if m.Recording == id {
			return m
		}
	}
	return NativeLayout{}
}

func captureDuration(r MediaRecord) float64 {
	if d := number(r.Video["duration"]); d > 0 {
		return d
	}
	return r.Duration
}

func captureBounds(r MediaRecord, m NativeLayout) (float64, float64) {
	first := -sourceOrigin(r)
	return MapTime(m.Knots, first), MapTime(m.Knots, first+captureDuration(r))
}

func occupiedByPeer(records []MediaRecord, layout []NativeLayout, target NativeLayout) bool {
	group, _ := SourceTrackGroup(records[target.Recording])
	start, end := captureBounds(records[target.Recording], target)
	for _, other := range layout {
		if other.Recording == target.Recording || other.Component != target.Component || len(other.Knots) < 2 {
			continue
		}
		key, _ := SourceTrackGroup(records[other.Recording])
		if key != group {
			continue
		}
		lo, hi := captureBounds(records[other.Recording], other)
		if min(end, hi)-max(start, lo) > .05 {
			return true
		}
	}
	return false
}

// Project a clock only one counter beyond three solved neighbors, in either
// direction. The estimate can seed verification but cannot place a recording.
func adjacentEstimate(records []MediaRecord, models map[int]NativeLayout, series []continuityEntry, index, step int) (ChronologicalPlacement, bool) {
	var none ChronologicalPlacement
	q := series[index].id
	if index+3*step < 0 || index+3*step >= len(series) || records[q].Audio == nil || models[q].ComponentSize != 1 {
		return none, false
	}
	group, _ := SourceTrackGroup(records[q])
	ids := [4]int{q}
	var starts, ends [4]float64
	for i := range ids {
		entry := series[index+i*step]
		if entry.sequence-series[index].sequence != int64(i*step) {
			return none, false
		}
		id := entry.id
		ids[i] = id
		key, _ := SourceTrackGroup(records[id])
		_, _, basis := detectSourceTrack(records[id])
		if key != group || basis == "transcoded" {
			return none, false
		}
		if i == 0 {
			continue
		}
		m := models[id]
		if !chronologyEarlyAnchor(m) {
			return none, false
		}
		starts[i], ends[i] = captureBounds(records[id], m)
		if i > 1 && (step < 0 && ends[i] > starts[i-1]+.05 || step > 0 && ends[i-1] > starts[i]+.05) {
			return none, false
		}
	}
	// Absolute date settings can be wrong. Only differences within the
	// recorder matter. Some devices stamp file close, others stamp open.
	predict := func(kind string, atEnd bool) (float64, bool) {
		var stamps [4]float64
		for i, id := range ids {
			t, ok := recordingStamp(records[id], kind)
			if !ok {
				return 0, false
			}
			if atEnd {
				t -= captureDuration(records[id])
			}
			stamps[i] = t
			if i > 0 && (t-stamps[i-1])*float64(step) <= 0 {
				return 0, false
			}
		}
		p := starts[1] + (stamps[0] - stamps[1])
		for i := 2; i < 4; i++ {
			if math.Abs(starts[i]+(stamps[0]-stamps[i])-p) > .75 {
				return 0, false
			}
		}
		return p, true
	}
	p, ok := predict("sidecar_creation", false)
	if !ok {
		p, ok = predict("container_creation", false)
	}
	if !ok {
		return none, false
	}
	corroborated := false
	for _, end := range []bool{false, true} {
		if v, valid := predict("filesystem_mtime", end); valid && math.Abs(p-v) <= .75 {
			corroborated = true
		}
	}
	gap := p - ends[1]
	if step > 0 {
		gap = starts[1] - p - captureDuration(records[q])
	}
	if !corroborated || gap < -.25 || gap > min(10, captureDuration(records[ids[1]])) {
		return none, false
	}
	return ChronologicalPlacement{Recording: q, Start: p, Uncertainty: 1, Basis: "adjacent_recorder_clock_search_only", Anchors: ids[1:]}, true
}

func corroborateSearchDates(records []MediaRecord, ids [3]int, left, right float64) (float64, bool) {
	predict := func(kind string, end bool) (float64, bool) {
		var stamps [3]float64
		for i, id := range ids {
			t, ok := recordingStamp(records[id], kind)
			if !ok {
				return 0, false
			}
			if end {
				t -= records[id].Duration
			}
			stamps[i] = t
		}
		if stamps[0] >= stamps[1] || stamps[1] >= stamps[2] {
			return 0, false
		}
		a := left + (stamps[1] - stamps[0])
		b := right + (stamps[1] - stamps[2])
		return (a + b) / 2, math.Abs(a-b) <= .75
	}
	created, ok := predict("sidecar_creation", false)
	if !ok {
		created, ok = predict("container_creation", false)
	}
	if !ok {
		return 0, false
	}
	matches := false
	for _, end := range []bool{false, true} {
		modified, ok := predict("filesystem_mtime", end)
		if !ok {
			continue
		}
		if math.Abs(created-modified) > .75 {
			return 0, false
		}
		matches = true
	}
	return created, matches
}
