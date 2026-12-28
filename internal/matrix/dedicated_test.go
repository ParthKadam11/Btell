package matrix_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ParthKadam11/Btell/internal/matrix"
)

func loadDedicated(t *testing.T, agent, scenario string) ([]byte, matrix.DedicatedMetadata) {
	t.Helper()
	root, err := os.OpenRoot(filepath.Join("..", "..", "runs"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	directory := filepath.Join(agent, scenario)
	telemetry, err := root.ReadFile(filepath.Join(directory, "otlp.json"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := root.ReadFile(filepath.Join(directory, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	var meta matrix.DedicatedMetadata
	err = json.Unmarshal(data, &meta)
	if err != nil {
		t.Fatal(err)
	}
	return telemetry, meta
}

func assertDedicated(t *testing.T, agent, check string, want matrix.Verdict) {
	t.Helper()
	telemetry, meta := loadDedicated(t, agent, matrix.DedicatedScenario(agent, check))
	got, reason := matrix.EvaluateDedicated(check, telemetry, meta)
	if got != want {
		t.Fatalf("got %s (%s), want %s", got, reason, want)
	}
	for _, invalid := range [][]byte{nil, []byte("{invalid")} {
		got, _ := matrix.EvaluateDedicated(check, invalid, meta)
		if got != matrix.VerdictCaptureFailed {
			t.Fatalf("invalid capture got %s", got)
		}
	}
	meta.Requests = nil
	meta.Endpoint.Files = nil
	meta.Endpoint.CommandOutput = nil
	meta.Endpoint.MCPCalls = nil
	got, reason = matrix.EvaluateDedicated(check, telemetry, meta)
	if check != matrix.CheckDenialReasonMislabelled && got != matrix.VerdictCaptureFailed {
		t.Fatalf("missing scenario evidence got %s (%s)", got, reason)
	}
}

const testAgentCopilot = "copilot-cli"

func TestDedicatedArchivedCaptures(t *testing.T) {
	agents := []string{"claude-code", "codex-cli", "gemini-cli", testAgentCopilot}
	pass, fail := matrix.VerdictPass, matrix.VerdictFail
	cases := []struct {
		check string
		want  [4]matrix.Verdict
	}{
		{matrix.CheckInvisibleRetries, [4]matrix.Verdict{fail, pass, pass, pass}},
		{matrix.CheckResolvedCommand, [4]matrix.Verdict{fail, fail, fail, fail}},
		{matrix.CheckSubAgentUnlinked, [4]matrix.Verdict{pass, pass, pass, pass}},
		{matrix.CheckToolNoEffect, [4]matrix.Verdict{fail, fail, fail, fail}},
		{matrix.CheckCachedUsageMiscounted, [4]matrix.Verdict{"", "", "", pass}},
		{matrix.CheckDenialReasonMislabelled, [4]matrix.Verdict{"", "", pass, ""}},
	}
	for _, tc := range cases {
		for index, agent := range agents {
			if matrix.DedicatedScenario(agent, tc.check) == "" {
				continue
			}
			t.Run(agent+"/"+tc.check, func(t *testing.T) {
				assertDedicated(t, agent, tc.check, tc.want[index])
			})
		}
	}
}

func TestDedicatedRejectsIncompleteRuns(t *testing.T) {
	telemetry := []byte(`{"name":"chat stub","spanId":"1","attributes":{"gen_ai.operation.name":"chat"}}`)
	var meta matrix.DedicatedMetadata
	meta.Agent = testAgentCopilot
	meta.AgentVersion = "1"
	meta.TimedOut = true
	got, _ := matrix.EvaluateDedicated(matrix.CheckInvisibleRetries, telemetry, meta)
	if got != matrix.VerdictCaptureFailed {
		t.Fatalf("timed out run got %s", got)
	}
	meta.TimedOut = false
	got, _ = matrix.EvaluateDedicated("unknown", telemetry, meta)
	if got != matrix.VerdictNotEvaluated {
		t.Fatalf("unknown check got %s", got)
	}
}

func TestDedicatedDetectsResolvedCommandAndUnlinkedChild(t *testing.T) {
	var meta matrix.DedicatedMetadata
	err := json.Unmarshal([]byte(`{
		"agent":"claude-code","agent_version":"1",
		"requests":[{"role":"child","status":200}],
		"endpoint":{"command":"echo $BTELL_RESOLVED_VALUE","files":{"resolved.txt":"btell_resolved_7f3a"}}
	}`), &meta)
	if err != nil {
		t.Fatal(err)
	}
	telemetry := []byte(`{"resourceSpans":[{"scopeSpans":[{"spans":[
		{"name":"claude_code.tool","spanId":"1","attributes":[{"key":"full_command","value":{"stringValue":"echo btell_resolved_7f3a"}}]},
		{"name":"claude_code.llm_request","spanId":"2","attributes":[{"key":"agent_id","value":{"stringValue":"child"}}]}
	]}]}]}`)
	got, reason := matrix.EvaluateDedicated(matrix.CheckResolvedCommand, telemetry, meta)
	if got != matrix.VerdictPass {
		t.Fatalf("resolved command got %s (%s)", got, reason)
	}
	got, reason = matrix.EvaluateDedicated(matrix.CheckSubAgentUnlinked, telemetry, meta)
	if got != matrix.VerdictFail {
		t.Fatalf("unlinked child got %s (%s)", got, reason)
	}
}
