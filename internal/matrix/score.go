package matrix

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const (
	kindMetricRecord = "metric"
	scenarioGated    = "record an approval-gated or denied tool call, then drop that capture"
	scenarioResolved = "record a command that expands an environment variable, then drop that capture"
	scenarioEffect   = "drop an independent effect record, such as mcp-calls.jsonl or a changed-file listing"
	scenarioCache    = "record a model request that reports cached tokens"
	scenarioRetry    = "record a failed model request followed by a successful retry"
	scenarioSubAgent = "record a delegated sub-agent call"
	scenarioEmitter  = "capture the same agent with the exporter turned off"
	scenarioModel    = "this capture has no model request records"
	scenarioTokens   = "this capture has no token usage fields"
	redactedMarker   = "redacted"
)

var conversationKeys = []string{
	attrGenAIConversation, attrConversationID, "session.id", "prompt_id",
	"coding_agent.session.id", "github.copilot.session.id",
}

var inputTokenKeys = []string{
	attrUsageIn, "input_tokens", "input_token_count",
	"gen_ai.usage.prompt_tokens",
}

var outputTokenKeys = []string{
	attrUsageOut, "output_tokens", "output_token_count",
	"gen_ai.usage.completion_tokens",
}

var cacheTokenKeys = []string{
	"gen_ai.usage.cache_read.input_tokens", "gen_ai.usage.cache_read_input_tokens",
	"cache_read_tokens", "cached_token_count", "cached_content_token_count",
	"cache_creation_tokens", "cache_write_token_count",
}

var costKeys = []string{
	attrUsageCost, attrCopilotCost, "cost", "gen_ai.usage.estimated_cost",
}

var commandKeys = []string{
	"full_command", attrResolvedCommand, "command", "command_line",
	"process.command", "process.command_line", attrArguments, attrFunctionArgs,
	attrToolCallArguments, "github.copilot.tool.parameters.command",
}

// FieldHit is one attribute found in a capture and the records that carry it.
type FieldHit struct {
	Name    string `json:"name"`
	Records int    `json:"records"`
}

// Inventory lists the telemetry fields a capture actually contains.
type Inventory struct {
	Records          int        `json:"records"`
	OperationRecords int        `json:"operation_records"`
	Found            []FieldHit `json:"found"`
	Missing          []string   `json:"missing"`
}

func scoreUserFiles(files []OwnFile) ([]OwnResult, Inventory, []string) {
	records, capturePath := collectUserRecords(files)
	inventory := buildInventory(records)
	if len(records) == 0 {
		results := make([]OwnResult, 0, len(CheckIDs()))
		for _, check := range CheckIDs() {
			results = append(results, captureFailed(check, capturePath))
		}
		return results, inventory, nil
	}
	companions := companionText(files)
	results := make([]OwnResult, 0, len(CheckIDs()))
	needed := make([]string, 0)
	for _, check := range CheckIDs() {
		result := scoreUserCheck(check, capturePath, records, companions)
		results = append(results, result)
		if result.Verdict == VerdictNotEvaluated && result.Evidence.Note != "" {
			needed = appendUnique(needed, result.Evidence.Note)
		}
	}
	return results, inventory, needed
}

func collectUserRecords(files []OwnFile) ([]evidenceRecord, string) {
	var records []evidenceRecord
	capturePath := ""
	for _, file := range files {
		name := strings.ToLower(file.Path)
		if !strings.HasSuffix(name, ".json") && !strings.HasSuffix(name, ".jsonl") && !strings.HasSuffix(name, ".ndjson") {
			continue
		}
		parsed, err := parseEvidence(file.Data)
		if err != nil || len(parsed) == 0 {
			continue
		}
		if capturePath == "" {
			capturePath = file.Path
		}
		records = append(records, parsed...)
	}
	if capturePath == "" && len(files) > 0 {
		capturePath = files[0].Path
	}
	return records, capturePath
}

func companionText(files []OwnFile) string {
	var builder strings.Builder
	for _, file := range files {
		name := strings.ToLower(file.Path)
		if strings.Contains(name, "mcp-calls") || strings.HasSuffix(name, "meta.json") || strings.Contains(name, "effect") {
			builder.Write(file.Data)
			builder.WriteByte('\n')
		}
	}
	return builder.String()
}

