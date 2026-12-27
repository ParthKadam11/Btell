package stubmodel

import (
	"net/http"

	"telemetrymatrix/internal/scenario"
)

// NewCombinedHandler serves Anthropic, Responses, Gemini, and Chat dialects on one model server.
func NewCombinedHandler(script scenario.Scenario) http.Handler {
	mux := http.NewServeMux()
	anthropic := NewAnthropicHandler(script)
	responses := NewResponsesHandler(script)
	gemini := NewGeminiHandler(script)
	chat := NewChatHandler(script)

	mux.Handle("/v1/messages", anthropic)
	mux.Handle("/v1/messages/count_tokens", anthropic)
	mux.Handle("/api/hello", anthropic)
	mux.Handle("/responses", responses)
	mux.Handle("/models", responses)
	mux.Handle("/v1beta/models/stub:streamGenerateContent", gemini)
	mux.Handle("/v1beta/models/stub:generateContent", gemini)
	mux.Handle("/v1/chat/completions", chat)

	return mux
}
