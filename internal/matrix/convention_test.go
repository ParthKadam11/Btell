package matrix_test

import (
	"testing"

	"github.com/ParthKadam11/Btell/internal/matrix"
)

func TestBareCaptureIsNotEvaluated(t *testing.T) {
	capture := []byte(`{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"chat","attributes":[{"key":"session.id","value":{"stringValue":"abc"}},{"key":"input_tokens","value":{"intValue":"12"}}]}]}]}]}`)
	report := matrix.EvaluateOwnReport([]matrix.OwnFile{{Path: "bare.json", Data: capture}})
	if report.Banner == "" {
		t.Fatal("expected a missing-convention banner")
	}
	if len(report.Detected) != 0 {
		t.Fatalf("detected = %v, want none", report.Detected)
	}
	if report.ChecksVersion != matrix.ChecksVersion {
		t.Fatalf("checks_version = %q", report.ChecksVersion)
	}
	if len(report.Results) != 13 {
		t.Fatalf("got %d results, want 13", len(report.Results))
	}
	for _, result := range report.Results {
		if result.Verdict != matrix.VerdictNotEvaluated {
			t.Fatalf("%s = %s, want NOT-EVALUATED", result.Check, result.Verdict)
		}
	}
}

func TestDetectConventionsFindsStandardAttributes(t *testing.T) {
	capture := []byte(`{"resourceSpans":[{"scopeSpans":[{"spans":[{"attributes":[{"key":"gen_ai.usage.input_tokens","value":{"intValue":"3"}},{"key":"coding_agent.session.id","value":{"stringValue":"s"}}]}]}]}]}`)
	detected := matrix.DetectConventions([]matrix.OwnFile{{Path: "detect.json", Data: capture}})
	if matrix.DetectedLabel(detected) != "gen_ai, coding_agent" {
		t.Fatalf("detected = %q", matrix.DetectedLabel(detected))
	}
}

func TestCodexCaptureKeepsVendorEvaluation(t *testing.T) {
	capture := []byte(`{"resourceLogs":[{"scopeLogs":[{"logRecords":[{"body":{"stringValue":"codex.tool_result"},"attributes":[{"key":"event.name","value":{"stringValue":"codex.tool_result"}}]}]}]}]}`)
	report := matrix.EvaluateOwnReport([]matrix.OwnFile{{Path: "vendor.json", Data: capture}})
	if report.Banner != "" {
		t.Fatalf("vendor capture showed banner %q", report.Banner)
	}
	if matrix.DetectedLabel(report.Detected) != "codex" {
		t.Fatalf("detected = %q", matrix.DetectedLabel(report.Detected))
	}
}
