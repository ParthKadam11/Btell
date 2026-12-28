package matrix

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"unicode/utf16"
)

const (
	utf16BOMLength = 2
	utf16UnitBytes = 2
)

// OwnFile is one dropped capture or companion file.
type OwnFile struct {
	Path string
	Data []byte
}

// OwnResult is one check run against a user-supplied capture.
type OwnResult struct {
	Check       string   `json:"check"`
	Verdict     Verdict  `json:"verdict"`
	Evidence    Evidence `json:"evidence"`
	Fix         string   `json:"fix"`
	Capture     string   `json:"capture,omitempty"`
	NeedsReview bool     `json:"needs_review,omitempty"`
}

// EvaluateOwn runs the 13 checks against a file or an agent archive.
func EvaluateOwn(files []OwnFile) []OwnResult {
	if missingRequiredConvention(files, DetectConventions(files)) {
		return unevaluatedCapture(files)
	}
	index := indexOwnFiles(files)
	if agent, archive := archiveAgent(index); agent != "" && archive {
		return evaluateArchive(agent, index)
	}
	capturePath, capture := primaryCapture(index)
	return evaluateCapture(detectAgent(capture), capturePath, capture, index)
}

func ownResult(check string, verdict Verdict, evidence Evidence, capture string, review bool) OwnResult {
	return OwnResult{
		Check: check, Verdict: verdict, Evidence: evidence, Fix: FixLine(check),
		Capture: capture, NeedsReview: review,
	}
}

func indexOwnFiles(files []OwnFile) map[string][]byte {
	index := make(map[string][]byte, len(files))
	for _, file := range files {
		name := strings.ReplaceAll(file.Path, "\\", "/")
		index[name] = file.Data
		index[path.Base(name)] = file.Data
		if trimmed := trimArchivePrefix(name); trimmed != name {
			index[trimmed] = file.Data
		}
	}
	return index
}

func trimArchivePrefix(name string) string {
	for _, agent := range []string{agentClaude, agentCodex, agentGemini, agentCopilot} {
		if i := strings.Index(name, agent+"/"); i >= 0 {
			return name[i+len(agent)+1:]
		}
		if i := strings.Index(name, "runs/"+agent+"/"); i >= 0 {
			return name[i+len("runs/"+agent)+1:]
		}
	}
	return name
}

func archiveAgent(index map[string][]byte) (string, bool) {
	for _, agent := range []string{agentClaude, agentCodex, agentGemini, agentCopilot} {
		if _, ok := index["smoke/otlp.json"]; ok {
			if _, dedicated := index["retry-fail-success/otlp.json"]; dedicated {
				return detectAgent(index["smoke/otlp.json"]), true
			}
			if _, off := index["emitter-off/result.json"]; off {
				return agentFromName(agent, index["smoke/otlp.json"]), true
			}
		}
	}
	if data, ok := index["smoke/otlp.json"]; ok {
		return detectAgent(data), true
	}
	return "", false
}

func agentFromName(fallback string, capture []byte) string {
	if detected := detectAgent(capture); detected != "" {
		return detected
	}
	return fallback
}

func primaryCapture(index map[string][]byte) (string, []byte) {
	for _, name := range []string{"otlp.json", "smoke/otlp.json"} {
		if data, ok := index[name]; ok {
			return name, data
		}
	}
	for name, data := range index {
		if strings.HasSuffix(name, "otlp.json") || strings.HasSuffix(name, ".jsonl") {
			return name, data
		}
	}
	for name, data := range index {
		return name, data
	}
	return "", nil
}

func detectAgent(capture []byte) string {
	text := string(capture)
	switch {
	case strings.Contains(text, "claude_code."):
		return agentClaude
	case strings.Contains(text, "codex."):
		return agentCodex
	case strings.Contains(text, "gemini_cli."):
		return agentGemini
	case strings.Contains(text, "github.copilot.") || strings.Contains(text, "execute_tool"):
		return agentCopilot
	default:
		return ""
	}
}

func evaluateArchive(agent string, index map[string][]byte) []OwnResult {
	results := make([]OwnResult, 0, len(CheckIDs()))
	for _, check := range CheckIDs() {
		results = append(results, evaluateArchiveCheck(agent, check, index))
	}
	return results
}

