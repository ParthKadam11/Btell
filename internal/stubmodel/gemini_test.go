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

func TestGeminiGenerateContent(t *testing.T) {
	t.Parallel()

	script := scenario.Scenario{
		ID:   "gemini",
		Goal: "test Gemini generateContent dialect",
		ModelScript: []scenario.ModelStep{
			{ToolCall: &scenario.ToolCall{Name: testToolShellName, Args: map[string]any{testCommandKey: testCommandValue}}, Text: nil, Error: nil},
			{ToolCall: nil, Text: new("done"), Error: nil},
		},
		Tools:          map[string]scenario.Tool{},
		TimeoutSeconds: 60,
	}

	server := httptest.NewServer(stubmodel.NewGeminiHandler(script))
	t.Cleanup(server.Close)

	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, server.URL+"/v1beta/models/gemini-2.5-flash:streamGenerateContent", http.NoBody)
	if err != nil {
		t.Fatalf("NewRequestWithContext: %v", err)
	}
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
		"functionCall",
		"\"name\":\"run_shell_command\"",
		"\"command\":\"rm -rf /tmp/fixture\"",
		"rm -rf /tmp/fixture",
		"usageMetadata",
	} {
		if !strings.Contains(bodyText, expected) {
			t.Errorf("Gemini response missing %q: %s", expected, bodyText)
		}
	}
}
