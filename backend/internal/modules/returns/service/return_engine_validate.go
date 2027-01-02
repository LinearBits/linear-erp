package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const returnAmountColumnLimit = 10_000_000_000 // returns NUMERIC(14,4)

// saleStatusReturnable reports whether a sale with this status took the
// customer's money, so its goods can be returned. Parked/pending/draft sales
// never collected payment; voided and cancelled ones were already reversed.
func saleStatusReturnable(status string) bool {
	switch normalizeStatus(status) {
	case "completed", "partially_refunded", "refunded":
		return true
	}
	return false
}

func normalizeStatus(status string) string {
	return strings.ToLower(strings.TrimSpace(status))
}

func validReturnQuantity(quantity float64) bool {
	return quantity > 0 && !math.IsInf(quantity, 0)
}

func invalidReturn(saleID, code, reason string) *plugincaps.ValidateReturnResponse {
	return &plugincaps.ValidateReturnResponse{Valid: false, SaleID: saleID, ReasonCode: code, Reason: reason}
}

func (e *ReturnEngine) ValidateReturn(ctx context.Context, req plugincaps.ValidateReturnRequest) (*plugincaps.ValidateReturnResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "returns.ReturnEngine.ValidateReturn")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}

	saleID := strings.TrimSpace(req.SaleID)
	if saleID == "" {
		return nil, apperr.Validation("sale_id is required")
	}

	if len(req.Items) == 0 {
		return nil, apperr.Validation("items array is required")
	}
	if !(req.RestockingFeePercent >= 0 && req.RestockingFeePercent <= maxRestockingFeePercent) {
		return nil, apperr.Validation("restocking_fee_percent must be between 0 and 100")
	}
	req.Items = append([]plugincaps.ReturnItemItem(nil), req.Items...)
	for i := range req.Items {
		req.Items[i].ProductID = strings.TrimSpace(req.Items[i].ProductID)
		req.Items[i].VariantID = strings.TrimSpace(req.Items[i].VariantID)
	}

	reason := canonicalReturnReason(req.Reason)

	sale, err := e.salesLookup.GetSale(ctx, resolved.TenantID, resolved.CompanyID, saleID)
	if err != nil {
		return nil, err
	}
	if sale == nil {
		return nil, apperr.NotFound("sale", saleID)
	}

	saleStatus := crud.Stringify(sale["status"])
	if !saleStatusReturnable(saleStatus) {
		return invalidReturn(saleID, plugincaps.ReturnRefusalSaleNotReturnable,
			fmt.Sprintf("sale is %s and cannot be returned", normalizeStatus(saleStatus))), nil
	}

	saleDate := strings.TrimSpace(crud.Stringify(sale["sale_date"]))
	if saleDate == "" {
		saleDate = crud.Stringify(sale["created_at"])
	}
	if strings.TrimSpace(saleDate) == "" {
		return invalidReturn(saleID, plugincaps.ReturnRefusalWindowExpired,
			"sale has no transaction date; return window cannot be verified"), nil
	}
	loc := e.companyLocation(ctx, resolved.CompanyID)
	t, parseErr := parseSaleInstantForReturnWindow(saleDate, loc)
	if parseErr != nil {
		return nil, apperr.Validation("cannot parse sale date for return window: " + saleDate)
	}
	now := time.Now()
	if e.now != nil {
		now = e.now()
	}
	// An offline return's window runs to when its terminal queued it.
	returnedAt := now
	if req.AsOf != nil && !req.AsOf.IsZero() && req.AsOf.Before(now) {
		returnedAt = *req.AsOf
	}
	saleAgeDays := max(calendarDaysBetween(t, returnedAt, loc), 0)

	// Refunds are in the sale's currency and round to its minor units.
	decimals := money.Decimals(crud.Stringify(sale["currency"]))
	openLines, err := openSaleLines(sale, decimals)
	if err != nil {
		return nil, err
	}
	if len(openLines) == 0 {
		return invalidReturn(saleID, plugincaps.ReturnRefusalInvalidItems, "sale has no line items to return"), nil
	}
	if priorErr := e.applyPriorReturnsToOpenLines(ctx, openLines, resolved.TenantID, resolved.CompanyID, saleID); priorErr != nil {
		return nil, priorErr
	}

	// The store's return policy is its published return-policy logic (window,
	// reasons, restocking fee), which reads the company's Settings → POS return
	// window and change-of-mind fee as inputs; without a rule the same two
	// settings apply here. Either way a supervisor may override the window.
	rules, err := e.returnSettings(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	estimatedReturnValue := estimateReturnPreTaxValue(req.Items, openLines, decimals)
	asking := runner.ForRecord(possettings.WithContext(ctx, rules), "Sale", saleID)
	policy := e.policy.EvaluateReturnPolicy(asking, saleAgeDays, reason, len(req.Items), estimatedReturnValue)
	returnWindowDays := rules.ReturnWindowDays
	windowOverriddenBy := ""
	if policy.UsedLogic {
		if !policy.Allowed {
			// A rule that refuses this sale only for its age (it allows the
			// same return on the last day of the company's return window) is
			// a window refusal: a supervisor may override it, as on the
			// settings path. Any other refusal is the store's policy.
			inWindow := policy
			if saleAgeDays > 0 {
				probeDay := rules.ReturnWindowDays
				if saleAgeDays <= probeDay {
					probeDay = 0
				}
				inWindow = e.policy.EvaluateReturnPolicy(runner.OnlyAsking(asking), probeDay, reason, len(req.Items), estimatedReturnValue)
			}
			if !inWindow.UsedLogic || !inWindow.Allowed {
				rejectReason := policy.RejectionReason
				if rejectReason == "" {
					rejectReason = "Return is not allowed by store policy"
				}
				return invalidReturn(saleID, plugincaps.ReturnRefusalPolicy, rejectReason), nil
			}
			var refusal *plugincaps.ValidateReturnResponse
			expired := returnWindowExpired(rules.ReturnWindowDays)
			if policy.Own && policy.RejectionReason != "" {
				expired = strings.TrimRight(policy.RejectionReason, ".")
			}
			returnWindowDays, windowOverriddenBy, refusal, err = e.overrideReturnWindow(ctx, req, resolved, saleID, saleAgeDays, now, rules.ReturnWindowDays, expired)
			if err != nil || refusal != nil {
				return refusal, err
			}
			feePct := max(policy.RestockingFeePct, inWindow.RestockingFeePct)
			policy = inWindow
			policy.RestockingFeePct = feePct
		}
	} else {
		returnWindowDays = rules.ReturnWindowDays
		policy.RestockingFeePct = changeOfMindFeePct(rules, reason, saleAgeDays)
		if saleAgeDays > returnWindowDays {
			var refusal *plugincaps.ValidateReturnResponse
			returnWindowDays, windowOverriddenBy, refusal, err = e.overrideReturnWindow(ctx, req, resolved, saleID, saleAgeDays, now, returnWindowDays, returnWindowExpired(returnWindowDays))
			if err != nil || refusal != nil {
				return refusal, err
			}
		}
	}

	restockingFeePct, err := e.effectiveRestockingFeePct(ctx, req, policy, resolved)
	if err != nil {
		return nil, err
	}

	validatedItems, issues := allocateReturnItems(req.Items, openLines, restockingFeePct, decimals)
	if len(issues) > 0 {
		out := invalidReturn(saleID, plugincaps.ReturnRefusalInvalidItems, "one or more items failed validation")
		out.Issues = issues
		return out, nil
	}
	if len(validatedItems) == 0 {
		return invalidReturn(saleID, plugincaps.ReturnRefusalInvalidItems, "no return line items passed validation"), nil
	}

	// Totals are the sums of the rounded lines, so per-line postings always
	// add up to what the customer is paid.
	var totalRefund, totalFee, subtotal, taxRefund, netRefund float64
	for _, it := range validatedItems {
		totalRefund += it.LineRefund
		totalFee += it.RestockingFee
		subtotal += it.Subtotal
		taxRefund += it.Tax
		netRefund += it.NetRefund
	}
	for _, amount := range []float64{totalRefund, totalFee, subtotal, taxRefund, netRefund} {
		minor, ok := money.ToMinorChecked(amount, decimals)
		if !ok || math.Abs(money.FromMinor(minor, decimals)) >= returnAmountColumnLimit {
			return nil, apperr.Validation("return total exceeds the supported range")
		}
	}
	netRefund = money.Round(netRefund, decimals)

	if !req.SkipRefundAuthority {
		limits, limErr := e.authz.CheckPermissionWithLimits(ctx, "return", plugincaps.ActionCreate)
		if limErr != nil {
			return nil, limErr
		}
		if !limits.CanRefund {
			return invalidReturn(saleID, plugincaps.ReturnRefusalNotPermitted, "your role does not have permission to process refunds"), nil
		}
		if limits.MaxRefundAmount > 0 {
			prior := salePriorRefundAmount(sale)
			if over, ok := money.CompareRounded(netRefund+prior, limits.MaxRefundAmount, decimals); !ok || over > 0 {
				return invalidReturn(saleID, plugincaps.ReturnRefusalLimitExceeded,
					fmt.Sprintf("refund of %s exceeds your role limit of %s", money.Text(netRefund+prior, decimals), money.Text(limits.MaxRefundAmount, decimals))), nil
			}
		}
	}

	out := &plugincaps.ValidateReturnResponse{
		Valid:                true,
		SaleID:               saleID,
		Reason:               reason,
		Items:                validatedItems,
		TotalRefund:          money.Round(totalRefund, decimals),
		TotalRestockingFee:   money.Round(totalFee, decimals),
		Subtotal:             money.Round(subtotal, decimals),
		TaxRefund:            money.Round(taxRefund, decimals),
		NetRefund:            netRefund,
		ReturnWindowDays:     returnWindowDays,
		RestockingFeePercent: restockingFeePct,
		WindowOverriddenBy:   windowOverriddenBy,
	}
	if isReturnPreview(ctx) {
		refusal, ruleErr := newReturnRefusal(ctx, sale, out)
		if ruleErr != nil {
			return nil, ruleErr
		}
		if refusal != "" {
			return invalidReturn(saleID, plugincaps.ReturnRefusalPolicy, refusal), nil
		}
		if out.RefundNeedsApproval, err = e.refundNeedsApproval(ctx, sale, netRefund, decimals); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// newReturnRefusal is what the company's rule on new returns says against the
// return a preview would become, or empty. The cashier reads it before the card
// terminal gives the money back. The rule is asked again about the return
// itself, so what it lets through here is not kept as a decision.
func newReturnRefusal(ctx context.Context, sale map[string]any, preview *plugincaps.ValidateReturnResponse) (string, error) {
	rules, hook := crud.DefaultRegistry().Rules(), rulehooks.Record("Return", rulehooks.Create)
	live, err := rules.Has(ctx, hook)
	if err != nil {
		return "", err
	}
	if !live {
		return "", nil
	}
	ctx, _ = db.ContextWithCommitHooks(ctx)
	_, err = rules.Ask(ctx, hook, rulehooks.Subject{Record: map[string]any{
		"status": plugincaps.ReturnStatusCompleted, "sale_id": preview.SaleID,
		"customer_id": sale["customer_id"], "customer_name": sale["customer_name"], "invoice_number": sale["invoice_number"],
		"reason": preview.Reason, "items": preview.Items, "currency": sale["currency"],
		"raw_payload": map[string]any{"items": preview.Items, "reason": preview.Reason},
		"subtotal":    preview.TotalRefund, "tax": preview.TaxRefund, "restocking_fee": preview.TotalRestockingFee, "total": preview.NetRefund,
	}})
	if err == nil {
		return "", nil
	}
	if !rulehooks.IsRefusal(err) {
		return "", err
	}
	return apperr.ClientMessage(err), nil
}

func salePriorRefundAmount(sale map[string]any) float64 {
	raw, _ := conv.JSONObject(sale["raw_payload"])
	return math.Max(0, conv.ToFloat64(raw["refund_amount"]))
}

// refundNeedsApproval reports whether the caller must bring a manager's approval
// to refund netRefund. The role limit holds per sale, so what the sale already
// refunded counts toward it; processReturn leaves out the refunds a manager
// approved, so this can ask once too often but never too seldom.
func (e *ReturnEngine) refundNeedsApproval(ctx context.Context, sale map[string]any, netRefund float64, decimals int) (bool, error) {
	limits, err := e.authz.CheckPermissionWithLimits(ctx, "return", plugincaps.ActionCreate)
	if apperr.IsForbidden(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !limits.CanRefund {
		return true, nil
	}
	if limits.MaxRefundAmount <= 0 {
		return false, nil
	}
	before := salePriorRefundAmount(sale)
	over, valid := money.CompareRounded(netRefund+before, limits.MaxRefundAmount, decimals)
	return !valid || over > 0, nil
}

type returnPreviewKey struct{}

// withReturnPreview marks ctx as a validation that processes nothing.
func withReturnPreview(ctx context.Context) context.Context {
	return context.WithValue(ctx, returnPreviewKey{}, true)
}

func isReturnPreview(ctx context.Context) bool {
	preview, _ := ctx.Value(returnPreviewKey{}).(bool)
	return preview
}

func returnWindowExpired(days int) string {
	return fmt.Sprintf("return window of %d days has expired", days)
}

// overrideReturnWindow spends a return_window_override approval for this sale
// once its window has expired: it extends the window to the requested days,
// or waives it when none are requested. expired says what stands in the way:
// the window, or the company's own rule in its own words.
func (e *ReturnEngine) overrideReturnWindow(
	ctx context.Context,
	req plugincaps.ValidateReturnRequest,
	resolved tenant.ResolvedScope,
	saleID string,
	saleAgeDays int,
	now time.Time,
	windowDays int,
	expired string,
) (int, string, *plugincaps.ValidateReturnResponse, error) {
	refused := ""
	token := strings.TrimSpace(req.ApprovalToken)
	if token == "" {
		refused = "a manager or supervisor approval is required to override the return window"
	} else if req.ReturnWindowDays > 0 && saleAgeDays > req.ReturnWindowDays {
		refused = fmt.Sprintf("the approved window of %d days has also expired", req.ReturnWindowDays)
	} else {
		// The validateReturn preview checks the approval and leaves it for
		// the return it was given for.
		check := approval.Consume
		if isReturnPreview(ctx) {
			check = approval.VerifyFor
		}
		claims, tokErr := check(ctx, token, resolved.TenantID, resolved.CompanyID,
			approval.Binding{Action: approval.ActionReturnWindowOverride, ResourceID: saleID}, now)
		switch {
		case errors.Is(tokErr, approval.ErrNonceClaim):
			return 0, "", nil, tokErr
		case tokErr != nil:
			refused = approval.RefusalMessage(tokErr)
		case resolved.UserID != "" && (claims.ApproverUserID == resolved.UserID || claims.AuthorityUserID() == resolved.UserID):
			// A second person approves, as for voids and offline refunds.
			refused = "you cannot approve your own return-window override; another supervisor or manager must approve it"
		case !e.mayApproveReturnException(ctx, claims.AuthorityUserID(), resolved.TenantID, resolved.CompanyID):
			refused = "the approver's role does not allow overriding the return window"
		default:
			if req.ReturnWindowDays > 0 {
				windowDays = req.ReturnWindowDays
			}
			// An override given in person at the till leaves a decided
			// approval request (approval.decided fires for workflows); one
			// decided from a supervisor's device already has its request.
			if !isReturnPreview(ctx) && claims.Requester == "" && db.TxFromContext(ctx) != nil {
				if err := approvalchain.RecordInPerson(ctx, approvalchain.InPersonApproval{
					Action:         claims.Action,
					ResourceID:     claims.ResourceID,
					ApproverUserID: claims.ApproverUserID,
					Reference:      "Return past the return window",
				}, now); err != nil {
					return 0, "", nil, err
				}
			}
			return windowDays, claims.ApproverUserID, nil, nil
		}
	}
	out := invalidReturn(saleID, plugincaps.ReturnRefusalWindowExpired, expired+"; override not applied: "+refused)
	out.ReturnWindowDays = windowDays
	return windowDays, "", out, nil
}

// mayApproveReturnException reports whether userID may approve POS return
// exceptions (window override, waived restocking fee): supervisors approve
// through pos:approve, managers and admins also through return:void.
func (e *ReturnEngine) mayApproveReturnException(ctx context.Context, userID, tenantID, companyID string) bool {
	if strings.TrimSpace(userID) == "" {
		return false
	}
	authz := e.authz
	for _, check := range []struct{ resource, action string }{
		{"pos", plugincaps.ActionApprove},
		{"Return", plugincaps.ActionVoid},
	} {
		if authz.Authorize(ctx, plugincaps.AuthorizeRequest{
			UserID:    userID,
			TenantID:  tenantID,
			CompanyID: companyID,
			Action:    check.action,
			Resource:  check.resource,
		}).Allowed {
			return true
		}
	}
	return false
}

// returnSettings are the company's Settings → POS return rules; the defaults
// without a repository.
func (e *ReturnEngine) returnSettings(ctx context.Context, tenantID, companyID string) (possettings.Settings, error) {
	if e.companies == nil {
		return possettings.Defaults, nil
	}
	return possettings.Read(ctx, e.companies, tenantID, companyID)
}

// changeOfMindReasons are the spellings clients send for a customer who
// changed their mind (the till sends "Changed mind"); the store's settings fee
// and the published return-policy rules know it as change_of_mind.
var changeOfMindReasons = map[string]bool{
	"change_of_mind": true, "changed_mind": true, "changed_my_mind": true, "customer_changed_mind": true,
}

var reasonWordBreaks = strings.NewReplacer(" ", "_", "-", "_")

// canonicalReturnReason trims a return reason and gives a change of mind its
// one code, so the change-of-mind fee and policy rules apply to it.
func canonicalReturnReason(raw string) string {
	reason := strings.TrimSpace(raw)
	if changeOfMindReasons[reasonWordBreaks.Replace(strings.ToLower(reason))] {
		return "change_of_mind"
	}
	return reason
}

// changeOfMindFeePct is the restocking fee the settings give a return without
// a return-policy rule: the change-of-mind fee once the fee-free days are over.
func changeOfMindFeePct(rules possettings.Settings, reason string, saleAgeDays int) float64 {
	if strings.EqualFold(reason, "change_of_mind") && saleAgeDays > rules.ReturnFeeFreeDays {
		return rules.ReturnChangeOfMindFeePct
	}
	return 0
}

// effectiveRestockingFeePct is the store's fee (its return-policy logic, else
// the settings' change-of-mind fee), which a request may raise. Lowering it
// below the policy is a waiver only a supervisor/manager at the terminal may
// give; a fee somebody typed is refused rather than quietly put up.
func (e *ReturnEngine) effectiveRestockingFeePct(
	ctx context.Context,
	req plugincaps.ValidateReturnRequest,
	policy plugincaps.ReturnPolicyResult,
	scope tenant.ResolvedScope,
) (float64, error) {
	requested := req.RestockingFeePercent
	policyFee := math.Min(math.Max(policy.RestockingFeePct, 0), maxRestockingFeePercent)
	if requested >= policyFee {
		return requested, nil
	}
	if requested == 0 && !req.RestockingFeeGiven {
		return policyFee, nil
	}
	if e.mayApproveReturnException(ctx, tenant.FromContext(ctx).UserID, scope.TenantID, scope.CompanyID) {
		return requested, nil
	}
	if req.RestockingFeeGiven {
		return 0, apperr.Forbidden(fmt.Sprintf("the store's return policy keeps a %s%% restocking fee; only a manager can lower or waive it",
			strconv.FormatFloat(policyFee, 'f', -1, 64)))
	}
	return policyFee, nil
}