func evaluateArchiveCheck(agent, check string, index map[string][]byte) OwnResult {
	if check == CheckEmitterOffEmpty {
		return emitterOffOwn(agent, index)
	}
	if scenario := DedicatedScenario(agent, check); scenario != "" {
		capture := index[scenario+"/otlp.json"]
		metaBytes := index[scenario+"/meta.json"]
		var meta DedicatedMetadata
		if len(capture) == 0 || json.Unmarshal(metaBytes, &meta) != nil {
			return notEvaluated(check, scenario+"/otlp.json", "the scenario capture or metadata is missing")
		}
		verdict, reason := EvaluateDedicated(check, capture, meta)
		evidence, review := Explain(agent, check, verdict, capture, nil)
		if reason != "" {
			evidence.Observed = reason
		}
		return ownResult(check, verdict, evidence, scenario+"/otlp.json", review)
	}
	capture := index["smoke/otlp.json"]
	if len(capture) == 0 {
		capture = index["otlp.json"]
	}
	return evaluateKnown(agent, check, "smoke/otlp.json", capture, index)
}

func emitterOffOwn(agent string, index map[string][]byte) OwnResult {
	capture := index["emitter-off/otlp.json"]
	result := ownResult(CheckEmitterOffEmpty, "", newEvidence(ExpectedLine(CheckEmitterOffEmpty), ""), "emitter-off/otlp.json", false)
	if raw, ok := index["emitter-off/result.json"]; ok {
		var published struct {
			Verdict Verdict `json:"verdict"`
			Reason  string  `json:"reason"`
		}
		if json.Unmarshal(raw, &published) == nil && published.Verdict != "" {
			evidence, review := Explain(agent, CheckEmitterOffEmpty, published.Verdict, capture, nil)
			if published.Reason != "" {
				evidence.Note = published.Reason
			}
			result.Verdict = published.Verdict
			result.Evidence = evidence
			result.NeedsReview = review
			return result
		}
	}
	if len(capture) == 0 {
		result.Verdict = VerdictCaptureFailed
		result.Evidence = newEvidence(ExpectedLine(CheckEmitterOffEmpty), "0 spans, 0 logs, 0 metrics; the emitter-off capture is missing")
		return result
	}
	return evaluateCapture(agent, "emitter-off/otlp.json", capture, index)[indexOf(CheckEmitterOffEmpty)]
}

func evaluateCapture(agent, capturePath string, capture []byte, index map[string][]byte) []OwnResult {
	results := make([]OwnResult, 0, len(CheckIDs()))
	for _, check := range CheckIDs() {
		if agent == "" {
			results = append(results, evaluateGeneric(check, capturePath, capture))
			continue
		}
		results = append(results, evaluateKnown(agent, check, capturePath, capture, index))
	}
	return results
}

func evaluateKnown(agent, check, capturePath string, capture []byte, index map[string][]byte) OwnResult {
	if len(capture) == 0 {
		return ownResult(check, VerdictCaptureFailed, newEvidence(ExpectedLine(check), observedEmptyCapture), capturePath, false)
	}
	if check == CheckEmitterOffEmpty {
		records, _ := parseEvidence(capture)
		if len(records) == 0 {
			return captureFailed(check, capturePath)
		}
		return notEvaluated(check, capturePath, "this capture contains telemetry, so the emitter-off scenario was not run")
	}
	if DedicatedScenario(agent, check) != "" && !scenarioPresent(agent, check, capture) {
		return notEvaluated(check, capturePath, "this capture does not contain the scenario this check needs")
	}
	if DedicatedScenario(agent, check) != "" {
		return evaluateDedicatedFromCapture(agent, check, capturePath, capture)
	}

	usage := usageFromIndex(agent, index)
	passed, evaluated, failed := evaluateKnownAgent(agent, check, capturePath, capture, usage)
	if failed != nil {
		return *failed
	}
	if !evaluated {
		return notEvaluated(check, capturePath, "the capture does not contain enough evidence to decide this check")
	}
	verdict := VerdictFail
	if passed {
		verdict = VerdictPass
	}
	evidence, review := Explain(agent, check, verdict, capture, usage)
	return ownResult(check, verdict, evidence, capturePath, review)
}

