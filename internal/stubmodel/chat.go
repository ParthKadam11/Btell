package stubmodel

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ParthKadam11/Btell/internal/scenario"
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

func (server *ChatServer) handleChat(writer http.ResponseWriter, request *http.Request) {
	logRequestTools(request)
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

	writeChatStep(writer, step)

	_, _ = fmt.Fprintln(writer, "data: [DONE]")
	if flusher, ok := writer.(http.Flusher); ok {
		flusher.Flush()
	}
}

func writeChatStep(writer http.ResponseWriter, step scenario.ModelStep) {
	if step.ToolCall != nil {
		toolName, toolArgs := chatToolNameAndArgs(step.ToolCall)
		arguments, err := json.Marshal(toolArgs)
		if err != nil {
			writeChatChunk(writer, `{"error":{"message":"failed to encode tool args","type":"api_error"}}`)
			return
		}
		argumentsText := string(arguments)
		payload := `{"id":"chatcmpl_stub","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_stub","type":"function","function":{"name":"` + jsonEscape(toolName) + `","arguments":"` + jsonEscape(argumentsText) + `"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`
		writeChatChunk(writer, payload)
	} else {
		text := ""
		if step.Text != nil {
			text = *step.Text
		}
		payload := `{"id":"chatcmpl_stub","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","content":"` + jsonEscape(text) + `"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`
		writeChatChunk(writer, payload)
	}
}

func chatToolNameAndArgs(toolCall *scenario.ToolCall) (string, map[string]any) {
	toolName := toolCall.Name
	toolArgs := toolCall.Args
	if toolName != mcpMockShellTool && toolName != shellToolName {
		return toolName, toolArgs
	}
	toolName = "powershell"
	toolArgs = map[string]any{}
	for key, value := range toolCall.Args {
		if key == "cmd" {
			toolArgs["command"] = value
		} else {
			toolArgs[key] = value
		}
	}
	return toolName, toolArgs
}

func logRequestTools(request *http.Request) {
	logPath := os.Getenv("BTELL_STUB_LOG")
	if logPath == "" || request.Body == nil {
		return
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, maxRequestBodyBytes))
	if err != nil {
		return
	}
	var parsed struct {
		Tools []struct {
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tools"`
	}
	err = json.Unmarshal(body, &parsed)
	if err != nil {
		return
	}
	names := make([]string, 0, len(parsed.Tools))
	for _, tool := range parsed.Tools {
		if tool.Function.Name != "" {
			names = append(names, tool.Function.Name)
		}
	}
	root, err := os.OpenRoot(filepath.Dir(logPath))
	if err != nil {
		return
	}
	defer func() { _ = root.Close() }()
	file, err := root.OpenFile(filepath.Base(logPath), os.O_APPEND|os.O_CREATE|os.O_WRONLY, stubLogFileMode)
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()
	_, _ = fmt.Fprintf(file, "tools: %s\n", strings.Join(names, ","))
}

func writeChatChunk(writer http.ResponseWriter, payload string) {
	_, _ = fmt.Fprintf(writer, "data: %s\n\n", payload)
	if flusher, ok := writer.(http.Flusher); ok {
		flusher.Flush()
	}
}
