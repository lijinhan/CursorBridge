package logutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLevelAndRotation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("AppData", dir)
	if err := Init("warn"); err != nil {
		t.Fatal(err)
	}
	defer Close()
	path := logFile.Filename
	if !strings.HasPrefix(path, dir) {
		t.Fatalf("unexpected log location %q", path)
	}
	Info("filtered")
	Warn("first")
	if err := logFile.Rotate(); err != nil {
		t.Fatal(err)
	}
	Error("second")
	backups, err := filepath.Glob(filepath.Join(filepath.Dir(path), "cursorbridge-*.log"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups %v: %v", backups, err)
	}
	for file, want := range map[string]string{backups[0]: "first", path: "second"} {
		b, err := os.ReadFile(file)
		if err != nil || !strings.Contains(string(b), want) || strings.Contains(string(b), "filtered") {
			t.Fatalf("log %q: %v", b, err)
		}
	}
}
