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
	errUsage        = errors.New("usage: btell check --capture <file-or-directory> [--check <id>] [--json]")
	errUnknownCheck = errors.New("unknown check")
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
	results := matrix.EvaluateOwn(files)
	if *checkID != "" {
		filtered := results[:0]
		for _, result := range results {
			if result.Check == *checkID {
				filtered = append(filtered, result)
			}
		}
		if len(filtered) == 0 {
			return fmt.Errorf("%w: %s", errUnknownCheck, *checkID)
		}
		results = filtered
	}
	if *asJSON {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(results)
	}
	for _, result := range results {
		_, printErr := fmt.Fprintf(os.Stdout, "%s %s\n  %s\n  fix: %s\n", result.Verdict, result.Check, result.Evidence.Observed, result.Fix)
		if printErr != nil {
			return printErr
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
