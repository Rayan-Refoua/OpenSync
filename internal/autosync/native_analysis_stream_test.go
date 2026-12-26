package autosync

import "testing"

func TestAnalysisInputRequiresMatchingTimeGrid(t *testing.T) {
	a := map[string]any{"start_time": "0", "duration": "60.00", "sample_rate": "48000"}
	b := map[string]any{"start_time": 0, "duration": 60, "sample_rate": 48000}
	if !alignedInput(a, b) {
		t.Fatal("equivalent metadata rejected")
	}
	for key, bad := range map[string]any{"start_time": "0.02", "duration": 59, "sample_rate": "44100"} {
		good := b[key]
		b[key] = bad
		if alignedInput(a, b) {
			t.Fatalf("accepted conflicting %s", key)
		}
		delete(b, key)
		if alignedInput(a, b) {
			t.Fatalf("accepted missing %s", key)
		}
		b[key] = good
	}
}
