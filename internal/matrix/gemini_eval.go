package matrix

import "strings"

const (
	geminiToolCallEvent   = "gemini_cli.tool_call"
	geminiUserPromptEvent = "gemini_cli.user_prompt"
)

// EvaluateGeminiCheck reports whether an agent passes a check (no gap present)
// and whether the check was decidable from the log capture at all.
func EvaluateGeminiCheck(checkID string, logs []LogRecord) (bool, bool) {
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
