package matrix

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

type otlpAttribute struct {
	Key   string             `json:"key"`
	Value otlpAttributeValue `json:"value"`
}

type otlpAttributeValue struct {
	StringValue *string `json:"stringValue"`
	IntValue    *string `json:"intValue"`
	BoolValue   *bool   `json:"boolValue"`
}

type otlpSpan struct {
	Name       string          `json:"name"`
	Attributes []otlpAttribute `json:"attributes"`
}

type otlpDocument struct {
	ResourceSpans []struct {
		Resource struct {
			Attributes []otlpAttribute `json:"attributes"`
		} `json:"resource"`
		ScopeSpans []struct {
			Spans []otlpSpan `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

// Span is one parsed OTLP span with stringified attributes.
type Span struct {
	Name       string
	Attributes map[string]string
}

// ParseSpans parses OTLP JSON into spans with stringified attributes.
// It accepts a single document or newline-delimited documents.
func ParseSpans(data []byte) ([]Span, error) {
	var spans []Span
	decoder := json.NewDecoder(bytes.NewReader(data))
	for decoder.More() {
		var document otlpDocument
		err := decoder.Decode(&document)
		if err != nil {
			return nil, fmt.Errorf("parse OTLP JSON: %w", err)
		}
		for _, resourceSpan := range document.ResourceSpans {
			for _, scopeSpan := range resourceSpan.ScopeSpans {
				for _, span := range scopeSpan.Spans {
					attributes := make(map[string]string, len(resourceSpan.Resource.Attributes)+len(span.Attributes))
					for _, attribute := range resourceSpan.Resource.Attributes {
						attributes[attribute.Key] = attributeValueString(attribute.Value)
					}
					for _, attribute := range span.Attributes {
						attributes[attribute.Key] = attributeValueString(attribute.Value)
					}
					spans = append(spans, Span{Name: span.Name, Attributes: attributes})
				}
			}
		}
	}
	return spans, nil
}

func attributeValueString(value otlpAttributeValue) string {
	switch {
	case value.StringValue != nil:
		return *value.StringValue
	case value.IntValue != nil:
		return *value.IntValue
	case value.BoolValue != nil:
		return strconv.FormatBool(*value.BoolValue)
	default:
		return ""
	}
}

// AnalyzeCapture parses an OTLP JSON file, counts spans, and finds a canary span name.
func AnalyzeCapture(data []byte, canaryName string) (Capture, error) {
	spans, err := ParseSpans(data)
	if err != nil {
		return Capture{}, err
	}

	capture := Capture{
		CaptureAttempted:  true,
		EmitterConfigured: true,
		SpanCount:         len(spans),
		CanaryPresent:     false,
		NotEvaluated:      false,
	}
	for _, span := range spans {
		if span.Name == canaryName {
			capture.CanaryPresent = true
		}
	}
	return capture, nil
}
