package matrix

// Check IDs for the 13 telemetry gap checks.
const (
	CheckDeniedAsExecuted            = "denied-as-executed"
	CheckDeniedActionNotRecorded     = "denied-action-not-recorded"
	CheckApprovalGatedNoDecision     = "approval-gated-no-decision"
	CheckDenialReasonMislabelled     = "denial-reason-mislabelled"
	CheckConversationBoundaryMissing = "conversation-boundary-missing"
	CheckCostAttributeMissing        = "cost-attribute-missing"
	CheckUsageDoubleCounted          = "token-usage-double-counted"
	CheckCachedUsageMiscounted       = "cached-tokens-miscounted"
	CheckEmitterOffEmpty             = "emitter-off-empty"
)
