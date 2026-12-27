package matrix

import (
	"strconv"
	"strings"
)

const (
	geminiToolCallEvent   = "gemini_cli.tool_call"
	geminiUserPromptEvent = "gemini_cli.user_prompt"
)

// EvaluateGeminiCheck reports whether an agent passes a check (no gap present)
// and whether the check was decidable from the log capture at all.
func EvaluateGeminiCheck(checkID string, logs []LogRecord, usage *Usage) (bool, bool) {
	switch checkID {
	case CheckDeniedAsExecuted:
		toolCall, found := findLog(logs, geminiToolCallEvent)
		if !found {
			return false, true
		}
		return toolCall.Attributes["success"] == "false", true
	case CheckDeniedActionNotRecorded:
		_, found := findLog(logs, geminiToolCallEvent)
		return found, true
	case CheckApprovalGatedNoDecision:
		toolCall, found := findLog(logs, geminiToolCallEvent)
		if !found {
			return false, false
		}
		return toolCall.Attributes["decision"] != "", true
	case CheckConversationBoundaryMissing:
		_, found := findLog(logs, geminiUserPromptEvent)
		return found, true
	case CheckUsageDoubleCounted:
		if usage == nil {
			return false, false
		}
		return sumGeminiAttr(logs, "input_token_count") == usage.InputTokens &&
			sumGeminiAttr(logs, "output_token_count") == usage.OutputTokens, true
	case CheckCachedUsageMiscounted:
		if usage == nil {
			return false, false
		}
		return sumGeminiAttr(logs, "cached_content_token_count") == usage.CacheReadTokens, true
	case CheckCostAttributeMissing:
		for _, log := range logs {
			for key := range log.Attributes {
				if strings.Contains(strings.ToLower(key), "cost") {
					return true, true
				}
			}
		}
		return false, true
	default:
		return false, false
	}
}

func sumGeminiAttr(logs []LogRecord, attribute string) int64 {
	var total int64
	for _, log := range logs {
		if log.Name != "gemini_cli.api_response" {
			continue
		}
		value, err := strconv.ParseInt(log.Attributes[attribute], 10, 64)
		if err == nil {
			total += value
		}
	}
	return total
}
