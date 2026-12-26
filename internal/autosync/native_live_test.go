package autosync

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func TestLiveCoalescedGraph(t *testing.T) {
	records := []MediaRecord{{ID: "a", Duration: 150}, {ID: "b", Duration: 60}, {ID: "c", Duration: 60}}
	events := make(chan ProgressEvent, 4)
	ctx := WithProgressObserver(context.Background(), func(e ProgressEvent) { events <- e })
	if startDraftStream(draftPass(WithoutTimelinePreview(ctx), true, "", nil), records) != nil || startDraftStream(draftPass(ctx, false, "", nil), records) != nil {
		t.Fatal("unexpected preview worker")
	}
	previewEvidence(WithoutTimelinePreview(ctx), records, []*PairEvidence{testRelation(0, 1, 7, .9)}, "", "disabled")
	if len(events) > 0 {
		t.Fatal("disabled draft")
	}
	d := startDraftStream(draftPass(ctx, true, "", []*PairEvidence{testRelation(0, 1, 7, .9)}), records)
	defer d.close()
	d.add(testRelation(0, 2, 27, .9))
	d.add(testRelation(0, 2, 25, .9))
	select {
	case e := <-events:
		if e.Kind != "layout" || recordingLayout(e.Layout, 2).Start != 25 || recordingLayout(e.Layout, 1).Start != 7 {
			t.Fatalf("wrong draft %#v", e.Layout)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("no live draft")
	}
	if d.snapshot() != nil {
		t.Fatal("unchanged graph requeued")
	}
}

// Optional real-file check. Set OPENSYNC_LIVE_FIXTURE to a directory of correlated recordings.
func TestLiveOutputParity(t *testing.T) {
	folder := os.Getenv("OPENSYNC_LIVE_FIXTURE")
	if folder == "" {
		t.Skip("no live fixture")
	}
	var expected NativePayload
	for _, live := range []bool{false, true} {
		var layouts, stages atomic.Int32
		ctx := WithProgressObserver(context.Background(), func(e ProgressEvent) {
			switch e.Kind {
			case "layout", "inventory":
				layouts.Add(1)
			case "stage":
				stages.Add(1)
			}
		})
		if !live {
			ctx = WithoutTimelinePreview(ctx)
		}
		out := filepath.Join(t.TempDir(), "project")
		err := NativeSync(ctx, NativeSyncOptions{Stage: "all", Name: "Live test", Folders: []string{folder}, Output: out, TrackLayout: "family", Mode: "chronological", MaxResidualMS: 150, Unsynced: "append", UseOriginalAudio: true})
		if err != nil {
			t.Fatal(err)
		}
		if stages.Load() == 0 || (!live && layouts.Load() != 0) || (live && layouts.Load() < 2) {
			t.Fatalf("live=%t stages=%d layouts=%d", live, stages.Load(), layouts.Load())
		}
		p, err := LoadNativeProject(filepath.Join(out, "OpenSync.opensync"))
		if err != nil {
			t.Fatal(err)
		}
		var got NativePayload
		if err := json.Unmarshal(p.Payload, &got); err != nil {
			t.Fatal(err)
		}
		t.Logf("live=%t layouts=%d models=%d", live, layouts.Load(), len(got.Models))
		if live && (!reflect.DeepEqual(expected.Models, got.Models) || !reflect.DeepEqual(expected.Graph["active_edges"], got.Graph["active_edges"])) {
			t.Fatal("preview changed timing or active edges")
		}
		expected = got
	}
}
