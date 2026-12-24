package agent

import (
	"context"
	ai "cursorbridge/internal/protocodec/gen/aiserver/v1"
	"cursorbridge/internal/strutil"
	"google.golang.org/protobuf/proto"
	"net/http"
	"strings"
)

func HandleGetConversationSummary(ctx context.Context, data []byte, contentType string, resolver AdapterResolver, model string) Result {
	var req ai.GetConversationSummaryRequest
	if err := decodeUnary(data, contentType, &req); err != nil {
		return errResult(http.StatusBadRequest, err.Error())
	}
	var resp ai.GetConversationSummaryResponse
	seen := map[string]bool{}
	for _, id := range req.ConversationIds {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		turns := HistoryFor(id)
		if len(turns) == 0 {
			continue
		}
		var history strings.Builder
		for _, turn := range turns[max(0, len(turns)-12):] {
			if turn == nil {
				continue
			}
			history.WriteString("User: " + strutil.Truncate(turn.User, 1000) + "\nAssistant: " + strutil.Truncate(turn.Assistant, 2000) + "\n")
		}
		if history.Len() == 0 {
			continue
		}
		target, ok := ResolveAdapterForModel(resolver.Resolve(), model)
		if !ok {
			return errResult(http.StatusBadRequest, "no BYOK adapter configured")
		}
		summary, err := generateSummary(ctx, history.String(), pickProviderStreamer(target.ProviderType), target.BaseURL, target.APIKey, target.Model, target.Opts)
		if err != nil {
			return errResult(http.StatusBadGateway, err.Error())
		}
		resp.Summaries = append(resp.Summaries, &ai.ConversationSummaryData{ConversationId: id, Summary: &summary})
	}
	body, err := proto.Marshal(&resp)
	if err != nil {
		return errResult(http.StatusInternalServerError, err.Error())
	}
	return Result{Status: http.StatusOK, ContentType: "application/proto", Body: body}
}
