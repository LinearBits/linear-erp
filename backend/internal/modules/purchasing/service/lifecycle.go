package service

import (
	"context"
	"errors"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// DomainService runs the purchase order lifecycle (approvePurchaseOrder) and
// the PO metrics.
type DomainService struct {
	deps        pluginkit.ServiceDeps
	repo        types.Repository
	orders      types.Service
	rfqs        *crud.CompositeService
	authz       plugincaps.AuthorizationPort
	budgeting   plugincaps.BudgetingPort
	financePost plugincaps.FinancePostPort
	records     *entityaccess.Service
	logos       *documents.Logos
	// mailer replaces deps.EmailSvc in tests.
	mailer poMailer
	// otherApproverExists is approvalchain.OtherApproverExists (a test
	// replaces it: it reads the role assignments in the transaction).
	otherApproverExists func(ctx context.Context, approvers, requesterIDs []string) (bool, error)
}

func NewDomain(deps pluginkit.ServiceDeps, repo types.Repository, orders types.Service, rfqs *crud.CompositeService) *DomainService {
	s := &DomainService{
		deps:        deps,
		repo:        repo,
		orders:      orders,
		rfqs:        rfqs,
		authz:       pluginkit.AuthorizationFromRegistry(deps.Registry),
		budgeting:   pluginkit.BudgetingFromRegistry(deps.Registry),
		financePost: pluginkit.FinancePostFromRegistry(deps.Registry),
		records:     entityaccess.FromDeps(deps),
		logos:       documents.NewLogos(deps.Config),

		otherApproverExists: approvalchain.OtherApproverExists,
	}
	approvalchain.RegisterOutcome(approvalchain.RecordPurchaseOrder, s.applyChainOutcome)
	return s
}

// purchaseOrderActionPermission is the purchaseorder permission each action
// needs: submitting and sending are edits; deciding on or short-closing an
// order is an approver's call. Cancelling is an edit while the order is not
// yet approved (a buyer withdraws their own draft or submission) and an
// approver's call once it is (cancel re-checks).
var purchaseOrderActionPermission = map[string]string{
	"submit":  plugincaps.ActionEdit,
	"send":    plugincaps.ActionEdit,
	"approve": plugincaps.ActionApprove,
	"reject":  plugincaps.ActionApprove,
	"cancel":  plugincaps.ActionEdit,
	"close":   plugincaps.ActionApprove,
}

// cancelNeedsApprover are the statuses only an approver may cancel from:
// the order was approved (and maybe sent to the supplier).
var cancelNeedsApprover = map[string]bool{"approved": true, "sent": true}

// ApplyPurchaseOrderAction runs one lifecycle action on a stored purchase
// order: the row is locked and transitioned from its stored status, and the
// budget check of an approval commits with it. reason is why, which a rejected
// order keeps.
func (s *DomainService) ApplyPurchaseOrderAction(ctx context.Context, purchaseOrderID, action, reason string) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DomainService.ApplyPurchaseOrderAction")
	defer span.End()
	action = strings.ToLower(strings.TrimSpace(action))
	perm, ok := purchaseOrderActionPermission[action]
	if !ok {
		return nil, apperr.Validation("action must be one of: submit, approve, reject, send, cancel, close")
	}
	if err := s.authz.CheckPermission(ctx, "purchaseorder", perm); err != nil {
		return nil, err
	}
	if strings.TrimSpace(purchaseOrderID) == "" {
		return nil, apperr.Validation("purchase_order_id is required")
	}
	out, err := crud.ApplyEntityActionLocked(ctx, s.deps, crud.ApplyActionConfig{
		EntityName: types.EntityPurchaseOrder,
		CRUD:       s.deps.CRUD,
		Actions: map[string]crud.ActionFunc{
			"submit":  s.submit,
			"approve": s.approve,
			"reject":  s.reject(reason),
			"send":    s.send,
			"cancel":  s.cancel,
			"close":   s.close,
		},
	}, purchaseOrderID, action)
	if err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}
	return out, nil
}

func (s *DomainService) transition(ctx context.Context, data map[string]any, transition entityplugin.LifecycleTransition) error {
	transition.EntityLabel = "purchase order"
	transition.RequiredMessage = "purchase order is required"
	return entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{
		Transition: transition,
		Normalize:  NormalizePurchaseOrderUpdate,
	})
}

// submit sends a draft (or reworked rejected) order for approval.
func (s *DomainService) submit(ctx context.Context, data map[string]any) error {
	if err := s.transition(ctx, data, entityplugin.LifecycleTransition{
		From:           []string{"draft", "rejected"},
		To:             "submitted",
		AlreadyMessage: "purchase order is already submitted",
		FromMessage:    "only draft or rejected purchase orders can be submitted",
	}); err != nil {
		return err
	}
	items, err := s.checkOrderable(ctx, data)
	if err != nil {
		return err
	}
	if err := s.rederiveTotals(ctx, data, items); err != nil {
		return err
	}
	return s.routeByPolicy(ctx, data, items)
}

