package service

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The stub's breakage store: what the Postgres repository does, over the
// stub's cards and ledger.

func (r *giftCardRepoStub) LockBreakageCandidates(ctx context.Context, tenantID, companyID string, cutoff time.Time) ([]types.GiftCard, error) {
	return r.BreakageCandidates(ctx, tenantID, companyID, cutoff, "", len(r.cardsByID))
}

func (r *giftCardRepoStub) BreakageCandidates(_ context.Context, tenantID, companyID string, cutoff time.Time, afterID string, limit int) ([]types.GiftCard, error) {
	out := []types.GiftCard{}
	for _, c := range r.cardsByID {
		status := strings.ToUpper(c.Status)
		due := status == "EXPIRED" || (status == "ACTIVE" && c.ExpiresAt != nil && !c.ExpiresAt.After(cutoff))
		if c.TenantID != tenantID || c.CompanyID != companyID || c.CurrentBalance <= 0 || !due || c.ID <= afterID {
			continue
		}
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *giftCardRepoStub) ExpireForBreakage(ctx context.Context, tenantID, cardID string) error {
	card := r.cardsByID[cardID]
	if card == nil || card.TenantID != tenantID || card.CompanyID != tenant.FromContext(ctx).CompanyID || card.CurrentBalance <= 0 ||
		(!strings.EqualFold(card.Status, "ACTIVE") && !strings.EqualFold(card.Status, "EXPIRED")) {
		return types.ErrBreakageNotApplied
	}
	card.CurrentBalance, card.Status = 0, "EXPIRED"
	return nil
}

func (r *giftCardRepoStub) OpenBreakage(_ context.Context, _ string, cardID string) (*types.GiftCardLedger, error) {
	for i := len(r.ledgers) - 1; i >= 0; i-- {
		b := r.ledgers[i]
		if b.GiftCardID != cardID || b.TransactionType != types.LedgerBreakage {
			continue
		}
		reversed := false
		for _, x := range r.ledgers {
			if x.GiftCardID == cardID && x.TransactionType == types.LedgerBreakageReversal && x.ReferenceID == b.ID {
				reversed = true
			}
		}
		if !reversed {
			return b, nil
		}
	}
	return nil, nil
}

func (r *giftCardRepoStub) RecognizedBreakage(_ context.Context, _, companyID, _ string) (float64, int64, error) {
	var amount float64
	cards := map[string]bool{}
	for _, b := range r.ledgers {
		if b.CompanyID != companyID || b.TransactionType != types.LedgerBreakage {
			continue
		}
		reversed := false
		for _, x := range r.ledgers {
			if x.TransactionType == types.LedgerBreakageReversal && x.ReferenceID == b.ID {
				reversed = true
			}
		}
		if !reversed {
			amount -= b.Amount
			cards[b.GiftCardID] = true
		}
	}
	return amount, int64(len(cards)), nil
}

var cairo = func() *time.Location {
	loc, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		panic(err)
	}
	return loc
}()

// breakageHarness is a Cairo company in EGP on 12 December 2026 at 10:00
// local time, with two cards past their expiry (10 and 25 left), one that
// expires today (still spendable), and one that never expires.
func breakageHarness(t *testing.T, authz fakeAuthz) *reviewHarness {
	t.Helper()
	h := newReviewHarness(t, authz)
	h.repo.companyCurrency = "EGP"
	h.repo.companyLoc = cairo
	h.now = time.Date(2026, 12, 12, 10, 0, 0, 0, cairo)
	day := func(y int, m time.Month, d int) *time.Time {
		v := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		return &v
	}
	for _, c := range []struct {
		id, code string
		balance  float64
		status   string
		expires  *time.Time
	}{
		{"card-a", "GC-72775202", 10, "ACTIVE", day(2026, 11, 20)},
		{"card-b", "GC-139818R347", 25, "EXPIRED", day(2026, 11, 23)},
		{"card-c", "GC-TODAY", 40, "ACTIVE", day(2026, 12, 12)},
		{"card-d", "GC-NEVER", 50, "ACTIVE", nil},
		{"card-e", "GC-SPENT", 0, "EXPIRED", day(2026, 10, 1)},
	} {
		card := giftCardForCompany(c.code, c.balance, c.status)
		card.ID, card.Currency, card.ExpiresAt = c.id, "EGP", c.expires
		h.repo.put("tenant-1", card)
	}
	return h
}

func managerCtx() context.Context { return userCtx("mgr-1") }

