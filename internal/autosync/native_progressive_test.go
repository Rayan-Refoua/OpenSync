package autosync

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestChronologyEndpointsRequireIndependentAudio(t *testing.T) {
	root := t.TempDir()
	audio := fixtureNoise(112, 2016)
	records := []MediaRecord{{ID: "master", Name: "master.wav", Source: filepath.Join(root, "master.wav"), Cache: filepath.Join(root, "master.wav"), Duration: 112, Audio: map[string]any{}}}
	if err := writeFixtureWAV(records[0].Cache, audio); err != nil {
		t.Fatal(err)
	}
	for i, start := range []int{8, 32, 56, 80} {
		name := fmt.Sprintf("C%04d.mov", i+1)
		stamp := time.Date(2011, 2, 3, 7, 0, start, 0, time.UTC)
		r := MediaRecord{ID: name, Name: name, Source: filepath.Join(root, "cam", name), Cache: filepath.Join(root, name+".wav"), Duration: 20, Audio: map[string]any{}, Video: map[string]any{"width": 1280}, FormatTags: map[string]any{"creation_time": stamp.Format(time.RFC3339)}, SourceMtime: stamp.Add(20 * time.Second).UnixNano()}
		if err := writeFixtureWAV(r.Cache, audio[start*16000:(start+20)*16000]); err != nil {
			t.Fatal(err)
		}
		records = append(records, r)
	}
	ctx := context.Background()
	progress := startNativeProgress(ctx)
	defer progress.close()
	for _, q := range []int{1, 4} {
		var edges []*PairEvidence
		for i := 1; i <= 4; i++ {
			if i != q {
				edges = append(edges, testRelation(0, i, float64(8+(i-1)*24), .9))
			}
		}
		a := NewNativeAnalyzer(records)
		defer a.Close()
		out := t.TempDir()
		early, err := a.chronologyFirst(ctx, edges, nil, out, progress, true)
		if err != nil || len(early) != 1 || early[0].Query != q || math.Abs(early[0].Selected.Offset-float64(8+(q-1)*24)) > .001 || early[0].Validation.Passed < 3 {
			t.Fatalf("endpoint %d: %+v %v", q, early, err)
		}
		got, err := a.recover(ctx, append(edges, early...), out)
		if err != nil || len(got) != 0 {
			t.Fatalf("unnecessary broad recovery: %v %v", got, err)
		}
		a.competingRecordings = map[int]bool{q: true}
		if early, err = a.chronologyFirst(ctx, edges, nil, out, progress, true); err != nil || len(early) != 0 {
			t.Fatal("competing matches need broad search")
		}
		a.competingRecordings = nil
		layout, _, err := nativeSolve(records, edges)
		if err != nil {
			t.Fatal(err)
		}
		if len(earlyChronologyEstimates(records, layout, true, false)) != 0 {
			t.Fatal("order hints bypassed disabled file-time placement")
		}
		occupied := recordingLayout(layout, q)
		occupied.Component = 1
		occupied.Knots = []TimePoint{{0, 40}, {20, 60}}
		if !occupiedByPeer(records, layout, occupied) {
			t.Fatal("a conflicting clip can occupy an already filled slot")
		}
		original := records[q]
		records[q].SourceMtime += int64(45 * time.Second)
		stamp, _ := time.Parse(time.RFC3339, original.FormatTags["creation_time"].(string))
		records[q].FormatTags = map[string]any{"creation_time": stamp.Add(45 * time.Second).Format(time.RFC3339)}
		if len(earlyChronologyEstimates(records, layout, false, true)) != 0 {
			t.Fatal("long gap or reversed order allowed an early exit")
		}
		records[q] = original
		records[q].SourceMtime += int64(time.Hour)
		if len(earlyChronologyEstimates(records, layout, false, true)) != 0 {
			t.Fatal("rewritten clock allowed a shortcut")
		}
		records[q] = original
		records[q].FormatTags = map[string]any{"encoder": "Lavf", "creation_time": original.FormatTags["creation_time"]}
		if len(earlyChronologyEstimates(records, layout, false, true)) != 0 {
			t.Fatal("transcoded clip allowed a shortcut")
		}
		records[q] = original
		records[q].Cache = filepath.Join(root, "wrong.wav")
		if err := writeFixtureWAV(records[q].Cache, fixtureNoise(20, 101)); err != nil {
			t.Fatal(err)
		}
		wrong := NewNativeAnalyzer(records)
		if early, err = wrong.chronologyFirst(ctx, edges, nil, t.TempDir(), progress, true); err != nil || len(early) != 0 {
			t.Fatalf("correct timestamps rescued unrelated audio: %v %v", early, err)
		}
		wrong.Close()
		records[q] = original
	}
}

func TestIndependentOccupancyHandoffs(t *testing.T) {
	var events []witnessBoundary
	add := func(key string, lo, hi float64) {
		events = append(events, witnessBoundary{lo, key, 1}, witnessBoundary{hi, key, -1})
	}
	add("cam", 0, 200)
	add("cam", 20, 180)
	add("mic", 10, 70)
	add("desk", 70, 90)
	add("desk", 150, 210)
	if got := corroboratedSpans(events); !reflect.DeepEqual(got, [][2]float64{{10, 90}, {150, 200}}) {
		t.Fatalf("lost handoff or hid free gap: %v", got)
	}
}

func TestVerificationDispatchOrder(t *testing.T) {
	records := []MediaRecord{{Duration: 1000}, {Duration: 4}, {Duration: 200}}
	pairs := []NativePair{{Reference: 0, Query: 1, Candidates: []NativeCandidate{{Votes: 10}}}, {Reference: 0, Query: 2, Candidates: []NativeCandidate{{Votes: 12}}}, {Reference: 0, Query: 2, Candidates: []NativeCandidate{{Votes: 100, Offset: 999}}}}
	if got := verificationOrder(records, pairs); !reflect.DeepEqual(got, []int{1, 2, 0}) {
		t.Fatal(got)
	}
}

func TestScreenPreservesRawAndSupportedWindows(t *testing.T) {
	ref := fixtureNoise(85, 1702)
	q := append([]int16(nil), ref[32*16000:52*16000]...)
	copy(q[:6*16000], fixtureNoise(6, 719))
	a := shortTestAnalyzer(t, ref, q)
	c := NativeCandidate{Offset: 32}
	full, err := a.assessCandidate(0, 1, c)
	if err != nil {
		t.Fatal(err)
	}
	screened, err := a.assessWithScreen(0, 1, c, .1)
	if err != nil || a.screenedWindows.Load() == 0 || len(full.Observations) != len(screened.Observations) {
		t.Fatalf("screen not exercised: %v", err)
	}
	for i, m := range screened.Observations {
		prior := full.Observations[i]
		if m.WaveOnly {
			if prior.Supported || prior.Wave >= .1 || m.Offset != prior.Offset {
				t.Fatal("dropped useful observation")
			}
		} else if !reflect.DeepEqual(m, prior) {
			t.Fatal("changed survivor")
		}
	}
	if full.Status != screened.Status || !reflect.DeepEqual(full.Fit, screened.Fit) {
		t.Fatal("changed supported fit")
	}
}