// routeByPolicy puts a submitted order to the purchasing policy, which refuses
// it, approves it, or leaves it to its approvers.
func (s *DomainService) routeByPolicy(ctx context.Context, data map[string]any, items []map[string]any) error {
	policyCtx, decisions := logicinvoke.WithDecisions(ctx)
	policy, err := s.askPolicy(policyCtx, data, len(items))
	if err != nil {
		return err
	}
	if policy.refused != nil {
		return policy.refused
	}
	data["rejection_reason"] = nil
	if raw, ok := withPolicyNote(data["raw_payload"], policy); ok {
		data["raw_payload"] = raw
	}
	if policy.autoApprove && !policy.requiresRFQ {
		err = s.approveByRule(policyCtx, data, purchasingPOPolicyLogicKey)
	} else {
		err = s.routeForApproval(policyCtx, data, policy)
	}
	if err != nil {
		return err
	}
	keepDecisions(data, decisions)
	return nil
}

// keepDecisions notes on the order which rules of the company decided on it.
func keepDecisions(data map[string]any, decisions *logicinvoke.Decisions) {
	if raw, ok := logicinvoke.PayloadWithDecisions(data["raw_payload"], decisions.List()); ok {
		data["raw_payload"] = raw
	}
}

// rederiveTotals prices a draft order again as it leaves draft: the totals
// its approval is routed on and its budget is charged with follow today's tax
// settings, not those of when its lines were last saved.
func (s *DomainService) rederiveTotals(ctx context.Context, data map[string]any, items []map[string]any) error {
	hooks := purchaseOrderHooks{
		port:    s.deps.CRUD,
		tax:     pluginkit.TaxCalculationFromRegistry(s.deps.Registry),
		catalog: pluginkit.CatalogLookupFromRegistry(s.deps.Registry),
	}
	totals, err := hooks.deriveTotals(ctx, data, items)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		// No tax engine or catalog to price it with: the stored totals stand.
		return nil
	}
	if err != nil {
		return err
	}
	for field, value := range totals {
		data[field] = value
	}
	return nil
}

// approveByRule approves a submitted order that a rule lets through without
// asking anybody. The rule stands as its approver.
func (s *DomainService) approveByRule(ctx context.Context, data map[string]any, logicKey string) error {
	if err := s.approveOrder(ctx, data, approving{mayWait: true}); err != nil {
		return err
	}
	if strings.EqualFold(conv.AsString(data["status"]), "approved") {
		data["approved_by"] = "policy:" + logicKey
	}
	return nil
}

// applyDirectApproval approves an order nobody else has to approve, unless the
// company's own purchasing policy holds it back.
func (s *DomainService) applyDirectApproval(ctx context.Context, data map[string]any) error {
	policyCtx, decisions := logicinvoke.WithDecisions(ctx)
	ask := func(items []map[string]any) error {
		policy, err := s.askPolicy(policyCtx, data, len(items))
		if err != nil || !policy.own {
			return err
		}
		if raw, ok := withPolicyNote(data["raw_payload"], policy); ok {
			data["raw_payload"] = raw
		}
		return policy.refused
	}
	if err := s.approveOrder(policyCtx, data, approving{check: ask, mayWait: true}); err != nil {
		return err
	}
	keepDecisions(data, decisions)
	return nil
}

// approving is how an order comes to be approved.
type approving struct {
	// check, when given, lets its priced lines through or refuses them.
	check func(items []map[string]any) error
	// mayWait is set when nobody else was asked about the order: where the
	// company's budget rule wants an approval the caller may not give, the order
	// waits for somebody who may.
	mayWait bool
	// budgetApproved is set when that approval was just given.
	budgetApproved bool
}

// approveOrder approves a draft or submitted order and charges its derived net
// value against the budget in the same transaction.
func (s *DomainService) approveOrder(ctx context.Context, data map[string]any, how approving) error {
	before := maps.Clone(data)
	fromDraft := strings.EqualFold(strings.TrimSpace(conv.AsString(data["status"])), "draft")
	if err := s.transition(ctx, data, entityplugin.LifecycleTransition{
		From:           []string{"draft", "submitted"},
		To:             "approved",
		TimestampField: "approved_at",
		AlreadyMessage: "purchase order is already approved",
		FromMessage:    "only draft or submitted purchase orders can be approved",
	}); err != nil {
		return err
	}
	if userID := strings.TrimSpace(tenant.FromContext(ctx).UserID); userID != "" {
		data["approved_by"] = userID
	}
	items, err := s.checkOrderable(ctx, data)
	if err != nil {
		return err
	}
	// A submitted order keeps the totals its approvers were routed on.
	if fromDraft {
		if err := s.rederiveTotals(ctx, data, items); err != nil {
			return err
		}
	}
	if how.check != nil {
		if err := how.check(items); err != nil {
			return err
		}
	}
	rate, waits, err := s.checkPurchaseOrderBudget(ctx, data, items, how)
	if err != nil {
		return err
	}
	if waits {
		return s.askForBudget(ctx, data, before)
	}
	if rate > 0 {
		data["exchange_rate"] = rate
	}
	return nil
}

