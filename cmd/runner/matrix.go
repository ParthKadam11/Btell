package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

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
		rows = append(rows,
			claudeRow(check.ID),
			otherRow(check.ID, "codex-cli", codex, codexFound),
			otherRow(check.ID, "gemini-cli", gemini, geminiFound),
			otherRow(check.ID, "copilot-cli", copilot, copilotFound),
		)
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

func claudeRow(checkID string) matrixRow {
	data, err := os.ReadFile(claudeCapturePath)
	if err != nil {
		return matrixRow{Agent: claudeAgentName, AgentVersion: "", Check: checkID, Verdict: matrix.VerdictCaptureFailed, Capture: "", Reason: claudeCaptureMissing, Reproduce: ""}
	}

	capture, analyzeErr := matrix.AnalyzeCapture(data, claudeDenyCanary)
	if analyzeErr != nil {
		return matrixRow{Agent: claudeAgentName, AgentVersion: "", Check: checkID, Verdict: matrix.VerdictCaptureFailed, Capture: claudeCapturePath, Reason: claudeCaptureMissing, Reproduce: ""}
	}

	if checkID != claudeDenyCheck {
		return matrixRow{Agent: claudeAgentName, AgentVersion: claudeVersion, Check: checkID, Verdict: matrix.VerdictNotEvaluated, Capture: claudeCapturePath, Reason: "live check not implemented for this gap yet", Reproduce: ""}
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
