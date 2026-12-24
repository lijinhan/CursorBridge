package mitm

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cursorbridge/internal/agent"
	"cursorbridge/internal/appdir"
	ai "cursorbridge/internal/protocodec/gen/aiserver/v1"
	"google.golang.org/protobuf/proto"
)

func contentRequest(t *testing.T, path string, msg proto.Message, resolver AgentResolver) *http.Response {
	t.Helper()
	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/"+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/proto")
	endpoint := contentEndpoints[req.URL.Path]
	if endpoint == nil {
		t.Fatal("missing endpoint", path)
	}
	resp := endpoint(req, resolver, func(purpose string) string { return "test-model" })
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func readContentFrame(t *testing.T, r io.Reader, end bool) []byte {
	t.Helper()
	var h [5]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		t.Fatal(err)
	}
	if (h[0]&2 != 0) != end {
		t.Fatal("unexpected end flag", h)
	}
	b := make([]byte, binary.BigEndian.Uint32(h[1:]))
	if _, err := io.ReadFull(r, b); err != nil {
		t.Fatal(err)
	}
	if h[0]&1 == 0 {
		return b
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	b, err = io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestContentEndpoints(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(key, dir)
	}
	cfg, err := appdir.ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(cfg, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(cfg, "mcp-tools.json"), []byte(`{"tools":[{"name":"catalog","serverName":"local"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	agent.RecordTurn("summary-test", "req", "hello-world", "response", "ask", nil, nil)
	for _, tc := range []struct {
		path               string
		req, resp          proto.Message
		input, reply, want string
		stream             bool
	}{
		{"AiService/GetChatTitle", &ai.GetChatTitleRequest{Conversation: []*ai.ConversationMessage{{Type: ai.ConversationMessage_MESSAGE_TYPE_HUMAN, Text: "hello-world"}}}, &ai.GetChatTitleResponse{}, "hello-world", "hello title", "hello title", false},
		{"AiService/GetTerminalCompletion", &ai.GetTerminalCompletionRequest{CurrentCommand: "git sta"}, &ai.GetTerminalCompletionResponse{}, "git sta", "git status", "git status", false},
		{"AiService/GetChatSuggestions", &ai.GetChatSuggestionsRequest{RecentChats: []*ai.RecentChat{{Title: "hello-world"}}}, &ai.GetChatSuggestionsResponse{}, "hello-world", `["first","second","third"]`, "third", false},
		{"ConversationsService/GetConversationSummary", &ai.GetConversationSummaryRequest{ConversationIds: []string{"summary-test", "missing"}}, &ai.GetConversationSummaryResponse{}, "hello-world", "short summary", "short summary", false},
		{"AiService/GenerateTldr", &ai.GenerateTldrRequest{Text: "hello-world"}, &ai.GenerateTldrResponse{}, "hello-world", "brief", "brief", false},
		{"LinterService/LintExplanation", &ai.LintExplanationRequest{LineSelection: "bad line"}, &ai.LintExplanationResponse{}, "bad line", "lint detail", "lint detail", true},
		{"AiService/StreamDiffReview", &ai.GetDiffReviewRequest{Diffs: []*ai.GetDiffReviewRequest_SimpleFileDiff{{RelativeWorkspacePath: "example.go"}}}, &ai.StreamDiffReviewResponse{}, "example.go", "review result", "review result", true},
		{"VmDaemonService/GetMcpTools", &ai.GetMcpToolsRequest{}, &ai.GetMcpToolsResponse{}, "", "", "catalog", false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, _ := io.ReadAll(r.Body)
				if tc.input == "" || !bytes.Contains(data, []byte(tc.input)) || r.URL.Path != "/chat/completions" {
					t.Error("unexpected provider request")
				}
				val, _ := json.Marshal(tc.reply)
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%s}}]}\n\ndata: [DONE]\n\n", val)
			}))
			defer srv.Close()
			resolver := agent.AdapterResolverFunc(func() []agent.AdapterTarget {
				return []agent.AdapterTarget{{BaseURL: srv.URL, Model: "test-model", Opts: agent.AdapterOpts{APIKeyOptional: true}}}
			})
			resp := contentRequest(t, "aiserver.v1."+tc.path, tc.req, resolver)
			if resp.StatusCode != 200 {
				t.Fatal(resp.StatusCode)
			}
			var data []byte
			if tc.stream {
				data = readContentFrame(t, resp.Body, false)
				if string(readContentFrame(t, resp.Body, true)) != "{}" {
					t.Fatal("invalid stream trailer")
				}
			} else {
				var err error
				data, err = io.ReadAll(resp.Body)
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := proto.Unmarshal(data, tc.resp); err != nil || !strings.Contains(fmt.Sprint(tc.resp), tc.want) {
				t.Fatalf("response %v, error %v", tc.resp, err)
			}
		})
	}
}

func TestCompletionTransports(t *testing.T) {
	for _, provider := range []string{"openai", "anthropic"} {
		t.Run(provider, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload struct {
					Model    string
					Messages []struct{ Content any }
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Model != "tab" {
					t.Error("wrong model", err)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				if provider == "anthropic" {
					if r.URL.Path != "/v1/messages" || !strings.Contains(fmt.Sprint(payload.Messages), "<after_cursor>") {
						t.Error("missing Anthropic context")
					}
					fmt.Fprint(w, "data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\"}}\n\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"  ok\"}}\n\ndata: {\"type\":\"message_stop\"}\n\n")
				} else {
					if r.URL.Path != "/chat/completions" || !strings.Contains(fmt.Sprint(payload.Messages), "<cursor>") {
						t.Error("missing OpenAI context")
					}
					fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"  ok\"}}]}\n\ndata: [DONE]\n\n")
				}
			}))
			defer srv.Close()
			resolver := agent.AdapterResolverFunc(func() []agent.AdapterTarget {
				return []agent.AdapterTarget{{Model: "default"}, {ProviderType: provider, BaseURL: srv.URL, Model: "tab", APIKey: "local-test"}}
			})
			data, err := proto.Marshal(&ai.GetCompletionRequest{CursorPosition: &ai.CursorPosition{Column: 1}, SurroundingLines: &ai.SurroundingLines{Lines: []string{"ab"}}})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("POST", "/aiserver.v1.AiService/GetCompletion", bytes.NewReader(data))
			req.Header.Set("Content-Type", "application/proto")
			resp := contentEndpoints[req.URL.Path](req, resolver, func(p string) string {
				if p != "completion" {
					t.Fatal(p)
				}
				return "tab"
			})
			defer resp.Body.Close()
			b, err := io.ReadAll(resp.Body)
			var result ai.GetCompletionResponse
			if err != nil || resp.StatusCode != 200 || proto.Unmarshal(b, &result) != nil || result.Completion != "  ok" {
				t.Fatalf("completion: %q %v", b, err)
			}
		})
	}
}
