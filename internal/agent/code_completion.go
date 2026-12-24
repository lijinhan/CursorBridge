package agent

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf16"

	aiserverv1 "cursorbridge/internal/protocodec/gen/aiserver/v1"

	"google.golang.org/protobuf/proto"
)

func HandleGetCompletion(ctx context.Context, reqBody []byte, contentType string, resolve AdapterResolver, selectedModel string) Result {
	req := &aiserverv1.GetCompletionRequest{}
	if err := decodeUnary(reqBody, contentType, req); err != nil {
		return errResult(http.StatusBadRequest, "decode completion: "+err.Error())
	}
	target, ok := ResolveAdapterForModel(resolve.Resolve(), selectedModel)
	if !ok {
		return errResult(http.StatusBadRequest, "no BYOK adapter configured")
	}
	stream := pickProviderStreamer(target.ProviderType)
	completion, score, err := generateCompletion(ctx, req, target, stream)
	if err != nil {
		return errResult(http.StatusBadGateway, "generate completion: "+err.Error())
	}
	body, err := proto.Marshal(&aiserverv1.GetCompletionResponse{Completion: completion, Score: score})
	if err != nil {
		return errResult(http.StatusInternalServerError, "marshal completion response: "+err.Error())
	}
	return Result{Status: http.StatusOK, ContentType: "application/proto", Body: body}
}

func generateCompletion(ctx context.Context, req *aiserverv1.GetCompletionRequest, target AdapterTarget, stream providerStreamer) (string, float32, error) {
	prompt := buildCompletionPrompt(req)
	if strings.TrimSpace(prompt) == "" {
		return "", 0, nil
	}
	if strings.EqualFold(target.ProviderType, "anthropic") {
		prompt = "Complete the insertion between the two code sections.\n" + strings.NewReplacer("<prefix>", "<before_cursor>", "<cursor><suffix>", "</before_cursor><after_cursor>").Replace(prompt) + "</after_cursor>"
	}
	fastOpts := target.Opts
	fastOpts.ThinkingBudget = 0
	fastOpts.ReasoningEffort = ""
	fastOpts.ServiceTier = ""
	if fastOpts.MaxOutputTokens <= 0 || fastOpts.MaxOutputTokens > 60 {
		fastOpts.MaxOutputTokens = 60
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var output strings.Builder
	_, err := stream(ctx, target.BaseURL, target.APIKey, target.Model, []openAIMessage{
		textMessage("system", "You are a code completion engine. Given code context with a cursor position, output ONLY the code that should be inserted at the cursor. No explanations, no markdown, no comments — just the raw code snippet to complete the line/block."),
		textMessage("user", prompt),
	}, nil, fastOpts, func(text, _ string, _ bool) error {
		output.WriteString(text)
		return nil
	})
	if err != nil {
		return "", 0, err
	}
	completion := output.String()
	score := float32(0.8)
	if completion == "" {
		score = 0
	}
	return completion, score, nil
}

func buildCompletionPrompt(req *aiserverv1.GetCompletionRequest) string {
	var b strings.Builder
	if fi := req.GetFileIdentifier(); fi != nil {
		if path := fi.GetRelativePath(); path != "" {
			b.WriteString("File: ")
			b.WriteString(path)
			b.WriteString("\n")
		}
		if lang := fi.GetLanguageId(); lang != "" {
			b.WriteString("Language: ")
			b.WriteString(lang)
			b.WriteString("\n")
		}
	}
	if sl, pos := req.GetSurroundingLines(), req.GetCursorPosition(); sl != nil && pos != nil {
		lines := sl.GetLines()
		row := int(pos.GetLine()) - int(sl.GetStartLine())
		if row >= 0 && row < len(lines) {
			line := lines[row]
			// Editor columns count UTF-16 code units. Never split a surrogate pair.
			col := int(pos.GetColumn())
			offset := 0
			for _, r := range line {
				col -= utf16.RuneLen(r)
				if col < 0 {
					break
				}
				offset += len(string(r))
			}
			lines = append([]string(nil), lines...)
			lines[row] = line[:offset] + "<cursor><suffix>" + line[offset:]
			b.WriteString("<prefix>")
			b.WriteString(strings.Join(lines, "\n"))
			b.WriteString("\n")
		}
	}
	for i, item := range req.GetSuggestionsFromEditor() {
		if i >= 5 {
			break
		}
		b.WriteString("Editor candidate: " + item + "\n")
	}
	if ec := req.GetExplicitContext(); ec != nil {
		if ctx := strings.TrimSpace(ec.GetContext()); ctx != "" {
			b.WriteString("\nContext: ")
			b.WriteString(ctx)
			b.WriteString("\n")
		}
	}
	return b.String()
}
