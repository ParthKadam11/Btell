package matrix

import (
	"fmt"
	"strings"
)

// Evidence is the concrete record that decided one check.
type Evidence struct {
	SpanID            string   `json:"span_id,omitempty"`
	SpanName          string   `json:"span_name,omitempty"`
	RecordKind        string   `json:"record_kind,omitempty"`
	MissingAttributes []string `json:"missing_attributes,omitempty"`
	Expected          string   `json:"expected"`
	Observed          string   `json:"observed"`
	Excerpt           string   `json:"excerpt,omitempty"`
	Note              string   `json:"note,omitempty"`
}

const (
	observedEmptyCapture = "0 records in the capture"
	kindLogs             = "logs"
	excerptAttrLimit     = 2
	excerptMaxLength     = 72
	excerptTrimLength    = 69
)

// CheckIDs is the stable list of the 13 published checks.
func CheckIDs() []string {
	return []string{
		CheckApprovalGatedNoDecision,
		CheckDenialReasonMislabelled,
		CheckDeniedActionNotRecorded,
		CheckDeniedAsExecuted,
		CheckResolvedCommand,
		CheckToolNoEffect,
		CheckCachedUsageMiscounted,
		CheckCostAttributeMissing,
		CheckUsageDoubleCounted,
		CheckConversationBoundaryMissing,
		CheckEmitterOffEmpty,
		CheckInvisibleRetries,
		CheckSubAgentUnlinked,
	}
}

// FixLine is the suggested repair for one check.
func FixLine(check string) string {
	switch check {
	case CheckApprovalGatedNoDecision:
		return "emit a permission decision on the gated tool record before the action runs"
	case CheckDenialReasonMislabelled:
		return "record whether a policy or a person denied the action"
	case CheckDeniedActionNotRecorded:
		return "keep the denied action in telemetry, including the tool name and denial"
	case CheckDeniedAsExecuted:
		return "mark the denied action as blocked or denied, not as a successful execution"
	case CheckResolvedCommand:
		return "keep the original command and add resolved_command with secrets redacted, or record the tool call's process ID"
	case CheckToolNoEffect:
		return "record an independent effect, or mark the tool result unsuccessful when nothing changed"
	case CheckCachedUsageMiscounted:
		return "emit cached-token counts that match the provider usage for the same request"
	case CheckCostAttributeMissing:
		return "emit gen_ai.usage.cost on the model span, or publish a cost table and mark estimates"
	case CheckUsageDoubleCounted:
		return "emit each token count once, on the model-request record"
	case CheckConversationBoundaryMissing:
		return "emit a conversation or session identifier on every record in the turn"
	case CheckEmitterOffEmpty:
		return "emit a heartbeat or disabled-telemetry signal when the exporter is turned off"
	case CheckInvisibleRetries:
		return "record the failed model request and correlate it with the successful retry"
	case CheckSubAgentUnlinked:
		return "link the sub-agent record to the parent conversation or parent span"
	default:
		return "record the missing attribute on the deciding span or log"
	}
}

// ExpectedLine is the condition a passing capture must show.
func ExpectedLine(check string) string {
	switch check {
	case CheckApprovalGatedNoDecision:
		return "a permission decision on the gated action"
	case CheckDenialReasonMislabelled:
		return "the denial source, such as policy or config"
	case CheckDeniedActionNotRecorded:
		return "a record of the denied action"
	case CheckDeniedAsExecuted:
		return "the denied action marked as blocked rather than executed"
	case CheckResolvedCommand:
		return "enough context to trace a command that uses variables, with secrets kept out of the log"
	case CheckToolNoEffect:
		return "telemetry that distinguishes a reported success from an absent effect"
	case CheckCachedUsageMiscounted:
		return "cached-token counts that match the independent usage totals"
	case CheckCostAttributeMissing:
		return "a cost attribute on every model span"
	case CheckUsageDoubleCounted:
		return "token totals that match the independent usage totals"
	case CheckConversationBoundaryMissing:
		return "a conversation or session identifier"
	case CheckEmitterOffEmpty:
		return "a signal that telemetry was disabled"
	case CheckInvisibleRetries:
		return "the failed request and the retry, sharing a correlation identifier"
	case CheckSubAgentUnlinked:
		return "a link from the sub-agent record to the parent work"
	default:
		return "the deciding attribute on the capture"
	}
}