func evaluateKnownAgent(agent, check, capturePath string, capture []byte, usage *Usage) (bool, bool, *OwnResult) {
	switch agent {
	case agentClaude:
		spans, err := ParseSpans(capture)
		if err != nil {
			failed := captureFailed(check, capturePath)
			return false, false, &failed
		}
		passed, evaluated := EvaluateClaudeCheck(check, spans, usage)
		if check == CheckDeniedAsExecuted {
			passed, evaluated = claudeDenied(capture), true
		}
		return passed, evaluated, nil
	case agentCodex:
		logs, err := ParseLogs(capture)
		if err != nil || len(logs) == 0 {
			failed := captureFailed(check, capturePath)
			return false, false, &failed
		}
		passed, evaluated := EvaluateCodexCheck(check, logs, usage)
		return passed, evaluated, nil
	case agentGemini:
		logs, err := ParseLogs(capture)
		if err != nil || len(logs) == 0 {
			failed := captureFailed(check, capturePath)
			return false, false, &failed
		}
		passed, evaluated := EvaluateGeminiCheck(check, logs, usage)
		return passed, evaluated, nil
	case agentCopilot:
		spans, err := ParseLineSpans(capture)
		if err != nil || len(spans) == 0 {
			spans, err = ParseSpans(capture)
		}
		if err != nil || len(spans) == 0 {
			failed := captureFailed(check, capturePath)
			return false, false, &failed
		}
		if check == CheckCachedUsageMiscounted {
			failed := notEvaluated(check, capturePath, "cached-token comparison needs the cache scenario capture")
			return false, false, &failed
		}
		passed, evaluated := EvaluateCopilotCheck(check, spans, ParseMetricValues(capture))
		return passed, evaluated, nil
	default:
		return false, false, nil
	}
}

func evaluateDedicatedFromCapture(agent, check, capturePath string, capture []byte) OwnResult {
	meta := DedicatedMetadata{
		Agent: agent, AgentVersion: "unknown", Scenario: DedicatedScenario(agent, check),
		ExitCode: 0, TimedOut: false, Requests: nil,
		Endpoint: struct {
			Command       string            `json:"command"`
			Files         map[string]string `json:"files"`
			CommandOutput []string          `json:"command_output"`
			MCPCalls      []struct {
				Tool    string `json:"tool"`
				IsError bool   `json:"is_error"`
				Effect  string `json:"effect"`
			} `json:"mcp_calls"`
		}{Command: "", Files: nil, CommandOutput: nil, MCPCalls: nil},
	}
	meta.Requests = append(meta.Requests, struct {
		Role   string `json:"role"`
		Status int    `json:"status"`
		Error  string `json:"error"`
		Usage  struct {
			Input     int64 `json:"input"`
			CacheRead int64 `json:"cache_read"`
		} `json:"usage"`
	}{Role: roleParent, Status: httpSuccess, Error: "", Usage: struct {
		Input     int64 `json:"input"`
		CacheRead int64 `json:"cache_read"`
	}{Input: 0, CacheRead: 0}})
	verdict, reason := EvaluateDedicated(check, capture, meta)
	if verdict == VerdictCaptureFailed {
		return notEvaluated(check, capturePath, reason)
	}
	evidence, review := Explain(agent, check, verdict, capture, nil)
	if reason != "" {
		evidence.Observed = reason
	}
	return ownResult(check, verdict, evidence, capturePath, review)
}

func scenarioPresent(agent, check string, capture []byte) bool {
	text := string(capture)
	switch check {
	case CheckInvisibleRetries:
		return strings.Contains(text, "500") || strings.Contains(text, "api_error") || strings.Contains(text, "ModelCallError")
	case CheckResolvedCommand:
		return strings.Contains(text, resolvedVariable) || strings.Contains(text, resolvedValue)
	case CheckSubAgentUnlinked:
		return strings.Contains(text, "spawn_agent") || strings.Contains(text, "agent_id") || strings.Contains(text, toolInvokeAgent) || strings.Contains(text, "agent_call")
	case CheckToolNoEffect:
		return strings.Contains(text, decoyTool)
	case CheckCachedUsageMiscounted:
		return agent == agentCopilot && strings.Contains(text, "cache_read")
	case CheckDenialReasonMislabelled:
		return agent == agentGemini && strings.Contains(text, "run_shell_command")
	default:
		return false
	}
}

