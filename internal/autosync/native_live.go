package autosync

import (
	"context"
	"sort"
	"sync"
	"time"
)

// A desktop caller may request progress logs without building disposable timelines.
type noTimelineKey struct{}

func WithoutTimelinePreview(ctx context.Context) context.Context {
	return context.WithValue(ctx, noTimelineKey{}, true)
}
func timelineEnabled(ctx context.Context) bool {
	return ctx.Value(observerKey{}) != nil && ctx.Value(noTimelineKey{}) == nil && ctx.Err() == nil
}

type draftKey struct{}
type draftSeed struct {
	reference string
	base      []*PairEvidence
}

// Only the pipeline's explicit passes may publish intermediate matches.
// Retry jobs and runs with a manual rejection ledger must not leak other hypotheses.
func draftPass(ctx context.Context, enabled bool, reference string, base []*PairEvidence) context.Context {
	if !enabled || !timelineEnabled(ctx) {
		return ctx
	}
	return context.WithValue(ctx, draftKey{}, draftSeed{reference, base})
}

// Completed evidence stays immutable until workers join. A single background
// reader coalesces updates, never queues work and exits before validation starts.
type draftStream struct {
	mu         sync.Mutex
	edges      map[[2]int]*PairEvidence
	dirty      bool
	stop, done chan struct{}
}

func startDraftStream(ctx context.Context, records []MediaRecord) *draftStream {
	seed, ok := ctx.Value(draftKey{}).(draftSeed)
	if !ok || !timelineEnabled(ctx) {
		return nil
	}
	d := &draftStream{edges: make(map[[2]int]*PairEvidence), stop: make(chan struct{}), done: make(chan struct{})}
	for _, e := range seed.base {
		d.edges[[2]int{e.Reference, e.Query}] = e
	}
	go func() {
		defer close(d.done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-d.stop:
				return
			case <-ticker.C:
				if edges := d.snapshot(); len(edges) > 0 {
					previewEvidence(ctx, records, edges, seed.reference, "Live matches · independent checks pending")
				}
			}
		}
	}()
	return d
}
func (d *draftStream) add(e *PairEvidence) {
	if d == nil || e == nil || e.Selected == nil || e.Ambiguous || (e.Validation != nil && e.Validation.Contradictory > 0) {
		return
	}
	d.mu.Lock()
	d.edges[[2]int{e.Reference, e.Query}] = e
	d.dirty = true
	d.mu.Unlock()
}
func (d *draftStream) snapshot() []*PairEvidence {
	d.mu.Lock()
	if !d.dirty {
		d.mu.Unlock()
		return nil
	}
	edges := make([]*PairEvidence, 0, len(d.edges))
	for _, e := range d.edges {
		edges = append(edges, e)
	}
	d.dirty = false
	d.mu.Unlock()
	sort.Slice(edges, func(i, j int) bool {
		a, b := edges[i], edges[j]
		return a.Reference < b.Reference || a.Reference == b.Reference && a.Query < b.Query
	})
	return edges
}
func (d *draftStream) close() {
	if d != nil {
		close(d.stop)
		<-d.done
	}
}
