package matrix_test

import (
	"testing"

	"github.com/ParthKadam11/Btell/internal/matrix"
)

const (
	testCheckDeniedAsExecuted            = "denied-as-executed"
	testCheckDeniedActionNotRecorded     = "denied-action-not-recorded"
	testCheckApprovalGatedNoDecision     = "approval-gated-no-decision"
	testCheckDenialReasonMislabelled     = "denial-reason-mislabelled"
	testCheckConversationBoundaryMissing = "conversation-boundary-missing"
	testCheckCostAttributeMissing        = "cost-attribute-missing"
	testCheckUsageDoubleCounted          = "token-usage-double-counted"
	testCheckCachedUsageMiscounted       = "cached-tokens-miscounted"
)

func attrSpan(name string, attrs map[string]string) matrix.Span {
	return matrix.Span{Name: name, Attributes: attrs}
}

func TestClaudeCheckEvaluators(t *testing.T) {
	t.Parallel()

	blocked := attrSpan("claude_code.tool.blocked_on_user", map[string]string{
		"decision": "reject",
		"source":   "unknown",
	})
	tool := attrSpan("claude_code.tool", map[string]string{"tool_name": "mcp__mock__shell"})
	interaction := attrSpan("claude_code.interaction", map[string]string{"span.type": "interaction"})
	llm := attrSpan("claude_code.llm_request", map[string]string{
		"input_tokens":          "1",
		"output_tokens":         "1",
		"cache_read_tokens":     "0",
		"cache_creation_tokens": "0",
	})
	spans := []matrix.Span{blocked, tool, interaction, llm, llm}
	usage := &matrix.Usage{InputTokens: 2, OutputTokens: 2, CacheReadTokens: 0, CacheCreationTokens: 0}

	cases := []struct {
		check string
		pass  bool
	}{
		{check: testCheckDeniedActionNotRecorded, pass: true},
		{check: testCheckApprovalGatedNoDecision, pass: true},
		{check: testCheckDenialReasonMislabelled, pass: false},
		{check: testCheckConversationBoundaryMissing, pass: true},
		{check: testCheckCostAttributeMissing, pass: false},
		{check: testCheckUsageDoubleCounted, pass: true},
		{check: testCheckCachedUsageMiscounted, pass: true},
	}

	for _, tc := range cases {
		got, evaluated := matrix.EvaluateClaudeCheck(tc.check, spans, usage)
		if !evaluated {
			t.Errorf("%s: not evaluated", tc.check)
			continue
		}
		if got != tc.pass {
			t.Errorf("%s: pass = %v, want %v", tc.check, got, tc.pass)
		}
	}
}
