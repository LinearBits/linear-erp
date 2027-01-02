package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// b2bContractScan bounds how many of a customer's active contracts are read
// to pick the current one.
const b2bContractScan = 50

// b2bContractBounds are a contract's first and last days (company calendar);
// a zero time is an open end. ok is false for a date that does not parse.
func b2bContractBounds(c map[string]any, loc *time.Location) (start, end time.Time, ok bool) {
	if raw := strings.TrimSpace(conv.AsString(c["start_date"])); raw != "" {
		t, err := validitywindow.ParseBound(raw, loc, false)
		if err != nil {
			return start, end, false
		}
		start = t
	}
	if raw := strings.TrimSpace(conv.AsString(c["end_date"])); raw != "" {
		t, err := validitywindow.ParseBound(raw, loc, true)
		if err != nil {
			return start, end, false
		}
		end = t
	}
	return start, end, true
}

// currentB2BContract is the customer's active contract in effect at now:
// nothing moves a lapsed contract out of active, so its start/end days
// decide. Of overlapping ones, the one that started last prices (then the
// one activated last), so the price does not depend on the list order.
func currentB2BContract(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, customerID string, now time.Time) (map[string]any, error) {
	if repo == nil || strings.TrimSpace(customerID) == "" {
		return nil, nil
	}
	rows, err := cachedCustomerRows(ctx, "B2bContract", tenantID, companyID, customerID, func() ([]map[string]any, error) {
		filters := activeCustomerFilters(tenantID, companyID, customerID)
		filters["__skip_total"] = true
		rows, _, err := repo.List(ctx, "B2bContract", filters, b2bContractScan, 0)
		return rows, err
	})
	if err != nil && !apperr.IsClientStatus(err) {
		return nil, fmt.Errorf("read the customer's B2B contracts: %w", err)
	}
	loc := companyLocation(ctx, repo, companyID)
	var best map[string]any
	var bestStart time.Time
	for _, row := range rows {
		start, end, ok := b2bContractBounds(row, loc)
		if !ok || (!start.IsZero() && now.Before(start)) || (!end.IsZero() && now.After(end)) {
			continue
		}
		if best == nil || laterB2BContract(start, row, bestStart, best) {
			best, bestStart = row, start
		}
	}
	return best, nil
}

func laterB2BContract(start time.Time, c map[string]any, bestStart time.Time, best map[string]any) bool {
	if !start.Equal(bestStart) {
		return start.After(bestStart)
	}
	at, bestAt := conv.ToTime(c["activated_at"]), conv.ToTime(best["activated_at"])
	if !at.Equal(bestAt) {
		return at.After(bestAt)
	}
	return conv.AsString(c["id"]) > conv.AsString(best["id"])
}

// usableB2BTier: a tier prices only while it is active and not archived.
func usableB2BTier(tier map[string]any) bool {
	if tier == nil || conv.ToBool(tier["archived"]) {
		return false
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(tier["status"])))
	return status == "" || status == "active"
}

// refuseB2BOrderBelowMinimum refuses to confirm an order smaller than the
// minimum order of the customer's B2B tier: the tier's terms are for orders
// of at least that amount. A tier priced in another currency is not compared.
func (s *DefaultService) refuseB2BOrderBelowMinimum(ctx context.Context, order map[string]any) error {
	customerID := strings.TrimSpace(conv.AsString(order["customer_id"]))
	if customerID == "" {
		return nil
	}
	repo := s.Repo()
	companyID := conv.AsString(order["company_id"])
	tenantID := conv.AsString(order["tenant_id"])
	if tenantID == "" {
		tenantID = tenant.FromContext(ctx).TenantID
	}
	contract, err := currentB2BContract(ctx, repo, tenantID, companyID, customerID, s.deps.Now(ctx))
	if err != nil {
		return err
	}
	if strings.TrimSpace(conv.AsString(contract["tier_id"])) == "" {
		return nil
	}
	tier, err := repo.Get(ctx, "B2bTier", conv.AsString(contract["tier_id"]))
	if apperr.IsNotFound(err) || (err == nil && !usableB2BTier(tier)) {
		return nil
	}
	if err != nil {
		return err
	}
	minimum := conv.ToFloat64(tier["min_order_amount"])
	if minimum <= 0 {
		return nil
	}
	company, err := repo.Get(ctx, "Company", companyID)
	if err != nil {
		return err
	}
	currency := strings.ToUpper(strings.TrimSpace(conv.AsString(company["currency"])))
	if tc := strings.ToUpper(strings.TrimSpace(conv.AsString(tier["currency"]))); tc != "" && tc != currency {
		return nil
	}
	d := money.Decimals(currency)
	rate, known, err := s.documentRate(ctx, order)
	if err != nil {
		return err
	}
	if !known {
		return apperr.Validation(fmt.Sprintf("no exchange rate is configured for %s; add one under Finance > Exchange Rates before confirming this order",
			strings.ToUpper(strings.TrimSpace(conv.AsString(order["currency"])))))
	}
	// What the customer pays for the goods, in the company's currency.
	goods := conv.ToFloat64(order["subtotal"])
	if conv.ToBool(company["prices_include_tax"]) {
		goods = conv.ToFloat64(order["total"])
	}
	goods = money.Round(goods*rate, d)
	if money.ToMinor(goods, d) >= money.ToMinor(minimum, d) {
		return nil
	}
	name := strings.TrimSpace(conv.AsString(tier["name"]))
	if name == "" {
		name = strings.TrimSpace(conv.AsString(tier["tier_code"]))
	}
	return apperr.Validation(fmt.Sprintf("This order cannot be confirmed: the customer's B2B tier %s has a minimum order of %.*f and this order comes to %.*f",
		name, d, minimum, d, goods))
}
