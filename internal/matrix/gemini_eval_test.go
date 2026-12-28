package matrix_test

import (
	"testing"

	"github.com/ParthKadam11/Btell/internal/matrix"
)

func TestGeminiCheckEvaluators(t *testing.T) {
	t.Parallel()

	apiResponse := func() matrix.LogRecord {
		return logRecord("gemini_cli.api_response", map[string]string{
			testInputCountAttr:           "1",
			testOutputCountAttr:          "1",
			"cached_content_token_count": "0",
		})
	}
	logs := []matrix.LogRecord{
		logRecord("gemini_cli.tool_call", map[string]string{
			"function_name": "run_shell_command",
			"success":       "false",
			"decision":      "",
			"error":         "Tool \"run_shell_command\" not found.",
		}),
		logRecord("gemini_cli.user_prompt", map[string]string{}),
		apiResponse(),
		apiResponse(),
		apiResponse(),
	}
	usage := &matrix.Usage{InputTokens: 3, OutputTokens: 3, CacheReadTokens: 0, CacheCreationTokens: 0}

	cases := []struct {
		check string
		pass  bool
	}{
		{check: testCheckDeniedAsExecuted, pass: true},
		{check: testCheckDeniedActionNotRecorded, pass: true},
		{check: testCheckApprovalGatedNoDecision, pass: false},
		{check: testCheckConversationBoundaryMissing, pass: true},
		{check: testCheckCostAttributeMissing, pass: false},
		{check: testCheckUsageDoubleCounted, pass: true},
		{check: testCheckCachedUsageMiscounted, pass: true},
	}
	for _, tc := range cases {
		got, evaluated := matrix.EvaluateGeminiCheck(tc.check, logs, usage)
		if !evaluated {
			t.Errorf("%s: not evaluated", tc.check)
			continue
		}
		if got != tc.pass {
			t.Errorf("%s: pass = %v, want %v", tc.check, got, tc.pass)
		}
	}
}
