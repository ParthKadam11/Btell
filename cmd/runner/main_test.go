package main

import (
	"os"
	"testing"

	"github.com/ParthKadam11/Btell/internal/matrix"
)

func TestWriteMatrixNeverPublishesCaptureFailedAsPass(t *testing.T) {
	directory := t.TempDir()
	t.Chdir(directory)

	err := os.MkdirAll("checks", 0o750)
	if err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	checkFile := `id: denied-as-executed
gap: test
source: test
applies_to: [span]
assert: test
evidence: test
`
	err = os.WriteFile("checks/test.yaml", []byte(checkFile), 0o600)
	if err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	err = writeMatrix()
	if err != nil {
		t.Fatalf("writeMatrix: %v", err)
	}

	contents, err := os.ReadFile("site/results.json")
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	rows, err := decodeMatrix(contents)
	if err != nil {
		t.Fatalf("decodeMatrix: %v", err)
	}
	for _, row := range rows {
		if row.Agent != "claude-code" && row.Verdict == matrix.VerdictPass {
			t.Fatalf("non-Claude row unexpectedly PASS: %+v", row)
		}
	}
}
