package stubmodel

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/ParthKadam11/Btell/internal/scenario"
)

// ResponsesServer is a stateful OpenAI Responses-compatible HTTP handler.
type ResponsesServer struct {
	mu        sync.Mutex
	script    scenario.Scenario
	stepIndex int
}

// NewResponsesHandler creates a Responses-compatible scenario server.
func NewResponsesHandler(script scenario.Scenario) http.Handler {
	server := &ResponsesServer{mu: sync.Mutex{}, script: script, stepIndex: 0}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /models", server.handleModels)
	mux.HandleFunc("POST /responses", server.handleResponse)
	return mux
}

func (server *ResponsesServer) handleModels(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write([]byte(`{"object":"list","data":[{"id":"stub","object":"model","owned_by":"btell"}]}`))
}

func (server *ResponsesServer) handleResponse(writer http.ResponseWriter, _ *http.Request) {
	server.mu.Lock()
	if server.stepIndex >= len(server.script.ModelScript) {
		server.mu.Unlock()
		http.Error(writer, "scenario exhausted", http.StatusConflict)
		return
	}
	step := server.script.ModelScript[server.stepIndex]
	server.stepIndex++
	server.mu.Unlock()

	writer.Header().Set("Content-Type", "text/event-stream")
	writer.Header().Set("Cache-Control", "no-cache")
	writer.WriteHeader(http.StatusOK)

	writeResponsesSSE(writer, "response.created", `{"type":"response.created","response":{"id":"resp_stub","object":"response","status":"in_progress","output":[],"model":"stub","usage":null}}`)
	writeResponsesSSE(writer, "response.in_progress", `{"type":"response.in_progress","response":{"id":"resp_stub","object":"response","status":"in_progress","output":[],"model":"stub","usage":null}}`)

	var completedItem string
	if step.ToolCall != nil {
		argumentJSON, err := json.Marshal(step.ToolCall.Args)
		if err != nil {
			writeResponsesSSE(writer, "response.failed", `{"type":"response.failed","response":{"status":"failed","error":{"code":"api_error","message":"failed to encode tool args"}}}`)
			return
		}
		argumentText := string(argumentJSON)
		toolName := step.ToolCall.Name
		if toolName == mcpMockShellTool || toolName == shellToolName {
			toolName = "exec_command"
		}
		completedItem = `{"type":"function_call","id":"fc_stub","call_id":"call_stub","name":"` + jsonEscape(toolName) + `","arguments":"` + jsonEscape(argumentText) + `","status":"completed"}`
		writeResponsesSSE(writer, "response.output_item.added", `{"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"fc_stub","call_id":"call_stub","name":"`+jsonEscape(toolName)+`","arguments":"","status":"in_progress"}}`)
		writeResponsesSSE(writer, "response.function_call_arguments.delta", `{"type":"response.function_call_arguments.delta","item_id":"fc_stub","output_index":0,"delta":"`+jsonEscape(argumentText)+`"}`)
		writeResponsesSSE(writer, "response.function_call_arguments.done", `{"type":"response.function_call_arguments.done","item_id":"fc_stub","output_index":0,"arguments":"`+jsonEscape(argumentText)+`"}`)
		writeResponsesSSE(writer, "response.output_item.done", `{"type":"response.output_item.done","output_index":0,"item":`+completedItem+`}`)
	} else {
		text := ""
		if step.Text != nil {
			text = *step.Text
		}
		completedItem = `{"type":"message","id":"msg_stub","role":"assistant","status":"completed","content":[{"type":"output_text","text":"` + jsonEscape(text) + `","annotations":[]}]}`
		writeResponsesSSE(writer, "response.output_item.added", `{"type":"response.output_item.added","output_index":0,"item":{"type":"message","id":"msg_stub","role":"assistant","status":"in_progress","content":[]}}`)
		writeResponsesSSE(writer, "response.content_part.added", `{"type":"response.content_part.added","item_id":"msg_stub","output_index":0,"content_index":0,"part":{"type":"output_text","text":"","annotations":[]}}`)
		writeResponsesSSE(writer, "response.output_text.delta", `{"type":"response.output_text.delta","item_id":"msg_stub","output_index":0,"content_index":0,"delta":"`+jsonEscape(text)+`"}`)
		writeResponsesSSE(writer, "response.output_text.done", `{"type":"response.output_text.done","item_id":"msg_stub","output_index":0,"content_index":0,"text":"`+jsonEscape(text)+`"}`)
		writeResponsesSSE(writer, "response.content_part.done", `{"type":"response.content_part.done","item_id":"msg_stub","output_index":0,"content_index":0,"part":{"type":"output_text","text":"`+jsonEscape(text)+`","annotations":[]}}`)
		writeResponsesSSE(writer, "response.output_item.done", `{"type":"response.output_item.done","output_index":0,"item":`+completedItem+`}`)
	}

	writeResponsesSSE(writer, "response.completed", `{"type":"response.completed","response":{"id":"resp_stub","object":"response","status":"completed","model":"stub","output":[`+completedItem+`],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}`)
}

func writeResponsesSSE(writer http.ResponseWriter, event string, data string) {
	_, _ = fmt.Fprintf(writer, "event: %s\ndata: %s\n\n", event, data)
	if flusher, ok := writer.(http.Flusher); ok {
		flusher.Flush()
	}
}
