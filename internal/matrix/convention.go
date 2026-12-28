package matrix

import "strings"

// ChecksVersion identifies the rule set that produced a report.
const ChecksVersion = "2"

const (
	conventionGenAI         = "gen_ai"
	conventionCodingAgent   = "coding_agent"
	conventionClaude        = "claude_code"
	conventionCodex         = "codex"
	conventionGemini        = "gemini_cli"
	conventionCopilot       = "github.copilot"
	missingConventionNote   = "required gen_ai or coding_agent convention is missing"
	missingConventionBanner = "No gen_ai or coding_agent attributes were found. These checks are NOT-EVALUATED until the capture uses a supported convention."
	detectedNone            = "none"
)

// OwnReport is one evaluation of a user-supplied capture.
type OwnReport struct {
	ChecksVersion   string      `json:"checks_version"`
	Detected        []string    `json:"detected"`
	Banner          string      `json:"banner,omitempty"`
	Inventory       Inventory   `json:"inventory"`
	NeededScenarios []string    `json:"needed_scenarios,omitempty"`
	Results         []OwnResult `json:"results"`
}

// EvaluateOwnReport runs the 13 checks and records the conventions found.
func EvaluateOwnReport(files []OwnFile) OwnReport {
	detected := DetectConventions(files)
	report := OwnReport{
		ChecksVersion:   ChecksVersion,
		Detected:        detected,
		Banner:          "",
		Inventory:       Inventory{Records: 0, OperationRecords: 0, Found: nil, Missing: nil},
		NeededScenarios: nil,
		Results:         nil,
	}
	records, _ := collectUserRecords(files)
	report.Inventory = buildInventory(records)
	if missingRequiredConvention(files, detected) {
		report.Banner = missingConventionBanner
		report.Results = unevaluatedCapture(files)
		return report
	}
	if agent, archive := archiveAgent(indexOwnFiles(files)); agent != "" && archive {
		report.Results = EvaluateOwn(files)
		report.NeededScenarios = neededFromResults(report.Results)
		return report
	}
	results, inventory, needed := scoreUserFiles(files)
	report.Inventory = inventory
	report.NeededScenarios = needed
	report.Results = results
	return report
}

func neededFromResults(results []OwnResult) []string {
	needed := make([]string, 0)
	for _, result := range results {
		if result.Verdict == VerdictNotEvaluated && result.Evidence.Note != "" {
			needed = appendUnique(needed, result.Evidence.Note)
		}
	}
	return needed
}

// DetectConventions returns the telemetry conventions present in the files.
func DetectConventions(files []OwnFile) []string {
	text := joinOwnText(files)
	needles := []struct {
		name   string
		needle string
	}{
		{conventionGenAI, "gen_ai."},
		{conventionCodingAgent, "coding_agent."},
		{conventionClaude, "claude_code."},
		{conventionCodex, "codex."},
		{conventionGemini, "gemini_cli."},
		{conventionCopilot, "github.copilot."},
	}
	found := make([]string, 0, len(needles))
	for _, item := range needles {
		if strings.Contains(text, item.needle) {
			found = append(found, item.name)
		}
	}
	return found
}

// DetectedLabel formats the conventions for a report header.
func DetectedLabel(detected []string) string {
	if len(detected) == 0 {
		return detectedNone
	}
	return strings.Join(detected, ", ")
}

func missingRequiredConvention(files []OwnFile, detected []string) bool {
	if hasStandardConvention(detected) || hasVendorConvention(detected) {
		return false
	}
	_, capture := primaryCapture(indexOwnFiles(files))
	if detectAgent(capture) != "" {
		return false
	}
	records, err := parseEvidence(capture)
	return err == nil && len(records) > 0
}

func hasStandardConvention(detected []string) bool {
	for _, name := range detected {
		if name == conventionGenAI || name == conventionCodingAgent {
			return true
		}
	}
	return false
}

func hasVendorConvention(detected []string) bool {
	for _, name := range detected {
		if name == conventionClaude || name == conventionCodex || name == conventionGemini || name == conventionCopilot {
			return true
		}
	}
	return false
}

func unevaluatedCapture(files []OwnFile) []OwnResult {
	capturePath, _ := primaryCapture(indexOwnFiles(files))
	results := make([]OwnResult, 0, len(CheckIDs()))
	for _, check := range CheckIDs() {
		results = append(results, notEvaluated(check, capturePath, missingConventionNote))
	}
	return results
}

func joinOwnText(files []OwnFile) string {
	var builder strings.Builder
	for _, file := range files {
		builder.Write(file.Data)
		builder.WriteByte('\n')
	}
	return builder.String()
}
