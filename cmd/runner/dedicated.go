package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"telemetrymatrix/internal/matrix"
)

func dedicatedRow(agent, check string) (matrixRow, bool) {
	var empty matrixRow
	scenario := matrix.DedicatedScenario(agent, check)
	if scenario == "" {
		return empty, false
	}
	directory := fmt.Sprintf("runs/%s/%s", agent, scenario)
	capturePath := directory + "/otlp.json"
	metadataPath := directory + "/meta.json"
	metadataData := readRunsFile(metadataPath)
	if metadataData == nil {
		_, err := os.Stat(capturePath)
		if err != nil {
			return empty, false
		}
	}
	row := matrixRow{
		Agent: agent, AgentVersion: "", Check: check, Verdict: matrix.VerdictCaptureFailed,
		Capture: capturePath, Reason: "dedicated capture metadata is missing or invalid",
		Reproduce: fmt.Sprintf("python scripts/capture.py --agent %s --scenario %s --force", agent, scenario),
	}
	var metadata matrix.DedicatedMetadata
	if json.Unmarshal(metadataData, &metadata) != nil {
		return row, true
	}
	if metadata.Agent != agent || metadata.Scenario != scenario {
		row.Reason = "dedicated capture metadata does not match the requested agent and scenario"
		return row, true
	}
	row.AgentVersion = metadata.AgentVersion
	data := readRunsFile(capturePath)
	if data == nil {
		row.Reason = "dedicated telemetry capture is missing"
		return row, true
	}
	row.Verdict, row.Reason = matrix.EvaluateDedicated(check, data, metadata)
	return row, true
}

func requireCompleteMatrix() error {
	data, err := os.ReadFile("site/results.json")
	if err != nil {
		return fmt.Errorf("read generated matrix: %w", err)
	}
	var rows []matrixRow
	err = json.Unmarshal(data, &rows)
	if err != nil {
		return fmt.Errorf("parse generated matrix: %w", err)
	}
	var incomplete []string
	for _, row := range rows {
		if row.Verdict != matrix.VerdictPass && row.Verdict != matrix.VerdictFail {
			incomplete = append(incomplete, fmt.Sprintf("%s/%s=%s", row.Agent, row.Check, row.Verdict))
		}
	}
	if len(rows) == 0 || len(incomplete) > 0 {
		return fmt.Errorf("%w: %s", errIncompleteMatrix, strings.Join(incomplete, ", "))
	}
	return nil
}

var errIncompleteMatrix = errors.New("matrix contains rows without a PASS or FAIL verdict")

func smokeReproduce(agent string) string {
	script, _, found := strings.Cut(agent, "-")
	if !found {
		return ""
	}
	return "powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-" + script + ".ps1"
}