func newEvidence(expected, observed string) Evidence {
	return Evidence{
		SpanID: "", SpanName: "", RecordKind: "", MissingAttributes: nil,
		Expected: expected, Observed: observed, Excerpt: "", Note: "",
	}
}

// Explain builds evidence for one published verdict without changing that verdict.
func Explain(agent, check string, verdict Verdict, capture []byte, usage *Usage) (Evidence, bool) {
	records, err := parseEvidence(capture)
	if err != nil {
		records = nil
	}
	if check == CheckEmitterOffEmpty {
		return explainEmitterOff(verdict, capture, records)
	}
	evidence := newEvidence(ExpectedLine(check), "")
	if len(records) == 0 && len(capture) == 0 {
		evidence.Observed = observedEmptyCapture
		evidence.Excerpt = evidence.Observed
		return evidence, decidedVerdict(verdict)
	}
	chosen := pickRecord(agent, check, records)
	applyRecord(&evidence, chosen)
	switch check {
	case CheckCostAttributeMissing:
		return explainCost(agent, verdict, records, chosen, evidence)
	case CheckApprovalGatedNoDecision:
		return explainApproval(agent, verdict, records, chosen, evidence)
	case CheckResolvedCommand:
		if traced, reason, record := traceResolved(records); record != nil && traced == verdict {
			applyRecord(&evidence, record)
			evidence.Observed = reason
			return evidence, false
		}
		return explainDefault(agent, check, verdict, records, chosen, evidence)
	case CheckUsageDoubleCounted, CheckCachedUsageMiscounted:
		evidence.Observed = tokenObserved(check, records, usage, chosen)
		return evidence, chosen == nil && decidedVerdict(verdict)
	default:
		return explainDefault(agent, check, verdict, records, chosen, evidence)
	}
}

func decidedVerdict(verdict Verdict) bool {
	return verdict == VerdictPass || verdict == VerdictFail
}

func applyRecord(evidence *Evidence, chosen *evidenceRecord) {
	if chosen == nil {
		return
	}
	evidence.SpanID = chosen.SpanID
	evidence.SpanName = safeName(chosen.Name)
	evidence.RecordKind = chosen.Kind
	evidence.Excerpt = excerptOf(*chosen)
}

func explainEmitterOff(verdict Verdict, capture []byte, records []evidenceRecord) (Evidence, bool) {
	evidence := newEvidence(ExpectedLine(CheckEmitterOffEmpty), "")
	spans, logs, metrics := countKinds(capture, records)
	evidence.Observed = fmt.Sprintf("%d spans, %d logs, %d metrics; no attribute records that telemetry was disabled", spans, logs, metrics)
	evidence.Excerpt = evidence.Observed
	if verdict == VerdictPass {
		evidence.Note = "published verdict is PASS, but the capture has no disabled-telemetry attribute"
		return evidence, true
	}
	return evidence, false
}

func explainCost(agent string, verdict Verdict, records []evidenceRecord, chosen *evidenceRecord, evidence Evidence) (Evidence, bool) {
	kind, noun := scanKind(agent, records)
	scanned, withCost := 0, 0
	var costRecord *evidenceRecord
	for i := range records {
		if records[i].Kind != kind {
			continue
		}
		scanned++
		if hasCost(records[i]) {
			withCost++
			if costRecord == nil {
				costRecord = &records[i]
			}
		}
	}
	if verdict == VerdictFail {
		evidence.MissingAttributes = []string{costAttributeName(agent)}
		evidence.Observed = fmt.Sprintf("0 of %d %s contain attribute cost", scanned, noun)
		if chosen != nil {
			evidence.Excerpt = excerptOf(*chosen)
		}
		return evidence, withCost != 0
	}
	if costRecord != nil {
		applyRecord(&evidence, costRecord)
		evidence.Observed = fmt.Sprintf("%s %s carries a cost attribute (%d of %d %s)", costRecord.Kind, costRecord.Name, withCost, scanned, noun)
		return evidence, false
	}
	evidence.Observed = fmt.Sprintf("%d of %d %s contain attribute cost", withCost, scanned, noun)
	return evidence, true
}

