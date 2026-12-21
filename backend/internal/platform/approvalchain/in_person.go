package approvalchain

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// POSApprovalEntity is the entity_type of POS approval requests: the ones a
// cashier sends to a supervisor's device, and the ones a supervisor gives in
// person at the till (RecordInPerson).
const POSApprovalEntity = "POSApproval"

// InPersonApproval is an approval a supervisor gave at the till with a PIN or
// badge, spent by the operation it authorized.
type InPersonApproval struct {
	// Action is the approval action (void_sale, apply_discount, ...).
	Action string
	// ResourceID is what the approval was bound to (sale, session, ...).
	ResourceID string
	Amount     *float64
	// ApproverUserID approved; the caller in ctx asked.
	ApproverUserID string
	// Reference names what was approved for people ("Void INV-00000026").
	Reference string
	Reason    string
}

// RecordInPerson records an in-person approval as a decided POS approval
// request, in ctx's transaction, and publishes approval.decided: an
// approval given at the till leaves the same record, and fires the same
// workflow trigger, as one decided from the approvals inbox. The signed
// approval token the operation just spent is the authority, so the row is
// written directly rather than through the generic approval CRUD (which only
// lets an approver move a pending request).
func RecordInPerson(ctx context.Context, a InPersonApproval, now time.Time) error {
	action := strings.TrimSpace(a.Action)
	if action == "" || strings.TrimSpace(a.ApproverUserID) == "" {
		return nil
	}
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return fmt.Errorf("record in-person approval %s: no transaction", action)
	}
	scope := tenant.FromContext(ctx)
	decidedAt := now.UTC().Format(time.RFC3339)
	entry := map[string]any{
		HistoryDecisionKey: StatusApproved,
		HistoryUserKey:     a.ApproverUserID,
		HistoryAtKey:       decidedAt,
		"channel":          "in_person",
	}
	if reason := strings.TrimSpace(a.Reason); reason != "" {
		entry[HistoryReasonKey] = reason
	}
	history, err := json.Marshal([]map[string]any{entry})
	if err != nil {
		return fmt.Errorf("encode in-person approval: %w", err)
	}
	reference := strings.TrimSpace(a.Reference)
	if reference == "" {
		reference = approval.ActionName(action)
	}
	binding := map[string]any{"action": action, "resource_id": strings.TrimSpace(a.ResourceID)}
	raw := map[string]any{
		"workflow_name": "POS Auth: " + action,
		"channel":       "in_person",
		"action":        action,
		"resource_id":   strings.TrimSpace(a.ResourceID),
		"reference":     reference,
		"binding":       binding,
		"metadata":      map[string]any{"action": action, "requested_by": scope.UserID, "cashier_id": scope.UserID},
		"decided_by":    a.ApproverUserID,
		"decided_at":    decidedAt,
	}
	if a.Amount != nil {
		binding["amount"] = *a.Amount
		raw["amount"] = *a.Amount
	}
	id := uuid.New().String()
	encoded, err := json.Marshal(raw)
	if err != nil {
		return fmt.Errorf("encode in-person approval: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO approval_workflows
			(id, tenant_id, company_id, entity_type, entity_id, status, approvals, raw_payload, created_by_id, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $1, $5, $6::jsonb, $7::jsonb, NULLIF($8, ''), NULLIF($8, ''), $9, $9)`,
		id, scope.TenantID, scope.CompanyID, POSApprovalEntity, StatusApproved, string(history), string(encoded), scope.UserID, now.UTC(),
	); err != nil {
		return fmt.Errorf("record in-person approval %s: %w", action, err)
	}
	return PublishDecided(ctx, map[string]any{
		"id":          id,
		"entity_type": POSApprovalEntity,
		"entity_id":   id,
		"status":      StatusApproved,
		HistoryField:  json.RawMessage(history),
		"raw_payload": raw,
	})
}
