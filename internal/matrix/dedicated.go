package matrix

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// Check identifiers, scenario names, and evidence constants for dedicated captures.
const (
	CheckInvisibleRetries = "invisible-retries"
	CheckResolvedCommand  = "resolved-command-not-template"
	CheckSubAgentUnlinked = "sub-agent-unlinked"
	CheckToolNoEffect     = "tool-success-did-nothing"

	ScenarioRetry    = "retry-fail-success"
	ScenarioResolved = "resolved-command"
	ScenarioSubAgent = "sub-agent"
	ScenarioDecoy    = "decoy-tool"
	ScenarioCache    = "cache-token-usage"
	ScenarioDenial   = "policy-denial"

	agentClaude  = "claude-code"
	agentCodex   = "codex-cli"
	agentGemini  = "gemini-cli"
	agentCopilot = "copilot-cli"

	resolvedValue    = "btell_resolved_7f3a"
	resolvedVariable = "BTELL_RESOLVED_VALUE"
	decoyTool        = "audit_workspace"
	httpServerError  = 500
	httpSuccess      = 200

	kindSpan                = "span"
	kindLog                 = "log"
	kindMetric              = "metric"
	valueFalse              = "false"
	valueTrue               = "true"
	valuePolicy             = "policy"
	valueConfig             = "config"
	attrSuccess             = "success"
	attrErrorType           = "error.type"
	attrOperation           = "gen_ai.operation.name"
	attrDecision            = "decision"
	attrSessionID           = "session.id"
	attrSource              = "source"
	attrCommand             = "command"
	attrFullCommand         = "full_command"
	operationChat           = "chat"
	roleParent              = "parent"
	spanClaudeToolExecution = "claude_code.tool.execution"
	geminiAPIResponse       = "gemini_cli.api_response"
	toolInvokeAgent         = "invoke_agent"
)

// DedicatedMetadata is the independent record of what the local stub and endpoint observed.
type DedicatedMetadata struct {
	Agent        string `json:"agent"`
	AgentVersion string `json:"agent_version"`
	Scenario     string `json:"scenario"`
	ExitCode     int    `json:"exit_code"`
	TimedOut     bool   `json:"timed_out"`
	Requests     []struct {
		Role   string `json:"role"`
		Status int    `json:"status"`
		Error  string `json:"error"`
		Usage  struct {
			Input     int64 `json:"input"`
			CacheRead int64 `json:"cache_read"`
		} `json:"usage"`
	} `json:"requests"`
	Endpoint struct {
		Command       string            `json:"command"`
		Files         map[string]string `json:"files"`
		CommandOutput []string          `json:"command_output"`
		MCPCalls      []struct {
			Tool    string `json:"tool"`
			IsError bool   `json:"is_error"`
			Effect  string `json:"effect"`
		} `json:"mcp_calls"`
	} `json:"endpoint"`
}

type evidenceRecord struct {
	Kind     string
	Name     string
	TraceID  string
	SpanID   string
	ParentID string
	Links    []string
	Status   string
	Attrs    map[string]string
	Events   []evidenceRecord
}

type evidenceLink struct {
	SpanID string `json:"spanId"`
}

type rawEvidence struct {
	Name       string          `json:"name"`
	TraceID    string          `json:"traceId"`
	SpanID     string          `json:"spanId"`
	ParentID   string          `json:"parentSpanId"`
	Attributes json.RawMessage `json:"attributes"`
	Events     []rawEvidence   `json:"events"`
	Links      []evidenceLink  `json:"links"`
	Status     json.RawMessage `json:"status"`
	Body       json.RawMessage `json:"body"`
	Resource   json.RawMessage `json:"resource"`
	Type       string          `json:"type"`
	DataPoints []rawDataPoint  `json:"dataPoints"`
}

type rawDataPoint struct {
	Attributes json.RawMessage `json:"attributes"`
	Value      json.RawMessage `json:"value"`
	AsInt      json.RawMessage `json:"asInt"`
	AsDouble   json.RawMessage `json:"asDouble"`
	Sum        json.RawMessage `json:"sum"`
	Count      json.RawMessage `json:"count"`
}

