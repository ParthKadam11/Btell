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
	row := newRow(agent, "", check, matrix.VerdictCaptureFailed, capturePath, "dedicated capture metadata is missing or invalid",
		fmt.Sprintf("python scripts/capture.py --agent %s --scenario %s --force", agent, scenario))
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

func attachEvidence(row *matrixRow) {
	capture := captureBytes(row.Agent, row.Capture)
	var usage *matrix.Usage
	switch row.Agent {
	case claudeAgentName:
		usage = readClaudeUsage("runs/claude-code/smoke/claude.json")
	case codexAgentName:
		usage = readCodexUsage("runs/codex-cli/smoke/codex.jsonl")
	case geminiAgentName:
		usage = readGeminiUsage("runs/gemini-cli/smoke/gemini.json")
	}
	evidence, review := matrix.Explain(row.Agent, row.Check, row.Verdict, capture, usage)
	row.Evidence = evidence
	row.Fix = matrix.FixLine(row.Check)
	row.NeedsReview = review
	if evidence.Observed != "" {
		row.Reason = evidence.Observed
	}
}

func captureBytes(agent, capture string) []byte {
	if data := readRunsFile(capture); len(data) > 0 && strings.HasSuffix(capture, "otlp.json") {
		return data
	}
	if capture != "" {
		directory := capture
		if index := strings.LastIndex(strings.ReplaceAll(capture, "\\", "/"), "/"); index >= 0 {
			directory = capture[:index]
		}
		if data := readRunsFile(directory + "/otlp.json"); len(data) > 0 {
			return data
		}
	}
	if data := readRunsFile("runs/" + agent + "/smoke/otlp.json"); len(data) > 0 && !strings.Contains(capture, "emitter-off") {
		return data
	}
	return nil
}

func smokeReproduce(agent string) string {
	script, _, found := strings.Cut(agent, "-")
	if !found {
		return ""
	}
	return "powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/smoke-" + script + ".ps1"
}
