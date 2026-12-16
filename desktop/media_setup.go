package main

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"opensync/internal/mediatools"
)

type MediaSetupStatus struct {
	mediatools.Availability
	Progress mediatools.Progress `json:"progress"`
	Running  bool                `json:"running"`
	Error    string              `json:"error,omitempty"`
}

type mediaSetupState struct {
	mu       sync.Mutex
	cancel   context.CancelFunc
	progress mediatools.Progress
	err      string
}

func (a *App) MediaToolsSetupStatus() MediaSetupStatus {
	s := &a.mediaSetup
	s.mu.Lock()
	defer s.mu.Unlock()
	return MediaSetupStatus{mediatools.Check(), s.progress, s.cancel != nil, s.err}
}

func (a *App) InstallMediaTools() error {
	s := &a.mediaSetup
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil || mediatools.Check().Ready {
		return nil
	}
	if !mediatools.CanInstall() {
		return fmt.Errorf("install FFmpeg and FFprobe manually on this system")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	s.cancel, s.err = cancel, ""
	s.progress = mediatools.Progress{Stage: "Starting media tools setup"}
	go func() {
		defer cancel()
		err := mediatools.Install(ctx, func(p mediatools.Progress) {
			s.mu.Lock()
			s.progress = p
			s.mu.Unlock()
		})
		s.mu.Lock()
		s.cancel = nil
		switch {
		case errors.Is(err, context.Canceled):
			s.progress = mediatools.Progress{Stage: "Download cancelled"}
		case err != nil:
			s.err = err.Error()
			s.progress.Stage = "Setup failed"
		default:
			s.progress.Stage = "FFmpeg and FFprobe are ready"
		}
		s.mu.Unlock()
		if err == nil {
			a.log("settings", "FFmpeg and FFprobe are ready for synchronization and preview")
		}
	}()
	return nil
}

func (a *App) CancelMediaToolsSetup() {
	s := &a.mediaSetup
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}
