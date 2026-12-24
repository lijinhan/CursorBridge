package bridge

import (
	"cursorbridge/internal/updater"
	"testing"
)

func TestUpdateRequiresCompletedDownload(t *testing.T) {
	svc := NewUpdateService(nil)
	svc.state = UpdateState{Available: true, Info: &updater.UpdateInfo{HasUpdate: true, Filename: "release.zip"}}
	if got := svc.InstallUpdate(); got.Installing || got.Error != "" || !got.Available {
		t.Fatalf("unexpected install before download: %+v", got)
	}
	svc.state.Downloading = true
	if !svc.DismissUpdate().Downloading {
		t.Fatal("dismissed active download")
	}
	svc.state.Downloading = false
	svc.archive = "verified.zip"
	svc.DismissUpdate()
	if svc.archive != "" || svc.GetState().Info != nil {
		t.Fatal("dismissed archive still retained")
	}
}
