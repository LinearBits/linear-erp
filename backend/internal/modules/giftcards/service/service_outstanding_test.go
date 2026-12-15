package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// HeldBalances sums the stub's cards like the repository query: live ACTIVE
// and EXPIRED cards in the currency that hold value, by status and expiry.
func (r *giftCardRepoStub) HeldBalances(_ context.Context, _, companyID, currency string) ([]types.HeldBalance, error) {
	groups := map[string]*types.HeldBalance{}
	out := []types.HeldBalance{}
	for _, c := range r.cardsByID {
		status := strings.ToUpper(c.Status)
		if c.CompanyID != companyID || (status != "ACTIVE" && status != "EXPIRED") || c.CurrentBalance <= 0 ||
			!strings.EqualFold(c.Currency, currency) {
			continue
		}
		key := status + "|"
		if c.ExpiresAt != nil {
			key += c.ExpiresAt.UTC().Format(time.RFC3339Nano)
		}
		g, ok := groups[key]
		if !ok {
			g = &types.HeldBalance{Status: status, ExpiresAt: c.ExpiresAt}
			groups[key] = g
		}
		g.Balance += c.CurrentBalance
		g.Cards++
	}
	for _, g := range groups {
		out = append(out, *g)
	}
	return out, nil
}

// Only active cards with value left that have not expired are owed. A card
// still marked ACTIVE after its expiry, an EXPIRED or CANCELLED card, a used
// up one and a card in another currency are not; the expired value is shown
// apart. An expiry stored at midnight stays valid through that day in the
// company timezone, as at the till.
func TestOutstandingSummaryOwesOnlySpendableCards(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, cairo)
	at := func(v time.Time) *time.Time { return &v }
	repo := newGiftCardRepoStub()
	repo.companyCurrency = "EGP"
	repo.companyLoc = cairo
	for _, c := range []*types.GiftCard{
		{Base: types.Base{ID: "open"}, Status: "ACTIVE", CurrentBalance: 100.10, Currency: "EGP"},
		{Base: types.Base{ID: "dated"}, Status: "ACTIVE", CurrentBalance: 50.20, Currency: "EGP", ExpiresAt: at(now.AddDate(0, 1, 0))},
		{Base: types.Base{ID: "today"}, Status: "active", CurrentBalance: 5, Currency: "egp", ExpiresAt: at(time.Date(2026, 12, 12, 0, 0, 0, 0, cairo))},
		{Base: types.Base{ID: "lapsed"}, Status: "ACTIVE", CurrentBalance: 10, Currency: "EGP", ExpiresAt: at(now.Add(-time.Hour))},
		{Base: types.Base{ID: "expired"}, Status: "EXPIRED", CurrentBalance: 25, Currency: "EGP", ExpiresAt: at(now.AddDate(0, -1, 0))},
		{Base: types.Base{ID: "voided"}, Status: "CANCELLED", CurrentBalance: 40, Currency: "EGP"},
		{Base: types.Base{ID: "empty"}, Status: "ACTIVE", CurrentBalance: 0, Currency: "EGP"},
		{Base: types.Base{ID: "used"}, Status: "EXHAUSTED", CurrentBalance: 0, Currency: "EGP"},
		{Base: types.Base{ID: "foreign"}, Status: "ACTIVE", CurrentBalance: 70, Currency: "USD"},
		{Base: types.Base{ID: "elsewhere", CompanyID: "company-2"}, Status: "ACTIVE", CurrentBalance: 90, Currency: "EGP"},
	} {
		if c.CompanyID == "" {
			c.CompanyID = "company-1"
		}
		repo.cardsByID[c.ID] = c
	}
	svc := newGiftCardService(repo).(*DefaultService)
	svc.now = func() time.Time { return now }
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})

	got, err := svc.OutstandingSummary(ctx, "tenant-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Currency != "EGP" || got.Outstanding != 155.30 || got.Cards != 3 || got.ExpiredValue != 35 || got.ExpiredCards != 2 {
		t.Fatalf("summary = %+v, want 155.30 owed on 3 cards and 35 left on 2 expired cards", got)
	}
	if got.LapsedCards != 1 {
		t.Fatalf("lapsed cards = %d, want 1: the active card past its expiry, not the one marked EXPIRED", got.LapsedCards)
	}

	if _, err := svc.OutstandingSummary(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"}), "tenant-1"); err == nil {
		t.Fatal("a caller without a company must not read the figure")
	}
}

// The till and the figure share the expiry rule: a card the figure counts as
// owed can still be spent, and one it leaves out cannot.
func TestStillOwedMatchesTheTillExpiryRule(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, loc)
	midnightToday := time.Date(2026, 12, 12, 0, 0, 0, 0, loc)
	exactPast := now.Add(-time.Minute)
	for name, tc := range map[string]struct {
		status  string
		balance float64
		expiry  *time.Time
		want    bool
	}{
		"no expiry":                 {"ACTIVE", 1, nil, true},
		"date-only expiry today":    {"ACTIVE", 1, &midnightToday, true},
		"exact expiry passed":       {"ACTIVE", 1, &exactPast, false},
		"cancelled":                 {"CANCELLED", 1, nil, false},
		"expired status":            {"EXPIRED", 1, nil, false},
		"no value left":             {"ACTIVE", 0, nil, false},
		"lower-case active is fine": {"active", 1, nil, true},
	} {
		if got := stillOwed(tc.status, tc.balance, tc.expiry, now, loc); got != tc.want {
			t.Errorf("%s: stillOwed = %v, want %v", name, got, tc.want)
		}
		if tc.expiry != nil && strings.EqualFold(tc.status, "ACTIVE") && tc.balance > 0 {
			if cardExpired(tc.expiry, now, loc) == tc.want {
				t.Errorf("%s: the till's expiry rule disagrees with the figure", name)
			}
		}
	}
}
