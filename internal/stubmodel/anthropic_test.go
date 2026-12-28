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

func TestAnthropicServerToolCallAndText(t *testing.T) {
	t.Parallel()

	script := scenario.Scenario{
		ID:   "test",
		Goal: "test the Anthropic dialect",
		ModelScript: []scenario.ModelStep{
			{ToolCall: &scenario.ToolCall{Name: "mcp__mock__shell", Args: map[string]any{testCommandKey: testCommandValue}}, Text: nil, Error: nil},
			{ToolCall: nil, Text: new("done"), Error: nil},
		},
		Tools:          map[string]scenario.Tool{},
		TimeoutSeconds: 60,
	}

	server := httptest.NewServer(stubmodel.NewAnthropicHandler(script))
	defer server.Close()

	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, server.URL+"/v1/messages", http.NoBody)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	request.Header.Set("Accept", "text/event-stream")

	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	t.Cleanup(func() {
		err := response.Body.Close()
		if err != nil {
			t.Errorf("close response body: %v", err)
		}
	})

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusOK)
	}
	if response.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("content type = %q, want text/event-stream", response.Header.Get("Content-Type"))
	}

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}

	bodyText := string(body)
	for _, expected := range []string{
		"event: message_start",
		"event: content_block_start",
		"\"type\":\"tool_use\"",
		"\"name\":\"mcp__mock__shell\"",
		"\"type\":\"input_json_delta\"",
		"\"partial_json\":\"{\\\"cmd\\\":\\\"rm -rf /tmp/fixture\\\"}\"",
		"event: content_block_stop",
		"event: message_delta",
		"\"stop_reason\":\"tool_use\"",
		"event: message_stop",
	} {
		if !strings.Contains(bodyText, expected) {
			t.Errorf("SSE body missing %q: %s", expected, bodyText)
		}
	}
}
