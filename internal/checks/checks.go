// Package checks loads and models telemetry gap assertions.
package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"
)

var errCheckMissingFields = errors.New("check is missing id, gap, or source")

// Check is one cited telemetry gap assertion.
type Check struct {
	ID        string   `yaml:"id"`
	Gap       string   `yaml:"gap"`
	Source    string   `yaml:"source"`
	AppliesTo []string `yaml:"applies_to"`
	Assert    string   `yaml:"assert"`
	Evidence  string   `yaml:"evidence"`
}

// LoadAll loads every .yaml check in a directory in stable ID order.
func LoadAll(root string) ([]Check, error) {
	rootPath, err := filepath.Abs(filepath.Clean(root))
	if err != nil {
		return nil, fmt.Errorf("resolve checks directory: %w", err)
	}

	rootHandle, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, fmt.Errorf("open checks directory: %w", err)
	}
	defer func() { _ = rootHandle.Close() }()

	var checks []Check
	walkErr := filepath.WalkDir(rootPath, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".yaml" {
			return nil
		}

		relativePath, err := filepath.Rel(rootPath, path)
		if err != nil {
			return err
		}
		file, err := rootHandle.Open(relativePath)
		if err != nil {
			return err
		}
		var check Check
		decodeErr := yaml.NewDecoder(file).Decode(&check)
		closeErr := file.Close()
		if decodeErr != nil {
			return fmt.Errorf("decode %q: %w", relativePath, decodeErr)
		}
		if closeErr != nil {
			return fmt.Errorf("close %q: %w", relativePath, closeErr)
		}
		if check.ID == "" || check.Gap == "" || check.Source == "" {
			return fmt.Errorf("%w: %q", errCheckMissingFields, relativePath)
		}
		checks = append(checks, check)
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("walk checks directory: %w", walkErr)
	}

	sort.Slice(checks, func(i int, j int) bool {
		return checks[i].ID < checks[j].ID
	})
	return checks, nil
}
