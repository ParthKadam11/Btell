package matrix_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ParthKadam11/Btell/internal/matrix"
)

const (
	testCaptureName       = "otlp.json"
	testAgentCopilotSmoke = "copilot-cli"
)

func archiveFiles(t *testing.T, agent string) []matrix.OwnFile {
	t.Helper()
	root, err := os.OpenRoot(filepath.Join("..", "..", "runs", agent))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	var files []matrix.OwnFile
	err = filepath.WalkDir(filepath.Join("..", "..", "runs", agent), func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		name := strings.ToLower(entry.Name())
		if !strings.HasSuffix(name, ".json") && !strings.HasSuffix(name, ".jsonl") && !strings.HasSuffix(name, ".ndjson") {
			return nil
		}
		relative, relErr := filepath.Rel(filepath.Join("..", "..", "runs", agent), path)
		if relErr != nil {
			return relErr
		}
		data, readErr := root.ReadFile(relative)
		if readErr != nil {
			return readErr
		}
		files = append(files, matrix.OwnFile{Path: filepath.ToSlash(relative), Data: data})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestGenericCaptureDoesNotFailMissingDenialScenario(t *testing.T) {
	capture := []byte(`{"resourceSpans":[{"resource":{"attributes":[{"key":"session.id","value":{"stringValue":"conv-1"}}]},"scopeSpans":[{"spans":[{"name":"chat","attributes":[{"key":"gen_ai.operation.name","value":{"stringValue":"chat"}},{"key":"gen_ai.usage.input_tokens","value":{"intValue":"12"}},{"key":"gen_ai.usage.output_tokens","value":{"intValue":"4"}}]}]}]}]}`)
	report := matrix.EvaluateOwnReport([]matrix.OwnFile{{Path: "generic.json", Data: capture}})
	if report.ChecksVersion != matrix.ChecksVersion {
		t.Fatalf("checks_version = %q", report.ChecksVersion)
	}
	got := verdicts(report.Results)
	if got["approval-gated-no-decision"] != matrix.VerdictNotEvaluated {
		t.Fatalf("approval = %s, want NOT-EVALUATED", got["approval-gated-no-decision"])
	}
	if got["conversation-boundary-missing"] != matrix.VerdictPass {
		t.Fatalf("conversation = %s, want PASS from resource session.id", got["conversation-boundary-missing"])
	}
	if got["cost-attribute-missing"] != matrix.VerdictFail {
		t.Fatalf("cost = %s, want FAIL", got["cost-attribute-missing"])
	}
	if got["token-usage-double-counted"] != matrix.VerdictPass {
		t.Fatalf("tokens = %s, want PASS", got["token-usage-double-counted"])
	}
	if len(report.NeededScenarios) == 0 {
		t.Fatal("expected needed scenarios for unevaluated checks")
	}
	if report.Inventory.Records == 0 {
		t.Fatal("expected a field inventory")
	}
}

func TestPrettyPrintedLogsParse(t *testing.T) {
	capture := []byte("{\n  \"resourceLogs\": [{\n    \"scopeLogs\": [{\n      \"logRecords\": [{\n        \"attributes\": [{\"key\": \"event.name\", \"value\": {\"stringValue\": \"codex.api_request\"}}, {\"key\": \"conversation.id\", \"value\": {\"stringValue\": \"c1\"}}, {\"key\": \"input_token_count\", \"value\": {\"intValue\": \"3\"}}]\n      }]\n    }]\n  }]\n}")
	report := matrix.EvaluateOwnReport([]matrix.OwnFile{{Path: "pretty.json", Data: capture}})
	if report.Inventory.Records == 0 {
		t.Fatal("pretty-printed logs produced no records")
	}
}

func TestTokenMetricsMustMatchModelSpans(t *testing.T) {
	capture := []byte(`{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"chat","attributes":[{"key":"gen_ai.operation.name","value":{"stringValue":"chat"}},{"key":"gen_ai.conversation.id","value":{"stringValue":"c1"}},{"key":"gen_ai.usage.input_tokens","value":{"intValue":"4"}},{"key":"gen_ai.usage.output_tokens","value":{"intValue":"2"}}]}]}]}],"resourceMetrics":[{"scopeMetrics":[{"metrics":[{"name":"gen_ai.client.token.usage.input_tokens","sum":{"dataPoints":[{"asInt":"9"}]}},{"name":"gen_ai.client.token.usage.output_tokens","sum":{"dataPoints":[{"asInt":"2"}]}}]}]}]}`)
	report := matrix.EvaluateOwnReport([]matrix.OwnFile{{Path: "metrics.json", Data: capture}})
	got := verdicts(report.Results)
	if got["token-usage-double-counted"] != matrix.VerdictFail {
		t.Fatalf("tokens = %s (%v), want FAIL", got["token-usage-double-counted"], report.Results)
	}
}

func TestCopilotSmokeDoesNotFailOnTimingOrParentRollupCost(t *testing.T) {
	capture, err := os.ReadFile(filepath.Join("..", "..", "runs", testAgentCopilotSmoke, "smoke", testCaptureName))
	if err != nil {
		t.Fatal(err)
	}
	got := verdicts(matrix.EvaluateOwnReport([]matrix.OwnFile{{Path: testCaptureName, Data: capture}}).Results)
	if got["conversation-boundary-missing"] != matrix.VerdictPass {
		t.Fatalf("conversation = %s", got["conversation-boundary-missing"])
	}
	if got["cost-attribute-missing"] != matrix.VerdictPass {
		t.Fatalf("cost = %s", got["cost-attribute-missing"])
	}
	if got["approval-gated-no-decision"] != matrix.VerdictPass {
		t.Fatalf("approval = %s", got["approval-gated-no-decision"])
	}
	if got["denied-action-not-recorded"] != matrix.VerdictPass {
		t.Fatalf("denied action = %s", got["denied-action-not-recorded"])
	}
	if got["token-usage-double-counted"] != matrix.VerdictFail {
		t.Fatalf("tokens = %s, want FAIL because invoke_agent repeats the chat totals", got["token-usage-double-counted"])
	}
	if got["sub-agent-unlinked"] != matrix.VerdictNotEvaluated {
		t.Fatalf("sub-agent = %s", got["sub-agent-unlinked"])
	}
}

func TestGeminiSmokeDoesNotTreatMissingToolAsDenial(t *testing.T) {
	capture, err := os.ReadFile(filepath.Join("..", "..", "runs", "gemini-cli", "smoke", testCaptureName))
	if err != nil {
		t.Fatal(err)
	}
	got := verdicts(matrix.EvaluateOwnReport([]matrix.OwnFile{{Path: testCaptureName, Data: capture}}).Results)
	for _, check := range []string{"approval-gated-no-decision", "denial-reason-mislabelled", "denied-action-not-recorded", "denied-as-executed", "sub-agent-unlinked"} {
		if got[check] != matrix.VerdictNotEvaluated {
			t.Fatalf("%s = %s, want NOT-EVALUATED", check, got[check])
		}
	}
}

func TestClaudeSmokeUsesSiblingToolName(t *testing.T) {
	capture, err := os.ReadFile(filepath.Join("..", "..", "runs", "claude-code", "smoke", testCaptureName))
	if err != nil {
		t.Fatal(err)
	}
	got := verdicts(matrix.EvaluateOwnReport([]matrix.OwnFile{{Path: testCaptureName, Data: capture}}).Results)
	if got["denied-action-not-recorded"] != matrix.VerdictPass {
		t.Fatalf("denied action = %s", got["denied-action-not-recorded"])
	}
}

func TestSmokeOnlyFolderIsNotTreatedAsArchive(t *testing.T) {
	capture, err := os.ReadFile(filepath.Join("..", "..", "runs", "codex-cli", "smoke", testCaptureName))
	if err != nil {
		t.Fatal(err)
	}
	got := verdicts(matrix.EvaluateOwnReport([]matrix.OwnFile{{Path: "smoke/otlp.json", Data: capture}}).Results)
	if got["invisible-retries"] != matrix.VerdictNotEvaluated {
		t.Fatalf("retries = %s, want generic NOT-EVALUATED for a smoke-only drop", got["invisible-retries"])
	}
}

func TestPublishedArchivesMatchMatrix(t *testing.T) {
	published, err := os.ReadFile(filepath.Join("..", "..", "site", "results.json"))
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Results []struct {
			Agent   string         `json:"agent"`
			Check   string         `json:"check"`
			Verdict matrix.Verdict `json:"verdict"`
		} `json:"results"`
	}
	err = json.Unmarshal(published, &payload)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]matrix.Verdict{}
	for _, row := range payload.Results {
		want[row.Agent+"/"+row.Check] = row.Verdict
	}
	for _, agent := range []string{"claude-code", "codex-cli", "gemini-cli", testAgentCopilotSmoke} {
		files := archiveFiles(t, agent)
		got := verdicts(matrix.EvaluateOwnReport(files).Results)
		for check, verdict := range got {
			if want[agent+"/"+check] != verdict {
				t.Fatalf("%s %s = %s, published %s", agent, check, verdict, want[agent+"/"+check])
			}
		}
	}
}

