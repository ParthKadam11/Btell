package matrix_test

import (
	"testing"

	"github.com/ParthKadam11/Btell/internal/matrix"
)

func TestAnalyzeCapture(t *testing.T) {
	t.Parallel()

	jsonText := []byte(`{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"claude_code.tool"},{"name":"claude_code.tool.blocked_on_user"}]}]}]}`)
	capture, err := matrix.AnalyzeCapture(jsonText, "claude_code.tool")
	if err != nil {
		t.Fatalf("AnalyzeCapture: %v", err)
	}
	if capture.SpanCount != 2 {
		t.Fatalf("SpanCount = %d, want 2", capture.SpanCount)
	}
	if !capture.CanaryPresent {
		t.Fatal("CanaryPresent = false, want true")
	}
}

func TestAnalyzeEmptyCapture(t *testing.T) {
	t.Parallel()

	capture, err := matrix.AnalyzeCapture([]byte(`{"resourceSpans":[]}`), "claude_code.tool")
	if err != nil {
		t.Fatalf("AnalyzeCapture: %v", err)
	}
	if capture.SpanCount != 0 || capture.CanaryPresent {
		t.Fatalf("capture = %+v, want zero/canary false", capture)
	}
}