func TestRecognizeBreakageTakesExpiredBalancesToIncome(t *testing.T) {
	h := breakageHarness(t, fakeAuthz{manager: true})
	res, err := h.svc.RecognizeBreakage(managerCtx(), "tenant-1")
	if err != nil {
		t.Fatalf("RecognizeBreakage() = %v", err)
	}
	if res.Cards != 2 || res.Amount != 35 || res.Currency != "EGP" || len(res.Failed) != 0 {
		t.Fatalf("result = %+v", res)
	}
	if len(h.finance.requests) != 2 {
		t.Fatalf("journals = %d, want 2", len(h.finance.requests))
	}
	wantDay := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	for _, req := range h.finance.requests {
		var debit, credit float64
		for _, l := range req.Lines {
			debit += l.Debit
			credit += l.Credit
		}
		if debit != credit || debit <= 0 {
			t.Fatalf("unbalanced journal %+v", req)
		}
		if req.Lines[0].AccountID != acctGiftCardLiability || req.Lines[0].Debit <= 0 ||
			req.Lines[1].AccountID != acctGiftCardBreakage || req.Lines[1].Credit <= 0 {
			t.Fatalf("journal lines = %+v, want Dr gift card liability / Cr gift card breakage", req.Lines)
		}
		if !req.Date.Equal(wantDay) || req.JournalType != "gift_card_breakage" || req.ReferenceType != "gift_card" ||
			!strings.HasPrefix(req.DedupeKey, "giftcard-breakage:") {
			t.Fatalf("journal header = %+v", req)
		}
	}
	for id, want := range map[string]float64{"card-a": 10, "card-b": 25} {
		card := h.repo.cardsByID[id]
		if card.CurrentBalance != 0 || card.Status != "EXPIRED" {
			t.Fatalf("%s = %v %s, want 0 EXPIRED", id, card.CurrentBalance, card.Status)
		}
		entry, _ := h.repo.OpenBreakage(managerCtx(), "tenant-1", id)
		if entry == nil || entry.Amount != -want || entry.BalanceAfter != 0 || entry.ReferenceType != "BREAKAGE" || entry.ReferenceID != entry.ID {
			t.Fatalf("%s breakage entry = %+v", id, entry)
		}
	}
	if h.repo.cardsByID["card-c"].CurrentBalance != 40 || h.repo.cardsByID["card-d"].CurrentBalance != 50 {
		t.Fatal("a card still in date lost its balance")
	}

	// A second run finds nothing left and posts nothing.
	again, err := h.svc.RecognizeBreakage(managerCtx(), "tenant-1")
	if err != nil || again.Cards != 0 || again.Amount != 0 || len(h.finance.requests) != 2 {
		t.Fatalf("re-run = %+v, %v (journals %d)", again, err, len(h.finance.requests))
	}

	summary, err := h.svc.OutstandingSummary(managerCtx(), "tenant-1")
	if err != nil {
		t.Fatal(err)
	}
	if summary.Outstanding != 90 || summary.ExpiredValue != 0 || summary.RecognizedValue != 35 || summary.RecognizedCards != 2 {
		t.Fatalf("summary = %+v", summary)
	}
	if !summary.CanRecognizeBreakage {
		t.Fatal("manager was not offered manual breakage recognition")
	}
}

func TestRecognizeBreakageNeedsAManager(t *testing.T) {
	h := breakageHarness(t, fakeAuthz{})
	ctx := userCtx("cashier-1")
	summary, err := h.svc.OutstandingSummary(ctx, "tenant-1")
	if err != nil {
		t.Fatal(err)
	}
	if summary.CanRecognizeBreakage {
		t.Fatal("edit-only cashier was offered manual breakage recognition")
	}
	if _, err := h.svc.RecognizeBreakage(ctx, "tenant-1"); err == nil || !strings.Contains(err.Error(), "needs a manager") {
		t.Fatalf("cashier = %v", err)
	}
	if _, err := h.svc.RecognizeReviewedBreakage(ctx, "tenant-1", types.BreakageReview{Cards: 2, Amount: 35, Currency: "EGP"}); err == nil || !strings.Contains(err.Error(), "needs a manager") {
		t.Fatalf("reviewed run as cashier: %v", err)
	}
	if len(h.finance.requests) != 0 || h.repo.cardsByID["card-a"].CurrentBalance != 10 {
		t.Fatal("a refused run moved value")
	}
}