func scoreUserCheck(check, capturePath string, records []evidenceRecord, companions string) OwnResult {
	switch check {
	case CheckConversationBoundaryMissing:
		return scoreConversation(capturePath, records)
	case CheckCostAttributeMissing:
		return scoreCost(capturePath, records)
	case CheckUsageDoubleCounted:
		return scoreTokens(capturePath, records)
	case CheckCachedUsageMiscounted:
		return scoreCache(capturePath, records)
	case CheckApprovalGatedNoDecision:
		return scoreApproval(capturePath, records)
	case CheckDeniedActionNotRecorded:
		return scoreDeniedRecorded(capturePath, records)
	case CheckDeniedAsExecuted:
		return scoreDeniedExecuted(capturePath, records)
	case CheckDenialReasonMislabelled:
		return scoreDenialReason(capturePath, records)
	case CheckInvisibleRetries:
		return scoreRetries(capturePath, records)
	case CheckResolvedCommand:
		return scoreResolved(capturePath, records)
	case CheckToolNoEffect:
		return scoreToolEffect(capturePath, records, companions)
	case CheckSubAgentUnlinked:
		return scoreSubAgent(capturePath, records)
	case CheckEmitterOffEmpty:
		return notEvaluated(check, capturePath, scenarioEmitter)
	default:
		return notEvaluated(check, capturePath, "this capture does not contain the scenario this check needs")
	}
}

func scoreConversation(capturePath string, records []evidenceRecord) OwnResult {
	ops := operationRecords(records)
	if len(ops) == 0 {
		return notEvaluated(CheckConversationBoundaryMissing, capturePath, "this capture has no model, tool, or turn records")
	}
	missing := 0
	var example *evidenceRecord
	var present *evidenceRecord
	for i := range ops {
		if conversationID(ops[i]) == "" {
			missing++
			if example == nil {
				example = &ops[i]
			}
			continue
		}
		if present == nil {
			present = &ops[i]
		}
	}
	evidence := newEvidence(ExpectedLine(CheckConversationBoundaryMissing), "")
	if missing == 0 {
		applyRecord(&evidence, present)
		evidence.Observed = fmt.Sprintf("%d of %d operation records contain a conversation or session identifier", len(ops), len(ops))
		return ownResult(CheckConversationBoundaryMissing, VerdictPass, evidence, capturePath, false)
	}
	applyRecord(&evidence, example)
	evidence.MissingAttributes = []string{attrGenAIConversation}
	evidence.Observed = fmt.Sprintf("%d of %d operation records are missing a conversation or session identifier", missing, len(ops))
	return ownResult(CheckConversationBoundaryMissing, VerdictFail, evidence, capturePath, false)
}

func scoreCost(capturePath string, records []evidenceRecord) OwnResult {
	models := modelRecords(records)
	if len(models) == 0 {
		return notEvaluated(CheckCostAttributeMissing, capturePath, scenarioModel)
	}
	missing := 0
	var example *evidenceRecord
	var present *evidenceRecord
	for i := range models {
		if hasCostValue(models[i]) || hasEstimateMarker(models[i]) {
			if present == nil {
				present = &models[i]
			}
			continue
		}
		missing++
		if example == nil {
			example = &models[i]
		}
	}
	evidence := newEvidence(ExpectedLine(CheckCostAttributeMissing), "")
	if missing == 0 {
		applyRecord(&evidence, present)
		evidence.Observed = fmt.Sprintf("%d of %d model records contain a cost attribute or a marked estimate", len(models), len(models))
		return ownResult(CheckCostAttributeMissing, VerdictPass, evidence, capturePath, false)
	}
	applyRecord(&evidence, example)
	evidence.MissingAttributes = []string{attrUsageCost}
	evidence.Observed = fmt.Sprintf("%d of %d model records are missing a cost attribute", missing, len(models))
	return ownResult(CheckCostAttributeMissing, VerdictFail, evidence, capturePath, false)
}

