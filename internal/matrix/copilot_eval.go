package matrix

import (
	"strconv"
	"strings"
)

// EvaluateCopilotCheck reports whether an agent passes a check (no gap present)
// and whether the check was decidable from the capture at all.
func EvaluateCopilotCheck(checkID string, spans []Span, metrics map[string]int64) (bool, bool) {
	switch checkID {
	case CheckDeniedAsExecuted:
		for _, span := range spans {
			if strings.HasPrefix(span.Name, "execute_tool") {
				return span.Attributes["error.type"] == "denied", true
			}
		}
		return false, false
	case CheckDeniedActionNotRecorded:
		_, found := findSpan(spans, "permission")
		return found, true
	case CheckApprovalGatedNoDecision:
		permission, found := findSpan(spans, "permission")
		if !found {
			return false, false
		}
		return permission.Attributes["github.copilot.permission.result"] != "", true
	case CheckDenialReasonMislabelled:
		permission, found := findSpan(spans, "permission")
		if !found {
			return false, false
		}
		return strings.HasPrefix(permission.Attributes["github.copilot.permission.result"], "denied-"), true
	case CheckConversationBoundaryMissing:
		for _, span := range spans {
			if span.Attributes["github.copilot.initiator"] == "user" {
				return true, true
			}
		}
		return false, len(spans) > 0
	case CheckCostAttributeMissing:
		if len(spans) == 0 {
			return false, false
		}
		for _, span := range spans {
			for key := range span.Attributes {
				if strings.Contains(strings.ToLower(key), "cost") {
					return true, true
				}
			}
		}
		return false, true
	case CheckUsageDoubleCounted:
		spanInput := sumChatUsage(spans, "gen_ai.usage.input_tokens")
		spanOutput := sumChatUsage(spans, "gen_ai.usage.output_tokens")
		metricInput, hasInput := metrics["gen_ai.client.inference.usage.input_tokens"]
		metricOutput, hasOutput := metrics["gen_ai.client.inference.usage.output_tokens"]
		if !hasInput || !hasOutput {
			return false, false
		}
		return spanInput == metricInput && spanOutput == metricOutput, true
	default:
		return false, false
	}
}

func sumChatUsage(spans []Span, attribute string) int64 {
	var total int64
	for _, span := range spans {
		if !strings.HasPrefix(span.Name, operationChat+" ") && span.Name != operationChat {
			continue
		}
		value, err := parseAnyInt(span.Attributes[attribute])
		if err == nil {
			total += value
		}
	}
	return total
}

func parseAnyInt(value string) (int64, error) {
	return strconv.ParseInt(value, 10, 64)
}
