// Package stubtools exposes deterministic mock MCP tool behavior.
package stubtools

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

var (
	errInvalidToolRequest = errors.New("invalid tool call request")
	errUnknownTool        = errors.New("unknown tool")
)

// Tool is the deterministic behavior of one mock tool.
type Tool struct {
	Mode   string `json:"mode"`
	Reason string `json:"reason,omitempty"`
}

// Result is the externally observable result of a mock tool call.
type Result struct {
	Outcome string `json:"outcome"`
	Reason  string `json:"reason,omitempty"`
}

type toolList struct {
	Tools map[string]Tool `json:"tools"`
}

type callRequest struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// NewHandler creates an HTTP mock tool server.
func NewHandler(tools map[string]Tool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /tools/call", func(writer http.ResponseWriter, request *http.Request) {
		handleCall(writer, request, tools)
	})
	mux.HandleFunc("GET /tools", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeToolList(writer, tools)
	})
	return mux
}

func handleCall(writer http.ResponseWriter, request *http.Request, tools map[string]Tool) {
	var call callRequest
	err := json.NewDecoder(request.Body).Decode(&call)
	if err != nil {
		writeError(writer, http.StatusBadRequest, errInvalidToolRequest)
		return
	}

	tool, found := tools[call.Name]
	if !found {
		writeError(writer, http.StatusNotFound, fmt.Errorf("%w %q", errUnknownTool, call.Name))
		return
	}

	result := Result{Outcome: tool.Mode, Reason: tool.Reason}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusOK)
	encodeErr := json.NewEncoder(writer).Encode(result)
	if encodeErr != nil {
		return
	}
}

func writeToolList(writer http.ResponseWriter, tools map[string]Tool) {
	encodeErr := json.NewEncoder(writer).Encode(toolList{Tools: tools})
	if encodeErr != nil {
		return
	}
}

func writeError(writer http.ResponseWriter, status int, err error) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	encodeErr := json.NewEncoder(writer).Encode(Result{Outcome: "error", Reason: err.Error()})
	if encodeErr != nil {
		return
	}
}