func (s *DomainService) reject(reason string) crud.ActionFunc {
	return func(ctx context.Context, data map[string]any) error {
		if err := s.refusePendingDecision(ctx, data); err != nil {
			return err
		}
		return s.applyRejection(ctx, data, reason)
	}
}

func (s *DomainService) applyRejection(ctx context.Context, data map[string]any, reason string) error {
	if err := s.transition(ctx, data, entityplugin.LifecycleTransition{
		From:           []string{"submitted"},
		To:             "rejected",
		AlreadyMessage: "purchase order is already rejected",
		FromMessage:    "only submitted purchase orders can be rejected",
	}); err != nil {
		return err
	}
	if reason = strings.TrimSpace(reason); reason != "" {
		data["rejection_reason"] = reason
	}
	return nil
}

// send marks an approved order as sent to the supplier.
func (s *DomainService) send(ctx context.Context, data map[string]any) error {
	return s.transition(ctx, data, entityplugin.LifecycleTransition{
		From:           []string{"approved"},
		To:             "sent",
		AlreadyMessage: "purchase order is already sent",
		FromMessage:    "only approved purchase orders can be sent",
	})
}

// cancel cancels an order nothing was received on yet (the statuses with
// receipts are not in From). An approved or sent order is an approver's
// cancel; a draft, submitted or rejected one its editor's.
func (s *DomainService) cancel(ctx context.Context, data map[string]any) error {
	if cancelNeedsApprover[strings.ToLower(conv.AsString(data["status"]))] {
		if err := s.authz.CheckPermission(ctx, "purchaseorder", plugincaps.ActionApprove); err != nil {
			return err
		}
	}
	if err := s.transition(ctx, data, entityplugin.LifecycleTransition{
		From:           []string{"draft", "submitted", "rejected", "approved", "sent"},
		To:             "cancelled",
		AlreadyMessage: "purchase order is already cancelled",
		FromMessage:    "a purchase order with received goods cannot be cancelled; close it instead",
	}); err != nil {
		return err
	}
	if err := reopenRFQOfOrder(ctx, s.deps.CRUD, data); err != nil {
		return err
	}
	// Nobody will decide a cancelled order: its pending approval request goes with it.
	return route.CancelPendingApprovalWorkflow(ctx, s.deps.CRUD, approvalchain.RecordPurchaseOrder, conv.AsString(data["id"]))
}

// close short-closes a partially received order: the rest will not come.
func (s *DomainService) close(ctx context.Context, data map[string]any) error {
	return s.transition(ctx, data, entityplugin.LifecycleTransition{
		From:           []string{"partially_received"},
		To:             "closed",
		AlreadyMessage: "purchase order is already closed",
		FromMessage:    "only partially received purchase orders can be closed",
	})
}

// checkOrderable refuses an order that has no lines, a header discount above
// its lines, or a supplier that is not an active vendor of the company.
func (s *DomainService) checkOrderable(ctx context.Context, po map[string]any) ([]map[string]any, error) {
	items, err := listPurchaseOrderItems(ctx, s.deps.CRUD, conv.AsString(po["id"]))
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, apperr.Validation("add at least one line to the purchase order")
	}
	decimals, err := documentDecimals(ctx, s.deps.CRUD, po, "")
	if err != nil {
		return nil, err
	}
	if err := validatePurchaseOrderLines(items, decimals); err != nil {
		return nil, err
	}
	if err := requireOrderableProducts(ctx, s.deps.CRUD, items); err != nil {
		return nil, err
	}
	var lines float64
	for _, item := range items {
		lines += purchaseOrderLineNet(item, decimals)
	}
	if money.ToMinor(conv.ToFloat64(po["discount_total"]), decimals) > money.ToMinor(lines, decimals) {
		return nil, apperr.Validation("the order discount is larger than its lines")
	}
	supplierID := strings.TrimSpace(conv.AsString(po["supplier_id"]))
	if supplierID == "" {
		return nil, apperr.Validation("choose the supplier of the purchase order")
	}
	vendors, err := pluginkit.ResolveCapability(ctx, s.deps.Registry, pluginkit.VendorLookupCapability)
	if err != nil {
		return nil, err
	}
	vendor, err := vendors.GetVendor(ctx, supplierID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil, apperr.Validation("supplier " + supplierID + " was not found")
		}
		return nil, err
	}
	if vendor == nil || !vendor.Active {
		return nil, apperr.Validation("supplier is not active; activate the vendor first")
	}
	return items, nil
}

// GetPurchaseOrderMetrics returns the caller company's PO KPI aggregates.
func (s *DomainService) GetPurchaseOrderMetrics(ctx context.Context) (*types.PurchaseOrderMetricsSnapshot, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DomainService.GetPurchaseOrderMetrics")
	defer span.End()
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, apperr.Validation("a company is required")
	}
	if s.repo == nil {
		return nil, apperr.ServiceUnavailable("purchasing repository is not initialized")
	}
	return s.repo.AggregatePurchaseOrderMetrics(ctx, scope.TenantID, scope.CompanyID)
}
