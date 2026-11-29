package autosync

import "testing"

func TestOTIOKeepsMixedRateSourceRangesAndOverlaps(t *testing.T) {
	sourceRate, timelineRate := FrameRate{24, true}, FrameRate{50, false}
	rec := MediaRecord{Name: "Camera A", Source: "I:/Media/Camera A.mp4", Duration: 10,
		Video: map[string]any{"nb_frames": "240"}, Audio: map[string]any{"channels": 2}}
	project := &NativeProject{Data: NativePayload{Name: "Test", Records: []MediaRecord{rec}}}
	first := NativePlacement{ID: "first", Start: 50, In: 24, Out: 48, rate: sourceRate, Sequence: "synced"}
	second := NativePlacement{ID: "second", Start: 75, In: 96, Out: 120, rate: sourceRate, Sequence: "synced", Disabled: true}
	timeline, err := buildNativeOTIO(project, []NativePlacement{first, second}, timelineRate, NativeExportOptions{}, "synced")
	if err != nil {
		t.Fatal(err)
	}
	tracks := timeline["tracks"].(otioObject)["children"].([]otioObject)
	if len(tracks) != 4 {
		t.Fatalf("expected separate audio and video lanes for both overlaps, got %d", len(tracks))
	}
	for _, track := range tracks {
		items := track["children"].([]otioObject)
		clip := items[1]
		meta := clip["metadata"].(otioObject)["OpenSync"].(otioObject)
		isFirst := meta["placement_id"] == "first"
		wantGap, wantIn := 75., 96.
		if isFirst {
			wantGap, wantIn = 50, 24
		}
		gap := items[0]["source_range"].(otioObject)["duration"].(otioObject)
		in := clip["source_range"].(otioObject)["start_time"].(otioObject)
		ref := clip["media_references"].(otioObject)["DEFAULT_MEDIA"].(otioObject)
		if gap["value"] != wantGap || in["value"] != wantIn || in["rate"] != sourceRate.FPS() ||
			clip["enabled"] != isFirst || ref["target_url"] != "file:///I:/Media/Camera%20A.mp4" {
			t.Fatalf("unexpected offset, trim, enabled state or media URL: %+v", items)
		}
	}
}
