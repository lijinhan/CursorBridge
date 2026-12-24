package bridge

import "testing"

func TestCompletionModelPreference(t *testing.T) {
	s := ProxyService{cfgDir: t.TempDir()}
	cfg := UserConfig{CompletionModelID: " tab-model ", ReviewModelID: "review-model"}
	if err := s.SaveUserConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if got := selectedModelFor(s.cfgDir, "completion"); got != "tab-model" {
		t.Fatalf("completion model: %q", got)
	}
	if got := selectedModelFor(s.cfgDir, "review"); got != "review-model" {
		t.Fatalf("review model: %q", got)
	}
}
