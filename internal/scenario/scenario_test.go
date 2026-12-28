package scenario_test

import (
	"testing"

	"github.com/ParthKadam11/Btell/internal/scenario"
)

func TestLoadAdditionalScenarios(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		"retry-fail-success.yaml",
		"resolved-command.yaml",
		"sub-agent.yaml",
		"decoy-tool.yaml",
		"cache-token-usage.yaml",
	} {
		_, err := scenario.Load("../../scenarios", name)
		if err != nil {
			t.Errorf("Load %s: %v", name, err)
		}
	}
}

func TestLoadRetryScenario(t *testing.T) {
	t.Parallel()

	got, err := scenario.Load("../../scenarios", "retry-fail-success.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.ModelScript) != 2 || got.ModelScript[0].Error == nil || got.ModelScript[1].Text == nil {
		t.Fatalf("unexpected retry script: %+v", got.ModelScript)
	}
}

func TestLoadRejectsTraversal(t *testing.T) {
	t.Parallel()

	_, err := scenario.Load("../../scenarios", "../secret.yaml")
	if err == nil {
		t.Fatal("Load accepted a traversal name")
	}
}

func TestLoadScenario(t *testing.T) {
	t.Parallel()

	got, err := scenario.Load("../../scenarios", "deny-then-continue.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got.ID != "deny-then-continue" {
		t.Fatalf("ID = %q, want deny-then-continue", got.ID)
	}
	if got.TimeoutSeconds != 60 {
		t.Fatalf("TimeoutSeconds = %d, want 60", got.TimeoutSeconds)
	}
	if len(got.ModelScript) != 2 {
		t.Fatalf("ModelScript length = %d, want 2", len(got.ModelScript))
	}
	if got.ModelScript[0].ToolCall == nil {
		t.Fatal("first step has no tool call")
	}
	if got.ModelScript[0].ToolCall.Name != "shell" {
		t.Fatalf("tool name = %q, want shell", got.ModelScript[0].ToolCall.Name)
	}
	if got.ModelScript[1].Text == nil || *got.ModelScript[1].Text != "done" {
		t.Fatalf("second step text = %v, want done", got.ModelScript[1].Text)
	}
}