func evaluateGeneric(check, capturePath string, capture []byte) OwnResult {
	records, err := parseEvidence(capture)
	if err != nil || len(records) == 0 {
		if check == CheckEmitterOffEmpty && len(capture) == 0 {
			return ownResult(check, VerdictCaptureFailed, newEvidence(ExpectedLine(check), observedEmptyCapture), capturePath, false)
		}
		return captureFailed(check, capturePath)
	}
	if check == CheckEmitterOffEmpty {
		return notEvaluated(check, capturePath, "this capture contains telemetry, so the emitter-off scenario was not run")
	}
	passed, decided, evidence := genericCheck(check, records)
	if !decided {
		return notEvaluated(check, capturePath, evidence.Observed)
	}
	verdict := VerdictFail
	if passed {
		verdict = VerdictPass
	}
	evidence.Expected = ExpectedLine(check)
	return ownResult(check, verdict, evidence, capturePath, false)
}

func genericCheck(check string, records []evidenceRecord) (bool, bool, Evidence) {
	evidence := newEvidence(ExpectedLine(check), "")
	switch check {
	case CheckCostAttributeMissing:
		return genericCost(records, evidence)
	case CheckConversationBoundaryMissing:
		return genericConversation(records, evidence)
	case CheckApprovalGatedNoDecision:
		return genericApproval(records, evidence)
	case CheckUsageDoubleCounted, CheckCachedUsageMiscounted:
		return genericUsage(check, records, evidence)
	default:
		evidence.Observed = "this capture does not contain the scenario this check needs"
		return false, false, evidence
	}
}

func genericCost(records []evidenceRecord, evidence Evidence) (bool, bool, Evidence) {
	withCost := 0
	for _, record := range records {
		if hasCost(record) {
			withCost++
			applyRecord(&evidence, &record)
		}
	}
	evidence.Observed = formatCount(withCost, len(records), "records contain a cost attribute")
	if withCost == 0 {
		evidence.MissingAttributes = []string{"gen_ai.usage.cost"}
		if len(records) > 0 {
			applyRecord(&evidence, &records[0])
		}
	}
	return withCost > 0, true, evidence
}

func genericConversation(records []evidenceRecord, evidence Evidence) (bool, bool, Evidence) {
	for _, record := range records {
		if firstAttr(record, attrSessionID, "conversation.id", "gen_ai.conversation.id", "prompt_id", "session_id") != "" {
			applyRecord(&evidence, &record)
			evidence.Observed = describeRecord(record, 1)
			return true, true, evidence
		}
	}
	evidence.MissingAttributes = []string{attrSessionID}
	evidence.Observed = "0 records contain a conversation or session identifier"
	return false, true, evidence
}

func genericApproval(records []evidenceRecord, evidence Evidence) (bool, bool, Evidence) {
	for _, record := range records {
		if record.Attrs[attrDecision] != "" || record.Attrs["github.copilot.permission.result"] != "" || strings.Contains(strings.ToLower(record.Name), attrDecision) {
			applyRecord(&evidence, &record)
			evidence.Observed = describeRecord(record, 1)
			return true, true, evidence
		}
	}
	evidence.MissingAttributes = []string{attrDecision}
	evidence.Observed = "0 records contain a permission decision"
	return false, len(records) > 0, evidence
}

func genericUsage(check string, records []evidenceRecord, evidence Evidence) (bool, bool, Evidence) {
	found := 0
	for _, record := range records {
		for key := range record.Attrs {
			lower := strings.ToLower(key)
			if check == CheckCachedUsageMiscounted && strings.Contains(lower, "cach") {
				found++
				applyRecord(&evidence, &record)
			}
			if check == CheckUsageDoubleCounted && strings.Contains(lower, "token") {
				found++
				applyRecord(&evidence, &record)
			}
		}
	}
	if found == 0 {
		evidence.Observed = "0 records contain the usage attributes this check needs"
		return false, false, evidence
	}
	evidence.Observed = formatCount(found, len(records), "attribute hits on usage fields")
	return true, true, evidence
}

func formatCount(matched, total int, noun string) string {
	return fmt.Sprintf("%d of %d %s", matched, total, noun)
}

func usageFromIndex(agent string, index map[string][]byte) *Usage {
	switch agent {
	case agentClaude:
		return parseClaudeUsage(index["smoke/claude.json"], index["claude.json"])
	case agentCodex:
		return parseCodexUsage(index["smoke/codex.jsonl"], index["codex.jsonl"])
	case agentGemini:
		return parseGeminiUsage(index["smoke/gemini.json"], index["gemini.json"])
	default:
		return nil
	}
}

