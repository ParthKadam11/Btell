package checks_test

import (
	"testing"

	"telemetrymatrix/internal/checks"
)

func TestLoadAllChecks(t *testing.T) {
	t.Parallel()

	loaded, err := checks.LoadAll("../../checks")
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if len(loaded) != 13 {
		t.Fatalf("loaded = %d, want 13", len(loaded))
	}
}
