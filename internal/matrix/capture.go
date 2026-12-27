package matrix

import (
	"encoding/json"
	"fmt"
)

type otlpDocument struct {
	ResourceSpans []struct {
		ScopeSpans []struct {
			Spans []struct {
				Name string `json:"name"`
			} `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

// AnalyzeCapture parses an OTLP JSON file, counts spans, and finds a canary span name.
func AnalyzeCapture(data []byte, canaryName string) (Capture, error) {
	var document otlpDocument
	err := json.Unmarshal(data, &document)
	if err != nil {
		return Capture{}, fmt.Errorf("parse OTLP JSON: %w", err)
	}

	capture := Capture{
		CaptureAttempted:  true,
		EmitterConfigured: true,
		SpanCount:         0,
		CanaryPresent:     false,
		NotEvaluated:      false,
	}

	for _, resourceSpan := range document.ResourceSpans {
		for _, scopeSpan := range resourceSpan.ScopeSpans {
			for _, span := range scopeSpan.Spans {
				capture.SpanCount++
				if span.Name == canaryName {
					capture.CanaryPresent = true
				}
			}
		}
	}

	return capture, nil
}
