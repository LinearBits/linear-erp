package coderevision

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

func marshalContent(content any) (json.RawMessage, string, error) {
	raw, err := json.Marshal(content)
	if err != nil {
		return nil, "", fmt.Errorf("marshal content: %w", err)
	}
	hash := sha256.Sum256(raw)
	return raw, hex.EncodeToString(hash[:]), nil
}

func resourceTable(resourceType string) (string, bool) {
	switch resourceType {
	case ResourceWorkflow:
		return "workflows", true
	case ResourceTemplate:
		return "templates", true
	case ResourceDecisionTable:
		return "decision_tables", true
	default:
		return "", false
	}
}

func nullable(s string) any {
	return conv.NullIfEmpty(s)
}
