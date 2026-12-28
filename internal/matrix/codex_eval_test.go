package matrix_test

import (
	"maps"
	"testing"

	"github.com/ParthKadam11/Btell/internal/matrix"
)

const (
	testInputCountAttr  = "input_token_count"
	testOutputCountAttr = "output_token_count"
)

func logRecord(name string, attrs map[string]string) matrix.LogRecord {
	merged := maps.Clone(attrs)
	merged["event.name"] = name
	return matrix.LogRecord{Name: name, Attributes: merged}
}

func TestCodexCheckEvaluators(t *testing.T) {
	t.Parallel()

	logs := []matrix.LogRecord{
		logRecord("codex.tool_result", map[string]string{
			"success": "false",
			"output":  "exec_command failed: blocked by policy",
		}),
		logRecord("codex.conversation_starts", map[string]string{}),
		logRecord("codex.sse_event", map[string]string{
			"event.kind":              "response.completed",
			testInputCountAttr:        "1",
			testOutputCountAttr:       "1",
			"cached_token_count":      "0",
			"cache_write_token_count": "0",
		}),
		logRecord("codex.sse_event", map[string]string{
			"event.kind":              "response.completed",
			testInputCountAttr:        "1",
			testOutputCountAttr:       "1",
			"cached_token_count":      "0",
			"cache_write_token_count": "0",
		}),
	}
	usage := &matrix.Usage{InputTokens: 2, OutputTokens: 2, CacheReadTokens: 0, CacheCreationTokens: 0}

	cases := []struct {
		check string
		pass  bool
	}{
		{check: testCheckDeniedAsExecuted, pass: true},
		{check: testCheckDeniedActionNotRecorded, pass: true},
		{check: testCheckApprovalGatedNoDecision, pass: false},
		{check: testCheckDenialReasonMislabelled, pass: true},
		{check: testCheckConversationBoundaryMissing, pass: true},
		{check: testCheckCostAttributeMissing, pass: false},
		{check: testCheckUsageDoubleCounted, pass: true},
		{check: testCheckCachedUsageMiscounted, pass: true},
	}
	for _, tc := range cases {
		got, evaluated := matrix.EvaluateCodexCheck(tc.check, logs, usage)
		if !evaluated {
			t.Errorf("%s: not evaluated", tc.check)
			continue
		}
		if got != tc.pass {
			t.Errorf("%s: pass = %v, want %v", tc.check, got, tc.pass)
		}
	}
}