// A journal the ledger refuses (no breakage account mapped, a closed period)
// leaves every card as it was and says why.
func TestRecognizeBreakageRefusedJournalLeavesCards(t *testing.T) {
	h := breakageHarness(t, fakeAuthz{manager: true})
	h.finance.refuse = true
	_, err := h.svc.RecognizeBreakage(managerCtx(), "tenant-1")
	if err == nil || !strings.Contains(err.Error(), "journal entry was refused (period closed)") {
		t.Fatalf("error = %v", err)
	}
	if h.repo.cardsByID["card-a"].CurrentBalance != 10 || h.repo.cardsByID["card-b"].CurrentBalance != 25 || len(h.repo.ledgers) != 0 {
		t.Fatal("a refused journal still moved card value")
	}
}

// A card that cannot be recognised does not hold up the others.
func TestRecognizeBreakageReportsCardsItLeft(t *testing.T) {
	h := breakageHarness(t, fakeAuthz{manager: true})
	h.repo.cardsByID["card-a"].Currency = "USD"
	res, err := h.svc.RecognizeBreakage(managerCtx(), "tenant-1")
	if err != nil {
		t.Fatalf("RecognizeBreakage() = %v", err)
	}
	if res.Cards != 1 || res.Amount != 25 || len(res.Failed) != 1 || res.Failed[0].CardID != "card-a" ||
		!strings.Contains(res.Failed[0].Reason, "keeps its books in EGP") {
		t.Fatalf("result = %+v", res)
	}
}

// The daily run recognises breakage only where the company turned it on.
func TestAutoRecognizeBreakageFollowsTheSetting(t *testing.T) {
	h := breakageHarness(t, fakeAuthz{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})
	h.svc.salesSettings = func(context.Context, string) (salessettings.Settings, error) {
		return salessettings.Settings{}, nil
	}
	if res, ran, err := h.svc.AutoRecognizeBreakage(ctx); err != nil || ran || res != nil || len(h.finance.requests) != 0 {
		t.Fatalf("off: res=%+v ran=%v err=%v", res, ran, err)
	}
	h.svc.salesSettings = func(context.Context, string) (salessettings.Settings, error) {
		return salessettings.Settings{GiftCardAutoBreakage: true}, nil
	}
	res, ran, err := h.svc.AutoRecognizeBreakage(ctx)
	if err != nil || !ran || res.Cards != 2 || res.Amount != 35 {
		t.Fatalf("on: res=%+v ran=%v err=%v", res, ran, err)
	}
}

type recordingBreakageRunner struct{ scopes []string }

func (r *recordingBreakageRunner) AutoRecognizeBreakage(ctx context.Context) (*types.BreakageResult, bool, error) {
	scope := tenant.FromContext(ctx)
	r.scopes = append(r.scopes, scope.TenantID+"/"+scope.CompanyID)
	return &types.BreakageResult{Cards: 1}, true, nil
}

func TestBreakageJobRunsEachEnabledCompanyInItsScope(t *testing.T) {
	runner := &recordingBreakageRunner{}
	job := NewBreakageJob(nil, runner, func(_ context.Context, tenantID, pluginID string) bool {
		return pluginID == "giftcards" && tenantID != "t-off"
	})
	job.companies = func(context.Context) ([][2]string, error) {
		return [][2]string{{"t1", "c1"}, {"t1", "c2"}, {"t-off", "c3"}}, nil
	}
	cards, err := job.RunOnce(context.Background())
	if err != nil || cards != 2 || strings.Join(runner.scopes, ",") != "t1/c1,t1/c2" {
		t.Fatalf("cards=%d err=%v scopes=%v", cards, err, runner.scopes)
	}
}

