package matrix_test

import (
	"testing"

	"telemetrymatrix/internal/matrix"
)

func TestGenericCaptureDoesNotFailMissingDenialScenario(t *testing.T) {
	capture := []byte(`{"resourceSpans":[{"resource":{"attributes":[{"key":"session.id","value":{"stringValue":"conv-1"}}]},"scopeSpans":[{"spans":[{"name":"chat","attributes":[{"key":"gen_ai.operation.name","value":{"stringValue":"chat"}},{"key":"gen_ai.usage.input_tokens","value":{"intValue":"12"}},{"key":"gen_ai.usage.output_tokens","value":{"intValue":"4"}}]}]}]}]}`)
	report := matrix.EvaluateOwnReport([]matrix.OwnFile{{Path: "generic.json", Data: capture}})
	if report.ChecksVersion != "2" {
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

func verdicts(results []matrix.OwnResult) map[string]matrix.Verdict {
	got := make(map[string]matrix.Verdict, len(results))
	for _, result := range results {
		got[result.Check] = result.Verdict
	}
	return got
}