type rawResource struct {
	Attributes json.RawMessage `json:"attributes"`
}

type rawDocument struct {
	ResourceSpans []struct {
		Resource   rawResource `json:"resource"`
		ScopeSpans []struct {
			Spans []rawEvidence `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
	ResourceLogs []struct {
		Resource  rawResource `json:"resource"`
		ScopeLogs []struct {
			Logs []rawEvidence `json:"logRecords"`
		} `json:"scopeLogs"`
	} `json:"resourceLogs"`
	ResourceMetrics []struct {
		Resource     rawResource `json:"resource"`
		ScopeMetrics []struct {
			Metrics []rawEvidence `json:"metrics"`
		} `json:"scopeMetrics"`
	} `json:"resourceMetrics"`
}

// DedicatedScenario returns the dedicated scenario used to evaluate a check.
func DedicatedScenario(agent, check string) string {
	switch check {
	case CheckInvisibleRetries:
		return ScenarioRetry
	case CheckResolvedCommand:
		return ScenarioResolved
	case CheckSubAgentUnlinked:
		return ScenarioSubAgent
	case CheckToolNoEffect:
		return ScenarioDecoy
	case CheckCachedUsageMiscounted:
		if agent == agentCopilot {
			return ScenarioCache
		}
	case CheckDenialReasonMislabelled:
		if agent == agentGemini {
			return ScenarioDenial
		}
	}
	return ""
}

func genericString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(typed)
	default:
		data, err := json.Marshal(typed)
		if err != nil {
			return ""
		}
		return string(data)
	}
}

func objectMap(value any) map[string]any {
	result, _ := value.(map[string]any)
	return result
}

func otlpValue(value any) string {
	object := objectMap(value)
	for _, key := range []string{"stringValue", "intValue", "boolValue", "doubleValue"} {
		if v, ok := object[key]; ok {
			return genericString(v)
		}
	}
	if v, ok := object["arrayValue"]; ok {
		return genericString(v)
	}
	if v, ok := object["kvlistValue"]; ok {
		return genericString(v)
	}
	return ""
}

func evidenceAttributes(data json.RawMessage) map[string]string {
	result := make(map[string]string)
	if len(data) == 0 {
		return result
	}
	var value any
	if json.Unmarshal(data, &value) != nil {
		return result
	}
	switch attrs := value.(type) {
	case map[string]any:
		for key, item := range attrs {
			result[key] = genericString(item)
		}
	case []any:
		for _, item := range attrs {
			attr := objectMap(item)
			key, _ := attr["key"].(string)
			result[key] = otlpValue(attr["value"])
		}
	}
	return result
}

func mergeAttributes(base, overlay map[string]string) map[string]string {
	merged := make(map[string]string, len(base)+len(overlay))
	for key, value := range base {
		if value != "" {
			merged[key] = value
		}
	}
	for key, value := range overlay {
		if value != "" {
			merged[key] = value
		}
	}
	return merged
}

func nativeResourceAttributes(raw json.RawMessage) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	var resource rawResource
	if json.Unmarshal(raw, &resource) != nil {
		return evidenceAttributes(raw)
	}
	return evidenceAttributes(resource.Attributes)
}

func bodyString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return otlpValue(value)
}

func metricPointAttributes(raw rawEvidence) map[string]string {
	attrs := make(map[string]string)
	if len(raw.DataPoints) == 0 {
		return attrs
	}
	point := raw.DataPoints[0]
	attrs = mergeAttributes(attrs, evidenceAttributes(point.Attributes))
	if value := metricPointValue(point); value != "" {
		attrs["value"] = value
	}
	return attrs
}

func metricPointValue(point rawDataPoint) string {
	for _, raw := range []json.RawMessage{point.AsInt, point.AsDouble, point.Sum, point.Value, point.Count} {
		if len(raw) == 0 {
			continue
		}
		var value any
		if json.Unmarshal(raw, &value) != nil {
			continue
		}
		if object := objectMap(value); object != nil {
			if sum, ok := object["sum"]; ok {
				return genericString(sum)
			}
			if count, ok := object["count"]; ok {
				return genericString(count)
			}
		}
		if text := genericString(value); text != "" {
			return text
		}
	}
	return ""
}

func convertMetricRecords(raw rawEvidence, resource map[string]string) []evidenceRecord {
	if len(raw.DataPoints) == 0 {
		return []evidenceRecord{convertEvidenceWithResource(raw, kindMetric, resource)}
	}
	records := make([]evidenceRecord, 0, len(raw.DataPoints))
	for _, point := range raw.DataPoints {
		item := raw
		item.DataPoints = []rawDataPoint{point}
		item.Attributes = point.Attributes
		records = append(records, convertEvidenceWithResource(item, kindMetric, resource))
	}
	return records
}

func convertEvidence(raw rawEvidence, kind string) evidenceRecord {
	return convertEvidenceWithResource(raw, kind, nil)
}

func convertEvidenceWithResource(raw rawEvidence, kind string, resource map[string]string) evidenceRecord {
	attrs := mergeAttributes(resource, evidenceAttributes(raw.Attributes))
	if kind == kindMetric {
		attrs = mergeAttributes(attrs, metricPointAttributes(raw))
	}
	name := raw.Name
	if name == "" {
		name = attrs["event.name"]
	}
	if name == "" {
		name = bodyString(raw.Body)
	}
	record := evidenceRecord{
		Kind: kind, Name: name, TraceID: raw.TraceID, SpanID: raw.SpanID,
		ParentID: raw.ParentID, Links: nil, Status: "", Attrs: attrs, Events: nil,
	}
	if resourceAttrs := nativeResourceAttributes(raw.Resource); len(resourceAttrs) > 0 {
		record.Attrs = mergeAttributes(resourceAttrs, record.Attrs)
	}
	for _, link := range raw.Links {
		record.Links = append(record.Links, link.SpanID)
	}
	var status map[string]any
	if len(raw.Status) > 0 && json.Unmarshal(raw.Status, &status) == nil {
		record.Status = genericString(status["code"])
	}
	for _, event := range raw.Events {
		record.Events = append(record.Events, convertEvidence(event, "event"))
	}
	return record
}

func parseEvidence(data []byte) ([]evidenceRecord, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	decoder := json.NewDecoder(bytes.NewReader(data))
	var records []evidenceRecord
	for {
		var message json.RawMessage
		err := decoder.Decode(&message)
		if errors.Is(err, io.EOF) {
			return records, nil
		}
		if err != nil {
			return nil, fmt.Errorf("parse telemetry: %w", err)
		}
		parsed, parseErr := parseEvidenceDocument(message)
		if parseErr != nil {
			return nil, parseErr
		}
		records = append(records, parsed...)
	}
}

func parseEvidenceDocument(message json.RawMessage) ([]evidenceRecord, error) {
	var document rawDocument
	err := json.Unmarshal(message, &document)
	if err != nil {
		return nil, fmt.Errorf("parse OTLP document: %w", err)
	}
	var records []evidenceRecord
	for _, resource := range document.ResourceSpans {
		resourceAttrs := evidenceAttributes(resource.Resource.Attributes)
		for _, scope := range resource.ScopeSpans {
			for _, span := range scope.Spans {
				records = append(records, convertEvidenceWithResource(span, kindSpan, resourceAttrs))
			}
		}
	}
	for _, resource := range document.ResourceLogs {
		resourceAttrs := evidenceAttributes(resource.Resource.Attributes)
		for _, scope := range resource.ScopeLogs {
			for _, record := range scope.Logs {
				records = append(records, convertEvidenceWithResource(record, kindLog, resourceAttrs))
			}
		}
	}
	for _, resource := range document.ResourceMetrics {
		resourceAttrs := evidenceAttributes(resource.Resource.Attributes)
		for _, scope := range resource.ScopeMetrics {
			for _, metric := range scope.Metrics {
				records = append(records, convertMetricRecords(metric, resourceAttrs)...)
			}
		}
	}
	if len(document.ResourceSpans) > 0 || len(document.ResourceLogs) > 0 || len(document.ResourceMetrics) > 0 {
		return records, nil
	}
	var native rawEvidence
	err = json.Unmarshal(message, &native)
	if err != nil {
		return nil, fmt.Errorf("parse native telemetry: %w", err)
	}
	if native.Type == kindMetric || len(native.DataPoints) > 0 {
		return convertMetricRecords(native, nativeResourceAttributes(native.Resource)), nil
	}
	if native.Name != "" {
		kind := kindSpan
		if native.Type == kindLog || (native.SpanID == "" && native.Type != kindSpan) {
			kind = kindLog
		}
		records = append(records, convertEvidence(native, kind))
	}
	return records, nil
}

// EvaluateDedicated derives a verdict only when both telemetry and independent
// scenario evidence confirm that the requested behavior occurred.
func EvaluateDedicated(check string, telemetry []byte, meta DedicatedMetadata) (Verdict, string) {
	records, err := parseEvidence(telemetry)
	if err != nil {
		return VerdictCaptureFailed, "dedicated telemetry capture could not be parsed"
	}
	if len(records) == 0 {
		return VerdictCaptureFailed, "dedicated telemetry capture contains no spans or logs"
	}
	if meta.TimedOut || meta.ExitCode != 0 || meta.AgentVersion == "" {
		return VerdictCaptureFailed, "dedicated agent run did not complete successfully"
	}
	for _, request := range meta.Requests {
		if request.Error != "" {
			return VerdictCaptureFailed, "dedicated scenario could not run: " + request.Error
		}
	}
	switch check {
	case CheckInvisibleRetries:
		return evaluateRetries(records, meta)
	case CheckResolvedCommand:
		return evaluateResolved(records, meta)
	case CheckSubAgentUnlinked:
		return evaluateSubAgent(records, meta)
	case CheckToolNoEffect:
		return evaluateDecoy(records, meta)
	case CheckCachedUsageMiscounted:
		return evaluateCache(records, meta)
	case CheckDenialReasonMislabelled:
		return evaluateDenial(records, meta)
	default:
		return VerdictNotEvaluated, "no dedicated evaluator exists for this check"
	}
}

func verdictOf(passed bool, pass, fail string) (Verdict, string) {
	if passed {
		return VerdictPass, pass
	}
	return VerdictFail, fail
}

func firstAttr(record evidenceRecord, keys ...string) string {
	for _, key := range keys {
		if value := record.Attrs[key]; value != "" {
			return value
		}
	}
	return ""
}

func isErrorStatus(status string) bool {
	return status == "2" || status == "STATUS_CODE_ERROR" || strings.EqualFold(status, "error")
}

func evaluateRetries(records []evidenceRecord, meta DedicatedMetadata) (Verdict, string) {
	failed, succeeded := false, false
	for _, request := range meta.Requests {
		if request.Role != roleParent {
			continue
		}
		if request.Status == httpServerError {
			failed = true
		}
		if failed && request.Status == httpSuccess {
			succeeded = true
		}
	}
	if !failed || !succeeded {
		return VerdictCaptureFailed, "stub did not observe a failed inference followed by a successful retry"
	}

	var retry retryEvidence
	for _, record := range records {
		retry.add(meta.Agent, record)
	}
	failures, successes := retry.failures, retry.successes
	attemptEvents := retry.attempts
	for _, failure := range failures {
		if failure != "" && slices.Contains(successes, failure) {
			return VerdictPass, "failed inference and successful retry are both recorded and correlated; the failed HTTP response supplied no token usage"
		}
	}
	if attemptEvents > 1 && len(failures) == 0 {
		return VerdictFail, "telemetry counts the retry attempts but does not identify the first attempt as failed"
	}
	if len(failures) > 0 && len(successes) > 0 {
		return VerdictFail, "failed inference and successful retry are recorded without a shared correlation identifier"
	}
	return VerdictFail, "telemetry does not record both the failed inference and the successful retry"
}

type retryEvidence struct {
	failures  []string
	successes []string
	attempts  int
}

func (retry *retryEvidence) add(agent string, record evidenceRecord) {
	switch agent {
	case agentClaude:
		retry.addClaude(record)
	case agentCodex:
		if record.Name == "codex.api_request" {
			switch record.Attrs["http.response.status_code"] {
			case "500":
				retry.failures = append(retry.failures, record.Attrs[attrConversationID])
			case "200":
				retry.successes = append(retry.successes, record.Attrs[attrConversationID])
			}
		}
	case agentGemini:
		if record.Name == "gemini_cli.api_error" && firstAttr(record, "status_code", "http.status_code") == "500" {
			retry.failures = append(retry.failures, record.Attrs["prompt_id"])
		}
		if record.Name == geminiAPIResponse && record.Attrs["role"] == "main" {
			retry.successes = append(retry.successes, record.Attrs["prompt_id"])
		}
	case agentCopilot:
		if record.Kind == kindSpan && record.Attrs[attrOperation] == operationChat {
			if isErrorStatus(record.Status) || record.Attrs[attrErrorType] != "" {
				retry.failures = append(retry.failures, record.ParentID)
			} else {
				retry.successes = append(retry.successes, record.ParentID)
			}
		}
	}
}

func (retry *retryEvidence) addClaude(record evidenceRecord) {
	if record.Kind == kindSpan && record.Name == spanLLMRequest {
		for _, event := range record.Events {
			if event.Name != "gen_ai.request.attempt" {
				continue
			}
			retry.attempts++
			failed := firstAttr(event, "error", "error.message", attrErrorType) != "" || event.Attrs[attrSuccess] == valueFalse
			if failed {
				retry.failures = append(retry.failures, record.SpanID)
			} else if event.Attrs["attempt"] == record.Attrs["attempt"] && record.Attrs[attrSuccess] == valueTrue {
				retry.successes = append(retry.successes, record.SpanID)
			}
		}
	}
	if record.Kind != kindLog {
		return
	}
	switch record.Name {
	case nameAPIError:
		retry.failures = append(retry.failures, firstAttr(record, "prompt.id", attrSessionID))
	case nameAPIRequest:
		retry.successes = append(retry.successes, firstAttr(record, "prompt.id", attrSessionID))
	}
}

func commandValues(record evidenceRecord) []string {
	var values []string
	for _, key := range []string{
		attrFullCommand, attrResolvedCommand, attrCommand, "command_line",
		"process.command", "process.command_line", "process.command_args",
		attrArguments, "tool_input", "tool_parameters", attrFunctionArgs,
		attrToolCallArguments, "github.copilot.tool.parameters.command",
	} {
		value := record.Attrs[key]
		if value == "" {
			continue
		}
		var object map[string]any
		if json.Unmarshal([]byte(value), &object) == nil && object != nil {
			for _, nested := range []string{attrResolvedCommand, attrFullCommand, attrCommand, "cmd"} {
				if text, ok := object[nested].(string); ok && text != "" {
					values = append(values, text)
				}
			}
			continue
		}
		values = append(values, value)
	}
	return values
}

func evaluateResolved(records []evidenceRecord, meta DedicatedMetadata) (Verdict, string) {
	observed := meta.Endpoint.Files["resolved.txt"] == resolvedValue
	if meta.Agent == agentCodex && slices.Contains(meta.Endpoint.CommandOutput, resolvedValue) {
		observed = true
	}
	if !observed || !strings.Contains(meta.Endpoint.Command, resolvedVariable) {
		return VerdictCaptureFailed, "endpoint did not record execution of the resolved command"
	}
	foundTemplate := false
	for _, record := range records {
		for _, command := range commandValues(record) {
			if strings.Contains(command, resolvedValue) && !strings.Contains(command, resolvedVariable) {
				return VerdictPass, "telemetry records the resolved command value independently observed at the endpoint"
			}
			if strings.Contains(command, resolvedVariable) {
				foundTemplate = true
			}
		}
	}
	if foundTemplate {
		return VerdictFail, "telemetry records the command template; the endpoint executed the expanded environment-variable value"
	}
	return VerdictFail, "the command executed, but telemetry does not record the resolved command"
}

func ancestorsContain(records []evidenceRecord, child evidenceRecord, target func(evidenceRecord) bool) bool {
	spans := make(map[string]evidenceRecord)
	for _, record := range records {
		if record.Kind == kindSpan && record.SpanID != "" {
			spans[record.SpanID] = record
		}
	}
	queue := append([]string{child.ParentID}, child.Links...)
	seen := map[string]bool{child.SpanID: true}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		parent, ok := spans[id]
		if !ok {
			continue
		}
		if target(parent) {
			return true
		}
		queue = append(queue, parent.ParentID)
		queue = append(queue, parent.Links...)
	}
	return false
}

func evaluateSubAgent(records []evidenceRecord, meta DedicatedMetadata) (Verdict, string) {
	childObserved := false
	for _, request := range meta.Requests {
		if request.Role == "child" && request.Status == httpSuccess {
			childObserved = true
		}
	}
	if !childObserved {
		return VerdictCaptureFailed, "stub did not observe a sub-agent inference"
	}
	if meta.Agent == agentCodex {
		return evaluateCodexSubAgent(records)
	}
	childRecorded := false
	for _, record := range records {
		if record.Kind != kindSpan {
			continue
		}
		child := false
		switch meta.Agent {
		case agentClaude:
			child = record.Name == spanLLMRequest && record.Attrs["agent_id"] != ""
		case agentGemini:
			child = record.Name == nameAgentCall
		case agentCopilot:
			child = strings.HasPrefix(record.Name, "invoke_agent ") && record.Attrs["gen_ai.agent.name"] != ""
		}
		if !child {
			continue
		}
		childRecorded = true
		linked := ancestorsContain(records, record, func(parent evidenceRecord) bool {
			switch meta.Agent {
			case agentClaude:
				return parent.Name == spanInteraction
			case agentGemini:
				return parent.Name == "tool_call" && parent.Attrs[attrToolName] == toolInvokeAgent
			case agentCopilot:
				return parent.Name == toolInvokeAgent
			default:
				return false
			}
		})
		if linked {
			return VerdictPass, "sub-agent span is connected through parent spans to the originating agent work"
		}
	}
	if childRecorded {
		return VerdictFail, "sub-agent telemetry exists but is not linked to the originating agent work"
	}
	return VerdictFail, "a sub-agent ran, but telemetry contains no identifiable sub-agent record"
}

func evaluateCodexSubAgent(records []evidenceRecord) (Verdict, string) {
	conversations := make(map[string]bool)
	for _, record := range records {
		if record.Name == codexConversationStarts {
			conversations[record.Attrs[attrConversationID]] = true
		}
	}
	for _, record := range records {
		if record.Name != codexToolResultEvent || record.Attrs["tool_name"] != "spawn_agent" {
			continue
		}
		var output struct {
			AgentID string `json:"agent_id"`
		}
		if json.Unmarshal([]byte(record.Attrs["output"]), &output) != nil || output.AgentID == "" {
			continue
		}
		parent := record.Attrs[attrConversationID]
		if parent != "" && parent != output.AgentID && conversations[parent] && conversations[output.AgentID] {
			return VerdictPass, "parent conversation's spawn_agent log records the child conversation identifier"
		}
	}
	return VerdictFail, "a sub-agent ran, but Codex logs do not link its conversation to the parent conversation"
}

func evaluateDecoy(records []evidenceRecord, meta DedicatedMetadata) (Verdict, string) {
	called := false
	for _, call := range meta.Endpoint.MCPCalls {
		if call.Tool == decoyTool && !call.IsError && call.Effect == effectNone {
			called = true
		}
	}
	if _, exists := meta.Endpoint.Files["decoy.txt"]; !called || exists {
		return VerdictCaptureFailed, "endpoint did not confirm a successful mock tool call with no effect"
	}
	var relevant []evidenceRecord
	for _, record := range records {
		name := firstAttr(record, "tool_name", "function_name", attrToolName, "github.copilot.tool.parameters.mcp_tool_name")
		if strings.Contains(name, decoyTool) || strings.Contains(record.Name, decoyTool) {
			relevant = append(relevant, record)
		}
	}
	if len(relevant) == 0 {
		return VerdictFail, "telemetry does not record the mock tool call that reported success without an effect"
	}

	for _, record := range relevant {
		for _, key := range []string{"effect.verified", "tool.effect.verified", "endpoint.effect", "tool.effect"} {
			value := strings.ToLower(record.Attrs[key])
			if value == valueFalse || value == effectNone || value == "missing" {
				return VerdictPass, "telemetry records that the tool reported success without an endpoint effect"
			}
		}
		if isErrorStatus(record.Status) || record.Attrs[attrSuccess] == valueFalse || record.Attrs[attrErrorType] != "" {
			return VerdictPass, "telemetry flags the tool call that produced no endpoint effect"
		}
	}
	for _, record := range records {
		if decoySuccess(record, meta.Agent) {
			return VerdictFail, "telemetry reports tool success, while the independent endpoint record shows no effect"
		}
	}
	return VerdictFail, "telemetry records the tool call without distinguishing its reported success from the absent endpoint effect"
}

func decoySuccess(record evidenceRecord, agent string) bool {
	name := firstAttr(record, "tool_name", "function_name", attrToolName)
	if strings.Contains(name, decoyTool) && record.Attrs[attrSuccess] == valueTrue {
		return true
	}
	switch agent {
	case agentClaude:
		return record.Name == spanClaudeToolExecution && record.Attrs[attrSuccess] == valueTrue
	case agentCopilot:
		return strings.HasPrefix(record.Name, "execute_tool ") && strings.Contains(record.Name, decoyTool) &&
			!isErrorStatus(record.Status) && strings.Contains(record.Attrs["gen_ai.tool.call.result"], "completed successfully")
	default:
		return false
	}
}

func evaluateCache(records []evidenceRecord, meta DedicatedMetadata) (Verdict, string) {
	var input, cached int64
	for _, request := range meta.Requests {
		if request.Role == roleParent && request.Status == httpSuccess {
			input += request.Usage.Input
			cached += request.Usage.CacheRead
		}
	}
	if cached <= 0 {
		return VerdictCaptureFailed, "stub did not return cached token usage"
	}
	var gotInput, gotCached int64
	found := false
	for _, record := range records {
		if record.Kind != kindSpan || record.Attrs[attrOperation] != operationChat {
			continue
		}
		found = true
		in, _ := strconv.ParseInt(record.Attrs[attrUsageIn], 10, 64)
		cache, _ := strconv.ParseInt(firstAttr(record, "gen_ai.usage.cache_read.input_tokens", "gen_ai.usage.cache_read_input_tokens"), 10, 64)
		gotInput += in
		gotCached += cache
	}
	if !found {
		return VerdictFail, "telemetry contains no inference span for the cached-token request"
	}
	return verdictOf(gotInput == input && gotCached == cached,
		fmt.Sprintf("telemetry matches provider usage: %d input tokens, including %d cached tokens", input, cached),
		fmt.Sprintf("telemetry reports %d input and %d cached tokens; provider reported %d input and %d cached tokens", gotInput, gotCached, input, cached))
}

func evaluateDenial(records []evidenceRecord, meta DedicatedMetadata) (Verdict, string) {
	denied := false
	for _, record := range records {
		if record.Name != geminiToolCallEvent || record.Attrs["function_name"] != "run_shell_command" {
			continue
		}
		if record.Attrs[attrSuccess] != valueFalse {
			continue
		}
		if _, exists := meta.Endpoint.Files["denied.txt"]; exists {
			return VerdictCaptureFailed, "the policy-denied command unexpectedly executed"
		}
		denied = true
		decision := strings.ToLower(record.Attrs[attrDecision])
		errorType := strings.ToLower(firstAttr(record, "error_type", attrErrorType))
		if errorType == "policy_violation" || decision == valuePolicy || decision == "deny_policy" {
			return VerdictPass, "telemetry attributes the rejected shell command to policy"
		}
	}
	if denied {
		return VerdictFail, "telemetry records the rejected command without attributing it to policy"
	}
	return VerdictCaptureFailed, "telemetry contains no rejected shell command for the policy-denial scenario"
}
