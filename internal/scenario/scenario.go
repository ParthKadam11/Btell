// Package scenario loads and models external scripted agent scenarios.
package scenario

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

var (
	errScenarioIDRequired   = errors.New("scenario id is required")
	errModelScriptRequired  = errors.New("scenario model_script is required")
	errTimeoutInvalid       = errors.New("scenario timeout_s must be positive")
	errStepShapeInvalid     = errors.New("scenario model_script step must set exactly one of tool_call or text")
	errToolCallShapeInvalid = errors.New("scenario tool_call requires name and args")
	errScenarioNameInvalid  = errors.New("scenario name is not relative")
	errScenarioNameEscapes  = errors.New("scenario name escapes scenarios directory")
)

// Scenario is one deterministic headless agent run.
type Scenario struct {
	ID             string          `yaml:"id"`
	Goal           string          `yaml:"goal"`
	ModelScript    []ModelStep     `yaml:"model_script"`
	Tools          map[string]Tool `yaml:"tools"`
	TimeoutSeconds int             `yaml:"timeout_s"`
}

// ModelStep is one ordered model response. Exactly one of ToolCall or Text should be set.
type ModelStep struct {
	ToolCall *ToolCall `yaml:"tool_call,omitempty"`
	Text     *string   `yaml:"text,omitempty"`
	Error    *string   `yaml:"error,omitempty"`
}

// ToolCall is a scripted tool invocation.
type ToolCall struct {
	Name string         `yaml:"name"`
	Args map[string]any `yaml:"args"`
}

// Tool describes the deterministic behavior exposed to the mock tool server.
type Tool struct {
	Mode   string `yaml:"mode"`
	Reason string `yaml:"reason,omitempty"`
}

// Load parses one scenario YAML file and validates its required fields.
func Load(root string, name string) (loaded Scenario, err error) {
	rootPath, err := filepath.Abs(filepath.Clean(root))
	if err != nil {
		return Scenario{}, fmt.Errorf("resolve scenarios directory: %w", err)
	}

	namePath := filepath.Clean(name)
	if namePath == "." || filepath.IsAbs(namePath) || namePath == ".." {
		return Scenario{}, fmt.Errorf("%w: %q", errScenarioNameInvalid, name)
	}

	prefix := ".." + string(filepath.Separator)
	if len(namePath) >= len(prefix) && namePath[:len(prefix)] == prefix {
		return Scenario{}, fmt.Errorf("%w: %q", errScenarioNameEscapes, name)
	}

	scenarioRoot, err := os.OpenRoot(rootPath)
	if err != nil {
		return Scenario{}, fmt.Errorf("open scenarios directory %q: %w", rootPath, err)
	}
	defer func() {
		closeErr := scenarioRoot.Close()
		if closeErr != nil && err == nil {
			err = fmt.Errorf("close scenarios directory %q: %w", rootPath, closeErr)
		}
	}()

	file, err := scenarioRoot.Open(namePath)
	if err != nil {
		return Scenario{}, fmt.Errorf("open scenario %q: %w", name, err)
	}
	defer func() {
		closeErr := file.Close()
		if closeErr != nil && err == nil {
			err = fmt.Errorf("close scenario %q: %w", name, closeErr)
		}
	}()

	var scenario Scenario
	err = yaml.NewDecoder(file).Decode(&scenario)
	if err != nil {
		return Scenario{}, fmt.Errorf("parse scenario %q: %w", name, err)
	}

	if scenario.ID == "" {
		return Scenario{}, fmt.Errorf("%w: %q", errScenarioIDRequired, name)
	}

	if len(scenario.ModelScript) == 0 {
		return Scenario{}, fmt.Errorf("%w: %q", errModelScriptRequired, name)
	}

	if scenario.TimeoutSeconds <= 0 {
		return Scenario{}, fmt.Errorf("%w: %q", errTimeoutInvalid, name)
	}

	for index, step := range scenario.ModelScript {
		setCount := 0
		if step.ToolCall != nil {
			setCount++
		}
		if step.Text != nil {
			setCount++
		}
		if step.Error != nil {
			setCount++
		}
		if setCount != 1 {
			return Scenario{}, fmt.Errorf("%w: %q model_script[%d]", errStepShapeInvalid, name, index)
		}

		if step.ToolCall != nil && (step.ToolCall.Name == "" || step.ToolCall.Args == nil) {
			return Scenario{}, fmt.Errorf("%w: %q model_script[%d]", errToolCallShapeInvalid, name, index)
		}
	}

	return scenario, nil
}