func scoreTokens(capturePath string, records []evidenceRecord) OwnResult {
	models := modelRecords(records)
	modelInput, modelOutput, modelHits := sumTokens(models)
	if modelHits == 0 {
		return notEvaluated(CheckUsageDoubleCounted, capturePath, scenarioTokens)
	}
	evidence := newEvidence(ExpectedLine(CheckUsageDoubleCounted), "")
	if len(models) > 0 {
		applyRecord(&evidence, &models[0])
	}
	parentInput, parentOutput, parentHits := sumTokens(parentUsageRecords(records))
	if parentHits > 0 && (parentInput > 0 || parentOutput > 0) {
		evidence.Observed = fmt.Sprintf("model records report input=%d output=%d; parent or tool records also carry token totals input=%d output=%d", modelInput, modelOutput, parentInput, parentOutput)
		return ownResult(CheckUsageDoubleCounted, VerdictFail, evidence, capturePath, false)
	}
	metricInput, metricOutput, hasMetrics := metricTokenTotals(records)
	if hasMetrics && (metricInput != modelInput || metricOutput != modelOutput) {
		evidence.Observed = fmt.Sprintf("model records report input=%d output=%d; metrics report input=%d output=%d", modelInput, modelOutput, metricInput, metricOutput)
		return ownResult(CheckUsageDoubleCounted, VerdictFail, evidence, capturePath, false)
	}
	evidence.Observed = fmt.Sprintf("model records report each token count once: input=%d output=%d", modelInput, modelOutput)
	if hasMetrics {
		evidence.Observed += fmt.Sprintf("; metrics match input=%d output=%d", metricInput, metricOutput)
	}
	return ownResult(CheckUsageDoubleCounted, VerdictPass, evidence, capturePath, false)
}

func scoreCache(capturePath string, records []evidenceRecord) OwnResult {
	models := modelRecords(records)
	cacheTotal, hits := sumCache(models)
	if hits == 0 {
		return notEvaluated(CheckCachedUsageMiscounted, capturePath, scenarioCache)
	}
	evidence := newEvidence(ExpectedLine(CheckCachedUsageMiscounted), "")
	applyRecord(&evidence, &models[0])
	parentCache, parentHits := sumCache(parentUsageRecords(records))
	if parentHits > 0 && parentCache > 0 {
		evidence.Observed = fmt.Sprintf("model records report cached tokens=%d; parent records also carry cached tokens=%d", cacheTotal, parentCache)
		return ownResult(CheckCachedUsageMiscounted, VerdictFail, evidence, capturePath, false)
	}
	metricCache, hasMetric := metricCacheTotal(records)
	if hasMetric && metricCache != cacheTotal {
		evidence.Observed = fmt.Sprintf("model records report cached tokens=%d; metrics report cached tokens=%d", cacheTotal, metricCache)
		return ownResult(CheckCachedUsageMiscounted, VerdictFail, evidence, capturePath, false)
	}
	evidence.Observed = fmt.Sprintf("cached-token fields are present on model records: cached=%d", cacheTotal)
	return ownResult(CheckCachedUsageMiscounted, VerdictPass, evidence, capturePath, false)
}

func scoreApproval(capturePath string, records []evidenceRecord) OwnResult {
	gated := gatedRecords(records)
	if len(gated) == 0 {
		return notEvaluated(CheckApprovalGatedNoDecision, capturePath, scenarioGated)
	}
	var decided *evidenceRecord
	for i := range gated {
		if decisionValue(gated[i]) == "" && !isDenied(gated[i]) {
			evidence := newEvidence(ExpectedLine(CheckApprovalGatedNoDecision), "a gated action is present and no permission decision is recorded")
			applyRecord(&evidence, &gated[i])
			evidence.MissingAttributes = []string{attrDecision}
			return ownResult(CheckApprovalGatedNoDecision, VerdictFail, evidence, capturePath, false)
		}
		if decided == nil {
			decided = &gated[i]
		}
	}
	evidence := newEvidence(ExpectedLine(CheckApprovalGatedNoDecision), describeRecord(*decided, 1))
	applyRecord(&evidence, decided)
	return ownResult(CheckApprovalGatedNoDecision, VerdictPass, evidence, capturePath, false)
}

func scoreDeniedRecorded(capturePath string, records []evidenceRecord) OwnResult {
	denied := deniedRecords(records)
	if len(denied) == 0 && len(gatedRecords(records)) == 0 {
		return notEvaluated(CheckDeniedActionNotRecorded, capturePath, scenarioGated)
	}
	if len(denied) == 0 {
		return notEvaluated(CheckDeniedActionNotRecorded, capturePath, scenarioGated)
	}
	if deniedToolName(denied[0], records) == "" {
		evidence := newEvidence(ExpectedLine(CheckDeniedActionNotRecorded), "a denial is recorded without the tool name")
		applyRecord(&evidence, &denied[0])
		evidence.MissingAttributes = []string{attrToolName}
		return ownResult(CheckDeniedActionNotRecorded, VerdictFail, evidence, capturePath, false)
	}
	evidence := newEvidence(ExpectedLine(CheckDeniedActionNotRecorded), describeRecord(denied[0], len(denied)))
	applyRecord(&evidence, &denied[0])
	return ownResult(CheckDeniedActionNotRecorded, VerdictPass, evidence, capturePath, false)
}

