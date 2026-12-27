package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// routeForApproval routes a submitted order. An active approval chain
// covering the order routes it through the chain's stages; otherwise the
// published approval rule (approval.route, which carries the purchase order
// rows) names its approver, or approves it outright. Either way the
// approval request is created with the order, its approvers decide it in the
// Approvals inbox, and their decision moves the order (applyChainOutcome). They
// also read what the company's own purchasing policy said of the order.
func (s *DomainService) routeForApproval(ctx context.Context, data map[string]any, policy poPolicyResult) error {
	scope := tenant.FromContext(ctx)
	amount, err := s.approvalAmount(ctx, data)
	if err != nil {
		return err
	}
	reference := conv.AsString(data["order_number"])
	if policy.own {
		reference += policy.because()
	}
	routed, err := route.SubmitEntityApproval(ctx, s.deps.CRUD, approvalchain.RecordPurchaseOrder, conv.AsString(data["id"]),
		reference, amount, scope.Role)
	if err != nil {
		return err
	}
	if conv.AsString(routed["status"]) != approvalchain.StatusApproved {
		return nil
	}
	// The rules approve the order outright: nobody is asked, and the policy
	// is recorded as its approver.
	if err := s.applyApproval(ctx, data); err != nil {
		return err
	}
	data["approved_by"] = purchaseOrderPolicyApprover
	return nil
}

// purchaseOrderPolicyApprover is approved_by of an order the approval rules
// approved without asking anyone.
const purchaseOrderPolicyApprover = "policy:" + route.ApprovalRouteLogicKey

// What a direct approve of an order does (ApproveOutcome).
const (
	// ApproveOutcomeApprove: the caller approves the order now.
	ApproveOutcomeApprove = "approve"
	// ApproveOutcomeSubmit: someone else must approve it, so approving
	// submits it for approval.
	ApproveOutcomeSubmit = "submit"
	// ApproveOutcomePending: it waits for its approvers in the Approvals inbox.
	ApproveOutcomePending = "pending"
)

// approve is a direct approval of a draft or submitted order. It obeys the
// routing a submission follows: when the rules approve the order outright,
// or the caller is a company administrator nobody else could approve it for,
// the order is approved now; when the routing names another approver,
// approving submits the order for approval instead. Either way the company's
// own purchasing policy can hold it back. An order waiting for its approval
// request is decided in the Approvals inbox, never here.
func (s *DomainService) approve(ctx context.Context, data map[string]any) error {
	switch strings.ToLower(conv.AsString(data["status"])) {
	case "draft", "submitted":
	default:
		// Says why the order cannot be approved.
		return s.applyApproval(ctx, data)
	}
	outcome, err := s.approveOutcome(ctx, data, true)
	if err != nil {
		return err
	}
	switch outcome {
	case ApproveOutcomePending:
		return errWaitingForApprovers()
	case ApproveOutcomeSubmit:
		if strings.EqualFold(conv.AsString(data["status"]), "submitted") {
			// A submitted order no request waits for (it lost its request) is
			// routed again.
			items, err := s.checkOrderable(ctx, data)
			if err != nil {
				return err
			}
			return s.routeByPolicy(ctx, data, items)
		}
		return s.submit(ctx, data)
	}
	return s.applyDirectApproval(ctx, data)
}

func errWaitingForApprovers() error {
	return apperr.Conflict("This purchase order is waiting for approval. Its approvers decide it in the Approvals inbox.")
}

// ApproveOutcome reports what a direct approve of each listed order would do
// for the caller (ApproveOutcome* by order id), so the approve control can say
// so. Orders past approval are left out. Nothing is written: the routing runs
// in a transaction that is rolled back.
func (s *DomainService) ApproveOutcome(ctx context.Context, purchaseOrderIDs []string) (map[string]string, error) {
	if err := s.authz.CheckPermission(ctx, "purchaseorder", plugincaps.ActionApprove); err != nil {
		return nil, err
	}
	if len(purchaseOrderIDs) > maxApproveOutcomeOrders {
		return nil, apperr.Validation(fmt.Sprintf("at most %d purchase orders at a time", maxApproveOutcomeOrders))
	}
	out := make(map[string]string, len(purchaseOrderIDs))
	err := s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		for _, id := range purchaseOrderIDs {
			id = strings.TrimSpace(id)
			if id == "" || out[id] != "" {
				continue
			}
			po, err := s.deps.CRUD.Get(txCtx, types.EntityPurchaseOrder, id)
			if err != nil {
				if apperr.IsNotFound(err) {
					continue
				}
				return err
			}
			switch strings.ToLower(conv.AsString(po["status"])) {
			case "draft", "submitted":
			default:
				continue
			}
			// A preview: the pending request is read without locking it.
			outcome, err := s.approveOutcome(txCtx, po, false)
			if err != nil {
				return err
			}
			out[id] = outcome
		}
		return errRollbackPreview
	})
	if err != nil && !errors.Is(err, errRollbackPreview) {
		return nil, err
	}
	return out, nil
}

// maxApproveOutcomeOrders bounds one ApproveOutcome call (a page of orders).
const maxApproveOutcomeOrders = 100

var errRollbackPreview = errors.New("approve outcome preview: roll back")

