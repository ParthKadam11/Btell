// Command btell checks an OpenTelemetry capture against the 13 Btell checks.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"telemetrymatrix/internal/matrix"
)

var (
	errUsage        = errors.New("usage: btell check --capture <file-or-directory> [--check <id>] [--json] [--fail-on FAIL]")
	errUnknownCheck = errors.New("unknown check")
	errUnknownFail  = errors.New("unknown --fail-on value")
	errChecksFailed = errors.New("one or more checks failed")
)

func main() {
	err := run(os.Args[1:])
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] != "check" {
		return errUsage
	}
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	capture := flags.String("capture", "", "OTLP JSON file or directory of captures")
	checkID := flags.String("check", "", "optional check id")
	asJSON := flags.Bool("json", false, "print JSON results")
	failOn := flags.String("fail-on", "", "exit 1 when any result matches this verdict")
	err := flags.Parse(args[1:])
	if err != nil {
		return err
	}
	if *capture == "" {
		return errUsage
	}
	files, err := readCapture(*capture)
	if err != nil {
		return err
	}
	report := matrix.EvaluateOwnReport(files)
	if *checkID != "" {
		filtered := report.Results[:0]
		for _, result := range report.Results {
			if result.Check == *checkID {
				filtered = append(filtered, result)
			}
		}
		if len(filtered) == 0 {
			return fmt.Errorf("%w: %s", errUnknownCheck, *checkID)
		}
		report.Results = filtered
	}
	if *asJSON {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(report)
	} else {
		err = printReport(report)
	}
	if err != nil {
		return err
	}
	return failIfNeeded(report.Results, *failOn)
}

func printReport(report matrix.OwnReport) error {
	_, err := fmt.Fprintf(os.Stdout, "checks_version: %s\ndetected: %s\n", report.ChecksVersion, matrix.DetectedLabel(report.Detected))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(os.Stdout, "inventory: %d records, %d operation records\n", report.Inventory.Records, report.Inventory.OperationRecords)
	if err != nil {
		return err
	}
	if len(report.Inventory.Missing) > 0 {
		_, err = fmt.Fprintf(os.Stdout, "missing_fields: %s\n", strings.Join(report.Inventory.Missing, ", "))
		if err != nil {
			return err
		}
	}
	if report.Banner != "" {
		_, err = fmt.Fprintln(os.Stdout, report.Banner)
		if err != nil {
			return err
		}
	}
	for _, result := range report.Results {
		_, printErr := fmt.Fprintf(os.Stdout, "%s %s\n  %s\n  fix: %s\n", result.Verdict, result.Check, result.Evidence.Observed, result.Fix)
		if printErr != nil {
			return printErr
		}
	}
	if len(report.NeededScenarios) > 0 {
		_, err = fmt.Fprintln(os.Stdout, "needed_scenarios:")
		if err != nil {
			return err
		}
		for _, scenario := range report.NeededScenarios {
			_, err = fmt.Fprintf(os.Stdout, "  %s\n", scenario)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func failIfNeeded(results []matrix.OwnResult, failOn string) error {
	if failOn == "" {
		return nil
	}
	if !strings.EqualFold(failOn, string(matrix.VerdictFail)) {
		return fmt.Errorf("%w: %s", errUnknownFail, failOn)
	}
	for _, result := range results {
		if result.Verdict == matrix.VerdictFail {
			return errChecksFailed
		}
	}
	return nil
}

func readCapture(root string) ([]matrix.OwnFile, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		data, readErr := readUserFile(root)
		if readErr != nil {
			return nil, readErr
		}
		return []matrix.OwnFile{{Path: filepath.Base(root), Data: data}}, nil
	}
	var files []matrix.OwnFile
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") && !strings.HasSuffix(name, ".jsonl") {
			return nil
		}
		data, readErr := readUserFile(path)
		if readErr != nil {
			return readErr
		}
		relative, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		files = append(files, matrix.OwnFile{Path: filepath.ToSlash(relative), Data: data})
		return nil
	})
	return files, err
}

func readUserFile(path string) ([]byte, error) {
	clean := filepath.Clean(path)
	abs, err := filepath.Abs(clean)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(filepath.Dir(abs))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(filepath.Base(abs))
}