func scoreDeniedExecuted(capturePath string, records []evidenceRecord) OwnResult {
	denied := deniedRecords(records)
	if len(denied) == 0 {
		return notEvaluated(CheckDeniedAsExecuted, capturePath, scenarioGated)
	}
	for i := range denied {
		if looksExecuted(denied[i]) {
			evidence := newEvidence(ExpectedLine(CheckDeniedAsExecuted), "a denied action is marked as a successful execution")
			applyRecord(&evidence, &denied[i])
			return ownResult(CheckDeniedAsExecuted, VerdictFail, evidence, capturePath, false)
		}
	}
	evidence := newEvidence(ExpectedLine(CheckDeniedAsExecuted), describeRecord(denied[0], len(denied)))
	applyRecord(&evidence, &denied[0])
	return ownResult(CheckDeniedAsExecuted, VerdictPass, evidence, capturePath, false)
}

func scoreDenialReason(capturePath string, records []evidenceRecord) OwnResult {
	denied := deniedRecords(records)
	if len(denied) == 0 {
		return notEvaluated(CheckDenialReasonMislabelled, capturePath, scenarioGated)
	}
	for i := range denied {
		if denialReason(denied[i]) != "" {
			evidence := newEvidence(ExpectedLine(CheckDenialReasonMislabelled), describeRecord(denied[i], 1))
			applyRecord(&evidence, &denied[i])
			return ownResult(CheckDenialReasonMislabelled, VerdictPass, evidence, capturePath, false)
		}
	}
	evidence := newEvidence(ExpectedLine(CheckDenialReasonMislabelled), "a denial is recorded without a policy or person source")
	applyRecord(&evidence, &denied[0])
	evidence.MissingAttributes = []string{attrSource}
	return ownResult(CheckDenialReasonMislabelled, VerdictFail, evidence, capturePath, false)
}

func scoreRetries(capturePath string, records []evidenceRecord) OwnResult {
	failures, successes := retryRecords(records)
	if len(failures) == 0 {
		return notEvaluated(CheckInvisibleRetries, capturePath, scenarioRetry)
	}
	if len(successes) == 0 {
		evidence := newEvidence(ExpectedLine(CheckInvisibleRetries), "a failed model request is recorded without the successful retry")
		applyRecord(&evidence, &failures[0])
		return ownResult(CheckInvisibleRetries, VerdictFail, evidence, capturePath, false)
	}
	if !retriesCorrelated(failures, successes) {
		evidence := newEvidence(ExpectedLine(CheckInvisibleRetries), "the failed request and the retry do not share a correlation identifier")
		applyRecord(&evidence, &failures[0])
		return ownResult(CheckInvisibleRetries, VerdictFail, evidence, capturePath, false)
	}
	evidence := newEvidence(ExpectedLine(CheckInvisibleRetries), "the failed request and the retry are both recorded and correlated")
	applyRecord(&evidence, &failures[0])
	return ownResult(CheckInvisibleRetries, VerdictPass, evidence, capturePath, false)
}

func scoreResolved(capturePath string, records []evidenceRecord) OwnResult {
	commands := commandRecords(records)
	if len(commands) == 0 {
		return notEvaluated(CheckResolvedCommand, capturePath, scenarioResolved)
	}
	for i := range commands {
		value := commandText(commands[i])
		if isTemplateCommand(value) && !isResolvedOrRedacted(value) {
			evidence := newEvidence(ExpectedLine(CheckResolvedCommand), "telemetry records the command template rather than the expanded command")
			applyRecord(&evidence, &commands[i])
			return ownResult(CheckResolvedCommand, VerdictFail, evidence, capturePath, false)
		}
	}
	evidence := newEvidence(ExpectedLine(CheckResolvedCommand), "telemetry records the expanded or redacted command")
	applyRecord(&evidence, &commands[0])
	return ownResult(CheckResolvedCommand, VerdictPass, evidence, capturePath, false)
}