// Extending the expiry of a card whose balance was taken to income puts the
// balance back: the opposite journal, a BREAKAGE_REVERSAL entry, and the card
// ACTIVE again, in the update's transaction.
func TestExtendingExpiryReversesBreakage(t *testing.T) {
	h := breakageHarness(t, fakeAuthz{manager: true})
	if _, err := h.svc.RecognizeBreakage(managerCtx(), "tenant-1"); err != nil {
		t.Fatal(err)
	}
	breakage, _ := h.repo.OpenBreakage(managerCtx(), "tenant-1", "card-b")
	data := map[string]any{"expiry_date": "2027-06-30", "status": "EXPIRED"}
	if err := h.svc.normalizeGiftCardUpdate(managerCtx(), "card-b", data); err != nil {
		t.Fatalf("extend expiry: %v", err)
	}
	card := h.repo.cardsByID["card-b"]
	if data["status"] != "ACTIVE" || data["balance"] != 25.0 {
		t.Fatalf("the update sets status %v and balance %v", data["status"], data["balance"])
	}
	last := h.finance.requests[len(h.finance.requests)-1]
	if last.Lines[0].AccountID != acctGiftCardBreakage || last.Lines[0].Debit != 25 ||
		last.Lines[1].AccountID != acctGiftCardLiability || last.Lines[1].Credit != 25 ||
		last.JournalType != "gift_card_breakage_reversal" || last.DedupeKey != "giftcard-breakage-reversal:"+breakage.ID {
		t.Fatalf("reversal journal = %+v", last)
	}
	entry := h.repo.ledgers[len(h.repo.ledgers)-1]
	if entry.TransactionType != types.LedgerBreakageReversal || entry.Amount != 25 || entry.BalanceAfter != 25 || entry.ReferenceID != breakage.ID {
		t.Fatalf("reversal entry = %+v", entry)
	}
	// The update then writes it.
	expiry := data["expiry_date"].(time.Time)
	card.ExpiresAt, card.CurrentBalance, card.Status = &expiry, 25, "ACTIVE"
	summary, _ := h.svc.OutstandingSummary(managerCtx(), "tenant-1")
	if summary.RecognizedValue != 10 || summary.RecognizedCards != 1 || summary.Outstanding != 115 {
		t.Fatalf("summary after reversal = %+v", summary)
	}
}

func TestExtendingExpiryOfARecognisedCardNeedsAManager(t *testing.T) {
	h := breakageHarness(t, fakeAuthz{manager: true})
	if _, err := h.svc.RecognizeBreakage(managerCtx(), "tenant-1"); err != nil {
		t.Fatal(err)
	}
	h.svc.authz = fakeAuthz{}
	err := h.svc.normalizeGiftCardUpdate(userCtx("clerk-1"), "card-a", map[string]any{"expiry_date": "2027-06-30"})
	if err == nil || !strings.Contains(err.Error(), "a manager must extend its expiry") {
		t.Fatalf("clerk = %v", err)
	}
	if h.repo.cardsByID["card-a"].CurrentBalance != 0 {
		t.Fatal("a refused extension restored the balance")
	}
}

// Moving the expiry of an expired card to another past day, or editing its
// other fields, changes nothing about its value.
func TestExpiredCardStaysExpiredWithoutANewExpiry(t *testing.T) {
	h := breakageHarness(t, fakeAuthz{manager: true})
	if _, err := h.svc.RecognizeBreakage(managerCtx(), "tenant-1"); err != nil {
		t.Fatal(err)
	}
	journals := len(h.finance.requests)
	data := map[string]any{"expiry_date": "2026-12-01", "status": "EXPIRED"}
	if err := h.svc.normalizeGiftCardUpdate(managerCtx(), "card-a", data); err != nil {
		t.Fatal(err)
	}
	if data["status"] != "EXPIRED" || h.repo.cardsByID["card-a"].CurrentBalance != 0 || len(h.finance.requests) != journals {
		t.Fatalf("status %v, balance %v", data["status"], h.repo.cardsByID["card-a"].CurrentBalance)
	}
	if err := h.svc.normalizeGiftCardUpdate(managerCtx(), "card-a", map[string]any{"status": "ACTIVE"}); err == nil {
		t.Fatal("an expired card was made active without a new expiry")
	}
}

// An expired card marked at the till but not yet recognised comes back with
// its balance; one with nothing on it comes back used up.
func TestExtendingExpiryWithoutBreakage(t *testing.T) {
	h := breakageHarness(t, fakeAuthz{})
	data := map[string]any{"expiry_date": nil}
	if err := h.svc.normalizeGiftCardUpdate(userCtx("clerk-1"), "card-b", data); err != nil {
		t.Fatal(err)
	}
	if data["status"] != "ACTIVE" || len(h.finance.requests) != 0 {
		t.Fatalf("status = %v", data["status"])
	}
	data = map[string]any{"expiry_date": "2027-01-31"}
	if err := h.svc.normalizeGiftCardUpdate(userCtx("clerk-1"), "card-e", data); err != nil {
		t.Fatal(err)
	}
	if data["status"] != "EXHAUSTED" {
		t.Fatalf("spent card status = %v", data["status"])
	}
}

