package autosync

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestManualReviewDraftBatchAndSingleCommit(t *testing.T) {
	_, records := solutionFixture(t)
	for i := range records {
		records[i].Audio = map[string]any{"start_time": "0"}
	}
	edges := []*PairEvidence{testRelation(0, 1, 12, 1)}
	layout, graph, err := nativeSolve(records, edges)
	if err != nil {
		t.Fatal(err)
	}
	hypothesis := func(offset, residual float64, ambiguous int) map[string]any {
		return map[string]any{"prior": map[string]any{"offset": offset}, "status": "corroboration_required",
			"timing_model_kind": "constant", "fitted_offset": offset + .1,
			"audit_result": ModelJudgment{Passes: true, Supported: 3, Ambiguous: ambiguous, Maximum: &residual}}
	}
	graph["unresolved_timing_hypotheses"] = []map[string]any{
		{"reference": 0, "query": 2, "hypotheses": []map[string]any{hypothesis(4.5, .015, 0), hypothesis(15, .014, 0)}},
		{"reference": 0, "query": 3, "hypotheses": []map[string]any{hypothesis(9, .021, 0)}},
	}
	graph["benchmark_evidence"] = strings.Repeat("evidence", 2_000_000)
	base := filepath.Join(t.TempDir(), "OpenSync.opensync")
	if err := saveNativeProject(base, "draft review", records, edges, layout, graph); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(base)
	if err != nil {
		t.Fatal(err)
	}
	draft, err := OpenManualReviewDraft(base)
	if err != nil {
		t.Fatal(err)
	}
	rules := ManualReviewBatchRules{MinAuditWindows: 3, MaxResidualMS: 25}
	preview, err := draft.BatchCandidates(rules, nil)
	if err != nil || len(preview) != 1 || preview[0].Query != 3 {
		t.Fatalf("competing offsets must stay out of the batch: %+v, %v", preview, err)
	}
	previewIDs := []string{preview[0].ID}
	for _, check := range []struct {
		rules   ManualReviewBatchRules
		offline []int
	}{
		{ManualReviewBatchRules{MinAuditWindows: 4, MaxResidualMS: 25}, nil},
		{ManualReviewBatchRules{MinAuditWindows: 2, MaxResidualMS: 20}, nil},
		{rules, []int{3}},
	} {
		if got, err := draft.BatchCandidates(check.rules, check.offline); err != nil || len(got) != 0 {
			t.Fatalf("unsafe candidate qualified: %+v, %v", got, err)
		}
	}
	if _, err := draft.ApplyBatch(rules, nil, []string{"stale"}); err == nil || draft.Pending() != 0 {
		t.Fatal("stale preview changed draft")
	}
	if n, err := draft.ApplyBatch(rules, nil, previewIDs); err != nil || n != 1 {
		t.Fatalf("stage confirmation: %d, %v", n, err)
	}
	if draft.View().Decisions[previewIDs[0]] != "confirmed" || draft.state.data.Models[3].Resolved {
		t.Fatal("confirmation-only batch moved a clip")
	}
	draft.Undo()
	if draft.View().Decisions[previewIDs[0]] != nil || draft.Pending() != 0 {
		t.Fatal("undo did not restore pending pair")
	}
	rules.ApplyPlacements = true
	if n, err := draft.ApplyBatch(rules, nil, previewIDs); err != nil || n != 1 {
		t.Fatalf("stage placement: %d, %v", n, err)
	}
	if err := draft.Apply(draft.View().Candidates[0].ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(base), "Solutions")); !os.IsNotExist(err) {
		t.Fatalf("staging wrote a revision: %v", err)
	}
	revision, err := draft.Save("")
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(filepath.Dir(base), "Solutions", "*.opensync"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one saved revision: %v, %v", files, err)
	}
	delta, err := os.ReadFile(revision)
	if err != nil || bytes.Contains(delta, []byte("benchmark_evidence")) {
		t.Fatalf("unchanged evidence was copied into revision: %v", err)
	}
	t.Logf("Base project %d bytes, saved review revision %d bytes", len(original), len(delta))
	saved, err := LoadNativeProject(revision)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(draft.View().Decisions, saved.Data.Graph["manual_candidate_decisions"]) ||
		solutionModel(t, saved, 3).Status != "manually_accepted" || solutionModel(t, saved, 3).Offset != 9.1 ||
		saved.Data.Graph["benchmark_evidence"] != graph["benchmark_evidence"] {
		t.Fatal("saved revision lost a staged edit or inherited evidence")
	}
	if current, err := os.ReadFile(base); err != nil || !bytes.Equal(current, original) {
		t.Fatalf("original project changed: %v", err)
	}
	resumed, err := OpenManualReviewDraft(revision)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range resumed.View().Candidates {
		if resumed.View().Decisions[c.ID] == nil {
			if err = resumed.Apply(c.ID, false); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	next, err := resumed.Save("")
	if err != nil || next == "" {
		t.Fatalf("could not save a second session: %s, %v", next, err)
	}
	savedAgain, err := LoadNativeProject(next)
	if err != nil {
		t.Fatal(err)
	}
	if len(savedAgain.Data.Graph["manual_candidate_decisions"].(map[string]any)) != 3 ||
		savedAgain.Data.Graph["solution_revision"].(map[string]any)["parent_project"] != revision {
		t.Fatal("second session lost prior decisions or the parent revision")
	}
}
