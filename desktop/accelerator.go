package main

import (
	"context"
	"fmt"
	"time"

	"opensync/internal/accelerator"
)

func (a *App) AcceleratorStatus() (accelerator.Status, error) { return accelerator.Current() }

func (a *App) InstallAccelerator() (status accelerator.Status, err error) {
	ctx, finish, err := a.beginAccelerator("Downloading review accelerator")
	if err != nil {
		return status, err
	}
	defer func() { finish(err) }()
	return accelerator.Install(ctx)
}

func (a *App) AnalyzeAcceleratorReview() (rows []accelerator.ReviewRow, err error) {
	p := a.media.Project()
	if p == nil || p.Path == "" {
		return nil, fmt.Errorf("open a saved project first")
	}
	ctx, finish, err := a.beginAccelerator("Analyzing review offsets")
	if err != nil {
		return nil, err
	}
	defer func() { finish(err) }()
	return accelerator.Review(ctx, p.Path)
}

func (a *App) beginAccelerator(stage string) (context.Context, func(error), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running {
		return nil, nil, fmt.Errorf("wait for the current operation")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.running, a.cancel = true, cancel
	a.stage, a.outcome, a.detail = stage, "running", ""
	a.stageStarted = time.Now()
	return ctx, func(err error) {
		cancel()
		a.mu.Lock()
		defer a.mu.Unlock()
		a.running, a.cancel = false, nil
		a.stage, a.outcome = "Accelerator ready", "ready"
		if err != nil {
			a.stage, a.outcome, a.detail = "Accelerator", "failed", err.Error()
		}
	}, nil
}
