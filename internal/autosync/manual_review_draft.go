package autosync

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"reflect"
	"slices"
)

type reviewDraftState struct {
	data   NativePayload
	models []map[string]any
}

// ManualReviewDraft holds unsaved decisions over one saved solution. Snapshots
// share the underlying evidence and only copy review state.
type ManualReviewDraft struct {
	parent, basePath, baseHash string
	baseGraph                  map[string]any
	state                      reviewDraftState
	undo                       []reviewDraftState
}

type ManualReviewView struct {
	Candidates []ManualCandidate `json:"candidates"`
	Decisions  map[string]any    `json:"decisions"`
	Waveforms  map[string]any    `json:"waveforms"`
	Pending    int               `json:"pending"`
}

type ManualReviewBatchRules struct {
	MinAuditWindows int     `json:"minAuditWindows"`
	MaxResidualMS   float64 `json:"maxResidualMS"`
	ApplyPlacements bool    `json:"applyPlacements"`
}

func OpenManualReviewDraft(path string) (*ManualReviewDraft, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	project, err := LoadNativeProject(path)
	if err != nil {
		return nil, err
	}
	models, err := reviewModelMaps(project)
	if err != nil {
		return nil, err
	}
	draft := &ManualReviewDraft{parent: path, basePath: path, baseHash: project.Hash, baseGraph: project.Data.Graph, state: reviewDraftState{project.Data, models}}
	if revision, ok := project.Data.Graph["solution_revision"].(map[string]any); ok {
		draft.basePath = stringValue(revision["base_project"])
		// A revision's hash describes the effective solution, not its base.
		draft.baseHash = project.baseHash
		draft.baseGraph = project.baseGraph
	}
	return draft, nil
}

func (d *ManualReviewDraft) View() ManualReviewView {
	decisions, _ := d.state.data.Graph["manual_candidate_decisions"].(map[string]any)
	proofs, _ := d.state.data.Graph["automatic_waveform_matches"].(map[string]any)
	waveforms := make(map[string]any, len(proofs))
	for id := range proofs {
		waveforms[id] = true
	}
	return ManualReviewView{ManualCandidates(d.state.data), maps.Clone(decisions), waveforms, len(d.undo)}
}

func (d *ManualReviewDraft) Pending() int { return len(d.undo) }

func (d *ManualReviewDraft) Apply(id string, accept bool) error {
	next, err := d.state.apply(id, accept, true, nil)
	if err != nil {
		return err
	}
	d.undo = append(d.undo, d.state)
	d.state = next
	return nil
}

func (d *ManualReviewDraft) Undo() {
	if n := len(d.undo); n > 0 {
		d.state = d.undo[n-1]
		d.undo[n-1] = reviewDraftState{}
		d.undo = d.undo[:n-1]
	}
}

func (s reviewDraftState) apply(id string, accept, place bool, proof *waveformReviewEvidence) (reviewDraftState, error) {
	data := s.data
	data.Graph = maps.Clone(data.Graph)
	if proof != nil {
		proofs, _ := data.Graph["automatic_waveform_matches"].(map[string]any)
		proofs = maps.Clone(proofs)
		if proofs == nil {
			proofs = make(map[string]any)
		}
		proofs[id] = map[string]any{"shift": proof.Shift, "validation": proof.Validation}
		data.Graph["automatic_waveform_matches"] = proofs
	}
	models := slices.Clone(s.models)
	if _, err := applyReviewCandidate(&NativeProject{Data: s.data}, models, data.Graph, id, accept, place); err != nil {
		return s, err
	}
	if accept && place {
		raw, err := json.Marshal(models)
		if err != nil {
			return s, err
		}
		data.Models = nil
		if err := json.Unmarshal(raw, &data.Models); err != nil {
			return s, err
		}
	}
	return reviewDraftState{data, models}, nil
}

func (d *ManualReviewDraft) BatchCandidates(rules ManualReviewBatchRules, offline []int) ([]ManualCandidate, error) {
	if rules.MinAuditWindows < 2 || rules.MinAuditWindows > 1000 ||
		math.IsNaN(rules.MaxResidualMS) || rules.MaxResidualMS <= 0 || rules.MaxResidualMS > 50 {
		return nil, fmt.Errorf("use at least two audit windows and a maximum residual greater than 0 and at most 50 ms")
	}
	view := d.View()
	pending := map[int]int{}
	for _, c := range view.Candidates {
		if !c.AuditOnly && view.Decisions[c.ID] == nil {
			pending[c.Query]++
		}
	}
	anchored := map[int]bool{}
	for _, model := range d.state.data.Models {
		anchored[model.Recording] = !reviewPlacementOpen(model) && model.Resolved
	}
	competing := map[int]bool{}
	if events, ok := d.state.data.Graph["event_decisions"].([]any); ok {
		for _, event := range events {
			e, _ := event.(map[string]any)
			if e["status"] == "unresolved_competing_events" || e["reason"] == competingEventCoverageReason {
				competing[int(number(e["recording"]))] = true
			}
		}
	}
	ledger, err := projectLedger(&NativeProject{Data: d.state.data})
	if err != nil {
		return nil, err
	}
	records := d.state.data.Records
	blocked, rejected, err := reviewBlocked(records, ledger)
	if err != nil {
		return nil, err
	}
	var selected []ManualCandidate
	for _, c := range view.Candidates {
		audit := c.TimingAudit
		if c.Status != "corroboration_required" || c.AuditOnly || view.Decisions[c.ID] != nil ||
			pending[c.Query] != 1 || !anchored[c.Reference] || competing[c.Query] || blocked[c.Reference] || blocked[c.Query] ||
			rejected[orderedReviewPair(records[c.Reference].ID, records[c.Query].ID)] ||
			slices.Contains(offline, c.Reference) || slices.Contains(offline, c.Query) ||
			audit == nil || !audit.Passes || audit.Ambiguous > 0 || audit.Supported < rules.MinAuditWindows ||
			audit.Maximum == nil || !(*audit.Maximum >= 0 && *audit.Maximum <= rules.MaxResidualMS/1000) {
			continue
		}
		selected = append(selected, c)
	}
	return selected, nil
}

func (d *ManualReviewDraft) ApplyBatch(rules ManualReviewBatchRules, offline []int, preview []string) (int, error) {
	candidates, err := d.BatchCandidates(rules, offline)
	if err != nil {
		return 0, err
	}
	if len(candidates) == 0 || len(candidates) != len(preview) {
		return 0, fmt.Errorf("batch eligibility changed; preview it again")
	}
	next := d.state
	for i, candidate := range candidates {
		if candidate.ID != preview[i] {
			return 0, fmt.Errorf("batch eligibility changed; preview it again")
		}
		next, err = next.apply(candidate.ID, true, rules.ApplyPlacements && candidate.BatchCanPlace, nil)
		if err != nil {
			return 0, err
		}
	}
	d.undo = append(d.undo, d.state)
	d.state = next
	return len(candidates), nil
}

func (d *ManualReviewDraft) Save(label string) (string, error) {
	if d.Pending() == 0 {
		return "", nil
	}
	if label == "" {
		label = fmt.Sprintf("Match Review · %d edits", d.Pending())
	}
	changes := make(map[string]any)
	for key, value := range d.state.data.Graph {
		if key != "solution_revision" && !reflect.DeepEqual(value, d.baseGraph[key]) {
			changes[key] = value
		}
	}
	return writeSolutionRevision(d.parent, d.basePath, d.baseHash, label, d.state.models, changes)
}
