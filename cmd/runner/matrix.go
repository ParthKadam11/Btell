package main

import (
	"encoding/json"
	"fmt"
	"os"

	"telemetrymatrix/internal/checks"
	"telemetrymatrix/internal/matrix"
)

const (
	matrixAgentCount = 4
	matrixDirMode    = 0o750
)

type matrixRow struct {
	Agent        string         `json:"agent"`
	AgentVersion string         `json:"agent_version,omitempty"`
	Check        string         `json:"check"`
	Verdict      matrix.Verdict `json:"verdict"`
	Capture      string         `json:"capture,omitempty"`
	Reason       string         `json:"reason,omitempty"`
}

func writeMatrix() error {
	loadedChecks, err := checks.LoadAll("checks")
	if err != nil {
		return err
	}

	rows := make([]matrixRow, 0, len(loadedChecks)*matrixAgentCount)
	for _, check := range loadedChecks {
		claudeVerdict := matrix.VerdictNotEvaluated
		if check.ID == "denied-as-executed" {
			claudeVerdict = matrix.VerdictPass
		}
		rows = append(rows,
			matrixRow{Agent: "claude-code", AgentVersion: "2.1.178", Check: check.ID, Verdict: claudeVerdict, Capture: "runs/claude-code/smoke/otlp.json", Reason: "live denial capture verified for denied-as-executed"},
			matrixRow{Agent: "codex-cli", AgentVersion: "0.167.1", Check: check.ID, Verdict: matrix.VerdictNotEvaluated, Capture: "runs/codex-cli/smoke/codex.jsonl", Reason: "Codex Responses tool routing not reproducible"},
			matrixRow{Agent: "gemini-cli", AgentVersion: "", Check: check.ID, Verdict: matrix.VerdictNotEvaluated, Capture: "", Reason: "Gemini CLI not installed locally"},
			matrixRow{Agent: "copilot-cli", AgentVersion: "", Check: check.ID, Verdict: matrix.VerdictNotEvaluated, Capture: "", Reason: "Copilot CLI not installed locally"},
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