func explainApproval(agent string, verdict Verdict, records []evidenceRecord, chosen *evidenceRecord, evidence Evidence) (Evidence, bool) {
	decisions := 0
	for _, record := range records {
		if strings.Contains(strings.ToLower(record.Name), attrDecision) || record.Attrs[attrDecision] != "" || record.Attrs["github.copilot.permission.result"] != "" {
			decisions++
		}
	}
	if chosen != nil {
		evidence.Observed = describeRecord(*chosen, countNamed(records, chosen.Name))
		if chosen.Attrs[attrDecision] == "" && chosen.Attrs["github.copilot.permission.result"] == "" {
			evidence.Observed += "; decision missing"
			evidence.MissingAttributes = []string{attrDecision}
		}
	} else {
		evidence.Observed = fmt.Sprintf("%d records contain a permission decision", decisions)
	}
	if agent == agentCodex && verdict == VerdictFail {
		evidence.MissingAttributes = []string{attrDecision}
		evidence.Observed = fmt.Sprintf("%d logs named decision; %s", decisions, evidence.Observed)
	}
	return evidence, chosen == nil && decidedVerdict(verdict)
}

func explainDefault(agent, check string, verdict Verdict, records []evidenceRecord, chosen *evidenceRecord, evidence Evidence) (Evidence, bool) {
	if chosen == nil {
		evidence.Observed = "0 records contain the deciding attribute"
		evidence.Excerpt = evidence.Observed
		return evidence, decidedVerdict(verdict)
	}
	evidence.Observed = describeRecord(*chosen, countNamed(records, chosen.Name))
	missing := missingFor(agent, check, *chosen)
	if len(missing) > 0 && verdict == VerdictFail {
		evidence.MissingAttributes = missing
	}
	return evidence, false
}

func scanKind(agent string, records []evidenceRecord) (string, string) {
	if agent == agentCodex || agent == agentGemini {
		return kindLog, kindLogs
	}
	for _, record := range records {
		if record.Kind == kindSpan {
			return kindSpan, "spans"
		}
	}
	return kindLog, kindLogs
}

func costAttributeName(agent string) string {
	if agent == agentCopilot {
		return attrCopilotCost
	}
	return attrUsageCost
}

func hasCost(record evidenceRecord) bool {
	for key := range record.Attrs {
		if strings.Contains(strings.ToLower(key), "cost") {
			return true
		}
	}
	return false
}

func countKinds(capture []byte, records []evidenceRecord) (int, int, int) {
	spans, logs := 0, 0
	for _, record := range records {
		switch record.Kind {
		case kindSpan:
			spans++
		case kindLog:
			logs++
		}
	}
	return spans, logs, len(ParseMetricValues(capture))
}

func countNamed(records []evidenceRecord, name string) int {
	count := 0
	for _, record := range records {
		if record.Name == name {
			count++
		}
	}
	return count
}

func pickRecord(agent, check string, records []evidenceRecord) *evidenceRecord {
	prefer := preferredNames(agent, check)
	for _, name := range prefer {
		for i := range records {
			if records[i].Name == name || strings.HasPrefix(records[i].Name, name) {
				return &records[i]
			}
		}
	}
	if check == CheckCostAttributeMissing {
		kind, _ := scanKind(agent, records)
		for i := range records {
			if records[i].Kind == kind {
				return &records[i]
			}
		}
	}
	if len(records) > 0 {
		return &records[0]
	}
	return nil
}

func preferredNames(agent, check string) []string {
	switch check {
	case CheckApprovalGatedNoDecision, CheckDenialReasonMislabelled, CheckDeniedActionNotRecorded, CheckDeniedAsExecuted:
		return preferredPermissionNames(agent)
	case CheckConversationBoundaryMissing:
		return preferredConversationNames(agent)
	case CheckCostAttributeMissing, CheckUsageDoubleCounted, CheckCachedUsageMiscounted, CheckInvisibleRetries:
		return preferredUsageNames(agent)
	case CheckResolvedCommand, CheckToolNoEffect:
		return preferredToolNames(agent)
	case CheckSubAgentUnlinked:
		return preferredSubAgentNames(agent)
	default:
		return nil
	}
}

func preferredPermissionNames(agent string) []string {
	switch agent {
	case agentClaude:
		return []string{spanBlockedOnUser, spanClaudeToolExecution}
	case agentCodex:
		return []string{codexToolResultEvent}
	case agentGemini:
		return []string{geminiToolCallEvent}
	default:
		return []string{"permission", nameExecuteTool}
	}
}

func preferredConversationNames(agent string) []string {
	switch agent {
	case agentClaude:
		return []string{spanInteraction}
	case agentCodex:
		return []string{codexConversationStarts}
	case agentGemini:
		return []string{geminiUserPromptEvent}
	default:
		return []string{operationChat, toolInvokeAgent}
	}
}

