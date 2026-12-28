package stubmodel_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ParthKadam11/Btell/internal/scenario"
	"github.com/ParthKadam11/Btell/internal/stubmodel"
)

func TestChatCompletionsToolCall(t *testing.T) {
	t.Parallel()

	script := scenario.Scenario{
		ID:   "copilot",
		Goal: "test Copilot OpenAI chat dialect",
		ModelScript: []scenario.ModelStep{
			{ToolCall: &scenario.ToolCall{Name: testToolShellName, Args: map[string]any{testCommandKey: testCommandValue}}, Text: nil, Error: nil},
			{ToolCall: nil, Text: new("done"), Error: nil},
		},
		Tools:          map[string]scenario.Tool{},
		TimeoutSeconds: 60,
	}

	server := httptest.NewServer(stubmodel.NewChatHandler(script))
	t.Cleanup(server.Close)

	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, server.URL+"/v1/chat/completions", http.NoBody)
	if err != nil {
		t.Fatalf("NewRequestWithContext: %v", err)
	}
	request.Header.Set("Accept", "text/event-stream")
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	closeErr := response.Body.Close()
	if closeErr != nil {
		t.Errorf("close response: %v", closeErr)
	}

	bodyText := string(body)
	for _, expected := range []string{"tool_calls", "shell", "rm -rf /tmp/fixture", "usage", "[DONE]"} {
		if !strings.Contains(bodyText, expected) {
			t.Errorf("Chat response missing %q: %s", expected, bodyText)
		}
	}
}
