package desktop

import (
	"math"
	"opensync/internal/autosync"
	"testing"
)

func TestChronologicalTailUsesRecorderCounters(t *testing.T) {
	records := []autosync.MediaRecord{
		{ID: "high", Name: "C10.wav", Source: "card/C10.wav", Duration: 5, SourceMtime: 1},
		{ID: "anchor", Name: "C5.wav", Source: "card/C5.wav", Duration: 5},
		{ID: "low", Name: "C2.wav", Source: "card/C2.wav", Duration: 5, SourceMtime: 2},
	}
	models := []autosync.TimeModel{
		{Recording: 0, Component: 2, Rate: 1, Status: "unresolved_no_supported_relation"},
		{Recording: 1, Component: 1, Rate: 1, Status: "acoustically_supported_not_certified", Resolved: true},
		{Recording: 2, Component: 3, Rate: 1, Status: "unresolved_no_supported_relation"},
	}
	project := BuildProject(autosync.NativePayload{Records: records, Models: models, Graph: map[string]any{"placement_mode": "chronological"}})
	if project.Clips[1].Start != 0 || project.Clips[2].Start < project.Clips[1].End || project.Clips[0].Start < project.Clips[2].End {
		t.Fatalf("wrong chronological layout: %+v", project.Clips)
	}
}

func TestReviewPlacementShowsBesideLocalReference(t *testing.T) {
	payload := autosync.NativePayload{
		Records: []autosync.MediaRecord{{ID: "main", Duration: 50}, {ID: "local", Duration: 50}, {ID: "review", Duration: 15}, {ID: "local-mate", Duration: 10}},
		Models: []autosync.TimeModel{
			{Recording: 0, Component: 1, Rate: 1, Resolved: true, Status: "acoustically_supported_not_certified"},
			{Recording: 1, Component: 2, ComponentSize: 2, Rate: 1, Status: "unresolved_disconnected_group"},
			{Recording: 2, Component: 3, Rate: 1, Status: "unresolved_no_supported_relation"},
			{Recording: 3, Component: 2, ComponentSize: 2, Rate: 1, Offset: 4, Status: "unresolved_disconnected_group"},
		},
		Graph: map[string]any{"provisional_placements": []any{
			map[string]any{"recording": 2, "reference": 1, "start_seconds": 12., "status": "provisional_onset_review_required", "timing_basis": "local_onset_consensus"},
			map[string]any{"recording": 3, "reference": 0, "start_seconds": 5., "status": "provisional_acoustic_review_required"},
		}},
	}
	p := BuildProject(payload)
	if c := p.Clips[2]; c.State != "provisional" || c.Start-p.Clips[1].Start != 12 || c.Component != 2 || c.Track == p.Clips[1].Track {
		t.Fatalf("review clip misplaced: %+v", c)
	}
	if p.Clips[1].Start < p.Clips[0].End || p.Clips[2].Start < p.Clips[0].End {
		t.Fatalf("disconnected review group overlaps main timeline: %+v", p.Clips)
	}
	if c := p.Clips[3]; c.State != "unresolved" || c.Component != 2 || c.Start-p.Clips[1].Start != 4 {
		t.Fatalf("review overlay changed a supported local relationship: %+v", c)
	}
	if payload.Models[2].Component != 3 {
		t.Fatal("review overlay modified saved timing models")
	}
}

func TestPreciseLayoutAndDisconnectedComponents(t *testing.T) {
	r := []autosync.MediaRecord{{ID: "a", Name: "a", Duration: 10, Source: "a.wav"}, {ID: "b", Name: "b", Duration: 4, Source: "b.wav"}, {ID: "c", Name: "c", Duration: 2, Source: "c.wav"}}
	m := []autosync.TimeModel{{Recording: 0, Component: 1, Rate: 1, Offset: 1.123456789, Resolved: true, Status: "acoustically_supported_not_certified"}, {Recording: 1, Component: 1, Rate: 1, Offset: -2.123456789, Status: "provisional_chronological_estimate"}, {Recording: 2, Component: 2, Rate: 1, Offset: 0, Status: "unresolved_no_supported_relation"}}
	p := BuildProject(autosync.NativePayload{Records: r, Models: m})
	if p.Clips[1].Start != 0 || math.Abs(p.Clips[0].Start-3.246913578) > 1e-12 {
		t.Fatal("precision lost", p.Clips)
	}
	if p.Clips[0].Track == p.Clips[1].Track {
		t.Fatal("overlap assigned same lane")
	}
	if math.Abs(p.Clips[2].Start-23.246913578) > 1e-12 || p.Clips[0].State != "supported" || p.Clips[1].State != "provisional" || p.Clips[2].State != "unresolved" {
		t.Fatal("status/append policy changed", p.Clips)
	}
	if m[1].Offset != -2.123456789 {
		t.Fatal("mutated engine models")
	}
}
func TestPiecewiseMappingPreserved(t *testing.T) {
	points := []autosync.TimePoint{{0, -1}, {2, 1.00001}, {5, 4.0002}}
	p := BuildProject(autosync.NativePayload{Records: []autosync.MediaRecord{{ID: "x", Duration: 5, Source: "x"}}, Models: []autosync.TimeModel{{Recording: 0, Component: 1, Rate: 1, Knots: points, Resolved: true, Status: "supported"}}})
	if points[0][1] != -1 || math.Abs(p.Clips[0].Mapping[1][1]-2.00001) > 1e-12 || math.Abs(p.Duration-5.0002) > 1e-12 {
		t.Fatal("nonlinear mapping changed")
	}
}
func TestBoundedCache(t *testing.T) {
	c := newCache(10)
	c.put("a", make([]byte, 6))
	c.put("b", make([]byte, 6))
	if _, ok := c.get("a"); ok {
		t.Fatal("LRU not evicted")
	}
	if c.bytes > 10 {
		t.Fatal("budget exceeded")
	}
}

func TestTimelineSeparatesAudioAndVideoWithSameSourceAssignment(t *testing.T) {
	assignment := &autosync.SourceAssignment{Group: "legacy-shared", Label: "Shared"}
	project := BuildProject(autosync.NativePayload{Records: []autosync.MediaRecord{
		{ID: "audio", Name: "clip.wav", Duration: 5, Audio: map[string]any{}, SourceAssignment: assignment},
		{ID: "video", Name: "clip.mov", Duration: 5, Video: map[string]any{}, SourceAssignment: assignment},
	}})
	if len(project.Tracks) != 2 || project.Tracks[0].Kind != "video" || project.Tracks[1].Kind != "audio" {
		t.Fatalf("expected separate tracks with video first: %+v", project.Tracks)
	}
	if project.Clips[0].Track != 1 || project.Clips[1].Track != 0 {
		t.Fatal("recording placed on the wrong track")
	}
}
