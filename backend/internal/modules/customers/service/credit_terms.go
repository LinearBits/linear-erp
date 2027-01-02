package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Credit terms (credit_limit, allow_credit) decide how much a customer may
// owe, so granting them is approved. A save that changes the limit or turns
// credit on is applied as it stands only when the caller may approve orders
// (managers, administrators) and no active customer_credit_limit approval
// chain covers the new limit. Otherwise the save keeps the current terms,
// records the limit asked for (requested_credit_limit) and sends a
// customer_credit_limit approval request to the Approvals inbox (the chain,
// else approval.route, else the supervisor and the company administrator).
// The decision that closes the request applies the limit and turns credit on,
// or drops the request (applyCreditLimitOutcome). Turning credit off needs no
// approval. Balances never move through a customer save.

const requestedCreditLimitField = "requested_credit_limit"

// registerCreditLimitApprovalOutcome sets how a closed customer_credit_limit
// request moves its customer.
func (s *DefaultService) registerCreditLimitApprovalOutcome() {
	approvalchain.RegisterOutcome(approvalchain.RecordCustomerCreditLimit, s.applyCreditLimitOutcome)
}

// guardCreditTerms validates the credit terms a create or update carries. It
// drops terms that do not change, and when a change needs approval it takes
// the terms out of data and puts the limit asked for in
// requested_credit_limit (afterCreditTermsSaved then routes it). id is empty
// for a create. It runs in the save's transaction.
func (s *DefaultService) guardCreditTerms(ctx context.Context, id string, data map[string]any) error {
	// Only this guard writes the requested limit.
	delete(data, requestedCreditLimitField)
	limit, hasLimit := data["credit_limit"]
	allow, hasAllow := data["allow_credit"]
	if !hasLimit && !hasAllow {
		return nil
	}
	if hasLimit && limit != nil {
		value, ok := conv.AsFloat64(limit)
		if !ok || value < 0 || !validate.NumericFitsScale(value, 15, 4) {
			return apperr.Validation("The credit limit must be a non-negative amount with at most four decimal places.")
		}
	}
	if hasAllow && allow != nil {
		if _, ok := allow.(bool); !ok {
			return apperr.Validation("Allow credit must be true or false.")
		}
	}
	var curLimit float64
	var curAllow bool
	var hasPending bool
	if id != "" {
		scope := tenant.FromContext(ctx)
		rows, _, err := s.crud.ListForUpdate(ctx, "Customer", map[string]any{
			"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return apperr.NotFound("Customer", id)
		}
		curLimit = conv.ToFloat64(rows[0]["credit_limit"])
		curAllow = conv.ToBool(rows[0]["allow_credit"])
		hasPending = rows[0][requestedCreditLimitField] != nil
	}
	newLimit := curLimit
	limitChanged := false
	if hasLimit && limit != nil {
		if v := conv.ToFloat64(limit); v != curLimit && !(v <= 0 && curLimit <= 0) {
			newLimit, limitChanged = v, true
		}
	}
	if !limitChanged {
		delete(data, "credit_limit")
	}
	// A positive limit is credit up to that limit: a save that sets one and
	// does not say whether the customer buys on account turns credit on.
	if limitChanged && newLimit > 0 && !curAllow && !hasAllow {
		allow, hasAllow = true, true
		data["allow_credit"] = true
	}
	grantsCredit := hasAllow && allow != nil && conv.ToBool(allow) && !curAllow
	if !hasAllow || allow == nil || conv.ToBool(allow) == curAllow {
		delete(data, "allow_credit")
	}
	zeroDisable := limitChanged && newLimit == 0 && !grantsCredit && (!curAllow || (hasAllow && allow == false))
	if (!limitChanged && !grantsCredit) || zeroDisable {
		if hasPending && (zeroDisable || (curAllow && hasAllow && allow == false)) {
			data[requestedCreditLimitField] = nil
		}
		return nil
	}
	limits, err := s.authz.CheckPermissionWithLimits(ctx, "customer", plugincaps.ActionEdit)
	if err != nil {
		return err
	}
	chain, err := approvalchain.Match(ctx, s.crud, approvalchain.RecordCustomerCreditLimit, newLimit)
	if err != nil {
		return err
	}
	if limits.CanApproveOrders && chain == nil {
		if hasPending {
			data[requestedCreditLimitField] = nil
		}
		return nil
	}
	if hasAllow && allow == false {
		return apperr.Validation("Enable credit when requesting approval for a new credit limit.")
	}
	delete(data, "credit_limit")
	if grantsCredit {
		delete(data, "allow_credit")
	}
	data[requestedCreditLimitField] = newLimit
	return nil
}

// afterCreditTermsSaved runs after a customer save wrote data (the save as
// guardCreditTerms left it): it sends the approval request the save asked
// for, or publishes the credit terms the save changed.
func (s *DefaultService) afterCreditTermsSaved(ctx context.Context, id string, data map[string]any) error {
	requested, routes := data[requestedCreditLimitField]
	_, limitSaved := data["credit_limit"]
	_, allowSaved := data["allow_credit"]
	if routes && requested == nil {
		if err := route.CancelPendingApprovalWorkflow(ctx, s.crud, approvalchain.RecordCustomerCreditLimit, id); err != nil {
			return err
		}
	}
	if !routes || requested == nil {
		if limitSaved || allowSaved {
			return s.publishCreditLimitChanged(ctx, id)
		}
		return nil
	}
	// A newer request replaces the one still waiting.
	if err := route.CancelPendingApprovalWorkflow(ctx, s.crud, approvalchain.RecordCustomerCreditLimit, id); err != nil {
		return err
	}
	row, err := s.crud.Get(ctx, "Customer", id)
	if err != nil {
		return err
	}
	scope := tenant.FromContext(ctx)
	routed, err := route.SubmitEntityApproval(ctx, s.crud, approvalchain.RecordCustomerCreditLimit, id,
		strings.TrimSpace(conv.AsString(row["full_name"])), conv.ToFloat64(requested), scope.Role)
	if err != nil {
		return err
	}
	if conv.AsString(routed["status"]) == approvalchain.StatusApproved {
		// The company's approval.route rule approves it outright. The save that
		// asked for it announces the customer.
		_, after, err := s.applyRequestedCreditLimit(ctx, id, approvalchain.StatusApproved)
		if err != nil {
			return err
		}
		for _, field := range []string{requestedCreditLimitField, "credit_limit", "allow_credit"} {
			data[field] = after[field]
		}
	}
	return nil
}

// applyCreditLimitOutcome applies the decision that closed a credit limit
// request, in the transaction that records it. The request's approvers are
// the authority.
func (s *DefaultService) applyCreditLimitOutcome(ctx context.Context, customerID, decision, _ string) error {
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		before, after, err := s.applyRequestedCreditLimit(txCtx, customerID, decision)
		if err != nil {
			return err
		}
		return crud.PublishUpdated(txCtx, "Customer", customerID, before, after)
	})
}