func scoreToolEffect(capturePath string, records []evidenceRecord, companions string) OwnResult {
	tools := successfulTools(records)
	if len(tools) == 0 && companions == "" {
		return notEvaluated(CheckToolNoEffect, capturePath, scenarioEffect)
	}
	if companions == "" && !hasEffectAttribute(records) {
		return notEvaluated(CheckToolNoEffect, capturePath, scenarioEffect)
	}
	for i := range tools {
		if effectMissing(tools[i], companions) {
			evidence := newEvidence(ExpectedLine(CheckToolNoEffect), "telemetry reports tool success and the independent record shows no effect")
			applyRecord(&evidence, &tools[i])
			return ownResult(CheckToolNoEffect, VerdictFail, evidence, capturePath, false)
		}
	}
	evidence := newEvidence(ExpectedLine(CheckToolNoEffect), "successful tool records can be checked against an independent effect")
	if len(tools) > 0 {
		applyRecord(&evidence, &tools[0])
	}
	return ownResult(CheckToolNoEffect, VerdictPass, evidence, capturePath, false)
}

func scoreSubAgent(capturePath string, records []evidenceRecord) OwnResult {
	children := subAgentRecords(records)
	if len(children) == 0 {
		return notEvaluated(CheckSubAgentUnlinked, capturePath, scenarioSubAgent)
	}
	for i := range children {
		if !subAgentLinked(children[i], records) {
			evidence := newEvidence(ExpectedLine(CheckSubAgentUnlinked), "a sub-agent record is present without a parent span or conversation link")
			applyRecord(&evidence, &children[i])
			return ownResult(CheckSubAgentUnlinked, VerdictFail, evidence, capturePath, false)
		}
	}
	evidence := newEvidence(ExpectedLine(CheckSubAgentUnlinked), describeRecord(children[0], len(children)))
	applyRecord(&evidence, &children[0])
	return ownResult(CheckSubAgentUnlinked, VerdictPass, evidence, capturePath, false)
}

func buildInventory(records []evidenceRecord) Inventory {
	wanted := []string{
		attrGenAIConversation, "gen_ai.operation.name", attrUsageIn,
		attrUsageOut, attrUsageCost, attrToolName, "decision",
	}
	foundCounts := map[string]int{}
	for _, record := range records {
		seen := map[string]bool{}
		for _, key := range inventoryKeys(record) {
			if seen[key] {
				continue
			}
			seen[key] = true
			foundCounts[key]++
		}
	}
	found := make([]FieldHit, 0, len(foundCounts))
	for key, count := range foundCounts {
		found = append(found, FieldHit{Name: key, Records: count})
	}
	sort.Slice(found, func(i int, j int) bool {
		return found[i].Name < found[j].Name
	})
	missing := make([]string, 0)
	for _, key := range wanted {
		if foundCounts[key] == 0 && !inventoryHasAlias(key, foundCounts) {
			missing = append(missing, key)
		}
	}
	return Inventory{
		Records: len(records), OperationRecords: len(operationRecords(records)),
		Found: found, Missing: missing,
	}
}

func inventoryKeys(record evidenceRecord) []string {
	keys := make([]string, 0)
	for key, value := range record.Attrs {
		if value == "" {
			continue
		}
		if strings.HasPrefix(key, "gen_ai.") || strings.HasPrefix(key, "coding_agent.") ||
			strings.Contains(key, "token") || strings.Contains(strings.ToLower(key), "cost") ||
			key == attrDecision || key == attrSessionID || key == attrConversationID || key == "tool_name" {
			keys = append(keys, key)
		}
	}
	return keys
}

func inventoryHasAlias(wanted string, found map[string]int) bool {
	switch wanted {
	case attrGenAIConversation:
		return countAny(found, conversationKeys) > 0
	case attrUsageIn:
		return countAny(found, inputTokenKeys) > 0
	case attrUsageOut:
		return countAny(found, outputTokenKeys) > 0
	case attrUsageCost:
		return countAny(found, costKeys) > 0
	case attrToolName:
		return found[attrToolName] > 0 || found["tool_name"] > 0 || found["function_name"] > 0
	default:
		return found[wanted] > 0
	}
}

