package mitm

import (
	"bytes"
	"context"
	"cursorbridge/internal/agent"
	"io"
	"net/http"
)

type contentEndpoint func(*http.Request, AgentResolver, func(string) string) *http.Response
type contentCall func(context.Context, []byte, string, agent.AdapterResolver, string) agent.Result

var contentEndpoints = map[string]contentEndpoint{
	"/aiserver.v1.AiService/GetCompletion":                     unaryContent("completion", agent.HandleGetCompletion),
	"/aiserver.v1.AiService/GetChatTitle":                      unaryContent("chat", agent.HandleGetChatTitle),
	"/aiserver.v1.AiService/GetChatSuggestions":                unaryContent("chat", agent.HandleGetChatSuggestions),
	"/aiserver.v1.AiService/GetTerminalCompletion":             unaryContent("terminal", agent.HandleGetTerminalCompletion),
	"/aiserver.v1.AiService/GenerateTldr":                      unaryContent("chat", agent.HandleGenerateTldr),
	"/aiserver.v1.AiService/CountTokens":                       localContent(agent.HandleCountTokens),
	"/aiserver.v1.ConversationsService/GetConversationSummary": unaryContent("chat", agent.HandleGetConversationSummary),
	"/aiserver.v1.VmDaemonService/GetMcpTools":                 localContent(agent.HandleGetMcpTools),
	"/aiserver.v1.LinterService/LintExplanation":               streamContent(agent.StreamLintExplanation),
	"/aiserver.v1.AiService/StreamDiffReview":                  streamContent(agent.HandleStreamDiffReview),
}

func localContent(call func([]byte, string) agent.Result) contentEndpoint {
	return unaryContent("", func(_ context.Context, b []byte, ct string, _ agent.AdapterResolver, _ string) agent.Result {
		return call(b, ct)
	})
}
func unaryContent(purpose string, call contentCall) contentEndpoint {
	return func(req *http.Request, resolver AgentResolver, selectModel func(string) string) *http.Response {
		data, err := readDecodedBody(req)
		if err != nil {
			return makeJSONResp(req, 400, `{"code":"invalid_argument"}`)
		}
		model := ""
		if purpose != "" {
			model = selectModel(purpose)
		}
		result := call(req.Context(), data, req.Header.Get("Content-Type"), resolver, model)
		return &http.Response{Request: req, StatusCode: result.Status, Status: http.StatusText(result.Status), Proto: req.Proto, ProtoMajor: req.ProtoMajor, ProtoMinor: req.ProtoMinor, Header: http.Header{"Content-Type": {result.ContentType}}, Body: io.NopCloser(bytes.NewReader(result.Body)), ContentLength: int64(len(result.Body))}
	}
}
func streamContent(call func(context.Context, []byte, string, io.Writer, agent.AdapterResolver, string)) contentEndpoint {
	return func(req *http.Request, resolver AgentResolver, selectModel func(string) string) *http.Response {
		data, err := readDecodedBody(req)
		if err != nil {
			return makeJSONResp(req, 400, `{"code":"invalid_argument"}`)
		}
		r, w := io.Pipe()
		ctx, cancel := context.WithCancel(req.Context())
		model := selectModel("review")
		go func() {
			defer w.Close()
			defer cancel()
			call(ctx, data, req.Header.Get("Content-Type"), w, resolver, model)
		}()
		return &http.Response{Request: req, StatusCode: 200, Status: "200 OK", Proto: req.Proto, ProtoMajor: req.ProtoMajor, ProtoMinor: req.ProtoMinor, ContentLength: -1, Body: &contentReader{r, cancel}, Header: http.Header{"Content-Type": {"application/connect+proto"}, "Connect-Content-Encoding": {"gzip"}}}
	}
}

type contentReader struct {
	*io.PipeReader
	cancel context.CancelFunc
}

func (r *contentReader) Close() error { r.cancel(); return r.PipeReader.Close() }
