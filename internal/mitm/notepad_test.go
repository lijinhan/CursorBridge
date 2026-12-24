package mitm

import (
	"bytes"
	"cursorbridge/internal/appdir"
	"cursorbridge/internal/notepad"
	ai "cursorbridge/internal/protocodec/gen/aiserver/v1"
	"google.golang.org/protobuf/proto"
	"io"
	"net/http/httptest"
	"testing"
)

func TestGetNotepad(t *testing.T) {
	dir := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, dir)
	}
	cfg, err := appdir.ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	text := "notes"
	if _, err = (notepad.Store{Dir: cfg}).Save("", "test", &text); err != nil {
		t.Fatal(err)
	}
	data, err := proto.Marshal(&ai.ConversationMessage_NotepadContext{Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/aiserver.v1.AiService/GetNotepad", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/proto")
	resp := handleGetNotepad(req)
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	var got ai.ConversationMessage_NotepadContext
	if err != nil || resp.StatusCode != 200 || proto.Unmarshal(b, &got) != nil || got.Text != text {
		t.Fatal(resp.StatusCode, err, got.Text)
	}
}