// An expired card's value leaves the books through breakage, not by
// cancelling the card.
func TestCancellingAnExpiredCardWithValueIsRefused(t *testing.T) {
	h := breakageHarness(t, fakeAuthz{manager: true})
	err := h.svc.normalizeGiftCardUpdate(managerCtx(), "card-b", map[string]any{"status": "CANCELLED"})
	if err == nil || !strings.Contains(err.Error(), "recognize expired balances as income first") {
		t.Fatalf("cancel = %v", err)
	}
	if err := h.svc.normalizeGiftCardUpdate(managerCtx(), "card-e", map[string]any{"status": "CANCELLED"}); err != nil {
		t.Fatalf("cancelling a spent expired card: %v", err)
	}
}

// An edit cannot move a live card's expiry before today in the company
// timezone (breakage would take its balance to income); today, a later day or
// none stays allowed. An expired or cancelled card keeps its own rules.
func TestEditCannotExpireALiveCardEarly(t *testing.T) {
	h := breakageHarness(t, fakeAuthz{})
	for _, c := range []struct{ id, code, status string }{
		{"card-f", "GC-USED", "EXHAUSTED"},
		{"card-g", "GC-VOID", "CANCELLED"},
	} {
		card := giftCardForCompany(c.code, 0, c.status)
		card.ID, card.Currency = c.id, "EGP"
		h.repo.put("tenant-1", card)
	}
	edit := func(id string, expiry any) (map[string]any, error) {
		data := map[string]any{"expiry_date": expiry}
		return data, h.svc.normalizeGiftCardUpdate(userCtx("clerk-1"), id, data)
	}
	for _, tc := range []struct {
		card string
		day  any
		ok   bool
	}{
		{"card-d", "2026-12-11", false},
		{"card-c", "2026-12-01", false},
		{"card-f", "2026-12-11", false},
		{"card-d", "2026-12-12", true},
		{"card-c", "2027-01-31", true},
		{"card-c", nil, true},
		{"card-c", "", true},
		{"card-a", "2026-11-01", true}, // ACTIVE but already past its expiry
		{"card-b", "2026-12-01", true},
		{"card-g", "2026-12-01", true},
	} {
		data, err := edit(tc.card, tc.day)
		switch {
		case tc.ok && err != nil:
			t.Errorf("%s to %v: %v", tc.card, tc.day, err)
		case !tc.ok && (err == nil || !strings.Contains(err.Error(), "cannot be before today")):
			t.Errorf("%s to %v: error = %v, want a refusal", tc.card, tc.day, err)
		case tc.ok && tc.day != nil && tc.day != "" && data["expiry_date"] == nil:
			t.Errorf("%s to %v: expiry was dropped", tc.card, tc.day)
		}
	}

	// At 01:00 in Cairo it is still 11 December in UTC, but the company's
	// 11 December has passed.
	h.now = time.Date(2026, 12, 12, 1, 0, 0, 0, cairo)
	if _, err := edit("card-d", "2026-12-11"); err == nil {
		t.Fatal("the company's yesterday was accepted")
	}
	if _, err := edit("card-d", "2026-12-12"); err != nil {
		t.Fatalf("the company's today: %v", err)
	}
}

// A card stored with a midnight expiry stays valid through that day in the
// company timezone, so it can be replaced on it; one past it cannot.
func TestReplacingACardOnItsExpiryDay(t *testing.T) {
	h := breakageHarness(t, fakeAuthz{manager: true})
	res, err := h.svc.ReplaceCard(managerCtx(), "tenant-1", types.ReplaceCardRequest{CardID: "card-c", Reason: "lost"})
	if err != nil {
		t.Fatalf("replace on the expiry day: %v", err)
	}
	if res.Card.CurrentBalance != 40 || res.Card.ExpiresAt == nil || !res.Card.ExpiresAt.Equal(*res.Replaced.ExpiresAt) {
		t.Fatalf("replacement = %+v", res.Card)
	}
	_, err = h.svc.ReplaceCard(managerCtx(), "tenant-1", types.ReplaceCardRequest{CardID: "card-a"})
	if err == nil || !strings.Contains(err.Error(), "has expired") {
		t.Fatalf("replace past the expiry day = %v", err)
	}
}

func TestValidityDay(t *testing.T) {
	for _, tc := range []struct {
		issued time.Time
		months int
		want   string
	}{
		{time.Date(2026, 12, 12, 10, 0, 0, 0, cairo), 12, "2027-12-12"},
		{time.Date(2027, 1, 31, 12, 0, 0, 0, cairo), 1, "2027-02-28"},
		{time.Date(2027, 1, 31, 12, 0, 0, 0, cairo), 13, "2028-02-29"},
		{time.Date(2026, 8, 31, 12, 0, 0, 0, cairo), 6, "2027-02-28"},
		// 23:30 UTC on 31 December is already 1 January in Cairo.
		{time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC), 12, "2028-01-01"},
	} {
		if got := validityDay(tc.issued, tc.months, cairo); got != tc.want {
			t.Errorf("validityDay(%v, %d) = %s, want %s", tc.issued, tc.months, got, tc.want)
		}
	}
}

