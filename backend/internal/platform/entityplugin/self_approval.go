package entityplugin

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RejectSelfApproval returns Forbidden when the caller is the employee or user
// the record belongs to (employee_id / created_by / submitted_by), so nobody
// approves their own expense, timesheet or leave, unless they are the only one
// who could (SoleReviewer). In a transaction, what the caller's API key entered
// counts as theirs too.
func RejectSelfApproval(ctx context.Context, reviewers Reviewers, data map[string]any, label string) error {
	refusal := selfApproval(ctx, data, label)
	if !apperr.IsForbidden(refusal) {
		return refusal
	}
	alone, err := SoleReviewer(ctx, reviewers)
	if err != nil {
		return err
	}
	if alone {
		return nil
	}
	return refusal
}

func selfApproval(ctx context.Context, data map[string]any, label string) error {
	scope := tenant.FromContext(ctx)
	if scope.IsSuperAdmin() {
		return nil
	}
	same := func(a, b string) bool {
		a, b = strings.TrimSpace(a), strings.TrimSpace(b)
		return a != "" && a == b
	}
	if same(scope.EmployeeID, conv.AsString(data["employee_id"])) {
		return apperr.Forbidden("you cannot approve your own " + label)
	}
	if same(scope.UserID, conv.AsString(data["user_id"])) {
		return apperr.Forbidden("you cannot approve your own " + label)
	}
	for _, key := range []string{"created_by", "created_by_id", "submitted_by"} {
		enteredBy := conv.AsString(data[key])
		owner, err := approvalchain.KeyOwner(ctx, enteredBy)
		if err != nil {
			return err
		}
		if same(scope.UserID, enteredBy) || same(scope.UserID, owner) {
			return apperr.Forbidden("you cannot approve a " + label + " you entered; another approver must review it")
		}
	}
	return nil
}

// selfApprovalOwnerKeys identify whose record it is.
var selfApprovalOwnerKeys = []string{"employee_id", "created_by", "created_by_id", "submitted_by", "user_id"}

// RejectSelfApprovalOfStored is RejectSelfApproval against the persisted row:
// a lifecycle action's map carries caller-supplied fields, so a client could
// send someone else's employee_id. The ownership fields in data are pinned to
// the stored values, which also stops an approval from reassigning the record.
func RejectSelfApprovalOfStored(ctx context.Context, reviewers Reviewers, entity string, data map[string]any, label string) error {
	if id := strings.TrimSpace(conv.AsString(data["id"])); id != "" {
		if svc := crud.Get(entity); svc != nil {
			stored, err := svc.Get(ctx, id)
			if err != nil {
				return err
			}
			for _, key := range selfApprovalOwnerKeys {
				if v, ok := stored[key]; ok {
					data[key] = v
				} else {
					delete(data, key)
				}
			}
		}
	}
	return RejectSelfApproval(ctx, reviewers, data, label)
}
