package stubmodel

import (
	"encoding/json"
	"net/http"
	"sync"

	"telemetrymatrix/internal/scenario"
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
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1beta/models/stub:streamGenerateContent", server.handleStream)
	mux.HandleFunc("POST /v1beta/models/stub:generateContent", server.handleStream)
	return mux
}

func (server *GeminiServer) handleStream(writer http.ResponseWriter, _ *http.Request) {
	server.mu.Lock()
	if server.stepIndex >= len(server.script.ModelScript) {
		server.mu.Unlock()
		http.Error(writer, "scenario exhausted", http.StatusConflict)
		return
	}
	step := server.script.ModelScript[server.stepIndex]
	server.stepIndex++
	server.mu.Unlock()

	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusOK)

	if step.ToolCall != nil {
		payload := map[string]any{
			"candidates": []map[string]any{{
				"content": map[string]any{
					"role": "model",
					"parts": []map[string]any{{
						"functionCall": map[string]any{
							"name": step.ToolCall.Name,
							"args": step.ToolCall.Args,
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
		encodeErr := json.NewEncoder(writer).Encode(payload)
		if encodeErr != nil {
			return
		}
		return
	}

	text := ""
	if step.Text != nil {
		text = *step.Text
	}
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
	encodeErr := json.NewEncoder(writer).Encode(payload)
	if encodeErr != nil {
		return
	}
}
