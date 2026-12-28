package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionPrintsProductAndChecksVersion(t *testing.T) {
	err := run([]string{"version"})
	if err != nil {
		t.Fatal(err)
	}
}

func TestUnknownCommandReturnsUsage(t *testing.T) {
	err := run([]string{"scan"})
	if err == nil || !strings.Contains(err.Error(), "usage: btell check") {
		t.Fatalf("err = %v", err)
	}
}

func TestDirectoryWalkReadsNDJSON(t *testing.T) {
	dir := t.TempDir()
	capture := []byte(`{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"chat","attributes":[{"key":"gen_ai.operation.name","value":{"stringValue":"chat"}},{"key":"gen_ai.conversation.id","value":{"stringValue":"c1"}},{"key":"gen_ai.usage.input_tokens","value":{"intValue":"3"}},{"key":"gen_ai.usage.output_tokens","value":{"intValue":"1"}},{"key":"gen_ai.usage.cost","value":{"doubleValue":0.01}}]}]}]}]}`)
	err := os.WriteFile(filepath.Join(dir, "capture.ndjson"), capture, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	files, err := readCapture(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "capture.ndjson" {
		t.Fatalf("files = %#v", files)
	}
}

func writeZip(t *testing.T, name, entry, body string) string {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	created, err := writer.Create(entry)
	if err != nil {
		t.Fatal(err)
	}
	_, err = created.Write([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	err = writer.Close()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name)
	err = os.WriteFile(path, buf.Bytes(), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestZipCaptureIsRead(t *testing.T) {
	files, err := readCapture(writeZip(t, "capture.zip", "nested/otlp.json", `{"resourceSpans":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "nested/otlp.json" {
		t.Fatalf("files = %#v", files)
	}
}

func TestZipPathTraversalIsRejected(t *testing.T) {
	_, err := readCapture(writeZip(t, "escape.zip", "../escape.json", `{}`))
	if err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("err = %v", err)
	}
}

func TestEmptyDirectoryReturnsError(t *testing.T) {
	_, err := readCapture(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "no .json") {
		t.Fatalf("err = %v", err)
	}
}

func TestFailOnRejectsUnknownVerdict(t *testing.T) {
	err := failIfNeeded(nil, "PASS")
	if err == nil || !strings.Contains(err.Error(), "unknown --fail-on") {
		t.Fatalf("err = %v", err)
	}
}

func TestJSONFlagRequiresCapture(t *testing.T) {
	err := run([]string{"check", "--json"})
	if err == nil {
		t.Fatal("expected usage error")
	}
}

func TestMissingCaptureReturnsError(t *testing.T) {
	err := run([]string{"check", "--capture", filepath.Join(t.TempDir(), "missing.json")})
	if err == nil {
		t.Fatal("expected missing capture error")
	}
}

func TestOversizedCaptureIsRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.json")
	err := os.WriteFile(path, make([]byte, maxCaptureBytes+1), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = readCapture(path)
	if err == nil || !strings.Contains(err.Error(), "20 MB") {
		t.Fatalf("err = %v", err)
	}
}

func TestReadZipRejectsEmptyArchive(t *testing.T) {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	err := writer.Close()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "empty.zip")
	err = os.WriteFile(path, buf.Bytes(), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = readCapture(path)
	if err == nil {
		t.Fatal("expected empty zip error")
	}
}
