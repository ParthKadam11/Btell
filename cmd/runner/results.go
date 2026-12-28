package main

import (
	"encoding/json"
	"fmt"

	"github.com/ParthKadam11/Btell/internal/matrix"
)

type matrixFile struct {
	ChecksVersion string      `json:"checks_version"`
	Results       []matrixRow `json:"results"`
}

func encodeMatrix(rows []matrixRow) matrixFile {
	return matrixFile{ChecksVersion: matrix.ChecksVersion, Results: rows}
}

func decodeMatrix(data []byte) ([]matrixRow, error) {
	var file matrixFile
	objectErr := json.Unmarshal(data, &file)
	if objectErr == nil && (file.ChecksVersion != "" || file.Results != nil) {
		return file.Results, nil
	}
	var rows []matrixRow
	err := json.Unmarshal(data, &rows)
	if err != nil {
		if objectErr != nil {
			return nil, fmt.Errorf("parse matrix object: %w", objectErr)
		}
		return nil, fmt.Errorf("parse matrix rows: %w", err)
	}
	return rows, nil
}
