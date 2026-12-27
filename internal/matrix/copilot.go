package matrix

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ParseLineSpans parses JSON-lines span objects (Copilot file exporter format).
func ParseLineSpans(data []byte) ([]Span, error) {
	var spans []Span
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, scannerInitialBufferSize), scannerMaxBufferSize)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var obj map[string]any
		err := json.Unmarshal(line, &obj)
		if err != nil {
			continue
		}
		name, _ := obj["name"].(string)
		if name == "" {
			continue
		}
		attributes := make(map[string]string)
		if rawAttrs, found := obj["attributes"].(map[string]any); found {
			for key, value := range rawAttrs {
				attributes[key] = stringifyAny(value)
			}
		}
		spans = append(spans, Span{Name: name, Attributes: attributes})
	}
	scanErr := scanner.Err()
	if scanErr != nil {
		return nil, fmt.Errorf("scan line spans: %w", scanErr)
	}
	return spans, nil
}

// ParseMetricValues sums datapoint values by metric name from JSON-lines data.
func ParseMetricValues(data []byte) map[string]int64 {
	values := make(map[string]int64)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, scannerInitialBufferSize), scannerMaxBufferSize)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var obj struct {
			Name       string `json:"name"`
			DataPoints []struct {
				Value int64 `json:"value"`
			} `json:"dataPoints"`
		}
		err := json.Unmarshal(line, &obj)
		if err != nil {
			continue
		}
		for _, point := range obj.DataPoints {
			values[obj.Name] += point.Value
		}
	}
	return values
}

func stringifyAny(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(typed)
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			parts = append(parts, stringifyAny(item))
		}
		return strings.Join(parts, ",")
	default:
		return fmt.Sprint(value)
	}
}
