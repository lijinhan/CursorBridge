package agent

import (
	"cursorbridge/internal/appdir"
	ai "cursorbridge/internal/protocodec/gen/aiserver/v1"
	"errors"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func HandleGetMcpTools(data []byte, contentType string) Result {
	var req ai.GetMcpToolsRequest
	if err := decodeUnary(data, contentType, &req); err != nil {
		return errResult(http.StatusBadRequest, err.Error())
	}
	// Use only the application's declared tool catalog. An incoming root path
	// never selects files or starts processes on this machine.
	dir, err := appdir.ConfigDir()
	if err != nil {
		return errResult(http.StatusInternalServerError, "configuration unavailable")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "mcp-tools.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return errResult(http.StatusInternalServerError, "cannot read MCP tool catalog")
	}
	var resp ai.GetMcpToolsResponse
	if err == nil {
		if err := protojson.Unmarshal(raw, &resp); err != nil {
			return errResult(http.StatusInternalServerError, "invalid mcp-tools.json")
		}
		for _, tool := range resp.Tools {
			if strings.TrimSpace(tool.Name) == "" {
				return errResult(http.StatusInternalServerError, "missing MCP tool name")
			}
		}
	}
	body, err := proto.Marshal(&resp)
	if err != nil {
		return errResult(http.StatusInternalServerError, err.Error())
	}
	return Result{Status: http.StatusOK, ContentType: "application/proto", Body: body}
}
