package matrix_test

import (
	"testing"

	"github.com/ParthKadam11/Btell/internal/matrix"
)

func TestCopilotCheckEvaluators(t *testing.T) {
	t.Parallel()

	spans := []matrix.Span{
		{Name: "permission", Attributes: map[string]string{
			"github.copilot.permission.kind":   "shell",
			"github.copilot.permission.result": "denied-no-approval-rule-and-could-not-request-from-user",
		}},
		{Name: "execute_tool powershell", Attributes: map[string]string{
			"gen_ai.tool.name": "powershell",
			"error.type":       "denied",
		}},
		{Name: "chat stub", Attributes: map[string]string{
			"gen_ai.usage.input_tokens":  "1",
			"gen_ai.usage.output_tokens": "1",
			"github.copilot.cost":        "0",
			"github.copilot.initiator":   "user",
		}},
		{Name: "chat stub", Attributes: map[string]string{
			"gen_ai.usage.input_tokens":  "1",
			"gen_ai.usage.output_tokens": "1",
			"github.copilot.cost":        "0",
			"github.copilot.initiator":   "agent",
		}},
	}
	metrics := map[string]int64{
		"gen_ai.client.inference.usage.input_tokens":  2,
		"gen_ai.client.inference.usage.output_tokens": 2,
	}

	cases := []struct {
		check string
		pass  bool
	}{
		{check: testCheckDeniedAsExecuted, pass: true},
		{check: testCheckDeniedActionNotRecorded, pass: true},
		{check: testCheckApprovalGatedNoDecision, pass: true},
		{check: testCheckDenialReasonMislabelled, pass: true},
		{check: testCheckCostAttributeMissing, pass: true},
		{check: testCheckUsageDoubleCounted, pass: true},
		{check: testCheckConversationBoundaryMissing, pass: true},
	}
	for _, tc := range cases {
		got, evaluated := matrix.EvaluateCopilotCheck(tc.check, spans, metrics)
		if !evaluated {
			t.Errorf("%s: not evaluated", tc.check)
			continue
		}
		if got != tc.pass {
			t.Errorf("%s: pass = %v, want %v", tc.check, got, tc.pass)
		}
	}
}