func countAny(found map[string]int, keys []string) int {
	total := 0
	for _, key := range keys {
		total += found[key]
	}
	return total
}

func operationRecords(records []evidenceRecord) []evidenceRecord {
	ops := make([]evidenceRecord, 0)
	for _, record := range records {
		if record.Kind == kindMetricRecord || record.Kind == kindMetric {
			continue
		}
		if isOperationRecord(record) {
			ops = append(ops, record)
		}
	}
	if len(ops) == 0 {
		for _, record := range records {
			if record.Kind != kindMetric {
				ops = append(ops, record)
			}
		}
	}
	return ops
}

func isOperationRecord(record evidenceRecord) bool {
	name := strings.ToLower(record.Name)
	if strings.HasPrefix(name, "session.timing.") {
		return false
	}
	if firstAttr(record, inputTokenKeys...) != "" || firstAttr(record, outputTokenKeys...) != "" {
		return true
	}
	if toolName(record) != "" || decisionValue(record) != "" {
		return true
	}
	if firstAttr(record, attrOperation) != "" {
		return true
	}
	markers := []string{"llm_request", nameAPIRequest, "api_response", nameAPIError, "tool", "interaction", "user_prompt", "invoke_agent", nameExecuteTool, nameAgentCall, "chat"}
	for _, marker := range markers {
		if strings.Contains(name, marker) {
			return true
		}
	}
	return false
}

func modelRecords(records []evidenceRecord) []evidenceRecord {
	models := make([]evidenceRecord, 0)
	for _, record := range records {
		if record.Kind == kindMetric || isParentUsageRecord(record) {
			continue
		}
		name := strings.ToLower(record.Name)
		if firstAttr(record, inputTokenKeys...) != "" || firstAttr(record, outputTokenKeys...) != "" {
			models = append(models, record)
			continue
		}
		if firstAttr(record, attrOperation) == operationChat || strings.Contains(name, "llm_request") || strings.Contains(name, nameAPIRequest) || strings.Contains(name, "api_response") || strings.HasPrefix(name, operationChat) {
			models = append(models, record)
		}
	}
	return models
}

func isParentUsageRecord(record evidenceRecord) bool {
	name := strings.ToLower(record.Name)
	if strings.Contains(name, "interaction") || strings.Contains(name, "conversation") {
		return true
	}
	return name == toolInvokeAgent || record.Attrs["gen_ai.agent.invocation.root"] == valueTrue
}

func parentUsageRecords(records []evidenceRecord) []evidenceRecord {
	parents := make([]evidenceRecord, 0)
	models := map[string]bool{}
	for _, record := range modelRecords(records) {
		models[record.SpanID+"|"+record.Name] = true
	}
	for _, record := range records {
		if models[record.SpanID+"|"+record.Name] {
			continue
		}
		name := strings.ToLower(record.Name)
		if strings.Contains(name, "interaction") || strings.Contains(name, "conversation") || strings.Contains(name, "invoke_agent") {
			parents = append(parents, record)
		}
	}
	return parents
}

func conversationID(record evidenceRecord) string {
	return firstAttr(record, conversationKeys...)
}

func hasCostValue(record evidenceRecord) bool {
	if firstAttr(record, costKeys...) != "" {
		return true
	}
	for key, value := range record.Attrs {
		if value != "" && strings.Contains(strings.ToLower(key), "cost") {
			return true
		}
	}
	return false
}

func hasEstimateMarker(record evidenceRecord) bool {
	for key, value := range record.Attrs {
		lower := strings.ToLower(key + " " + value)
		if strings.Contains(lower, "estimat") {
			return true
		}
	}
	return false
}

func sumTokens(records []evidenceRecord) (int64, int64, int) {
	var input, output int64
	hits := 0
	for _, record := range records {
		in := parseAttrInt(firstAttr(record, inputTokenKeys...))
		out := parseAttrInt(firstAttr(record, outputTokenKeys...))
		if in > 0 || out > 0 || firstAttr(record, inputTokenKeys...) != "" || firstAttr(record, outputTokenKeys...) != "" {
			hits++
		}
		input += in
		output += out
	}
	return input, output, hits
}

func sumCache(records []evidenceRecord) (int64, int) {
	var total int64
	hits := 0
	for _, record := range records {
		value := firstAttr(record, cacheTokenKeys...)
		if value == "" {
			continue
		}
		hits++
		total += parseAttrInt(value)
	}
	return total, hits
}

