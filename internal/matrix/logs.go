package matrix

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
)

// LogRecord is one parsed OTLP log record with stringified attributes.
type LogRecord struct {
	Name       string
	Attributes map[string]string
}

type otlpLogDocument struct {
	ResourceLogs []struct {
		ScopeLogs []struct {
			LogRecords []struct {
				Attributes []otlpAttribute `json:"attributes"`
			} `json:"logRecords"`
		} `json:"scopeLogs"`
	} `json:"resourceLogs"`
}

// ParseLogs parses multi-document OTLP JSON (one document per line) into log records.
func ParseLogs(data []byte) ([]LogRecord, error) {
	var records []LogRecord
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, scannerInitialBufferSize), scannerMaxBufferSize)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var document otlpLogDocument
		err := json.Unmarshal(line, &document)
		if err != nil {
			continue
		}
		for _, resourceLog := range document.ResourceLogs {
			for _, scopeLog := range resourceLog.ScopeLogs {
				for _, logRecord := range scopeLog.LogRecords {
					attributes := make(map[string]string, len(logRecord.Attributes))
					for _, attribute := range logRecord.Attributes {
						attributes[attribute.Key] = attributeValueString(attribute.Value)
					}
					records = append(records, LogRecord{Name: attributes["event.name"], Attributes: attributes})
				}
			}
		}
	}
	scanErr := scanner.Err()
	if scanErr != nil {
		return nil, fmt.Errorf("scan OTLP logs: %w", scanErr)
	}
	return records, nil
}
