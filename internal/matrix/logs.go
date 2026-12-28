package matrix

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
)

// LogRecord is one parsed OTLP log record with stringified attributes.
type LogRecord struct {
	Name       string
	Attributes map[string]string
}

type otlpLogDocument struct {
	ResourceLogs []struct {
		Resource struct {
			Attributes []otlpAttribute `json:"attributes"`
		} `json:"resource"`
		ScopeLogs []struct {
			LogRecords []struct {
				Attributes []otlpAttribute    `json:"attributes"`
				Body       otlpAttributeValue `json:"body"`
			} `json:"logRecords"`
		} `json:"scopeLogs"`
	} `json:"resourceLogs"`
}

// ParseLogs parses OTLP JSON logs, including pretty-printed and newline-delimited documents.
func ParseLogs(data []byte) ([]LogRecord, error) {
	var records []LogRecord
	decoder := json.NewDecoder(bytes.NewReader(data))
	for decoder.More() {
		var document otlpLogDocument
		err := decoder.Decode(&document)
		if err != nil {
			return nil, fmt.Errorf("parse OTLP logs: %w", err)
		}
		records = append(records, logRecordsFromDocument(document)...)
	}
	return records, nil
}

func logRecordsFromDocument(document otlpLogDocument) []LogRecord {
	var records []LogRecord
	for _, resourceLog := range document.ResourceLogs {
		resourceAttrs := make(map[string]string, len(resourceLog.Resource.Attributes))
		for _, attribute := range resourceLog.Resource.Attributes {
			resourceAttrs[attribute.Key] = attributeValueString(attribute.Value)
		}
		for _, scopeLog := range resourceLog.ScopeLogs {
			for _, logRecord := range scopeLog.LogRecords {
				records = append(records, logRecordFromOTLP(resourceAttrs, logRecord.Attributes, logRecord.Body))
			}
		}
	}
	return records
}

func logRecordFromOTLP(resourceAttrs map[string]string, raw []otlpAttribute, body otlpAttributeValue) LogRecord {
	attributes := make(map[string]string, len(resourceAttrs)+len(raw))
	maps.Copy(attributes, resourceAttrs)
	for _, attribute := range raw {
		attributes[attribute.Key] = attributeValueString(attribute.Value)
	}
	name := attributes["event.name"]
	if name == "" && body.StringValue != nil {
		name = *body.StringValue
	}
	return LogRecord{Name: name, Attributes: attributes}
}
