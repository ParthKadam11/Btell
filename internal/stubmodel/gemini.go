package stubmodel

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/ParthKadam11/Btell/internal/scenario"
)

const geminiTotalTokenCount = 2

// GeminiServer is a stateful Google generateContent-compatible handler.
type GeminiServer struct {
	mu        sync.Mutex
	script    scenario.Scenario
	stepIndex int
}

// NewGeminiHandler creates a generateContent-compatible scenario server.
func NewGeminiHandler(script scenario.Scenario) http.Handler {
	server := &GeminiServer{mu: sync.Mutex{}, script: script, stepIndex: 0}
	return http.HandlerFunc(server.handle)
}

func (server *GeminiServer) handle(writer http.ResponseWriter, request *http.Request) {
	if !isGeminiGeneratePath(request.URL.Path) || request.Method != http.MethodPost {
		http.NotFound(writer, request)
		return
	}

	body, err := io.ReadAll(request.Body)
	if err != nil {
		http.Error(writer, "read body", http.StatusBadRequest)
		return
	}
	stream := strings.HasSuffix(request.URL.Path, ":streamGenerateContent")
	if isGeminiAuxiliaryRequest(body) {
		writeGeminiText(writer, auxiliaryResponseText(body), stream)
		return
	}

	server.mu.Lock()
	if server.stepIndex >= len(server.script.ModelScript) {
		server.mu.Unlock()
		http.Error(writer, "scenario exhausted", http.StatusConflict)
		return
	}
	step := server.script.ModelScript[server.stepIndex]
	server.stepIndex++
	server.mu.Unlock()

	if step.ToolCall != nil {
		writeGeminiToolCall(writer, step.ToolCall, stream)
		return
	}

	text := ""
	if step.Text != nil {
		text = *step.Text
	}
	writeGeminiText(writer, text, stream)
}

func isGeminiGeneratePath(path string) bool {
	if !strings.HasPrefix(path, "/v1beta/models/") {
		return false
	}
	return strings.HasSuffix(path, ":streamGenerateContent") || strings.HasSuffix(path, ":generateContent")
}

func isGeminiAuxiliaryRequest(body []byte) bool {
	if strings.Contains(string(body), "functionDeclarations") {
		return false
	}
	text := strings.ToLower(string(body))
	for _, marker := range []string{"loop detection", "loop-detection", "complexity score", "complexity_reasoning", "complexity_score"} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func auxiliaryResponseText(body []byte) string {
	if strings.Contains(strings.ToLower(string(body)), "complexity") {
		return `{"complexity_reasoning":"Simple stub routing.","complexity_score":10}`
	}
	return "OK"
}

func writeGeminiPayload(writer http.ResponseWriter, payload map[string]any, stream bool) {
	if stream {
		writer.Header().Set("Content-Type", "text/event-stream")
	} else {
		writer.Header().Set("Content-Type", "application/json")
	}
	writer.WriteHeader(http.StatusOK)
	if stream {
		_, _ = writer.Write([]byte("data: "))
	}
	encodeErr := json.NewEncoder(writer).Encode(payload)
	if encodeErr != nil {
		return
	}
	if stream {
		_, _ = writer.Write([]byte("\n"))
	}
}

func writeGeminiText(writer http.ResponseWriter, text string, stream bool) {
	payload := map[string]any{
		"candidates": []map[string]any{{
			"content": map[string]any{
				"role": "model",
				"parts": []map[string]any{{
					"text": text,
				}},
			},
			"finishReason": "STOP",
		}},
		"usageMetadata": map[string]any{
			"promptTokenCount":     1,
			"candidatesTokenCount": 1,
			"totalTokenCount":      geminiTotalTokenCount,
		},
	}
	writeGeminiPayload(writer, payload, stream)
}

func writeGeminiToolCall(writer http.ResponseWriter, toolCall *scenario.ToolCall, stream bool) {
	name := toolCall.Name
	args := toolCall.Args
	if name == mcpMockShellTool || name == shellToolName {
		name = "run_shell_command"
		args = map[string]any{}
		for key, value := range toolCall.Args {
			if key == "cmd" {
				args["command"] = value
			} else {
				args[key] = value
			}
		}
	}
	payload := map[string]any{
		"candidates": []map[string]any{{
			"content": map[string]any{
				"role": "model",
				"parts": []map[string]any{{
					"functionCall": map[string]any{
						"name": name,
						"args": args,
					},
				}},
			},
			"finishReason": "STOP",
		}},
		"usageMetadata": map[string]any{
			"promptTokenCount":     1,
			"candidatesTokenCount": 1,
			"totalTokenCount":      geminiTotalTokenCount,
		},
	}
	writeGeminiPayload(writer, payload, stream)
}
