package main

import (
	"context"
	"fmt"
	"os"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"opensync/internal/autosync"
	"opensync/internal/desktop"
)

func (a *App) matchReviewDraft() (*autosync.ManualReviewDraft, error) {
	p := a.media.Project()
	a.mu.Lock()
	busy := a.running
	a.mu.Unlock()
	if busy || p == nil || p.Path == "" {
		return nil, fmt.Errorf("open a saved project and wait for the current operation")
	}
	if a.matchDraft != nil && a.matchDraftProject.Path != p.Path {
		if a.matchDraft.Pending() > 0 {
			return nil, fmt.Errorf("the active project changed while Match Review has unsaved decisions")
		}
		a.matchDraft = nil
	}
	if a.matchDraft == nil {
		draft, err := autosync.OpenManualReviewDraft(p.Path)
		if err != nil {
			return nil, err
		}
		a.matchDraft = draft
	}
	a.matchDraftProject = p
	return a.matchDraft, nil
}

func (a *App) StageMatchReview(kind, candidate string) (autosync.ManualReviewView, error) {
	a.matchReviewMu.Lock()
	defer a.matchReviewMu.Unlock()
	draft, err := a.matchReviewDraft()
	if err != nil {
		return autosync.ManualReviewView{}, err
	}
	switch kind {
	case "accept_candidate", "reject_candidate":
		if err := draft.Apply(candidate, kind == "accept_candidate"); err != nil {
			return autosync.ManualReviewView{}, err
		}
	case "undo":
		draft.Undo()
	default:
		return autosync.ManualReviewView{}, fmt.Errorf("unknown Match Review action")
	}
	return draft.View(), nil
}

func (a *App) SaveMatchReview() (*desktop.Project, error) {
	a.matchReviewMu.Lock()
	defer a.matchReviewMu.Unlock()
	draft := a.matchDraft
	if draft == nil || draft.Pending() == 0 {
		a.matchDraft, a.matchDraftProject = nil, nil
		return nil, nil
	}
	p := a.media.Project()
	if p == nil || p.Path != a.matchDraftProject.Path {
		return nil, fmt.Errorf("reopen the project under review before saving its decisions")
	}
	path, err := draft.Save("")
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(path)
		}
	}()
	next, err := desktop.LoadProject(path, a.GetSettings().QueueUncertain)
	if err != nil {
		return nil, err
	}
	if err := saveActiveReview(reviewBase(p), path); err != nil {
		return nil, err
	}
	committed = true
	a.media.SetProject(next)
	a.matchDraft, a.matchDraftProject = nil, nil
	a.log("review", "Match Review decisions saved as one revision")
	return next, nil
}

type matchDraftResult struct {
	View  autosync.ManualReviewView `json:"view"`
	Added int                       `json:"added"`
}

func (a *App) VerifyDraftMatches() (matchDraftResult, error) {
	a.matchReviewMu.Lock()
	defer a.matchReviewMu.Unlock()
	draft, err := a.matchReviewDraft()
	if err != nil {
		return matchDraftResult{}, err
	}
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	a.media.PausePreview()
	defer a.media.ResumePreview()
	added, err := draft.VerifyWaveforms(autosync.WithHiddenMediaWindows(ctx))
	if err != nil {
		return matchDraftResult{}, err
	}
	return matchDraftResult{draft.View(), added}, nil
}

func (a *App) PreviewMatchBatch(rules autosync.ManualReviewBatchRules) ([]autosync.ManualCandidate, error) {
	a.matchReviewMu.Lock()
	defer a.matchReviewMu.Unlock()
	draft, err := a.matchReviewDraft()
	if err != nil {
		return nil, err
	}
	return draft.BatchCandidates(rules, a.matchOfflineClips())
}

func (a *App) StageMatchBatch(rules autosync.ManualReviewBatchRules, preview []string) (matchDraftResult, error) {
	a.matchReviewMu.Lock()
	defer a.matchReviewMu.Unlock()
	draft, err := a.matchReviewDraft()
	if err != nil {
		return matchDraftResult{}, err
	}
	added, err := draft.ApplyBatch(rules, a.matchOfflineClips(), preview)
	if err != nil {
		return matchDraftResult{}, err
	}
	return matchDraftResult{draft.View(), added}, nil
}

func (a *App) matchOfflineClips() []int {
	var offline []int
	for _, clip := range a.matchDraftProject.Clips {
		if clip.Missing {
			offline = append(offline, clip.Index)
		}
	}
	return offline
}

func (a *App) beforeClose(ctx context.Context) bool {
	if !a.matchReviewMu.TryLock() {
		return true
	}
	pending := a.matchDraft != nil && a.matchDraft.Pending() != 0
	a.matchReviewMu.Unlock()
	if !pending {
		return false
	}
	_, _ = wr.MessageDialog(ctx, wr.MessageDialogOptions{
		Type: wr.InfoDialog, Title: "Unsaved Match Review decisions",
		Message: "Use Save & return in Match Review to save your decisions before closing OpenSync.",
	})
	return true
}
