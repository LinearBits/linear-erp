package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// GetSubledgerReconciliation compares the receivables and payables
// subledgers (the sum of their open items) with their control accounts in the
// general ledger as of a date.
func (s *DefaultService) GetSubledgerReconciliation(ctx context.Context, req types.SubledgerReconciliationRequest) (*types.SubledgerReconciliation, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	asOf, err := s.asOfEndOfDay(ctx, resolved.CompanyID, req.AsOf)
	if err != nil {
		return nil, err
	}
	decimals, err := s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	side := func(name, symbol string, sign float64) (types.SubledgerSide, error) {
		var out types.SubledgerSide
		items, err := s.financeRepo.OpenItems(ctx, resolved.TenantID, resolved.CompanyID, name, asOf)
		if err != nil {
			return out, err
		}
		for _, it := range items {
			out.Subledger += it.Amount
		}
		out.Subledger = money.Round(out.Subledger, decimals)
		account, err := s.financeRepo.PostingAccount(ctx, resolved.TenantID, resolved.CompanyID, symbol)
		if err != nil {
			return out, err
		}
		out.ControlAccount = account
		if account != "" {
			balance, err := s.financeRepo.ControlAccountBalanceAsOf(ctx, resolved.TenantID, resolved.CompanyID, account, asOf)
			if err != nil {
				return out, err
			}
			out.Ledger = money.Round(sign*balance, decimals)
			// On a revaluation date the control account also holds the
			// unrealized exchange difference of the open foreign items. It
			// is named apart: counted as a difference, every revaluation
			// reported the subledger out of balance.
			revalued, err := s.financeRepo.ControlAccountRevaluationAsOf(ctx, resolved.TenantID, resolved.CompanyID, account, asOf)
			if err != nil {
				return out, err
			}
			out.UnrealizedFX = money.Round(sign*revalued, decimals)
		}
		out.Difference = money.Round(out.Ledger-out.UnrealizedFX-out.Subledger, decimals)
		return out, nil
	}
	receivable, err := side(types.SideReceivable, "accounts_receivable", 1)
	if err != nil {
		return nil, err
	}
	// A payable is a credit balance.
	payable, err := side(types.SidePayable, "accounts_payable", -1)
	if err != nil {
		return nil, err
	}
	return &types.SubledgerReconciliation{
		AsOf:       asOf.Format("2006-01-02"),
		Receivable: receivable,
		Payable:    payable,
		Balanced:   receivable.Difference == 0 && payable.Difference == 0,
	}, nil
}

// listOpenInvoicesForUpdate locks every open invoice or bill of the party
// (keyset by id) so auto-apply does not stop at a 1000-row page.
func (s *DefaultService) listOpenInvoicesForUpdate(ctx context.Context, tenantID, companyID, partyField, partyID, invoiceType string) ([]map[string]any, error) {
	var rows []map[string]any
	lastID := ""
	pageSize := int32(pagination.InternalScanBatch)
	for {
		filters := map[string]any{
			"tenant_id": tenantID, "company_id": companyID, partyField: partyID,
			"invoice_type": invoiceType, "balance_due": map[string]any{"$gt": 0}, "__skip_total": true,
			"status": map[string]any{"$in": payableInvoiceStatuses},
		}
		if lastID != "" {
			filters["id"] = map[string]any{"$gt": lastID}
		}
		page, _, err := s.invoices.Repo().ListForUpdate(ctx, "Invoice", filters, pageSize, 0)
		if err != nil {
			return nil, fmt.Errorf("list open invoices: %w", err)
		}
		rows = append(rows, page...)
		if int32(len(page)) < pageSize {
			return rows, nil
		}
		lastID = crud.Stringify(page[len(page)-1]["id"])
		if lastID == "" {
			return nil, fmt.Errorf("list open invoices: empty id")
		}
	}
}

// asOfEndOfDay is the end of a YYYY-MM-DD day in the company's timezone, or
// the end of the company's today when empty.
func (s *DefaultService) asOfEndOfDay(ctx context.Context, companyID, raw string) (time.Time, error) {
	return endOfLocalDay(s.companyLocation(ctx, companyID), raw, time.Now())
}

func endOfLocalDay(loc *time.Location, raw string, now time.Time) (time.Time, error) {
	if loc == nil {
		loc = time.UTC
	}
	// No date is today: to its end, as the ledger dates a posting by its day,
	// so a payment dated later today is open now as it is in the ledger.
	var d time.Time
	if strings.TrimSpace(raw) == "" {
		d = now.In(loc)
	} else {
		parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(raw), loc)
		if err != nil {
			return time.Time{}, apperr.Validation("as_of must be a YYYY-MM-DD date")
		}
		d = parsed
	}
	y, m, day := d.Date()
	return time.Date(y, m, day, 23, 59, 59, int(time.Second-time.Nanosecond), loc), nil
}

// sameParty returns the customer (or supplier) two documents share; both
// empty when they belong to different parties.
func sameParty(a, b map[string]any) (customerID, supplierID string) {
	ac, bc := crud.Stringify(a["customer_id"]), crud.Stringify(b["customer_id"])
	as, bs := crud.Stringify(a["supplier_id"]), crud.Stringify(b["supplier_id"])
	if ac != "" && ac == bc {
		return ac, ""
	}
	if as != "" && as == bs {
		return "", as
	}
	return "", ""
}

// documentCurrency is a document's currency; blank is the base currency.
func documentCurrency(row map[string]any, base string) string {
	if c := normalizeCurrencyCode(crud.Stringify(row["currency"])); c != "" {
		return c
	}
	return base
}

// sortByDue orders open invoices oldest due first (else by invoice date, then
// id). A sale's invoice has neither and is dated by its creation.
func sortByDue(rows []map[string]any) {
	key := func(inv map[string]any) string {
		for _, k := range []string{"due_at", "invoice_date", "created_at"} {
			if t, err := conv.ParseDate(crud.Stringify(inv[k])); err == nil && !t.IsZero() {
				return t.UTC().Format(time.RFC3339)
			}
		}
		return ""
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := key(rows[i]), key(rows[j])
		if a != b {
			return a < b
		}
		return crud.Stringify(rows[i]["id"]) < crud.Stringify(rows[j]["id"])
	})
}

func allocationDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Now().UTC(), nil
	}
	d, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return time.Time{}, apperr.Validation("date must be a valid YYYY-MM-DD")
	}
	return d, nil
}

// checkAllocationDay refuses a requested application date (raw, "" for today)
// that is in the company's future or before the day of the invoice or of what
// settles it (documents, each with the field its day is read from): open
// items and aging as of the days in between would disagree with the ledger.
func (s *DefaultService) checkAllocationDay(ctx context.Context, companyID, raw string, on time.Time, documents map[string]map[string]any) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	if on.After(localAccountingDay(time.Now(), s.companyLocation(ctx, companyID))) {
		return apperr.Validation("the date cannot be in the future")
	}
	for field, doc := range documents {
		dated := parseJournalDate(doc[field])
		if dated.IsZero() {
			continue
		}
		if on.Before(s.accountingDay(ctx, companyID, dated, true)) {
			return apperr.Validation("the date cannot be before the invoice or the payment it settles")
		}
	}
	return nil
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
