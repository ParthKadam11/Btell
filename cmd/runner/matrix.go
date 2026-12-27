package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"telemetrymatrix/internal/checks"
	"telemetrymatrix/internal/matrix"
)

const (
	matrixAgentCount     = 4
	matrixDirMode        = 0o750
	claudeCapturePath    = "runs/claude-code/smoke/otlp.json"
	claudeVersion        = "2.1.178"
	claudeDenyCanary     = "claude_code.tool.blocked_on_user"
	claudeDenyCheck      = "denied-as-executed"
	rejectValue          = `"stringValue":"reject"`
	codexResultPath      = "runs/codex-cli/smoke/result.json"
	geminiResultPath     = "runs/gemini-cli/smoke/result.json"
	copilotResultPath    = "runs/copilot-cli/smoke/result.json"
	agentNotEvaluatedMsg = "no live reproducible capture exists for this agent yet"
	claudeCaptureMissing = "Claude OTLP capture is missing or has no denial canary"
	claudeAgentName      = "claude-code"
	noDecidableReason    = "no decidable evidence for this check in the current capture scenario"
	utf16BOMLength       = 2
	utf16UnitBytes       = 2
	utf16Shift           = 8
)

type matrixRow struct {
	Agent        string         `json:"agent"`
	AgentVersion string         `json:"agent_version,omitempty"`
	Check        string         `json:"check"`
	Verdict      matrix.Verdict `json:"verdict"`
	Capture      string         `json:"capture,omitempty"`
	Reason       string         `json:"reason,omitempty"`
	Reproduce    string         `json:"reproduce,omitempty"`
}

type agentResult struct {
	Agent        string         `json:"agent"`
	AgentVersion string         `json:"agent_version"`
	Verdict      matrix.Verdict `json:"verdict"`
	Reason       string         `json:"reason"`
	Capture      string         `json:"capture"`
}

