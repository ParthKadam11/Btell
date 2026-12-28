package matrix_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ParthKadam11/Btell/internal/matrix"
)

const testAgentCodex = "codex-cli"

func TestExplainAlwaysNamesARecordOrCount(t *testing.T) {
	runsRoot, err := os.OpenRoot(filepath.Join("..", "..", "runs"))
	if err != nil {
		t.Fatalf("open runs: %v", err)
	}
	t.Cleanup(func() { _ = runsRoot.Close() })
	capture, err := runsRoot.ReadFile("codex-cli/smoke/otlp.json")
	if err != nil {
		t.Fatalf("read capture: %v", err)
	}
	for _, check := range matrix.CheckIDs() {
		evidence, _ := matrix.Explain(testAgentCodex, check, matrix.VerdictFail, capture, nil)
		if evidence.Observed == "" {
			t.Fatalf("%s produced empty observed evidence", check)
		}
		if evidence.Expected == "" {
			t.Fatalf("%s produced empty expected evidence", check)
		}
	}
}

func TestEvaluateOwnCodexArchiveMatchesPublishedSmokeChecks(t *testing.T) {
	runsRoot, err := os.OpenRoot(filepath.Join("..", "..", "runs"))
	if err != nil {
		t.Fatalf("open runs: %v", err)
	}
	t.Cleanup(func() { _ = runsRoot.Close() })
	var files []matrix.OwnFile
	err = fs.WalkDir(runsRoot.FS(), testAgentCodex, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		name := entry.Name()
		if filepath.Ext(name) != ".json" && filepath.Ext(name) != ".jsonl" {
			return nil
		}
		data, readErr := runsRoot.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		relative := strings.TrimPrefix(path, testAgentCodex+"/")
		files = append(files, matrix.OwnFile{Path: relative, Data: data})
		return nil
	})
	if err != nil {
		t.Fatalf("walk archive: %v", err)
	}
	results := matrix.EvaluateOwn(files)
	if len(results) != 13 {
		t.Fatalf("got %d results, want 13", len(results))
	}
	repoRoot, err := os.OpenRoot(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = repoRoot.Close() })
	published, err := repoRoot.ReadFile("site/results.json")
	if err != nil {
		t.Fatalf("read matrix: %v", err)
	}
	type publishedRow struct {
		Agent   string         `json:"agent"`
		Check   string         `json:"check"`
		Verdict matrix.Verdict `json:"verdict"`
	}
	var rows []publishedRow
	trimmed := strings.TrimSpace(string(published))
	if strings.HasPrefix(trimmed, "[") {
		err = json.Unmarshal(published, &rows)
	} else {
		var file struct {
			ChecksVersion string         `json:"checks_version"`
			Results       []publishedRow `json:"results"`
		}
		err = json.Unmarshal(published, &file)
		rows = file.Results
	}
	if err != nil {
		t.Fatalf("parse matrix: %v", err)
	}
	want := map[string]matrix.Verdict{}
	for _, row := range rows {
		if row.Agent == testAgentCodex {
			want[row.Check] = row.Verdict
		}
	}
	for _, result := range results {
		if result.Evidence.Observed == "" {
			t.Fatalf("%s missing evidence", result.Check)
		}
		if want[result.Check] != result.Verdict {
			t.Fatalf("%s: got %s, matrix has %s (%s)", result.Check, result.Verdict, want[result.Check], result.Evidence.Observed)
		}
	}
}
