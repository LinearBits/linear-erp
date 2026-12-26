package service

import (
	"encoding/json"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var forbiddenApprovalPayloadKeys = []string{
	"approval_token",
	"approval_action",
	"approval_resource_id",
	"approval_amount",
	"approval_discount_pct",
	"requester_user_id",
	"requester_name",
	"decided_by",
	"decided_by_name",
	"decided_at",
	"decision_reason",
	"on_behalf_of",
}

// rejectForbiddenApprovalPayloadWrite blocks client raw_payload mutations on
// POSApproval requests and rejects binding/token/decision keys on any request.
func rejectForbiddenApprovalPayloadWrite(row, data map[string]any) error {
	if strings.EqualFold(strings.TrimSpace(conv.AsString(row["entity_type"])), "POSApproval") {
		return apperr.Forbidden("POS approval payloads cannot be modified directly")
	}
	var payload map[string]any
	switch raw := data["raw_payload"].(type) {
	case nil:
		return nil
	case map[string]any:
		payload = raw
	case string:
		if strings.TrimSpace(raw) == "" {
			return apperr.Validation("raw_payload must be a JSON object")
		}
		if err := json.Unmarshal([]byte(raw), &payload); err != nil || payload == nil {
			return apperr.Validation("raw_payload must be a JSON object")
		}
	case []byte:
		if err := json.Unmarshal(raw, &payload); err != nil || payload == nil {
			return apperr.Validation("raw_payload must be a JSON object")
		}
	case json.RawMessage:
		if err := json.Unmarshal(raw, &payload); err != nil || payload == nil {
			return apperr.Validation("raw_payload must be a JSON object")
		}
	default:
		return apperr.Validation("raw_payload must be a JSON object")
	}
	for _, key := range forbiddenApprovalPayloadKeys {
		if _, exists := payload[key]; exists {
			return apperr.Forbidden("approval payload field " + key + " cannot be modified directly")
		}
	}
	return nil
}

// stripApprovalSecrets removes server-minted approval tokens from generic
// ApprovalWorkflow reads (both top-level and inside raw_payload). Remote
// approval consumers read the token through posRepo directly, never through
// generic entity APIs.
func stripApprovalSecrets(rows ...map[string]any) {
	for _, row := range rows {
		if row == nil {
			continue
		}
		delete(row, "approval_token")
		switch raw := row["raw_payload"].(type) {
		case map[string]any:
			if _, ok := raw["approval_token"]; ok {
				cleaned := maps.Clone(raw)
				delete(cleaned, "approval_token")
				row["raw_payload"] = cleaned
			}
		case string:
			if raw == "" {
				continue
			}
			var decoded map[string]any
			if json.Unmarshal([]byte(raw), &decoded) == nil {
				if _, ok := decoded["approval_token"]; ok {
					delete(decoded, "approval_token")
					if b, err := json.Marshal(decoded); err == nil {
						row["raw_payload"] = string(b)
					}
				}
			}
		case []byte:
			if len(raw) == 0 {
				continue
			}
			var decoded map[string]any
			if json.Unmarshal(raw, &decoded) == nil {
				if _, ok := decoded["approval_token"]; ok {
					delete(decoded, "approval_token")
					if b, err := json.Marshal(decoded); err == nil {
						row["raw_payload"] = b
					}
				}
			}
		case json.RawMessage:
			if len(raw) == 0 {
				continue
			}
			var decoded map[string]any
			if json.Unmarshal(raw, &decoded) == nil {
				if _, ok := decoded["approval_token"]; ok {
					delete(decoded, "approval_token")
					if b, err := json.Marshal(decoded); err == nil {
						row["raw_payload"] = json.RawMessage(b)
					}
				}
			}
		}
	}
}
