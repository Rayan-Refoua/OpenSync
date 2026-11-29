package autosync

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"opensync/internal/researchmatch"
)

func TestLateTimingReusesUnchangedPrior(t *testing.T) {
	root := t.TempDir()
	samples := fixtureNoise(64, 627)
	records := make([]MediaRecord, 2)
	for i, name := range []string{"reference", "query"} {
		pcm := samples
		if i == 1 {
			pcm = samples[30*16000 : 51*16000]
		}
		path := filepath.Join(root, name+".wav")
		if err := writeFixtureWAV(path, pcm); err != nil {
			t.Fatal(err)
		}
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		records[i] = MediaRecord{ID: name, Source: path, Cache: path, Name: name, Duration: float64(len(pcm)) / 16000,
			Audio: map[string]any{"sample_rate": "16000"}, SourceBytes: st.Size(), SourceMtime: st.ModTime().UnixNano()}
	}
	ctx := context.Background()
	a := NewNativeAnalyzer(records)
	defer a.Close()
	seed := func(out string, withRecovery bool) {
		t.Helper()
		evidence := filepath.Join(out, "evidence-v2")
		if err := os.MkdirAll(evidence, 0755); err != nil {
			t.Fatal(err)
		}
		candidate := &CandidateEvidence{NativeCandidate: NativeCandidate{Offset: 30},
			Observations: []*Measurement{{Supported: true, Wave: .8}, {Supported: true, Wave: .7}}}
		if err := writeJSON(filepath.Join(evidence, "pair.json"),
			PairEvidence{Reference: 0, Query: 1, Candidates: []*CandidateEvidence{candidate}}); err != nil {
			t.Fatal(err)
		}
		if withRecovery {
			report := NativeDistributedReport{Pairs: []NativeDistributedPair{{Reference: 0, Query: 1,
				DistributedResult: researchmatch.DistributedResult{Peaks: []researchmatch.DistributedPeak{{Offset: 7, Score: .21}}}}}}
			if err := writeJSON(filepath.Join(out, "distributed-discovery.json"), report); err != nil {
				t.Fatal(err)
			}
		}
	}
	out := t.TempDir()
	seed(out, false)
	first, err := a.runProfiles(ctx, out, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	seed(out, true)
	reused, err := a.runProfiles(ctx, out, nil, first)
	if err != nil {
		t.Fatal(err)
	}
	freshOut := t.TempDir()
	seed(freshOut, true)
	fresh, err := a.runProfiles(ctx, freshOut, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, gotErr := json.Marshal(reused)
	want, wantErr := json.Marshal(fresh)
	if gotErr != nil || wantErr != nil || !bytes.Equal(got, want) || a.reusedTimingCandidates.Load() != 1 ||
		len(reused) != 1 || len(reused[0].Profiles) < 2 {
		t.Fatalf("late pass changed evidence or skipped the new prior. Reused %d candidates, marshal errors %v and %v",
			a.reusedTimingCandidates.Load(), gotErr, wantErr)
	}
	if first[0].liveProfile(first[0].Profiles[0].Prior, true) != nil {
		t.Fatal("a dense profile was reused under the adaptive schedule")
	}
	cached, err := a.runProfiles(ctx, out, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cached[0].liveProfile(cached[0].Profiles[0].Prior, false) != nil {
		t.Fatal("a deserialized profile was eligible for partial reuse")
	}
}