// approveOutcome decides what a direct approve of the order does for the
// caller, inside the caller's transaction. lock holds the order's pending
// request until the transaction ends (an approve that will act on it); a
// preview reads it unlocked.
func (s *DomainService) approveOutcome(ctx context.Context, data map[string]any, lock bool) (string, error) {
	readPending := route.PendingApprovalWorkflow
	if lock {
		readPending = route.LockedPendingApprovalWorkflow
	}
	pending, err := readPending(ctx, s.deps.CRUD, approvalchain.RecordPurchaseOrder, conv.AsString(data["id"]))
	if err != nil {
		return "", err
	}
	if pending != nil {
		return ApproveOutcomePending, nil
	}
	stages, err := s.approverStages(ctx, data)
	if err != nil {
		return "", err
	}
	if len(stages) == 0 {
		return ApproveOutcomeApprove, nil
	}
	alone, err := s.callerApprovesAlone(ctx, stages)
	if err != nil {
		return "", err
	}
	if alone {
		return ApproveOutcomeApprove, nil
	}
	return ApproveOutcomeSubmit, nil
}

// approverStages lists, stage by stage, the approvers (required_approvers
// tokens) a submission of the order would wait for: the stages of the active
// chain covering it, or the approvers the approval rules name (with the
// company administrators). It is empty when the rules approve the order
// outright.
func (s *DomainService) approverStages(ctx context.Context, data map[string]any) ([][]string, error) {
	// The amount the submission is routed on (routeForApproval).
	amount, err := s.approvalAmount(ctx, data)
	if err != nil {
		return nil, err
	}
	chain, err := approvalchain.Match(ctx, s.deps.CRUD, approvalchain.RecordPurchaseOrder, amount)
	if err != nil {
		return nil, err
	}
	if chain != nil {
		stages := make([][]string, 0, len(chain.Stages))
		for _, stage := range chain.Stages {
			stages = append(stages, []string{stage.Approver.Token()})
		}
		return stages, nil
	}
	// A preview: the rule is read, no process run is started.
	routed := route.PreviewApprovalRoute(ctx, approvalchain.RecordPurchaseOrder, conv.AsString(data["id"]), amount, tenant.FromContext(ctx).Role)
	if routed.AutoApprove {
		return nil, nil
	}
	return [][]string{approvalchain.WithAdminApprover(routed.ApproverChain)}, nil
}

// callerApprovesAlone reports whether the caller may approve an order those
// stages would route without asking anyone: they administer the company, are
// an approver of every stage, and nobody else is. It is the rule an approval
// request's requester decides it by (CanSelfApprove), applied before any
// request exists.
func (s *DomainService) callerApprovesAlone(ctx context.Context, stages [][]string) (bool, error) {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.UserID) == "" || !scope.HasRole(approvalchain.IsAdminRole) {
		return false, nil
	}
	for _, approvers := range stages {
		if !slices.ContainsFunc(approvers, func(token string) bool {
			if id, ok := strings.CutPrefix(strings.TrimSpace(token), "user:"); ok {
				return strings.TrimSpace(id) == scope.UserID
			}
			return approvalchain.RoleSatisfies(token, scope.RoleNames()...)
		}) {
			return false, nil
		}
		others, err := s.otherApproverExists(ctx, approvers, []string{scope.UserID})
		if err != nil || others {
			return false, err
		}
	}
	return true, nil
}

// refusePendingDecision refuses a direct decision on an order that waits for
// its approval request: its approvers decide it in the Approvals inbox.
func (s *DomainService) refusePendingDecision(ctx context.Context, data map[string]any) error {
	pending, err := route.LockedPendingApprovalWorkflow(ctx, s.deps.CRUD, approvalchain.RecordPurchaseOrder, conv.AsString(data["id"]))
	if err != nil {
		return err
	}
	if pending != nil {
		return errWaitingForApprovers()
	}
	return nil
}

// applyChainOutcome moves an order whose approval chain request just closed:
// approved by the chain's last stage, or sent back with the approver's
// reason. It runs in the transaction that records the decision; the chain's
// approvers are the authority, so no purchase order permission is asked.
func (s *DomainService) applyChainOutcome(ctx context.Context, purchaseOrderID, decision, reason string) error {
	actions := map[string]crud.ActionFunc{
		approvalchain.StatusApproved: s.applyApproval,
		approvalchain.StatusRejected: func(ctx context.Context, data map[string]any) error {
			if err := s.applyRejection(ctx, data); err != nil {
				return err
			}
			data["rejection_reason"] = strings.TrimSpace(reason)
			return nil
		},
	}
	_, err := crud.ApplyEntityActionLocked(ctx, s.deps, crud.ApplyActionConfig{
		EntityName: types.EntityPurchaseOrder,
		CRUD:       s.deps.CRUD,
		Actions:    actions,
	}, purchaseOrderID, decision)
	return err
}

// approvalAmount is the order's total in the company's base currency, which
// approval chains' and rules' amounts are kept in (as budgets are): a
// foreign-currency order is converted at today's rate. Without finance there
// is no rate, and the order's own total is used.
func (s *DomainService) approvalAmount(ctx context.Context, data map[string]any) (float64, error) {
	total := conv.ToFloat64(data["total"])
	currency := strings.TrimSpace(conv.AsString(data["currency"]))
	if currency == "" || total == 0 {
		return total, nil
	}
	companyID := strings.TrimSpace(conv.AsString(data["company_id"]))
	fx, err := s.financePost.BaseCurrencyRate(ctx, plugincaps.BaseCurrencyRateRequest{
		TenantID:  strings.TrimSpace(conv.AsString(data["tenant_id"])),
		CompanyID: companyID,
		Currency:  currency,
		Date:      companyday.Date(s.deps.Now(ctx), companyday.Location(ctx, s.deps.CRUD, companyID)),
		Label:     "Purchase order " + conv.AsString(data["order_number"]),
	})
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return total, nil
	}
	if err != nil {
		return 0, err
	}
	if !fx.Foreign || fx.Rate <= 0 {
		return total, nil
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, companyID)
	if err != nil {
		return 0, err
	}
	return money.Round(total*fx.Rate, decimals), nil
}