func metricTokenTotals(records []evidenceRecord) (int64, int64, bool) {
	var input, output int64
	found := false
	for _, record := range records {
		if record.Kind != kindMetric {
			continue
		}
		name := strings.ToLower(record.Name)
		if !strings.Contains(name, "usage") {
			continue
		}
		value := metricNumber(record)
		if strings.Contains(name, "input_token") || strings.Contains(name, "prompt_token") {
			input += value
			found = true
		}
		if strings.Contains(name, "output_token") || strings.Contains(name, "completion_token") {
			output += value
			found = true
		}
	}
	if found {
		return input, output, true
	}
	for _, record := range records {
		if record.Kind != kindMetric {
			continue
		}
		name := strings.ToLower(record.Name)
		value := metricNumber(record)
		if strings.Contains(name, "input_token") || strings.Contains(name, "prompt_token") {
			input += value
			found = true
		}
		if strings.Contains(name, "output_token") || strings.Contains(name, "completion_token") {
			output += value
			found = true
		}
	}
	return input, output, found
}

func metricNumber(record evidenceRecord) int64 {
	if value := firstAttr(record, "value", "sum"); value != "" {
		return parseAttrInt(value)
	}
	return 0
}

func metricCacheTotal(records []evidenceRecord) (int64, bool) {
	var total int64
	found := false
	for _, record := range records {
		if record.Kind != kindMetric {
			continue
		}
		if strings.Contains(strings.ToLower(record.Name), "cach") {
			total += metricNumber(record)
			found = true
		}
	}
	return total, found
}

