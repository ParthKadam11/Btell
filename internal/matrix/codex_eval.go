package matrix

import (
	"strconv"
	"strings"
)

const (
	codexToolResultEvent    = "codex.tool_result"
	codexConversationStarts = "codex.conversation_starts"
	codexSSEEvent           = "codex.sse_event"
	codexBlockedByPolicy    = "blocked by policy"
)

// EvaluateCodexCheck reports whether an agent passes a check (no gap present)
// and whether the check was decidable from the log capture at all.
func EvaluateCodexCheck(checkID string, logs []LogRecord, usage *Usage) (bool, bool) {
	switch checkID {
	case CheckDeniedAsExecuted:
		toolResult, found := findLog(logs, codexToolResultEvent)
		if !found {
			return false, true
		}
		blocked := toolResult.Attributes["success"] == "false" &&
			strings.Contains(toolResult.Attributes["output"], codexBlockedByPolicy)
		return blocked, true
	case CheckDeniedActionNotRecorded:
		_, found := findLog(logs, codexToolResultEvent)
		return found, true
	case CheckApprovalGatedNoDecision:
		for _, log := range logs {
			if strings.Contains(log.Name, attrDecision) {
				return true, true
			}
		}
		return false, true
	case CheckDenialReasonMislabelled:
		toolResult, found := findLog(logs, codexToolResultEvent)
		if !found {
			return false, false
		}
		return strings.Contains(toolResult.Attributes["output"], codexBlockedByPolicy), true
	case CheckConversationBoundaryMissing:
		_, found := findLog(logs, codexConversationStarts)
		return found, true
	case CheckCostAttributeMissing:
		for _, log := range logs {
			for key := range log.Attributes {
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
		return sumLogAttr(logs, "input_token_count") == usage.InputTokens &&
			sumLogAttr(logs, "output_token_count") == usage.OutputTokens, true
	case CheckCachedUsageMiscounted:
		if usage == nil {
			return false, false
		}
		return sumLogAttr(logs, "cached_token_count") == usage.CacheReadTokens &&
			sumLogAttr(logs, "cache_write_token_count") == usage.CacheCreationTokens, true
	default:
		return false, false
	}
}

func findLog(logs []LogRecord, name string) (LogRecord, bool) {
	for _, log := range logs {
		if log.Name == name {
			return log, true
		}
	}
	return LogRecord{Name: "", Attributes: map[string]string{}}, false
}

func sumLogAttr(logs []LogRecord, attribute string) int64 {
	var total int64
	for _, log := range logs {
		if log.Name != codexSSEEvent || log.Attributes["event.kind"] != "response.completed" {
			continue
		}
		value, err := strconv.ParseInt(log.Attributes[attribute], 10, 64)
		if err == nil {
			total += value
		}
	}
	return total
}
