package autosync

import "context"

// ProgressEvent is observational only. It never participates in evidence,
// scheduling or acceptance decisions. Callbacks must return promptly.
type ProgressEvent struct {
	IO        *IOProgress    `json:"io,omitempty"`
	Kind      string         `json:"kind"`
	Stage     string         `json:"stage,omitempty"`
	Detail    string         `json:"detail,omitempty"`
	Elapsed   float64        `json:"elapsed,omitempty"`
	Records   []MediaRecord  `json:"records,omitempty"`
	Layout    []NativeLayout `json:"layout,omitempty"`
	Completed int            `json:"completed,omitempty"`
	Total     int            `json:"total,omitempty"`
	Reference int            `json:"reference,omitempty"`
	Query     int            `json:"query,omitempty"`
	Status    string         `json:"status,omitempty"`
}
type observerKey struct{}

func WithProgressObserver(ctx context.Context, fn func(ProgressEvent)) context.Context {
	return context.WithValue(ctx, observerKey{}, fn)
}
func observe(ctx context.Context, e ProgressEvent) {
	if fn, ok := ctx.Value(observerKey{}).(func(ProgressEvent)); ok {
		fn(e)
	}
}

// Previews are disposable. Do not feed draft offsets back to verification
// or allow a draft graph failure to stop independent recovery.
func previewEvidence(ctx context.Context, records []MediaRecord, edges []*PairEvidence, reference, detail string) {
	if ctx.Value(observerKey{}) == nil || ctx.Err() != nil {
		return
	}
	clearEdges := make([]*PairEvidence, 0, len(edges))
	for _, e := range edges {
		if e != nil && !e.Ambiguous && e.Selected != nil && (e.Validation == nil || e.Validation.Contradictory == 0) {
			clearEdges = append(clearEdges, e)
		}
	}
	if len(clearEdges) == 0 {
		return
	}
	layout, _, err := nativeSolve(records, clearEdges, preferredReference(records, reference)...)
	if err != nil {
		return
	}
	observe(ctx, ProgressEvent{Kind: "layout", Records: records, Layout: layout, Detail: detail})
}
