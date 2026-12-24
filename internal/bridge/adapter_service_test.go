package bridge

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAdapterLocalPresets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Method != "POST" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var payload struct{ Model string }
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Model != "local" {
			t.Errorf("invalid payload: %v %v", payload, err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	svc := ProxyService{cfgDir: t.TempDir()}
	for _, tc := range []struct{ provider, want string }{{"lmstudio", "ok"}, {"ollama", "ok"}, {"gemini", "missing API key"}} {
		cfg := UserConfig{ModelAdapters: []ModelAdapterConfig{{Type: tc.provider, BaseURL: srv.URL + "/v1", ModelID: "local"}}}
		if err := svc.SaveUserConfig(cfg); err != nil {
			t.Fatal(err)
		}
		got, err := svc.TestAdapter(0)
		if err != nil || got.LastTestResult != tc.want {
			t.Errorf("%s: %q, %v", tc.provider, got.LastTestResult, err)
		}
	}
}
