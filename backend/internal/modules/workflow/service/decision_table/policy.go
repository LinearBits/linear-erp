package decision_table

import (
	"encoding/json"
	"strings"
	"time"

	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
)

func normalizeDecisionTableToken(value string) string {
	return strings.TrimSpace(value)
}

func normalizeUpsertDecisionTableRequest(req UpsertDecisionTableRequest) UpsertDecisionTableRequest {
	req.Name = normalizeDecisionTableToken(req.Name)
	req.Description = normalizeDecisionTableToken(req.Description)
	return req
}

// prepareDecisionTableContent returns the JDM to store for a save: the starter
// table when the request carries none, and a validation error when the
// document is not one the engine can load. Unreachable rows and other rule
// findings do not block a draft save; LintTable reports them at validate time.
func prepareDecisionTableContent(logicKey string, content json.RawMessage) ([]byte, error) {
	jdm, err := MarshalDecisionTableContent(content)
	if err != nil {
		return nil, err
	}
	jdm = logicdefaults.ApplyDefaultContent(logicKey, jdm)
	if err := ValidateJDM(jdm); err != nil {
		return nil, err
	}
	return jdm, nil
}

func applyDecisionTableUpdate(existing *DecisionTable, req UpsertDecisionTableRequest, content []byte, now time.Time) {
	req = normalizeUpsertDecisionTableRequest(req)
	if req.Name != "" {
		existing.Name = req.Name
	}
	if req.Description != "" {
		existing.Description = req.Description
	}
	existing.Content = content
	existing.DraftStatus = "draft"
	existing.UpdatedAt = now
}

func normalizeDecisionTableInput(input map[string]any) map[string]any {
	if input == nil {
		return map[string]any{}
	}
	return input
}
