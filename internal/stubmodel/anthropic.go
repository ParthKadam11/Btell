// Package stubmodel serves deterministic model responses in per-agent wire formats.
package stubmodel

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/ParthKadam11/Btell/internal/scenario"
)

// AnthropicServer is a stateful Anthropic Messages-compatible HTTP handler.
type AnthropicServer struct {
	mu        sync.Mutex
	script    scenario.Scenario
	stepIndex int
}

// NewAnthropicHandler creates a Messages-compatible scenario server.
func NewAnthropicHandler(script scenario.Scenario) http.Handler {
	server := &AnthropicServer{mu: sync.Mutex{}, script: script, stepIndex: 0}
	mux := http.NewServeMux()
	mux.HandleFunc("HEAD /api/hello", func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("POST /v1/messages", server.handleMessages)
	mux.HandleFunc("POST /v1/messages/count_tokens", server.handleCountTokens)
	return mux
}

func (server *AnthropicServer) handleCountTokens(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusOK)
	_, err := writer.Write([]byte(`{"input_tokens":1,"output_tokens":1}`))
	if err != nil {
		return
	}
}

func (server *AnthropicServer) handleMessages(writer http.ResponseWriter, _ *http.Request) {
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

	writeSSE(writer, "message_start", `{"type":"message_start","message":{"id":"msg_stub","type":"message","role":"assistant","content":[],"model":"stub","stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":0}}}`)

	if step.ToolCall != nil {
		writeSSE(writer, "content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_stub","name":"`+jsonEscape(step.ToolCall.Name)+`","input":{}}}`)
		inputJSON, err := json.Marshal(step.ToolCall.Args)
		if err != nil {
			writeSSE(writer, "error", `{"type":"error","error":{"type":"api_error","message":"failed to encode tool args"}}`)
			return
		}
		writeSSE(writer, "content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"`+jsonEscape(string(inputJSON))+`"}}`)
		writeSSE(writer, "content_block_stop", `{"type":"content_block_stop","index":0}`)
		writeSSE(writer, "message_delta", `{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":{"output_tokens":1}}`)
	} else {
		text := ""
		if step.Text != nil {
			text = *step.Text
		}
		writeSSE(writer, "content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
		writeSSE(writer, "content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"`+jsonEscape(text)+`"}}`)
		writeSSE(writer, "content_block_stop", `{"type":"content_block_stop","index":0}`)
		writeSSE(writer, "message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":1}}`)
	}

	writeSSE(writer, "message_stop", `{"type":"message_stop"}`)
}

func writeSSE(writer http.ResponseWriter, event string, data string) {
	_, _ = fmt.Fprintf(writer, "event: %s\ndata: %s\n\n", event, data)
	if flusher, ok := writer.(http.Flusher); ok {
		flusher.Flush()
	}
}

func jsonEscape(value string) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(encoded[1 : len(encoded)-1])
}