func writeMatrix() error {
	loadedChecks, err := checks.LoadAll("checks")
	if err != nil {
		return err
	}

	codex, codexFound := loadAgentResult(codexResultPath)
	gemini, geminiFound := loadAgentResult(geminiResultPath)
	copilot, copilotFound := loadAgentResult(copilotResultPath)

	rows := make([]matrixRow, 0, len(loadedChecks)*matrixAgentCount)
	for _, check := range loadedChecks {
		generated := []matrixRow{
			claudeRow(check.ID),
			codexRow(check.ID, codex, codexFound),
			geminiRow(check.ID, gemini, geminiFound),
			copilotRow(check.ID, copilot, copilotFound),
		}
		for index, row := range generated {
			if dedicated, ok := dedicatedRow(row.Agent, row.Check); ok {
				generated[index] = dedicated
			}
			if generated[index].Reproduce == "" && generated[index].Capture != "" {
				generated[index].Reproduce = smokeReproduce(row.Agent)
			}
		}
		rows = append(rows, generated...)
	}

	err = os.MkdirAll("site", matrixDirMode)
	if err != nil {
		return fmt.Errorf("create site directory: %w", err)
	}
	file, err := os.Create("site/results.json")
	if err != nil {
		return fmt.Errorf("create results: %w", err)
	}
	encoder := json.NewEncoder(file)
	encodeErr := encoder.Encode(rows)
	closeErr := file.Close()
	if encodeErr != nil {
		return fmt.Errorf("encode results: %w", encodeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close results: %w", closeErr)
	}
	return nil
}

func emitterOffRow(checkID string, agent string, version string, resultPath string, reproduce string) (matrixRow, bool) {
	emptyRow := matrixRow{Agent: "", AgentVersion: "", Check: "", Verdict: "", Capture: "", Reason: "", Reproduce: ""}
	if checkID != matrix.CheckEmitterOffEmpty {
		return emptyRow, false
	}
	result, found := loadAgentResult(resultPath)
	if !found {
		return emptyRow, false
	}
	row := matrixRow{Agent: agent, AgentVersion: version, Check: checkID, Verdict: result.Verdict, Capture: result.Capture, Reason: result.Reason, Reproduce: reproduce}
	return row, true
}

func claudeRow(checkID string) matrixRow {
	if row, ok := emitterOffRow(checkID, claudeAgentName, claudeVersion, "runs/claude-code/emitter-off/result.json", "powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-claude.ps1 -EmitterOff"); ok {
		return row
	}
	data, err := os.ReadFile(claudeCapturePath)
	if err != nil {
		return matrixRow{Agent: claudeAgentName, AgentVersion: "", Check: checkID, Verdict: matrix.VerdictCaptureFailed, Capture: "", Reason: claudeCaptureMissing, Reproduce: ""}
	}

	capture, analyzeErr := matrix.AnalyzeCapture(data, claudeDenyCanary)
	if analyzeErr != nil {
		return matrixRow{Agent: claudeAgentName, AgentVersion: "", Check: checkID, Verdict: matrix.VerdictCaptureFailed, Capture: claudeCapturePath, Reason: claudeCaptureMissing, Reproduce: ""}
	}

	if checkID != claudeDenyCheck {
		return claudeEvaluatedRow(checkID, data)
	}

	checkPassed := capture.CanaryPresent && bytes.Contains(data, []byte(rejectValue))
	verdict := matrix.Evaluate(capture, checkPassed)
	reason := "live denial capture verified: tool blocked_on_user with decision reject"
	if verdict != matrix.VerdictPass {
		reason = claudeCaptureMissing
	}
	return matrixRow{Agent: claudeAgentName, AgentVersion: claudeVersion, Check: checkID, Verdict: verdict, Capture: claudeCapturePath, Reason: reason, Reproduce: "powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-claude.ps1"}
}

func otherRow(checkID string, agent string, result agentResult, found bool) matrixRow {
	if found {
		return matrixRow{Agent: agent, AgentVersion: result.AgentVersion, Check: checkID, Verdict: result.Verdict, Capture: result.Capture, Reason: result.Reason, Reproduce: ""}
	}
	return matrixRow{Agent: agent, AgentVersion: "", Check: checkID, Verdict: matrix.VerdictNotEvaluated, Capture: "", Reason: agentNotEvaluatedMsg, Reproduce: ""}
}

func claudeEvaluatedRow(checkID string, data []byte) matrixRow {
	spans, err := matrix.ParseSpans(data)
	if err != nil {
		return matrixRow{Agent: claudeAgentName, AgentVersion: claudeVersion, Check: checkID, Verdict: matrix.VerdictCaptureFailed, Capture: claudeCapturePath, Reason: "OTLP capture could not be parsed", Reproduce: ""}
	}
	usage := readClaudeUsage("runs/claude-code/smoke/claude.json")
	passed, evaluated := matrix.EvaluateClaudeCheck(checkID, spans, usage)
	if !evaluated {
		return matrixRow{Agent: claudeAgentName, AgentVersion: claudeVersion, Check: checkID, Verdict: matrix.VerdictNotEvaluated, Capture: claudeCapturePath, Reason: noDecidableReason, Reproduce: ""}
	}
	flow := matrix.Capture{CaptureAttempted: true, EmitterConfigured: true, SpanCount: len(spans), CanaryPresent: len(spans) > 0, NotEvaluated: false}
	verdict := matrix.Evaluate(flow, passed)
	reason := "check passed on live capture evidence"
	if !passed {
		reason = "gap present on live capture evidence"
	}
	return matrixRow{Agent: claudeAgentName, AgentVersion: claudeVersion, Check: checkID, Verdict: verdict, Capture: claudeCapturePath, Reason: reason, Reproduce: ""}
}

type claudeUsageJSON struct {
	InputTokens         int64 `json:"input_tokens"`
	OutputTokens        int64 `json:"output_tokens"`
	CacheReadTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreationTokens int64 `json:"cache_creation_input_tokens"`
}

type claudeResultJSON struct {
	Usage claudeUsageJSON `json:"usage"`
}

func readClaudeUsage(path string) *matrix.Usage {
	data := readRunsFile(path)
	if data == nil {
		return nil
	}
	text := decodeMaybeUTF16(data)
	var result claudeResultJSON
	err := json.Unmarshal([]byte(text), &result)
	if err != nil {
		return nil
	}
	return &matrix.Usage{InputTokens: result.Usage.InputTokens, OutputTokens: result.Usage.OutputTokens, CacheReadTokens: result.Usage.CacheReadTokens, CacheCreationTokens: result.Usage.CacheCreationTokens}
}

func readRunsFile(path string) []byte {
	root, err := os.OpenRoot("runs")
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()
	relativePath := strings.TrimPrefix(path, "runs/")
	file, err := root.Open(relativePath)
	if err != nil {
		return nil
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(file)
	if err != nil {
		return nil
	}
	return data
}

func decodeMaybeUTF16(data []byte) string {
	if len(data) < utf16BOMLength {
		return string(data)
	}
	if data[0] == 0xFF && data[1] == 0xFE {
		return decodeUTF16(data[utf16BOMLength:], true)
	}
	if data[0] == 0xFE && data[1] == 0xFF {
		return decodeUTF16(data[utf16BOMLength:], false)
	}
	return string(data)
}

func decodeUTF16(data []byte, littleEndian bool) string {
	runes := make([]rune, 0, len(data)/utf16UnitBytes)
	for i := 0; i+1 < len(data); i += utf16UnitBytes {
		var unit uint16
		if littleEndian {
			unit = uint16(data[i]) | uint16(data[i+1])<<utf16Shift
		} else {
			unit = uint16(data[i])<<utf16Shift | uint16(data[i+1])
		}
		runes = append(runes, rune(unit))
	}
	return string(runes)
}

const codexCapturePath = "runs/codex-cli/smoke/otlp.json"

func codexRow(checkID string, fallback agentResult, fallbackFound bool) matrixRow {
	if row, ok := emitterOffRow(checkID, "codex-cli", "0.167.1", "runs/codex-cli/emitter-off/result.json", "powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-codex.ps1 -EmitterOff"); ok {
		return row
	}
	data, err := os.ReadFile(codexCapturePath)
	if err != nil {
		return otherRow(checkID, "codex-cli", fallback, fallbackFound)
	}
	logs, parseErr := matrix.ParseLogs(data)
	if parseErr != nil || len(logs) == 0 {
		return otherRow(checkID, "codex-cli", fallback, fallbackFound)
	}
	usage := readCodexUsage("runs/codex-cli/smoke/codex.jsonl")
	passed, evaluated := matrix.EvaluateCodexCheck(checkID, logs, usage)
	if !evaluated {
		return matrixRow{Agent: "codex-cli", AgentVersion: "0.167.1", Check: checkID, Verdict: matrix.VerdictNotEvaluated, Capture: codexCapturePath, Reason: noDecidableReason, Reproduce: ""}
	}
	flow := matrix.Capture{CaptureAttempted: true, EmitterConfigured: true, SpanCount: len(logs), CanaryPresent: len(logs) > 0, NotEvaluated: false}
	verdict := matrix.Evaluate(flow, passed)
	reason := "check passed on live log capture evidence"
	if !passed {
		reason = "gap present on live log capture evidence"
	}
	reproduce := ""
	if checkID == claudeDenyCheck {
		reproduce = "powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-codex.ps1"
	}
	return matrixRow{Agent: "codex-cli", AgentVersion: "0.167.1", Check: checkID, Verdict: verdict, Capture: codexCapturePath, Reason: reason, Reproduce: reproduce}
}

type codexUsageJSON struct {
	InputTokens       int64 `json:"input_tokens"`
	OutputTokens      int64 `json:"output_tokens"`
	CachedInputTokens int64 `json:"cached_input_tokens"`
	CacheWriteTokens  int64 `json:"cache_write_input_tokens"`
}

type codexEventJSON struct {
	Type  string         `json:"type"`
	Usage codexUsageJSON `json:"usage"`
}

func readCodexUsage(path string) *matrix.Usage {
	data := readRunsFile(path)
	if data == nil {
		return nil
	}
	text := decodeMaybeUTF16(data)
	var usage *matrix.Usage
	for _, line := range splitLines(text) {
		var event codexEventJSON
		err := json.Unmarshal([]byte(line), &event)
		if err != nil {
			continue
		}
		if event.Type == "turn.completed" {
			usage = &matrix.Usage{InputTokens: event.Usage.InputTokens, OutputTokens: event.Usage.OutputTokens, CacheReadTokens: event.Usage.CachedInputTokens, CacheCreationTokens: event.Usage.CacheWriteTokens}
		}
	}
	return usage
}

func splitLines(text string) []string {
	var lines []string
	start := 0
	for i, ch := range text {
		if ch == '\n' {
			lines = append(lines, text[start:i])
			start = i + 1
		}
	}
	if start < len(text) {
		lines = append(lines, text[start:])
	}
	return lines
}

const geminiCapturePath = "runs/gemini-cli/smoke/otlp.json"

func geminiRow(checkID string, fallback agentResult, fallbackFound bool) matrixRow {
	if row, ok := emitterOffRow(checkID, "gemini-cli", "0.74.1", "runs/gemini-cli/emitter-off/result.json", "powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-gemini.ps1 -EmitterOff"); ok {
		return row
	}
	data, err := os.ReadFile(geminiCapturePath)
	if err != nil {
		return otherRow(checkID, "gemini-cli", fallback, fallbackFound)
	}
	logs, parseErr := matrix.ParseLogs(data)
	if parseErr != nil || len(logs) == 0 {
		return otherRow(checkID, "gemini-cli", fallback, fallbackFound)
	}
	passed, evaluated := matrix.EvaluateGeminiCheck(checkID, logs, readGeminiUsage("runs/gemini-cli/smoke/gemini.json"))
	if !evaluated {
		return matrixRow{Agent: "gemini-cli", AgentVersion: "0.74.1", Check: checkID, Verdict: matrix.VerdictNotEvaluated, Capture: geminiCapturePath, Reason: noDecidableReason, Reproduce: ""}
	}
	flow := matrix.Capture{CaptureAttempted: true, EmitterConfigured: true, SpanCount: len(logs), CanaryPresent: len(logs) > 0, NotEvaluated: false}
	verdict := matrix.Evaluate(flow, passed)
	reason := "check passed on live log capture evidence"
	if !passed {
		reason = "gap present on live log capture evidence"
	}
	reproduce := ""
	if checkID == claudeDenyCheck {
		reproduce = "powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-gemini.ps1"
	}
	return matrixRow{Agent: "gemini-cli", AgentVersion: "0.74.1", Check: checkID, Verdict: verdict, Capture: geminiCapturePath, Reason: reason, Reproduce: reproduce}
}

const copilotCapturePath = "runs/copilot-cli/smoke/otlp.json"

func copilotRow(checkID string, fallback agentResult, fallbackFound bool) matrixRow {
	if row, ok := emitterOffRow(checkID, "copilot-cli", "1.0.129", "runs/copilot-cli/emitter-off/result.json", "powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-copilot.ps1 -EmitterOff"); ok {
		return row
	}
	data, err := os.ReadFile(copilotCapturePath)
	if err != nil {
		return otherRow(checkID, "copilot-cli", fallback, fallbackFound)
	}
	spans, parseErr := matrix.ParseLineSpans(data)
	if parseErr != nil || len(spans) == 0 {
		return otherRow(checkID, "copilot-cli", fallback, fallbackFound)
	}
	metrics := matrix.ParseMetricValues(data)
	passed, evaluated := matrix.EvaluateCopilotCheck(checkID, spans, metrics)
	if !evaluated {
		return matrixRow{Agent: "copilot-cli", AgentVersion: "1.0.129", Check: checkID, Verdict: matrix.VerdictNotEvaluated, Capture: copilotCapturePath, Reason: noDecidableReason, Reproduce: ""}
	}
	flow := matrix.Capture{CaptureAttempted: true, EmitterConfigured: true, SpanCount: len(spans), CanaryPresent: len(spans) > 0, NotEvaluated: false}
	verdict := matrix.Evaluate(flow, passed)
	reason := "check passed on live capture evidence"
	if !passed {
		reason = "gap present on live capture evidence"
	}
	reproduce := ""
	if checkID == claudeDenyCheck {
		reproduce = "powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-copilot.ps1"
	}
	return matrixRow{Agent: "copilot-cli", AgentVersion: "1.0.129", Check: checkID, Verdict: verdict, Capture: copilotCapturePath, Reason: reason, Reproduce: reproduce}
}

type geminiStatsJSON struct {
	Stats struct {
		Models map[string]struct {
			Tokens struct {
				Input  int64 `json:"input"`
				Cached int64 `json:"cached"`
				// Candidates is the output token total reported by the CLI.
				Candidates int64 `json:"candidates"`
			} `json:"tokens"`
		} `json:"models"`
	} `json:"stats"`
}

func readGeminiUsage(path string) *matrix.Usage {
	data := readRunsFile(path)
	if data == nil {
		return nil
	}
	text := decodeMaybeUTF16(data)
	var parsed geminiStatsJSON
	err := json.Unmarshal([]byte(text), &parsed)
	if err != nil {
		return nil
	}
	usage := &matrix.Usage{InputTokens: 0, OutputTokens: 0, CacheReadTokens: 0, CacheCreationTokens: 0}
	for _, model := range parsed.Stats.Models {
		usage.InputTokens += model.Tokens.Input
		usage.OutputTokens += model.Tokens.Candidates
		usage.CacheReadTokens += model.Tokens.Cached
	}
	return usage
}

func loadAgentResult(path string) (agentResult, bool) {
	empty := agentResult{Agent: "", AgentVersion: "", Verdict: "", Reason: "", Capture: ""}
	root, err := os.OpenRoot("runs")
	if err != nil {
		return empty, false
	}
	defer func() { _ = root.Close() }()

	relativePath := path[len("runs/"):]
	file, err := root.Open(relativePath)
	if err != nil {
		return empty, false
	}
	defer func() { _ = file.Close() }()

	var result agentResult
	err = json.NewDecoder(file).Decode(&result)
	if err != nil {
		return empty, false
	}
	return result, true
}
