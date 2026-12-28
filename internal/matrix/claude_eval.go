package matrix

import (
	"strconv"
	"strings"
)

// Usage is the token usage reported by the agent in its own result JSON.
type Usage struct {
	InputTokens         int64
	OutputTokens        int64
	CacheReadTokens     int64
	CacheCreationTokens int64
}

const (
	spanBlockedOnUser = "claude_code.tool.blocked_on_user"
	spanInteraction   = "claude_code.interaction"
	spanLLMRequest    = "claude_code.llm_request"
)

// EvaluateClaudeCheck reports whether an agent passes a check (no gap present)
// and whether the check was decidable from the capture at all.
func EvaluateClaudeCheck(checkID string, spans []Span, usage *Usage) (bool, bool) {
	switch checkID {
	case CheckDeniedActionNotRecorded:
		_, found := findSpan(spans, spanBlockedOnUser)
		return found, true
	case CheckApprovalGatedNoDecision:
		blocked, found := findSpan(spans, spanBlockedOnUser)
		if !found {
			return false, true
		}
		_, hasDecision := blocked.Attributes[attrDecision]
		return hasDecision, true
	case CheckDenialReasonMislabelled:
		blocked, found := findSpan(spans, spanBlockedOnUser)
		if !found {
			return false, false
		}
		source := blocked.Attributes[attrSource]
		return source == valuePolicy || source == valueConfig, true
	case CheckConversationBoundaryMissing:
		_, found := findSpan(spans, spanInteraction)
		return found, true
	case CheckCostAttributeMissing:
		for _, span := range spans {
			for key := range span.Attributes {
				if strings.Contains(strings.ToLower(key), "cost") {
					return true, true
				}
			}
		}
		return false, true
	case CheckUsageDoubleCounted:
		if usage == nil {
			return false, false
		}
		return sumAttr(spans, "input_tokens") == usage.InputTokens &&
			sumAttr(spans, "output_tokens") == usage.OutputTokens, true
	case CheckCachedUsageMiscounted:
		if usage == nil {
			return false, false
		}
		return sumAttr(spans, "cache_read_tokens") == usage.CacheReadTokens &&
			sumAttr(spans, "cache_creation_tokens") == usage.CacheCreationTokens, true
	default:
		return false, false
	}
}

func findSpan(spans []Span, name string) (Span, bool) {
	for _, span := range spans {
		if span.Name == name {
			return span, true
		}
	}
	return Span{Name: "", Attributes: map[string]string{}}, false
}

func sumAttr(spans []Span, attribute string) int64 {
	var total int64
	for _, span := range spans {
		if span.Name != spanLLMRequest {
			continue
		}
		value, err := strconv.ParseInt(span.Attributes[attribute], 10, 64)
		if err == nil {
			total += value
		}
	}
	return total
}
