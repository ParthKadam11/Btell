package stubmodel

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"telemetrymatrix/internal/scenario"
)

// ChatServer is a stateful OpenAI Chat Completions-compatible handler.
type ChatServer struct {
	mu        sync.Mutex
	script    scenario.Scenario
	stepIndex int
}

// NewChatHandler creates a Chat Completions-compatible scenario server.
func NewChatHandler(script scenario.Scenario) http.Handler {
	server := &ChatServer{mu: sync.Mutex{}, script: script, stepIndex: 0}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat/completions", server.handleChat)
	return mux
}

func (server *ChatServer) handleChat(writer http.ResponseWriter, _ *http.Request) {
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

	if step.ToolCall != nil {
		arguments, err := json.Marshal(step.ToolCall.Args)
		if err != nil {
			writeChatChunk(writer, `{"error":{"message":"failed to encode tool args","type":"api_error"}}`)
			return
		}
		argumentsText := string(arguments)
		payload := `{"id":"chatcmpl_stub","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_stub","type":"function","function":{"name":"` + jsonEscape(step.ToolCall.Name) + `","arguments":"` + jsonEscape(argumentsText) + `"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`
		writeChatChunk(writer, payload)
	} else {
		text := ""
		if step.Text != nil {
			text = *step.Text
		}
		payload := `{"id":"chatcmpl_stub","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","content":"` + jsonEscape(text) + `"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`
		writeChatChunk(writer, payload)
	}

	_, _ = fmt.Fprintln(writer, "data: [DONE]")
	if flusher, ok := writer.(http.Flusher); ok {
		flusher.Flush()
	}
}

func writeChatChunk(writer http.ResponseWriter, payload string) {
	_, _ = fmt.Fprintf(writer, "data: %s\n\n", payload)
	if flusher, ok := writer.(http.Flusher); ok {
		flusher.Flush()
	}
}
