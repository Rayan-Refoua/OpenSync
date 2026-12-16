package autosync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"opensync/internal/audio"
	"opensync/internal/researchmatch"
)

// The optional WAVs must contain mono 16 kHz PCM prepared identically for both builds.
func BenchmarkShortPartitionSearch(b *testing.B) {
	refPath, queryPath := os.Getenv("OPENSYNC_BENCH_REFERENCE"), os.Getenv("OPENSYNC_BENCH_QUERY")
	var a *NativeAnalyzer
	if refPath == "" && queryPath == "" {
		ref := fixtureNoise(125, 87171)
		first := 59*16000 + 4985
		a = shortTestAnalyzer(b, ref, ref[first:first+5*16000])
	} else {
		a = NewNativeAnalyzer([]MediaRecord{
			{Cache: refPath, Duration: benchmarkWAVDuration(b, refPath)},
			{Cache: queryPath, Duration: benchmarkWAVDuration(b, queryPath)},
		})
		b.Cleanup(a.Close)
	}
	b.ReportAllocs()
	b.ResetTimer()
	var result *NativeProfile
	for i := 0; i < b.N; i++ {
		var err error
		result, err = a.shortPartitionProfile(0, 1)
		if err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	if result == nil {
		b.Fatal("benchmark pair did not enter short timing search")
	}
	if refPath == "" && (result.Model == nil || math.Abs(result.Model.Offset-(59+4985./16000)) > .002) {
		b.Fatal("synthetic placement missed its known offset")
	}
	data, err := json.Marshal(result)
	if err != nil {
		b.Fatal(err)
	}
	b.Logf("profile SHA-256 %x (%s)", sha256.Sum256(data), result.Status)
}

func benchmarkWAVDuration(b *testing.B, path string) float64 {
	b.Helper()
	wav, err := audio.Open(path)
	if err != nil {
		b.Fatal(err)
	}
	defer wav.Close()
	return float64(wav.Frames()) / 16000
}

func shortTestAnalyzer(t testing.TB, reference, query []int16) *NativeAnalyzer {
	t.Helper()
	root := t.TempDir()
	records := []MediaRecord{}
	for i, samples := range [][]int16{reference, query} {
		name := []string{"reference.wav", "query.wav"}[i]
		path := filepath.Join(root, name)
		if err := writeFixtureWAV(path, samples); err != nil {
			t.Fatal(err)
		}
		records = append(records, MediaRecord{ID: name, Name: name, Source: path, Cache: path, Duration: float64(len(samples)) / 16000, Audio: map[string]any{"sample_rate": "16000"}})
	}
	a := NewNativeAnalyzer(records)
	t.Cleanup(a.Close)
	return a
}

func TestShortPartitionDeferredAudit(t *testing.T) {
	ref := fixtureNoise(181, 1789)
	query := append([]int16(nil), ref[160003:160003+4*16000]...)
	for _, kind := range []string{"match", "bad audit", "bad fit"} {
		t.Run(kind, func(t *testing.T) {
			q := append([]int16(nil), query...)
			if kind == "bad audit" {
				copy(q[32000:], fixtureNoise(2, 654))
			} else if kind == "bad fit" {
				copy(q, fixtureNoise(2, 987))
			}
			a := shortTestAnalyzer(t, ref, q)
			audio := newDirectAudio()
			defer audio.Close()
			a.ctx = context.WithValue(a.ctx, workspaceKey{}, &nativeWorkspace{audio: audio})
			got, err := a.shortPartitionProfile(0, 1)
			if err != nil {
				t.Fatal(err)
			}
			a.ctx = context.WithValue(a.ctx, analysisSettingsKey{}, AnalysisSettings{DisableSearchShortcuts: true})
			full, err := a.shortPartitionProfile(0, 1)
			if err != nil {
				t.Fatal(err)
			}
			want := 2
			if kind == "bad fit" {
				want = 1
			}
			if len(got.ShortWindows) != want || len(full.ShortWindows) != 2 || got.Status != full.Status ||
				(got.Model != nil) != (kind == "match") || got.Prior.Offset != full.Prior.Offset {
				t.Fatalf("deferred %+v full %+v", got, full)
			}
		})
	}
}

func TestLateTimingReusesShortPartitionEvidence(t *testing.T) {
	a := shortTestAnalyzer(t, fixtureNoise(70, 87171), fixtureNoise(4, 332))
	ctx := context.Background()
	seed := func(out string, peaks ...researchmatch.DistributedPeak) {
		t.Helper()
		report := NativeDistributedReport{Pairs: []NativeDistributedPair{{
			Reference: 0, Query: 1,
			DistributedResult: researchmatch.DistributedResult{Peaks: peaks},
		}}}
		if err := writeJSON(filepath.Join(out, "distributed-discovery.json"), report); err != nil {
			t.Fatal(err)
		}
	}
	firstPeak := researchmatch.DistributedPeak{Offset: 7, Score: .21}
	newPeak := researchmatch.DistributedPeak{Offset: 33, Score: .19}
	out := t.TempDir()
	seed(out, firstPeak)
	initial, err := a.runProfiles(ctx, out, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	seed(out, firstPeak, newPeak)
	reused, err := a.runProfiles(ctx, out, nil, initial)
	if err != nil {
		t.Fatal(err)
	}
	freshOut := t.TempDir()
	seed(freshOut, firstPeak, newPeak)
	fresh, err := a.runProfiles(ctx, freshOut, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(reused) != 1 || len(reused[0].Profiles) != 3 || a.reusedShortProfiles.Load() != 1 {
		t.Fatalf("expected two candidate profiles and one reused short search, got %+v", reused)
	}
	got, gotErr := json.Marshal(reused)
	want, wantErr := json.Marshal(fresh)
	if gotErr != nil || wantErr != nil || !bytes.Equal(got, want) {
		t.Fatalf("reused short search changed evidence (%v, %v)", gotErr, wantErr)
	}
}

func TestShortPartitionKnownOffsetsAndBoundaries(t *testing.T) {
	ref := fixtureNoise(72, 87171)
	for _, test := range []struct {
		name          string
		start, length float64
		degrade       bool
	}{
		{"origin", 0, 2.1, false}, {"fractional_sample_phase", 5.1231875, 4.2, true}, {"tile_boundary", 59.3123125, 8.1, false}, {"source_end", 67.8, 4.2, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			first, count := roundFrame(test.start*16000), roundFrame(test.length*16000)
			query := append([]int16(nil), ref[first:first+count]...)
			if test.degrade {
				noise := fixtureNoise(5, 332)
				for i := len(query) - 1; i > 0; i-- {
					query[i] = int16(-.6*float64(query[i]) - .15*float64(query[i-1]) + .05*float64(noise[i]))
				}
			}
			a := shortTestAnalyzer(t, ref, query)
			p, err := a.shortPartitionProfile(0, 1)
			if err != nil {
				t.Fatal(err)
			}
			if p == nil || p.Status != "validated_relation" {
				t.Fatalf("known match rejected: %+v", p)
			}
			if math.Abs(p.Model.Offset-test.start) > .002 {
				t.Fatalf("offset %.9f, want %.9f", p.Model.Offset, test.start)
			}
			if p.Model.Kind != "constant" || p.Model.Slope != 0 || len(p.Training) != 1 || len(p.Audit) != 1 {
				t.Fatal("short fallback invented drift or duplicate evidence")
			}
			train, audit := p.Training[0], p.Audit[0]
			if audit.QueryTime-audit.Window/2-(train.QueryTime+train.Window/2) < .039 {
				t.Fatal("holdout guard missing")
			}
		})
	}
}

func TestShortPartitionRejectsFalseAndAmbiguousMatches(t *testing.T) {
	base := fixtureNoise(30, 902)
	excerpt := append([]int16(nil), base[5*16000:9*16000]...)
	repeated := append([]int16(nil), base...)
	copy(repeated[20*16000:], excerpt)
	spliced := append([]int16(nil), base[5*16000:7*16000]...)
	spliced = append(spliced, base[20*16000:22*16000]...)
	partial := append([]int16(nil), base[5*16000:7*16000]...)
	partial = append(partial, fixtureNoise(2, 711)...)
	tone := make([]int16, len(base))
	for i := range tone {
		tone[i] = int16(10000 * math.Sin(float64(i)*2*math.Pi*330/16000))
	}
	for _, test := range []struct {
		name       string
		ref, query []int16
	}{
		{"repeated_music_passage", repeated, excerpt},
		{"inconsistent_half_offsets", base, spliced},
		{"only_one_matching_half", base, partial},
		{"stationary_tone", tone, tone[5*16000 : 9*16000]},
		{"silence", make([]int16, len(base)), make([]int16, 4*16000)},
		{"too_short", base, excerpt[:24000]},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := shortTestAnalyzer(t, test.ref, test.query)
			p, err := a.shortPartitionProfile(0, 1)
			if err != nil {
				t.Fatal(err)
			}
			if p != nil && p.Status == "validated_relation" {
				t.Fatalf("false acceptance: %+v", p)
			}
		})
	}
	for seed := 1; seed <= 8; seed++ {
		a := shortTestAnalyzer(t, base, fixtureNoise(4, uint32(seed+3000)))
		p, err := a.shortPartitionProfile(0, 1)
		if err != nil {
			t.Fatal(err)
		}
		if p != nil && p.Status == "validated_relation" {
			t.Fatalf("unrelated audio accepted, seed %d", seed)
		}
	}
}
