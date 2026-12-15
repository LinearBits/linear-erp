package service

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// pendingApprovalsMaxIDs bounds one getPendingApprovals call: a page of a
// record list.
const pendingApprovalsMaxIDs = 100

// approvalRecordEntities is the entity each approval record type is about.
var approvalRecordEntities = map[string]string{
	approvalchain.RecordPurchaseOrder:       "PurchaseOrder",
	approvalchain.RecordExpense:             "Expense",
	approvalchain.RecordLeaveRequest:        "LeaveRequest",
	approvalchain.RecordPayrollRun:          "PayrollRun",
	approvalchain.RecordStockCount:          "StockCount",
	approvalchain.RecordStockAdjustment:     "StockAdjustment",
	approvalchain.RecordTimesheet:           "Timesheet",
	approvalchain.RecordSalesOrder:          "SalesOrder",
	approvalchain.RecordCustomerCreditLimit: "Customer",
	approvalchain.RecordJournalEntry:        "JournalEntry",
	approvalchain.RecordBudget:              "Budget",
	approvalchain.RecordSupplierBill:        "Invoice",
	approvalchain.RecordSupplierPayment:     "Payment",
	approvalchain.RecordCustomerRefund:      "Payment",
}

// pendingApprovalsRequest is getPendingApprovals' payload: records of one
// approval record type (leave_request, timesheet, …).
type pendingApprovalsRequest struct {
	RecordType string   `json:"record_type"`
	RecordIDs  []string `json:"record_ids"`
}

// pendingApproval is a record waiting for its approval request.
type pendingApproval struct {
	RecordID   string `json:"record_id"`
	ApprovalID string `json:"approval_id"`
	// RequestedByMe: the caller sent the request or entered the record.
	RequestedByMe bool `json:"requested_by_me"`
	// CanDecide: the caller decides the request now (the chain stage it
	// waits at, or the approver roles a rule named), by the rules a decision
	// is checked with.
	CanDecide bool `json:"can_decide"`
}

type pendingApprovals struct {
	Items []pendingApproval `json:"items"`
}

// pendingApprovalStore is the read getPendingApprovals makes.
type pendingApprovalStore interface {
	ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error)
}

type pendingApprovalReader struct {
	authz plugincaps.AuthorizationPort
	tx    db.TxManager
	store pendingApprovalStore
}

// RegisterPendingApprovals registers getPendingApprovals: which records of a
// page wait for an approval request. While one waits, the record's own
// decisions (approve, reject, issue, complete…) are refused, its approvers
// decide it in the Approvals inbox, so a record screen hides those and links
// to the request instead. One read per page answers every record on it. Only
// records the caller may see are answered (the entity's view permission and
// data scope), and of the request only its id, whether the caller sent it,
// and whether the caller decides it now.
func RegisterPendingApprovals(registry *functions.Registry, authz plugincaps.AuthorizationPort, tx db.TxManager, store pendingApprovalStore) {
	reader := pendingApprovalReader{authz: authz, tx: tx, store: store}
	functions.RegisterTyped(registry, "getPendingApprovals", reader.read,
		functions.WithAllowAll(), functions.WithReadOnly())
}

func (r pendingApprovalReader) read(ctx context.Context, req pendingApprovalsRequest) (pendingApprovals, error) {
	out := pendingApprovals{Items: []pendingApproval{}}
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() || strings.TrimSpace(scope.UserID) == "" || strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.CompanyID) == "" {
		return out, apperr.Unauthorized("sign in to a company to see what waits for approval")
	}
	if r.authz == nil || r.tx == nil || r.store == nil {
		return out, apperr.ServiceUnavailable("approval requests are not available")
	}
	recordType := strings.ToLower(strings.TrimSpace(req.RecordType))
	entity, ok := approvalRecordEntities[recordType]
	if !ok {
		return out, apperr.Validation("choose what the records are: " + strings.Join(approvalchain.RecordTypes, " or "))
	}
	ids := compactRecordIDs(req.RecordIDs)
	if len(ids) > pendingApprovalsMaxIDs {
		return out, apperr.Validation(fmt.Sprintf("ask about at most %d records at a time", pendingApprovalsMaxIDs))
	}
	if len(ids) == 0 {
		return out, nil
	}
	if err := plugincaps.CheckEntityPermission(ctx, r.authz, entity, plugincaps.ActionView); err != nil {
		return out, err
	}
	mayApprove := r.authz.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "approvalworkflow", plugincaps.ActionApprove) == nil
	// Deciding who may decide a chain stage reads role assignments in a transaction.
	err := r.tx.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		visible, err := r.visibleRecords(txCtx, scope, entity, ids)
		if err != nil || len(visible) == 0 {
			return err
		}
		requests, err := r.store.ListData(txCtx, approvalchain.RequestEntity, map[string]any{
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
			"entity_type": recordType, "entity_id": map[string]any{"$in": visible},
			"status": approvalchain.StatusPending, "__skip_total": true,
		}, int32(len(visible)), 0)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, request := range requests {
			recordID := conv.AsString(request["entity_id"])
			if recordID == "" || seen[recordID] {
				continue
			}
			seen[recordID] = true
			item := pendingApproval{
				RecordID:      recordID,
				ApprovalID:    conv.AsString(request["id"]),
				RequestedByMe: requestedBy(request, scope.UserID),
			}
			if mayApprove {
				if item.CanDecide, err = decidesNow(txCtx, scope, request); err != nil {
					return err
				}
			}
			out.Items = append(out.Items, item)
		}
		return nil
	})
	if err != nil {
		return pendingApprovals{Items: []pendingApproval{}}, err
	}
	return out, nil
}

// visibleRecords returns those of ids the caller's data scope shows in entity.
func (r pendingApprovalReader) visibleRecords(ctx context.Context, scope tenant.Scope, entity string, ids []string) ([]string, error) {
	filters := r.authz.ApplyDataScopeToFilters(ctx, entity, map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"id": map[string]any{"$in": ids}, "__fields": []string{"id"}, "__skip_total": true,
	})
	rows, err := r.store.ListData(ctx, entity, filters, int32(len(ids)), 0)
	if err != nil {
		return nil, err
	}
	visible := make([]string, 0, len(rows))
	for _, row := range rows {
		if id := conv.AsString(row["id"]); id != "" {
			visible = append(visible, id)
		}
	}
	return visible, nil
}

// decidesNow reports whether the caller decides the pending request now, by
// the rules a decision is checked with: an approver of the chain stage it
// waits at, or of a role the approval.route rule named; never its requester,
// unless nobody else can decide it.
func decidesNow(ctx context.Context, scope tenant.Scope, request map[string]any) (bool, error) {
	if tenant.IsPlatformAdminRole(scope.Role) {
		// A platform admin decides only under break-glass, never from a list.
		return false, nil
	}
	if approvalchain.IsChainRequest(request) {
		actor, err := approvalchain.DecidingActor(ctx, request)
		if err != nil {
			return false, err
		}
		// A stage that cannot be read decides nothing either.
		return approvalchain.Authorize(request, actor) == nil, nil
	}
	if route.IsRequester(request, scope.UserID) {
		return route.CanSelfApprove(ctx, request, scope.Role, scope.BaseRoleType)
	}
	approvers := route.RequiredApproverRoles(request)
	if len(approvers) == 0 {
		role := strings.ToLower(strings.TrimSpace(scope.Role))
		return role == "tenant_admin" || role == "admin", nil
	}
	return slices.ContainsFunc(approvers, func(required string) bool {
		return approvalchain.RoleSatisfies(required, scope.Role, scope.BaseRoleType)
	}), nil
}

func compactRecordIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}
