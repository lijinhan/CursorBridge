package bridge

import (
	"context"
	_ "embed"
	"strings"
	"sync"

	"cursorbridge/internal/updater"
)

//go:embed version.txt
var appVersionTag string

type UpdateState struct {
	Checking    bool                      `json:"checking"`
	Available   bool                      `json:"available"`
	Downloading bool                      `json:"downloading"`
	Installing  bool                      `json:"installing"`
	Info        *updater.UpdateInfo       `json:"info,omitempty"`
	Progress    *updater.DownloadProgress `json:"progress,omitempty"`
	Error       string                    `json:"error,omitempty"`
}

type UpdateService struct {
	mu      sync.Mutex
	state   UpdateState
	quitFn  func()
	archive string
}

func NewUpdateService(quitFn func()) *UpdateService {
	return &UpdateService{quitFn: quitFn}
}

func (u *UpdateService) GetState() UpdateState {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state
}

func (u *UpdateService) CheckForUpdates() UpdateState {
	u.mu.Lock()
	if u.state.Checking || u.state.Downloading || u.state.Installing {
		defer u.mu.Unlock()
		return u.state
	}
	u.archive = ""
	u.state = UpdateState{Checking: true}
	u.mu.Unlock()

	info, err := updater.Check(context.Background(), strings.TrimSpace(appVersionTag))

	u.mu.Lock()
	defer u.mu.Unlock()
	if err != nil {
		u.state = UpdateState{Error: err.Error()}
		return u.state
	}
	u.state = UpdateState{
		Available: info.HasUpdate,
		Info:      &info,
	}
	return u.state
}

func (u *UpdateService) DownloadUpdate() UpdateState {
	u.mu.Lock()
	info := u.state.Info
	if info == nil || !info.HasUpdate || u.state.Downloading || u.state.Installing {
		defer u.mu.Unlock()
		return u.state
	}
	u.archive = ""
	u.state.Downloading = true
	u.state.Progress = nil
	u.mu.Unlock()

	path, err := updater.Download(context.Background(), *info, func(p updater.DownloadProgress) {
		u.mu.Lock()
		u.state.Progress = &p
		u.mu.Unlock()
	})

	u.mu.Lock()
	defer u.mu.Unlock()
	if err != nil {
		u.state = UpdateState{Error: err.Error(), Info: info}
		return u.state
	}
	u.state.Downloading = false
	u.state.Available = true
	u.state.Info = info
	u.archive = path
	u.state.Progress = &updater.DownloadProgress{Percent: 100, Path: path}
	return u.state
}

func (u *UpdateService) InstallUpdate() UpdateState {
	u.mu.Lock()
	info := u.state.Info
	if info == nil || u.archive == "" || u.state.Downloading || u.state.Installing {
		defer u.mu.Unlock()
		return u.state
	}
	u.state.Installing = true
	archive := u.archive
	u.archive = ""
	u.mu.Unlock()

	newBinary, err := updater.PrepareInstall(archive, info.SHA256URL)
	if err != nil {
		u.mu.Lock()
		u.state = UpdateState{Error: err.Error(), Info: info}
		defer u.mu.Unlock()
		return u.state
	}

	err = updater.InstallAndRestart(newBinary, u.quitFn)
	u.mu.Lock()
	defer u.mu.Unlock()
	if err != nil {
		u.state = UpdateState{Error: err.Error(), Info: info}
		return u.state
	}
	// If we reach here, the replacement was launched and quitFn was called.
	// The app will exit shortly.
	u.state.Installing = true
	return u.state
}

func (u *UpdateService) DismissUpdate() UpdateState {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.state.Installing || u.state.Downloading || u.state.Checking {
		return u.state
	}
	u.archive = ""
	u.state = UpdateState{}
	return u.state
}
