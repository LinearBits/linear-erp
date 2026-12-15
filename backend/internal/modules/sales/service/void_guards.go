package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// refuseVoidOfSettledInvoice refuses a void once the customer has paid any of
// the amount the sale charged to their account: reversing the whole charge
// would forgive other debt by the amount already paid. Such a sale is
// returned instead. Amounts compare in the sale currency's minor units
// (decimals).
func refuseVoidOfSettledInvoice(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, saleID string, decimals int) error {
	charges, _, err := repo.List(ctx, "CustomerTransaction", map[string]any{
		"tenant_id":        tenantID,
		"company_id":       companyID,
		"reference_type":   "sale",
		"reference_id":     saleID,
		"transaction_type": "charge",
		"__skip_total":     true,
	}, 100, 0)
	if err != nil {
		return err
	}
	var charged float64
	for _, c := range charges {
		charged += conv.ToFloat64(c["amount"])
	}
	if money.ToMinor(charged, decimals) <= 0 {
		return nil
	}
	invoices, _, err := repo.List(ctx, "Invoice", map[string]any{
		"tenant_id":    tenantID,
		"company_id":   companyID,
		"sale_id":      saleID,
		"__skip_total": true,
	}, 50, 0)
	if err != nil {
		return err
	}
	var due float64
	for _, inv := range invoices {
		switch strings.ToLower(strings.TrimSpace(crud.Stringify(inv["status"]))) {
		case "voided", "cancelled":
			continue
		}
		due += conv.ToFloat64(inv["balance_due"])
	}
	if money.ToMinor(charged, decimals) > money.ToMinor(due, decimals) {
		return apperr.Conflict("the customer already paid part of this sale's account charge; process a return instead of a void")
	}
	return nil
}

// releaseExchangeCredit gives an exchange sale's credit back to the return
// that funded it, so the customer can spend it again.
func releaseExchangeCredit(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, saleID string,
	existing map[string]any,
	now time.Time,
) error {
	returnID := strings.TrimSpace(crud.Stringify(extractPaymentDetails(existing)["exchange_return_id"]))
	if returnID == "" {
		return nil
	}
	rows, _, err := repo.ListForUpdate(ctx, "Return", map[string]any{
		"id": returnID, "tenant_id": tenantID, "company_id": companyID,
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	raw := map[string]any{}
	for k, v := range asObject(rows[0]["raw_payload"]) {
		raw[k] = v
	}
	claims := exchangeClaims(raw)
	kept := claims[:0:0]
	for _, c := range claims {
		if c.SaleID != saleID {
			kept = append(kept, c)
		}
	}
	if len(kept) == len(claims) {
		return nil
	}
	setExchangeClaims(raw, kept, money.Decimals(crud.Stringify(existing["currency"])))
	_, err = repo.Update(ctx, "Return", returnID, map[string]any{"raw_payload": raw, "updated_at": now.UTC()})
	return err
}

// refuseVoidOutsideOpenSession refuses voiding a sale that is not in an open
// cashier session: a sale with no session (imported or older) and a sale
// whose session is closed have final counted totals, so they are returned
// instead (the same refusal AdjustSessionTotalsForVoid gives).
func refuseVoidOutsideOpenSession(ctx context.Context, repo plugincaps.CRUDPort, sessionID string) error {
	refuse := func(reason, msg string) error {
		return apperr.Conflict(msg).WithDetails(map[string]any{"reason": reason})
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return refuse("no_session", "the sale is not part of a POS session and cannot be voided; process a return instead")
	}
	session, err := repo.Get(ctx, "CashierSession", sessionID)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if session == nil {
		return refuse("no_session", "the sale's POS session no longer exists, so it cannot be voided; process a return instead")
	}
	if status := strings.ToLower(strings.TrimSpace(crud.Stringify(session["status"]))); status == "" || status == "open" {
		return nil
	}
	return refuse("session_closed", "the sale belongs to a closed POS session and can no longer be voided; process a return instead")
}
