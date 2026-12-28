package stubmodel_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ParthKadam11/Btell/internal/scenario"
	"github.com/ParthKadam11/Btell/internal/stubmodel"
)

func TestCombinedHandlerRoutesDialects(t *testing.T) {
	t.Parallel()

	script := scenario.Scenario{
		ID:   "combined",
		Goal: "route Anthropic and Responses",
		ModelScript: []scenario.ModelStep{
			{ToolCall: nil, Text: new("done"), Error: nil},
		},
		Tools:          map[string]scenario.Tool{},
		TimeoutSeconds: 60,
	}
	server := httptest.NewServer(stubmodel.NewCombinedHandler(script))
	t.Cleanup(server.Close)

	for _, path := range []string{"/v1/messages", "/responses", "/models", "/v1beta/models/stub:streamGenerateContent", "/v1/chat/completions"} {
		request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL+path, http.NoBody)
		if err != nil {
			t.Fatalf("NewRequestWithContext: %v", err)
		}
		if path != "/models" {
			request.Method = http.MethodPost
		}
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatalf("Do %s: %v", path, err)
		}
		closeErr := response.Body.Close()
		if closeErr != nil {
			t.Errorf("close %s: %v", path, closeErr)
		}
	}
}
