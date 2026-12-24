package agent

import (
	"context"
	aiserverv1 "cursorbridge/internal/protocodec/gen/aiserver/v1"
	"testing"
)

func TestCompletionUnicodeAndWhitespace(t *testing.T) {
	req := &aiserverv1.GetCompletionRequest{CursorPosition: &aiserverv1.CursorPosition{Line: 6, Column: 3}, SurroundingLines: &aiserverv1.SurroundingLines{StartLine: 5, Lines: []string{"before", "😊字end"}}}
	if got := buildCompletionPrompt(req); got != "<prefix>before\n😊字<cursor><suffix>end\n" {
		t.Fatal(got)
	}
	if req.SurroundingLines.Lines[1] != "😊字end" {
		t.Fatal("input modified")
	}
	stream := func(ctx context.Context, base, key, model string, messages []openAIMessage, tools []openAITool, opts AdapterOpts, delta openAIDelta) (*streamResult, error) {
		if _, ok := ctx.Deadline(); !ok || opts.MaxOutputTokens != 60 {
			t.Fatal("missing completion limits")
		}
		return nil, delta("  value\n", "ignored", true)
	}
	got, _, err := generateCompletion(context.Background(), req, AdapterTarget{}, stream)
	if err != nil || got != "  value\n" {
		t.Fatalf("%q %v", got, err)
	}
}