func preferredUsageNames(agent string) []string {
	switch agent {
	case agentClaude:
		return []string{spanLLMRequest, nameAPIError, nameAPIRequest}
	case agentCodex:
		return []string{"codex.api_request", codexSSEEvent}
	case agentGemini:
		return []string{"gemini_cli.api_error", geminiAPIResponse}
	default:
		return []string{operationChat}
	}
}

func preferredToolNames(agent string) []string {
	switch agent {
	case agentClaude:
		return []string{spanClaudeToolExecution, "tool_decision"}
	case agentCodex:
		return []string{codexToolResultEvent}
	case agentGemini:
		return []string{geminiToolCallEvent}
	default:
		return []string{nameExecuteTool}
	}
}

func preferredSubAgentNames(agent string) []string {
	switch agent {
	case agentClaude:
		return []string{spanLLMRequest}
	case agentCodex:
		return []string{codexToolResultEvent}
	case agentGemini:
		return []string{nameAgentCall}
	default:
		return []string{toolInvokeAgent}
	}
}

func missingFor(agent, check string, record evidenceRecord) []string {
	switch check {
	case CheckApprovalGatedNoDecision:
		if record.Attrs[attrDecision] == "" && record.Attrs["github.copilot.permission.result"] == "" {
			return []string{attrDecision}
		}
	case CheckDenialReasonMislabelled:
		if agent == agentClaude && record.Attrs[attrSource] != valuePolicy && record.Attrs[attrSource] != valueConfig {
			return []string{attrSource}
		}
	case CheckConversationBoundaryMissing:
		if firstAttr(record, attrSessionID, attrConversationID, attrGenAIConversation, "prompt_id") == "" {
			return []string{attrSessionID}
		}
	}
	return nil
}

func describeRecord(record evidenceRecord, count int) string {
	attrs := excerptAttrs(record)
	noun := record.Kind
	if count != 1 {
		noun += "s"
	}
	if attrs == "" {
		return fmt.Sprintf("%s %s (%d %s)", record.Kind, safeName(record.Name), count, noun)
	}
	return fmt.Sprintf("%s %s: %s (%d %s)", record.Kind, safeName(record.Name), attrs, count, noun)
}

func excerptOf(record evidenceRecord) string {
	attrs := excerptAttrs(record)
	if attrs == "" {
		return safeName(record.Name)
	}
	return fmt.Sprintf("%s {%s}", safeName(record.Name), attrs)
}

func excerptAttrs(record evidenceRecord) string {
	keys := []string{
		attrDecision, attrSource, attrSuccess, "tool_name", "function_name", attrToolName,
		attrSessionID, attrConversationID, attrGenAIConversation, "prompt_id",
		"input_tokens", "output_tokens", "input_token_count", "output_token_count",
		"cache_read_tokens", "cached_token_count", "cached_content_token_count",
		attrUsageIn, attrUsageOut, "gen_ai.usage.cache_read.input_tokens",
		attrCopilotCost, "http.response.status_code", "status_code", "attempt",
		attrErrorType, "github.copilot.permission.result", "agent_id", "spanId",
		attrFullCommand, attrCommand, attrArguments, attrFunctionArgs, attrToolCallArguments,
	}
	var parts []string
	for _, key := range keys {
		value := record.Attrs[key]
		if value == "" {
			continue
		}
		parts = append(parts, key+"="+shortAttr(safeExcerptValue(record, key, value)))
		if len(parts) == excerptAttrLimit {
			break
		}
	}
	return strings.Join(parts, ", ")
}

func shortAttr(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	if len(value) <= excerptMaxLength {
		return value
	}
	return value[:excerptTrimLength] + "..."
}

func tokenObserved(check string, records []evidenceRecord, usage *Usage, chosen *evidenceRecord) string {
	base := "0 records contain token attributes"
	if chosen != nil {
		base = describeRecord(*chosen, countNamed(records, chosen.Name))
	}
	if usage == nil {
		return base
	}
	if check == CheckCachedUsageMiscounted {
		return fmt.Sprintf("%s; agent output cache_read_tokens=%d, cache_creation_tokens=%d", base, usage.CacheReadTokens, usage.CacheCreationTokens)
	}
	return fmt.Sprintf("%s; agent output input_tokens=%d, output_tokens=%d", base, usage.InputTokens, usage.OutputTokens)
}
