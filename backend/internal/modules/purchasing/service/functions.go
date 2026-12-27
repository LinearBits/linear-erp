package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// purchaseOrderActionRequest is approvePurchaseOrder's payload.
type purchaseOrderActionRequest struct {
	PurchaseOrderID string `json:"purchase_order_id"`
	// Action is submit, approve, reject, send, cancel or close.
	Action   string `json:"action"`
	Comments string `json:"comments"`
}

// RegisterFunctions wires the purchase order lifecycle and metrics functions.
// Goods are received against an order by receiving's receivePurchaseOrder.
func RegisterFunctions(registry *functions.Registry, svc *DomainService) {
	functions.RegisterTyped(registry, "approvePurchaseOrder",
		func(ctx context.Context, req purchaseOrderActionRequest) (map[string]any, error) {
			ctx, budgetWarnings := withBudgetWarnings(ctx)
			po, err := svc.ApplyPurchaseOrderAction(ctx, req.PurchaseOrderID, req.Action, req.Comments)
			if err != nil {
				return nil, err
			}
			status := strings.ToLower(conv.AsString(po["status"]))
			msg := "Purchase order " + strings.ReplaceAll(status, "_", " ")
			if strings.EqualFold(strings.TrimSpace(req.Action), "approve") && status == "submitted" {
				// The routing named another approver: approving submitted it.
				msg = "Purchase order sent for approval"
			}
			if action := strings.ToLower(strings.TrimSpace(req.Action)); action == "submit" || action == "approve" {
				msg += policyRemark(po)
			}
			if c := strings.TrimSpace(req.Comments); c != "" {
				msg += ": " + c
			}
			out := map[string]any{
				"success":        true,
				"message":        msg,
				"purchase_order": po,
			}
			if len(*budgetWarnings) > 0 {
				out["budget_warnings"] = *budgetWarnings
			}
			return out, nil
		},
		// Every action is at least an edit; each checks its own permission
		// (edit or approve) again.
		functions.WithPermission("purchaseorder", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{
			Entity: "purchaseOrder", IDKey: "purchase_order_id", ReasonKey: "comments",
			ActionKey: "action", Actions: []string{"submit", "approve", "reject", "send", "cancel", "close"},
		}),
	)
	functions.RegisterTyped(registry, "getPurchaseOrderPdf", svc.GetPurchaseOrderPDF,
		functions.WithPermission("purchaseorder", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	// emailPurchaseOrder sends an approved order to its supplier (and marks
	// it sent); the service checks purchaseorder:edit.
	functions.RegisterTyped(registry, "emailPurchaseOrder", svc.EmailPurchaseOrder,
		functions.WithPermission("purchaseorder", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "purchaseOrder", IDKey: "purchase_order_id"}),
	)
	// getPurchaseOrderApproveOutcomes tells the approve control what approving
	// each order does for the caller (approve, submit or pending).
	functions.RegisterTyped(registry, "getPurchaseOrderApproveOutcomes",
		func(ctx context.Context, req struct {
			PurchaseOrderIDs []string `json:"purchase_order_ids"`
		}) (map[string]any, error) {
			outcomes, err := svc.ApproveOutcome(ctx, req.PurchaseOrderIDs)
			if err != nil {
				return nil, err
			}
			return map[string]any{"outcomes": outcomes}, nil
		},
		functions.WithPermission("purchaseorder", plugincaps.ActionApprove),
		functions.WithReadOnly(),
	)
	// awardRfq raises the purchase order, so it also needs purchaseorder:create.
	functions.RegisterTyped(registry, "awardRfq", func(ctx context.Context, req AwardRFQRequest) (*AwardRFQResult, error) {
		return svc.AwardRFQ(ctx, req)
	}, functions.WithPermission("rfq", plugincaps.ActionEdit))
	// getReorderPlan is what to move and what to buy; draftReorderOrders drafts
	// it. The service holds a role to its branches.
	functions.RegisterTyped(registry, "getReorderPlan",
		func(ctx context.Context, _ struct{}) (*types.ReorderPlan, error) { return svc.GetReorderPlan(ctx) },
		functions.WithPermission("purchaseorder", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(registry, "draftReorderOrders", svc.DraftReorder,
		functions.WithPermission("purchaseorder", plugincaps.ActionCreate),
	)
	// A role held to its branches orders only their requests.
	functions.RegisterTyped(registry, "orderPurchaseRequest", svc.OrderPurchaseRequest,
		functions.WithPermission("purchaseorder", plugincaps.ActionCreate),
		functions.WithRecord(types.EntityPurchaseRequest, "purchase_request_id"),
	)
	// Cancelling one's own request takes edit; the service asks for approve
	// for anything else.
	functions.RegisterTyped(registry, "decidePurchaseRequest", svc.DecidePurchaseRequest,
		functions.WithPermission("purchaserequest", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{
			Entity: "purchaseRequest", IDKey: "purchase_request_id", ReasonKey: "reason",
			ActionKey: "action", Actions: []string{"decline", "cancel", "reopen"},
		}),
	)
	functions.RegisterTyped(registry, "getPurchaseOrderMetrics",
		func(ctx context.Context, _ struct{}) (map[string]any, error) {
			snap, err := svc.GetPurchaseOrderMetrics(ctx)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"total_count":    snap.TotalCount,
				"approved_count": snap.ApprovedCount,
				"pending_count":  snap.PendingCount,
				"total_amount":   snap.TotalAmount,
				// Orders are in their own currencies: the list shows a total per
				// currency instead of adding them up.
				"amounts_by_currency": snap.AmountsByCurrency,
			}, nil
		},
		functions.WithPermission("purchaseorder", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
}