// Cards issued at the back office, sold at the till or created through the
// cards page without an expiry take the company's validity; with no
// validity set they never expire.
func TestNewCardsTakeTheValidityPolicy(t *testing.T) {
	wantExpiry := func(t *testing.T, got *time.Time, want string) {
		t.Helper()
		if want == "" {
			if got != nil {
				t.Fatalf("expiry = %v, want none", got)
			}
			return
		}
		day, _ := time.ParseInLocation(time.DateOnly, want, cairo)
		end := day.AddDate(0, 0, 1).Add(-time.Nanosecond)
		if got == nil || !got.Equal(end) {
			t.Fatalf("expiry = %v, want the end of %s in Cairo (%v)", got, want, end.UTC())
		}
	}
	for _, months := range []int{0, 12} {
		want := ""
		if months > 0 {
			want = "2027-12-12"
		}
		h := breakageHarness(t, fakeAuthz{manager: true})
		h.svc.salesSettings = func(_ context.Context, companyID string) (salessettings.Settings, error) {
			if companyID != "company-1" {
				t.Fatalf("settings read for %q", companyID)
			}
			return salessettings.Settings{GiftCardValidityMonths: months}, nil
		}
		issued, err := h.svc.IssueCard(managerCtx(), "tenant-1", types.ManualIssueRequest{
			Amount: 25, IdempotencyKey: "k-1", Funding: types.Funding{Mode: "goodwill", Reason: "apology"},
		})
		if err != nil {
			t.Fatal(err)
		}
		wantExpiry(t, issued.Card.ExpiresAt, want)

		sold, err := h.svc.IssueForReference(managerCtx(), "tenant-1", types.IssueRequest{
			Amount: 30, ReferenceType: "sale", ReferenceID: "sale-1:0",
		})
		if err != nil {
			t.Fatal(err)
		}
		wantExpiry(t, sold.Card.ExpiresAt, want)

		for _, data := range []map[string]any{{"card_number": "GC-NEW-1"}, {"card_number": "GC-NEW-2", "expiry_date": ""}} {
			if err := h.svc.normalizeGiftCardCreate(managerCtx(), data); err != nil {
				t.Fatal(err)
			}
			got, _ := data["expiry_date"].(time.Time)
			if months == 0 {
				if data["expiry_date"] != nil {
					t.Fatalf("create expiry = %v, want none", data["expiry_date"])
				}
				continue
			}
			wantExpiry(t, &got, want)
		}

		// An imported card counts from the day it was issued.
		if months > 0 {
			imported := map[string]any{"card_number": "GC-OLD-1", "issued_date": "2026-01-31"}
			if err := h.svc.normalizeGiftCardCreate(managerCtx(), imported); err != nil {
				t.Fatal(err)
			}
			got, _ := imported["expiry_date"].(time.Time)
			wantExpiry(t, &got, "2027-01-31")
		}

		// A typed expiry wins over the policy.
		typed := map[string]any{"card_number": "GC-NEW-3", "expiry_date": "2027-03-01"}
		if err := h.svc.normalizeGiftCardCreate(managerCtx(), typed); err != nil {
			t.Fatal(err)
		}
		got, _ := typed["expiry_date"].(time.Time)
		wantExpiry(t, &got, "2027-03-01")
	}
}

// A settings read that fails stops the issue rather than issuing a card
// with no expiry by mistake.
func TestIssueFailsWhenTheValidityCannotBeRead(t *testing.T) {
	h := breakageHarness(t, fakeAuthz{manager: true})
	h.svc.salesSettings = func(context.Context, string) (salessettings.Settings, error) {
		return salessettings.Settings{}, errors.New("settings unavailable")
	}
	if _, err := h.svc.IssueForReference(managerCtx(), "tenant-1", types.IssueRequest{
		Amount: 30, ReferenceType: "sale", ReferenceID: "sale-1:0",
	}); err == nil {
		t.Fatal("issued a card without reading the validity")
	}
}

var _ plugincaps.FinancePostPort = (*fakeFinance)(nil)
