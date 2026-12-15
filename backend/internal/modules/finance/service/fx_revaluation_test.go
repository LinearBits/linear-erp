package service

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type revaluationRateRepo struct {
	*stubFinanceRepo
	items       []types.OpenItemRow
	payables    []types.OpenItemRow
	rate        float64
	rateLookups int
}

func (r *revaluationRateRepo) OpenItems(_ context.Context, _, _, side string, _ time.Time) ([]types.OpenItemRow, error) {
	if side == types.SideReceivable {
		return r.items, nil
	}
	return r.payables, nil
}

func (r *revaluationRateRepo) LatestExchangeRate(_ context.Context, _, _, _, _ string, _ time.Time) (float64, time.Time, bool, error) {
	r.rateLookups++
	return r.rate, time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC), true, nil
}

func newRevaluationService(t *testing.T, rate float64) (*DefaultService, context.Context, *revaluationRateRepo) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
	repo := &revaluationRateRepo{
		stubFinanceRepo: &stubFinanceRepo{accountsByType: map[string]string{"accounts_receivable": "ar", "accounts_payable": "ap", "exchange_gain_loss": "fx"}},
		rate:            rate,
	}
	svc, ctx := newHookTestService(t, mock, repo.stubFinanceRepo)
	svc.financeRepo = repo
	return svc, ctx, repo
}

func TestRevalueForeignCurrencyLooksUpRateOncePerCurrency(t *testing.T) {
	svc, ctx, repo := newRevaluationService(t, 55)
	repo.items = []types.OpenItemRow{
		{Number: "INV-1", Currency: "USD", ForeignAmount: 10, Amount: 500},
		{Number: "INV-2", Currency: "USD", ForeignAmount: 20, Amount: 1000},
	}
	repo.payables = []types.OpenItemRow{{Number: "BILL-1", Currency: "USD", ForeignAmount: 5, Amount: 250}}
	result, err := svc.revalueForeignCurrency(ctx, "t1", "c1", time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if repo.rateLookups != 1 || result.Items != 3 || result.GainLoss != 125 || len(repo.journals) != 2 {
		t.Fatalf("result = %+v, rate lookups = %d, journals = %d", result, repo.rateLookups, len(repo.journals))
	}
}

func TestRateInForceRejectsInvalidRates(t *testing.T) {
	for _, rate := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		svc, ctx, _ := newRevaluationService(t, rate)
		_, _, _, err := svc.rateInForce(ctx, "t1", "c1", "USD", "EGP", time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC))
		if err == nil || !apperr.IsBadRequest(err) {
			t.Fatalf("rate %v: want validation error, got %v", rate, err)
		}
	}
}

// An allocation is entered in the invoice's own currency, so an open item says
// what is open in that currency beside its base-currency balance. A document
// without a currency of its own is in the base currency.
func TestGetOpenItemsCarriesTheDocumentCurrency(t *testing.T) {
	svc, ctx, repo := newRevaluationService(t, 50)
	repo.items = []types.OpenItemRow{
		{Kind: "invoice", ID: "inv-usd", Currency: "usd", ForeignAmount: 100.004, Amount: 5000},
		{Kind: "invoice", ID: "inv-base", ForeignAmount: 70, Amount: 70},
	}
	out, err := svc.GetOpenItems(ctx, types.GetOpenItemsRequest{Side: types.SideReceivable})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]types.OpenItem{}
	for _, it := range out.Items {
		got[it.ID] = it
	}
	if usd := got["inv-usd"]; usd.Currency != "USD" || usd.ForeignAmount != 100 || usd.Amount != 5000 {
		t.Fatalf("foreign invoice = %+v", usd)
	}
	if base := got["inv-base"]; base.Currency != "EGP" || base.ForeignAmount != 70 || base.Amount != 70 {
		t.Fatalf("base-currency invoice = %+v", base)
	}
}

// An open item's dates are calendar days: a picked date stays that day and an
// instant (a created_at fallback) is dated by the company's calendar, not UTC's.
func TestGetOpenItemsDatesAreCompanyDays(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "Africa/Cairo", "currency": "EGP"})
	repo := &revaluationRateRepo{stubFinanceRepo: &stubFinanceRepo{}}
	svc, ctx := newHookTestService(t, mock, repo.stubFinanceRepo)
	svc.financeRepo = repo
	picked := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	cairoMidnight := time.Date(2026, 10, 9, 21, 0, 0, 0, time.UTC) // 2026-10-10 00:00 in Cairo
	repo.items = []types.OpenItemRow{{Kind: "invoice", ID: "inv", Date: cairoMidnight, DueDate: picked, Amount: 10}}
	out, err := svc.GetOpenItems(ctx, types.GetOpenItemsRequest{Side: types.SideReceivable})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 1 || out.Items[0].Date != "2026-10-10" || out.Items[0].DueDate != "2026-10-10" {
		t.Fatalf("items = %+v", out.Items)
	}
}
