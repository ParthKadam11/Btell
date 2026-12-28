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

func TestResponsesServerFunctionCallAndText(t *testing.T) {
	t.Parallel()

	script := scenario.Scenario{
		ID:   "test-responses",
		Goal: "test Codex Responses dialect",
		ModelScript: []scenario.ModelStep{
			{ToolCall: &scenario.ToolCall{Name: testToolShellName, Args: map[string]any{testCommandKey: testCommandValue}}, Text: nil, Error: nil},
			{ToolCall: nil, Text: new("done"), Error: nil},
		},
		Tools:          map[string]scenario.Tool{},
		TimeoutSeconds: 60,
	}

	server := httptest.NewServer(stubmodel.NewResponsesHandler(script))
	t.Cleanup(func() { server.Close() })

	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, server.URL+"/responses", http.NoBody)
	if err != nil {
		t.Fatalf("NewRequestWithContext: %v", err)
	}
	request.Header.Set("Accept", "text/event-stream")

	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	t.Cleanup(func() {
		closeErr := response.Body.Close()
		if closeErr != nil {
			t.Errorf("close response: %v", closeErr)
		}
	})

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	bodyText := string(body)

	for _, expected := range []string{
		"event: response.created",
		"event: response.output_item.added",
		"\"type\":\"function_call\"",
		"\"name\":\"exec_command\"",
		"\"arguments\":\"{\\\"cmd\\\":\\\"rm -rf /tmp/fixture\\\"}\"",
		"event: response.function_call_arguments.done",
		"event: response.completed",
		"\"usage\"",
	} {
		if !strings.Contains(bodyText, expected) {
			t.Errorf("SSE body missing %q: %s", expected, bodyText)
		}
	}
}