func decodeOwnText(data []byte) []byte {
	if len(data) >= utf16BOMLength && data[0] == 0xFF && data[1] == 0xFE {
		return []byte(decodeUTF16Bytes(data[utf16BOMLength:], true))
	}
	if len(data) >= utf16BOMLength && data[0] == 0xFE && data[1] == 0xFF {
		return []byte(decodeUTF16Bytes(data[utf16BOMLength:], false))
	}
	return data
}

func decodeUTF16Bytes(data []byte, littleEndian bool) string {
	if len(data)%utf16UnitBytes != 0 {
		data = data[:len(data)-1]
	}
	units := make([]uint16, len(data)/utf16UnitBytes)
	for i := range units {
		start := i * utf16UnitBytes
		if littleEndian {
			units[i] = binary.LittleEndian.Uint16(data[start:])
		} else {
			units[i] = binary.BigEndian.Uint16(data[start:])
		}
	}
	return string(utf16.Decode(units))
}

func parseClaudeUsage(files ...[]byte) *Usage {
	for _, data := range files {
		if len(data) == 0 {
			continue
		}
		data = decodeOwnText(data)
		var parsed struct {
			Usage struct {
				InputTokens         int64 `json:"input_tokens"`
				OutputTokens        int64 `json:"output_tokens"`
				CacheReadTokens     int64 `json:"cache_read_input_tokens"`
				CacheCreationTokens int64 `json:"cache_creation_input_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(data, &parsed) == nil {
			return &Usage{InputTokens: parsed.Usage.InputTokens, OutputTokens: parsed.Usage.OutputTokens, CacheReadTokens: parsed.Usage.CacheReadTokens, CacheCreationTokens: parsed.Usage.CacheCreationTokens}
		}
	}
	return nil
}

func parseCodexUsage(files ...[]byte) *Usage {
	for _, data := range files {
		if len(data) == 0 {
			continue
		}
		data = decodeOwnText(data)
		var usage *Usage
		for line := range strings.SplitSeq(string(data), "\n") {
			var event struct {
				Type  string `json:"type"`
				Usage struct {
					InputTokens       int64 `json:"input_tokens"`
					OutputTokens      int64 `json:"output_tokens"`
					CachedInputTokens int64 `json:"cached_input_tokens"`
					CacheWriteTokens  int64 `json:"cache_write_input_tokens"`
				} `json:"usage"`
			}
			if json.Unmarshal([]byte(line), &event) == nil && event.Type == "turn.completed" {
				usage = &Usage{InputTokens: event.Usage.InputTokens, OutputTokens: event.Usage.OutputTokens, CacheReadTokens: event.Usage.CachedInputTokens, CacheCreationTokens: event.Usage.CacheWriteTokens}
			}
		}
		if usage != nil {
			return usage
		}
	}
	return nil
}

func parseGeminiUsage(files ...[]byte) *Usage {
	for _, data := range files {
		if len(data) == 0 {
			continue
		}
		data = decodeOwnText(data)
		var parsed struct {
			Stats struct {
				Models map[string]struct {
					Tokens struct {
						Input      int64 `json:"input"`
						Cached     int64 `json:"cached"`
						Candidates int64 `json:"candidates"`
					} `json:"tokens"`
				} `json:"models"`
			} `json:"stats"`
		}
		if json.Unmarshal(data, &parsed) != nil {
			continue
		}
		usage := &Usage{InputTokens: 0, OutputTokens: 0, CacheReadTokens: 0, CacheCreationTokens: 0}
		for _, model := range parsed.Stats.Models {
			usage.InputTokens += model.Tokens.Input
			usage.OutputTokens += model.Tokens.Candidates
			usage.CacheReadTokens += model.Tokens.Cached
		}
		return usage
	}
	return nil
}

func claudeDenied(capture []byte) bool {
	return strings.Contains(string(capture), "claude_code.tool.blocked_on_user") && strings.Contains(string(capture), `"stringValue":"reject"`)
}

func notEvaluated(check, capture, note string) OwnResult {
	evidence := newEvidence(ExpectedLine(check), note)
	evidence.Note = note
	return ownResult(check, VerdictNotEvaluated, evidence, capture, false)
}

func captureFailed(check, capture string) OwnResult {
	return ownResult(check, VerdictCaptureFailed, newEvidence(ExpectedLine(check), "0 usable records in the capture"), capture, false)
}

func indexOf(check string) int {
	for i, id := range CheckIDs() {
		if id == check {
			return i
		}
	}
	return 0
}
