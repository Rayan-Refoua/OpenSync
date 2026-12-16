package autosync

import (
	"context"
	"reflect"
	"testing"
)

func TestProgressiveDraftExcludesAmbiguity(t *testing.T) {
	records := []MediaRecord{{ID: "a", Duration: 150}, {ID: "b", Duration: 60}, {ID: "c", Duration: 60}}
	a, b := testRelation(0, 1, 7, .9), testRelation(0, 2, 24, .9)
	b.Ambiguous = true
	var events []ProgressEvent
	ctx := WithProgressObserver(context.Background(), func(e ProgressEvent) { events = append(events, e) })
	previewEvidence(ctx, records, []*PairEvidence{a, b}, "", "draft")
	if len(events) != 1 || events[0].Kind != "layout" || recordingLayout(events[0].Layout, 2).ComponentSize != 1 || recordingLayout(events[0].Layout, 1).Start != 7 {
		t.Fatalf("bad preview: %+v", events)
	}
	b.Ambiguous = false
	b.Validation = &HoldoutReport{Contradictory: 1}
	previewEvidence(ctx, records, []*PairEvidence{b}, "", "contradiction")
	if len(events) != 1 || a.Validation != nil {
		t.Fatal("preview exposed a contradiction or mutated evidence")
	}
}

func TestRankedSpectrumMatchesDenseLandmarks(t *testing.T) {
	noise := fixtureNoise(6, 891)
	sparse := make([]int16, len(noise))
	copy(sparse[16000:], noise[:1200])
	tone := make([]int16, len(noise))
	for i := range tone {
		tone[i] = int16((i % 8) * 4096)
	}
	for _, x := range [][]int16{noise, noise[:1024], sparse, tone, make([]int16, 32000)} {
		dense := fingerprintSpectrum(x)
		ranked, cut, _ := rankedSpectrum(x, true)
		for _, ties := range []bool{false, true} {
			want, m := fingerprintFromSpectrum(x, 0, dense, ties)
			got, g := fingerprintFromSpectrum(x, 0, ranked, ties, cut)
			if !reflect.DeepEqual(got, want) || m.TiedPeaks != g.TiedPeaks {
				t.Fatalf("landmarks changed at %d samples, ties=%v", len(x), ties)
			}
		}
	}
}