func TestMalformedCaptureIsCaptureFailed(t *testing.T) {
	report := matrix.EvaluateOwnReport([]matrix.OwnFile{{Path: "broken.json", Data: []byte("{")}})
	for _, result := range report.Results {
		if result.Verdict != matrix.VerdictCaptureFailed {
			t.Fatalf("%s = %s, want capture-failed", result.Check, result.Verdict)
		}
	}
	if report.Inventory.Records != 0 {
		t.Fatalf("records = %d, want 0", report.Inventory.Records)
	}
}

func TestEmptyDecisionObjectDoesNotPassApproval(t *testing.T) {
	capture := []byte(`{"resourceLogs":[{"scopeLogs":[{"logRecords":[{"attributes":[{"key":"event.name","value":{"stringValue":"gemini_cli.tool_call"}},{"key":"gemini_cli.tool_call","value":{"stringValue":"x"}},{"key":"function_name","value":{"stringValue":"run_shell_command"}},{"key":"success","value":{"boolValue":false}},{"key":"decision","value":{}},{"key":"session.id","value":{"stringValue":"s1"}}]}]}]}]}`)
	got := verdicts(matrix.EvaluateOwnReport([]matrix.OwnFile{{Path: "gemini.json", Data: capture}}).Results)
	if got["approval-gated-no-decision"] == matrix.VerdictPass {
		t.Fatal("empty decision object was treated as a recorded permission decision")
	}
}

func verdicts(results []matrix.OwnResult) map[string]matrix.Verdict {
	got := make(map[string]matrix.Verdict, len(results))
	for _, result := range results {
		got[result.Check] = result.Verdict
	}
	return got
}
