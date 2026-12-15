package repository

import (
	"encoding/json"
	"fmt"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

type rowScanner interface {
	Scan(dest ...any) error
}

func nullable(s string) any {
	return conv.NullIfEmpty(s)
}

func nullableInt(v int) *int {
	if v == 0 {
		return nil
	}
	return &v
}

func nullableJSON(raw []byte) any {
	return conv.NullIfEmptyBytes(raw)
}

// DecodeStringMap unmarshals a JSON object of strings. Empty input is nil.
// Corrupt JSON is an error so callers do not treat a bad blob as an empty map.
func DecodeStringMap(raw []byte) (map[string]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("decode string map: %w", err)
	}
	return m, nil
}

// OrEmptyStringMap returns m, or an empty map when m is nil.
func OrEmptyStringMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

// executionMode is the stored mode of a run: ExecutionModeManual unless set.
func executionMode(mode string) string {
	if mode == "" {
		return wftypes.ExecutionModeManual
	}
	return mode
}
