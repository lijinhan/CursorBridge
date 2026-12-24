package agent

import (
	ai "cursorbridge/internal/protocodec/gen/aiserver/v1"
	"google.golang.org/protobuf/proto"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCountTokensLocalEncoding(t *testing.T) {
	req := &ai.CountTokensRequest{ModelName: "gpt-4"}
	for _, text := range []string{"hello world", "hello", ""} {
		req.ContextItems = append(req.ContextItems, &ai.ContextItem{Item: &ai.ContextItem_CmdKQuery_{CmdKQuery: &ai.ContextItem_CmdKQuery{Query: text}}})
	}
	b, err := proto.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	got := HandleCountTokens(b, "application/proto")
	var resp ai.CountTokensResponse
	if err := proto.Unmarshal(got.Body, &resp); err != nil || got.Status != 200 || resp.Count != 3 || len(resp.TokenDetails) != 3 || resp.TokenDetails[0].Count != 2 {
		t.Fatalf("unexpected token counts: %v %v", err, &resp)
	}
}
func TestChatSuggestionsFormats(t *testing.T) {
	for _, s := range []string{`["a","b","c","d"]`, "a\nb\nc"} {
		got := parseSuggestions(s)
		if len(got) != 3 || got[0].Text != "a" || got[2].Text != "c" {
			t.Fatal(got)
		}
	}
}
func TestTitleContextUnicode(t *testing.T) {
	got := buildChatTitlePrompt(&ai.GetChatTitleRequest{Conversation: []*ai.ConversationMessage{{Type: ai.ConversationMessage_MESSAGE_TYPE_HUMAN, Text: strings.Repeat("汉", 600)}}})
	if !utf8.ValidString(got) || !strings.Contains(got, "汉") {
		t.Fatal("broken Unicode context")
	}
}
