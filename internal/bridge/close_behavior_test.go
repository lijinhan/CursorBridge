package bridge

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCloseActionPersistence(t *testing.T) {
	dir := t.TempDir()
	s := &ProxyService{cfgDir: dir}
	if got := s.GetCloseAction(); got != "" {
		t.Fatalf("initial action %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"baseURL":"https://example.org"}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, want string }{{"tray", "tray"}, {"quit", "quit"}, {"unknown", ""}, {"tray", "tray"}, {"", ""}} {
		if err := s.SetCloseAction(tc.input); err != nil {
			t.Fatal(err)
		}
		fresh := &ProxyService{cfgDir: dir}
		if got := fresh.GetCloseAction(); got != tc.want {
			t.Fatalf("saved %q: got %q, want %q", tc.input, got, tc.want)
		}
		cfg, err := fresh.LoadUserConfig()
		if err != nil || cfg.BaseURL != "https://example.org" {
			t.Fatalf("unrelated setting lost: %q, %v", cfg.BaseURL, err)
		}
	}
}