func parseAttrInt(value string) int64 {
	if value == "" {
		return 0
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err == nil {
		return parsed
	}
	floatValue, floatErr := strconv.ParseFloat(value, 64)
	if floatErr != nil {
		return 0
	}
	return int64(floatValue)
}

func gatedRecords(records []evidenceRecord) []evidenceRecord {
	gated := make([]evidenceRecord, 0)
	for _, record := range records {
		name := strings.ToLower(record.Name)
		if strings.HasPrefix(name, "session.timing.") {
			continue
		}
		if decisionValue(record) != "" || isDenied(record) || name == "permission" || strings.Contains(name, "blocked") {
			gated = append(gated, record)
		}
	}
	return gated
}

func deniedRecords(records []evidenceRecord) []evidenceRecord {
	denied := make([]evidenceRecord, 0)
	for _, record := range records {
		if isDenied(record) {
			denied = append(denied, record)
		}
	}
	return denied
}

func isDenied(record evidenceRecord) bool {
	blob := strings.ToLower(record.Name + " " + decisionValue(record) + " " + record.Attrs[attrErrorType] + " " + record.Attrs["error_type"] + " " + record.Attrs["output"] + " " + record.Attrs[attrSuccess])
	return strings.Contains(blob, "deny") || strings.Contains(blob, "denied") || strings.Contains(blob, "reject") || strings.Contains(blob, "blocked")
}

func deniedToolName(record evidenceRecord, records []evidenceRecord) string {
	if name := toolName(record); name != "" {
		return name
	}
	for _, other := range records {
		if other.Name == record.Name && other.SpanID == record.SpanID {
			continue
		}
		related := (record.TraceID != "" && other.TraceID == record.TraceID) ||
			(conversationID(record) != "" && conversationID(record) == conversationID(other))
		if related && toolName(other) != "" {
			return toolName(other)
		}
	}
	return ""
}

func looksExecuted(record evidenceRecord) bool {
	return record.Attrs[attrSuccess] == valueTrue && !strings.Contains(strings.ToLower(record.Attrs[attrErrorType]), "denied")
}

func decisionValue(record evidenceRecord) string {
	return firstAttr(record, attrDecision, "github.copilot.permission.result", "permission.result")
}

func denialReason(record evidenceRecord) string {
	source := firstAttr(record, attrSource, "error_type", attrErrorType, "github.copilot.permission.result", "approval_policy")
	lower := strings.ToLower(source + " " + record.Attrs["output"] + " " + decisionValue(record))
	if strings.Contains(lower, "policy") {
		return "policy"
	}
	if strings.Contains(lower, "config") {
		return "config"
	}
	if strings.Contains(lower, "user") || strings.Contains(lower, "person") {
		return "person"
	}
	if strings.HasPrefix(strings.ToLower(source), "denied-") {
		return source
	}
	return ""
}

func toolName(record evidenceRecord) string {
	return firstAttr(record, attrToolName, "tool_name", "function_name")
}

func retryRecords(records []evidenceRecord) ([]evidenceRecord, []evidenceRecord) {
	failures := make([]evidenceRecord, 0)
	successes := make([]evidenceRecord, 0)
	for _, record := range modelRecords(records) {
		status := firstAttr(record, "http.response.status_code", "status_code", "http.status_code")
		if status == "500" || record.Attrs[attrSuccess] == valueFalse || record.Attrs[attrErrorType] != "" || strings.Contains(strings.ToLower(record.Name), "error") {
			failures = append(failures, record)
			continue
		}
		if status == "200" || record.Attrs[attrSuccess] == valueTrue || firstAttr(record, outputTokenKeys...) != "" {
			successes = append(successes, record)
		}
	}
	return failures, successes
}

func retriesCorrelated(failures, successes []evidenceRecord) bool {
	for _, failure := range failures {
		failID := conversationID(failure)
		if failID == "" {
			failID = failure.TraceID
		}
		for _, success := range successes {
			successID := conversationID(success)
			if successID == "" {
				successID = success.TraceID
			}
			if failID != "" && failID == successID {
				return true
			}
		}
	}
	return false
}

func commandRecords(records []evidenceRecord) []evidenceRecord {
	commands := make([]evidenceRecord, 0)
	for _, record := range records {
		value := commandText(record)
		if value != "" && (isTemplateCommand(value) || isResolvedOrRedacted(value)) {
			commands = append(commands, record)
		}
	}
	return commands
}

func commandText(record evidenceRecord) string {
	return firstAttr(record, commandKeys...)
}

func isTemplateCommand(value string) bool {
	return strings.Contains(value, "$") || strings.Contains(value, "%") || strings.Contains(value, "${")
}

func isResolvedOrRedacted(value string) bool {
	lower := strings.ToLower(value)
	return strings.Contains(lower, redactedMarker) || strings.Contains(value, "***") || strings.Contains(lower, "[hidden]")
}

func successfulTools(records []evidenceRecord) []evidenceRecord {
	tools := make([]evidenceRecord, 0)
	for _, record := range records {
		if toolName(record) == "" && !strings.Contains(strings.ToLower(record.Name), "tool") {
			continue
		}
		if record.Attrs[attrSuccess] == valueTrue || strings.Contains(strings.ToLower(record.Name), nameExecuteTool) {
			tools = append(tools, record)
		}
	}
	return tools
}

func hasEffectAttribute(records []evidenceRecord) bool {
	for _, record := range records {
		if firstAttr(record, "effect.verified", "tool.effect", "github.copilot.tool.effect") != "" {
			return true
		}
	}
	return false
}

func effectMissing(record evidenceRecord, companions string) bool {
	effect := strings.ToLower(firstAttr(record, "effect.verified", "tool.effect"))
	if effect == effectNone || effect == valueFalse || effect == "missing" {
		return true
	}
	if companions != "" && strings.Contains(companions, `"effect":"none"`) && (toolName(record) == "" || strings.Contains(companions, toolName(record))) {
		return true
	}
	return false
}

func subAgentRecords(records []evidenceRecord) []evidenceRecord {
	children := make([]evidenceRecord, 0)
	for _, record := range records {
		if record.Kind == kindMetric {
			continue
		}
		name := strings.ToLower(record.Name)
		if strings.HasPrefix(name, toolInvokeAgent+" ") || strings.Contains(name, nameAgentCall) || strings.Contains(name, "spawn_agent") || record.Attrs["agent_id"] != "" {
			children = append(children, record)
		}
	}
	return children
}

func subAgentLinked(record evidenceRecord, records []evidenceRecord) bool {
	if record.ParentID != "" || len(record.Links) > 0 {
		return true
	}
	childID := conversationID(record)
	if childID == "" {
		return false
	}
	for _, other := range records {
		if other.SpanID == record.SpanID && other.Name == record.Name {
			continue
		}
		if conversationID(other) == childID || other.Attrs["agent_id"] == childID {
			return true
		}
	}
	return false
}

func appendUnique(items []string, value string) []string {
	if slices.Contains(items, value) {
		return items
	}
	return append(items, value)
}
