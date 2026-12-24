package mitm

import (
	"cursorbridge/internal/appdir"
	"cursorbridge/internal/notepad"
	ai "cursorbridge/internal/protocodec/gen/aiserver/v1"
	"google.golang.org/protobuf/proto"
	"net/http"
	"strings"
)

// The exported schema has no separate GetNotepad message. Use the existing
// NotepadContext name and text fields for this local, read-only contract.
func handleGetNotepad(req *http.Request) *http.Response {
	var query ai.ConversationMessage_NotepadContext
	body, err := readDecodedBody(req)
	if err != nil || decodeUnaryMsg(body, req.Header.Get("Content-Type"), &query) != nil {
		return makeJSONResp(req, 400, `{"code":"invalid_argument"}`)
	}
	name := strings.TrimSpace(query.Name)
	if name == "" {
		return mockProto(req, nil)
	}
	dir, err := appdir.ConfigDir()
	if err != nil {
		return makeJSONResp(req, 500, `{"code":"internal"}`)
	}
	notes, err := (notepad.Store{Dir: dir}).List()
	if err != nil {
		return makeJSONResp(req, 500, `{"code":"internal"}`)
	}
	text, ok := notes[name]
	if !ok {
		return mock404(req)
	}
	data, err := proto.Marshal(&ai.ConversationMessage_NotepadContext{Name: name, Text: text})
	if err != nil {
		return makeJSONResp(req, 500, `{"code":"internal"}`)
	}
	return mockProto(req, data)
}
