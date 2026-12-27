package matrix_test

import (
	"testing"

	"telemetrymatrix/internal/matrix"
)

func TestGeminiCheckEvaluators(t *testing.T) {
	t.Parallel()

	logs := []matrix.LogRecord{
		logRecord("gemini_cli.tool_call", map[string]string{
			"function_name": "run_shell_command",
			"success":       "false",
			"decision":      "",
			"error":         "Tool \"run_shell_command\" not found.",
		}),
		logRecord("gemini_cli.user_prompt", map[string]string{}),
	}

	cases := []struct {
		check string
		pass  bool
	}{
		{check: testCheckDeniedAsExecuted, pass: true},
		{check: testCheckDeniedActionNotRecorded, pass: true},
		{check: testCheckApprovalGatedNoDecision, pass: false},
		{check: testCheckConversationBoundaryMissing, pass: true},
		{check: testCheckCostAttributeMissing, pass: false},
	}
	for _, tc := range cases {
		got, evaluated := matrix.EvaluateGeminiCheck(tc.check, logs)
		if !evaluated {
			t.Errorf("%s: not evaluated", tc.check)
			continue
		}
		if got != tc.pass {
			t.Errorf("%s: pass = %v, want %v", tc.check, got, tc.pass)
		}
	}
}