// applyRequestedCreditLimit writes the decision on the customer, and returns the
// record as it was and as it is.
func (s *DefaultService) applyRequestedCreditLimit(ctx context.Context, customerID, decision string) (before, after map[string]any, err error) {
	scope := tenant.FromContext(ctx)
	rows, _, err := s.crud.ListForUpdate(ctx, "Customer", map[string]any{
		"id": customerID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, apperr.NotFound("Customer", customerID)
	}
	requested := rows[0][requestedCreditLimitField]
	if requested == nil {
		return nil, nil, apperr.Conflict("this customer has no credit limit change waiting for approval")
	}
	patch := map[string]any{requestedCreditLimitField: nil}
	switch decision {
	case approvalchain.StatusApproved:
		approvedLimit := conv.ToFloat64(requested)
		patch["credit_limit"] = approvedLimit
		patch["allow_credit"] = approvedLimit > 0
	case approvalchain.StatusRejected:
	default:
		return nil, nil, apperr.Validation("unknown approval decision " + decision)
	}
	stored, err := s.crud.Update(ctx, "Customer", customerID, patch)
	if err != nil {
		return nil, nil, err
	}
	if decision == approvalchain.StatusApproved {
		err = s.publishCreditLimitChanged(ctx, customerID)
	}
	return rows[0], merged(patch, stored), err
}

// publishCreditLimitChanged publishes the customer's credit terms as saved,
// and customer.credit_limit_exceeded when they now owe more than the limit.
func (s *DefaultService) publishCreditLimitChanged(ctx context.Context, customerID string) error {
	if s.publish == nil {
		return nil
	}
	row, err := s.crud.Get(ctx, "Customer", customerID)
	if err != nil || row == nil {
		return err
	}
	scope := tenant.FromContext(ctx)
	payload := map[string]any{
		"customer_id":     customerID,
		"full_name":       row["full_name"],
		"credit_limit":    conv.ToFloat64(row["credit_limit"]),
		"allow_credit":    conv.ToBool(row["allow_credit"]),
		"account_balance": conv.ToFloat64(row["account_balance"]),
	}
	if err := s.publish.PublishEventTx(ctx, events.CustomerCreditLimitChanged, scope.TenantID, scope.CompanyID, customerID, payload); err != nil {
		return err
	}
	limit, owed := conv.ToFloat64(row["credit_limit"]), conv.ToFloat64(row["account_balance"])
	if limit > 0 && owed > limit {
		return s.publish.PublishEventTx(ctx, events.CustomerCreditLimitExceeded, scope.TenantID, scope.CompanyID, customerID, payload)
	}
	return nil
}
