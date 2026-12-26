package autosync

import "testing"

func TestRetryTimeGridAndChannels(t *testing.T) {
	primary := map[string]any{"start_time": "1", "duration": "90", "sample_rate": "48000", "channels": 2}
	delayed := map[string]any{"start_time": "2", "duration": "90", "sample_rate": "48000", "channels": 2}
	r := MediaRecord{Audio: primary, AudioStreams: []map[string]any{primary, delayed}, Duration: 90}
	got := retryInputs(r)
	if len(got) != 2 || got[0] != (RecoveryInput{0, 1}) || got[1] != (RecoveryInput{0, 2}) {
		t.Fatal(got)
	}
	r.RecoveryInput = &got[1]
	if r.AuditionInput() != got[1] || r.analysisMap() != "0:a:0" {
		t.Fatal("primary cache changed")
	}
}

func TestAlternateMatchesRequireOneTimeline(t *testing.T) {
	hit := func(ref int, offset, slope float64) inputHit {
		p := &NativeProfile{Model: &NativeRelationModel{Offset: offset, Slope: slope}}
		return inputHit{pair: NativeProfilePair{Reference: ref, Profiles: []*NativeProfile{p}}}
	}
	positions := []NativeLayout{{Component: 1, Knots: []TimePoint{{0, 0}, {100, 100}}}, {Component: 1, Knots: []TimePoint{{0, 10}, {100, 110}}}}
	left, right := hit(0, 20, 0), hit(1, 10, 0)
	if !sameInputPlacement(left, right, 50, positions) {
		t.Fatal("coincident placements rejected")
	}
	for _, other := range []inputHit{hit(0, 32, 0), hit(1, 10, .001)} {
		if sameInputPlacement(left, other, 50, positions) {
			t.Fatal("conflicting inputs")
		}
	}
	positions[1].Component = 2
	if sameInputPlacement(left, right, 50, positions) {
		t.Fatal("unrelated groups")
	}
}

func TestRetryDirectedLandmarks(t *testing.T) {
	records := []MediaRecord{{Duration: 70}, {Duration: 30}}
	hashes := make([][]Fingerprint, 2)
	for i := int64(0); i < 10; i++ {
		hashes[1] = append(hashes[1], Fingerprint{i, 128 + i})
	}
	index := indexLandmarks(hashes)
	if len(index.search(records, 0, hashes[1], false)) != 0 {
		t.Fatal("changed normal voting order")
	}
	if len(index.search(records, 1, hashes[1], true)) != 0 {
		t.Fatal("self-match")
	}
	if pairs := index.search(records, 0, hashes[1], true); len(pairs) != 1 || pairs[0].Reference != 1 {
		t.Fatal(pairs)
	}
}
