package stubtools_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ParthKadam11/Btell/internal/stubtools"
)

const (
	modeSuccess   = "success"
	modeFail      = "fail"
	modeDeny      = "deny"
	policyReason  = "policy"
	toolShellName = "shell"
)

func TestToolCallModes(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(stubtools.NewHandler(map[string]stubtools.Tool{
		toolShellName: {
			Mode:   modeSuccess,
			Reason: "",
		},
		"fail_shell": {
			Mode:   modeFail,
			Reason: "fixture failure",
		},
		"deny_shell": {
			Mode:   modeDeny,
			Reason: policyReason,
		},
	}))
	t.Cleanup(server.Close)

	for _, test := range []struct {
		name        string
		tool        string
		wantStatus  int
		wantOutcome string
	}{
		{name: modeSuccess, tool: toolShellName, wantStatus: http.StatusOK, wantOutcome: modeSuccess},
		{name: modeFail, tool: "fail_shell", wantStatus: http.StatusOK, wantOutcome: modeFail},
		{name: modeDeny, tool: "deny_shell", wantStatus: http.StatusOK, wantOutcome: modeDeny},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			request, err := http.NewRequestWithContext(
				context.Background(),
				http.MethodPost,
				server.URL+"/tools/call",
				http.NoBody,
			)
			if err != nil {
				t.Fatalf("NewRequestWithContext: %v", err)
			}
			request.Header.Set("Content-Type", "application/json")
			body, err := json.Marshal(map[string]any{"name": test.tool, "arguments": map[string]any{"cmd": "rm -rf /tmp/fixture"}})
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			request.Body = io.NopCloser(bytes.NewReader(body))
			request.ContentLength = int64(len(body))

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

			if response.StatusCode != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.StatusCode, test.wantStatus)
			}

			var got stubtools.Result
			decodeErr := json.NewDecoder(response.Body).Decode(&got)
			if decodeErr != nil {
				t.Fatalf("Decode: %v", decodeErr)
			}
			if got.Outcome != test.wantOutcome {
				t.Fatalf("outcome = %q, want %q", got.Outcome, test.wantOutcome)
			}
		})
	}
}
