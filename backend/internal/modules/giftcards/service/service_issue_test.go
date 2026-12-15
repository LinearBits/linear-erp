package service

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestIssueForReference(t *testing.T) {
	t.Run("new card gets a server code, a hashed PIN and an ISSUE row", func(t *testing.T) {
		repo := newGiftCardRepoStub()
		repo.companyCurrency = "EGP"
		svc := newGiftCardService(repo)
		res, err := svc.IssueForReference(giftCardCompanyCtx(), "tenant-1", types.IssueRequest{
			Amount: 50.004, ReferenceType: "sale", ReferenceID: "sale-1:0", IssuedBy: "user-1", CustomerID: "cust-1",
		})
		if err != nil {
			t.Fatalf("IssueForReference() error = %v", err)
		}
		card := res.Card
		if len(card.Code) != 16 || card.CurrentBalance != 50 || card.Currency != "EGP" || card.IssuedBy != "user-1" || card.CustomerID != "cust-1" {
			t.Fatalf("card = %#v", card)
		}
		if len(res.PIN) != giftCardPINDigits || res.Reloaded || res.Idempotent {
			t.Fatalf("result = %#v", res)
		}
		hash := repo.pinHashes[card.ID]
		if hash == "" || hash == res.PIN || bcrypt.CompareHashAndPassword([]byte(hash), []byte(res.PIN)) != nil {
			t.Fatalf("pin hash %q does not verify the issued PIN", hash)
		}
		if len(repo.ledgers) != 1 || repo.ledgers[0].TransactionType != "ISSUE" || repo.ledgers[0].ReferenceID != "sale-1:0" || repo.ledgers[0].Amount != 50 {
			t.Fatalf("ledgers = %#v", repo.ledgers)
		}

		again, err := svc.IssueForReference(giftCardCompanyCtx(), "tenant-1", types.IssueRequest{
			Amount: 50, ReferenceType: "sale", ReferenceID: "sale-1:0",
		})
		if err != nil {
			t.Fatalf("replay error = %v", err)
		}
		if !again.Idempotent || !again.PINWithheld || again.PIN != "" || again.Card.ID != card.ID || len(repo.ledgers) != 1 || card.CurrentBalance != 50 {
			t.Fatalf("replay = %#v, ledgers %d, balance %v", again, len(repo.ledgers), card.CurrentBalance)
		}
	})

	t.Run("card number loads the existing card", func(t *testing.T) {
		repo := newGiftCardRepoStub()
		card := giftCardForCompany("CODE", 0, "EXHAUSTED")
		card.Currency = "USD"
		repo.put("tenant-1", card)
		svc := newGiftCardService(repo)
		res, err := svc.IssueForReference(giftCardCompanyCtx(), "tenant-1", types.IssueRequest{
			Amount: 20, CardNumber: "CODE", ReferenceType: "sale", ReferenceID: "sale-2:1",
		})
		if err != nil {
			t.Fatalf("reload error = %v", err)
		}
		if !res.Reloaded || res.PIN != "" || card.CurrentBalance != 20 || card.Status != "ACTIVE" {
			t.Fatalf("reload = %#v card %#v", res, card)
		}
		if len(repo.ledgers) != 1 || repo.ledgers[0].TransactionType != "LOAD" {
			t.Fatalf("ledgers = %#v", repo.ledgers)
		}
		again, err := svc.IssueForReference(giftCardCompanyCtx(), "tenant-1", types.IssueRequest{
			Amount: 20, CardNumber: "CODE", ReferenceType: "sale", ReferenceID: "sale-2:1",
		})
		if err != nil || !again.Idempotent || !again.Reloaded || again.PINWithheld || card.CurrentBalance != 20 {
			t.Fatalf("reload replay = %#v, %v, balance %v", again, err, card.CurrentBalance)
		}
	})

	errCases := []struct {
		name    string
		card    *types.GiftCard
		req     types.IssueRequest
		wantErr string
	}{
		{name: "missing reference", req: types.IssueRequest{Amount: 10, ReferenceType: "sale"}, wantErr: "reference"},
		{name: "zero amount", req: types.IssueRequest{Amount: 0, ReferenceType: "sale", ReferenceID: "s"}, wantErr: "greater than zero"},
		{name: "not the base currency", req: types.IssueRequest{Amount: 5, Currency: "EUR", ReferenceType: "sale", ReferenceID: "s"}, wantErr: "issued in the company currency USD"},
		{name: "unknown card", req: types.IssueRequest{Amount: 5, CardNumber: "NOPE", ReferenceType: "sale", ReferenceID: "s"}, wantErr: "not found"},
		{
			name: "cancelled card cannot be loaded", card: giftCardForCompany("DEAD", 0, "CANCELLED"),
			req: types.IssueRequest{Amount: 5, CardNumber: "DEAD", ReferenceType: "sale", ReferenceID: "s"}, wantErr: "not eligible",
		},
		{
			name: "currency mismatch", card: &types.GiftCard{Base: types.Base{CompanyID: "company-1"}, Code: "EUR1", Status: "ACTIVE", Currency: "EUR"},
			req: types.IssueRequest{Amount: 5, CardNumber: "EUR1", ReferenceType: "sale", ReferenceID: "s"}, wantErr: "is in EUR",
		},
	}
	for _, tt := range errCases {
		t.Run(tt.name, func(t *testing.T) {
			repo := newGiftCardRepoStub()
			if tt.card != nil {
				repo.put("tenant-1", tt.card)
			}
			_, err := newGiftCardService(repo).IssueForReference(giftCardCompanyCtx(), "tenant-1", tt.req)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tt.wantErr)) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestIssueForReferenceReplayRejectsDifferentCard(t *testing.T) {
	repo := newGiftCardRepoStub()
	first := giftCardForCompany("FIRST", 0, "EXHAUSTED")
	second := giftCardForCompany("SECOND", 0, "EXHAUSTED")
	repo.put("tenant-1", first)
	repo.put("tenant-1", second)
	svc := newGiftCardService(repo)
	request := types.IssueRequest{Amount: 20, CardNumber: first.Code, ReferenceType: "sale", ReferenceID: "sale-1:0"}
	if _, err := svc.IssueForReference(giftCardCompanyCtx(), "tenant-1", request); err != nil {
		t.Fatalf("initial load: %v", err)
	}
	for _, cardNumber := range []string{second.Code, ""} {
		request.CardNumber = cardNumber
		if _, err := svc.IssueForReference(giftCardCompanyCtx(), "tenant-1", request); !apperr.IsConflict(err) {
			t.Errorf("replay with card %q: got %v, want conflict", cardNumber, err)
		}
	}
	if len(repo.ledgers) != 1 || first.CurrentBalance != 20 || second.CurrentBalance != 0 {
		t.Fatalf("replay changed funding: ledgers=%d, first=%v, second=%v", len(repo.ledgers), first.CurrentBalance, second.CurrentBalance)
	}

	newCardRequest := types.IssueRequest{Amount: 10, ReferenceType: "sale", ReferenceID: "sale-2:0"}
	if _, err := svc.IssueForReference(giftCardCompanyCtx(), "tenant-1", newCardRequest); err != nil {
		t.Fatalf("initial new-card issue: %v", err)
	}
	newCardRequest.CardNumber = second.Code
	if _, err := svc.IssueForReference(giftCardCompanyCtx(), "tenant-1", newCardRequest); !apperr.IsConflict(err) {
		t.Fatalf("replay changing issue to load: got %v, want conflict", err)
	}
	newCardRequest.CardNumber = ""
	newCardRequest.CustomerID = "different-customer"
	if _, err := svc.IssueForReference(giftCardCompanyCtx(), "tenant-1", newCardRequest); !apperr.IsConflict(err) {
		t.Fatalf("replay changing the customer: got %v, want conflict", err)
	}
}

func TestVoidIssue(t *testing.T) {
	tests := []struct {
		name        string
		spend       float64
		wantErr     string
		wantVoided  float64
		wantStatus  string
		wantBalance float64
	}{
		{name: "unspent card is cancelled", wantVoided: 30, wantStatus: "CANCELLED", wantBalance: 0},
		{name: "spent card refuses the void", spend: 5, wantErr: "already been used", wantStatus: "ACTIVE", wantBalance: 25},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newGiftCardRepoStub()
			svc := newGiftCardService(repo)
			res, err := svc.IssueForReference(giftCardCompanyCtx(), "tenant-1", types.IssueRequest{Amount: 30, ReferenceType: "sale", ReferenceID: "sale-9:0"})
			if err != nil {
				t.Fatalf("issue: %v", err)
			}
			card := res.Card
			if tt.spend > 0 {
				if err := svc.ChargeCardByID(giftCardCompanyCtx(), "tenant-1", card.ID, redeemToken(t, card.ID), tt.spend, "sale", "sale-10"); err != nil {
					t.Fatalf("spend: %v", err)
				}
			}
			voided, err := svc.VoidIssue(giftCardCompanyCtx(), "tenant-1", "sale", "sale-9")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
			} else if err != nil || voided != tt.wantVoided {
				t.Fatalf("VoidIssue = %v, %v; want %v", voided, err, tt.wantVoided)
			}
			if card.Status != tt.wantStatus || card.CurrentBalance != tt.wantBalance {
				t.Fatalf("card = %v/%s, want %v/%s", card.CurrentBalance, card.Status, tt.wantBalance, tt.wantStatus)
			}
			if tt.wantErr == "" {
				again, err := svc.VoidIssue(giftCardCompanyCtx(), "tenant-1", "sale", "sale-9")
				if err != nil || again != 0 {
					t.Fatalf("second VoidIssue = %v, %v; want 0, nil", again, err)
				}
			}
		})
	}
}

func giftCardCashierCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "cashier-1"})
}

func TestVerifyCardRequiresPINAndIssuesRedemptionToken(t *testing.T) {
	approval.SetSigningSecret("giftcards-test")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	repo := newGiftCardRepoStub()
	svc := newGiftCardService(repo)
	ctx := giftCardCashierCtx()
	res, err := svc.IssueForReference(ctx, "tenant-1", types.IssueRequest{Amount: 10, ReferenceType: "sale", ReferenceID: "s-1:0"})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	code := res.Card.Code
	if _, err := svc.VerifyCard(ctx, "tenant-1", code, ""); err == nil || !strings.Contains(err.Error(), "PIN") {
		t.Fatalf("no PIN error = %v", err)
	}
	if _, err := svc.VerifyCard(ctx, "tenant-1", code, "000000x"); err == nil || !strings.Contains(err.Error(), "invalid gift card PIN") {
		t.Fatalf("wrong PIN error = %v", err)
	}
	verified, err := svc.VerifyCard(ctx, "tenant-1", code, res.PIN)
	if err != nil || verified.RedemptionToken == "" || verified.Card.ID != res.Card.ID {
		t.Fatalf("right PIN = %+v, %v", verified, err)
	}
	if err := svc.ChargeCardByID(ctx, "tenant-1", res.Card.ID, verified.RedemptionToken, 4, "sale", "sale-2:"+res.Card.ID); err != nil {
		t.Fatalf("charge with the token: %v", err)
	}
	if err := svc.ChargeCardByID(ctx, "tenant-1", res.Card.ID, verified.RedemptionToken, 4, "sale", "sale-2:"+res.Card.ID); err != nil {
		t.Fatalf("a retry of the same charge is a no-op: %v", err)
	}
	if err := svc.ChargeCardByID(ctx, "tenant-1", res.Card.ID, verified.RedemptionToken, 1, "sale", "sale-3:"+res.Card.ID); apperr.HTTPStatus(err) != http.StatusForbidden {
		t.Fatalf("reusing the token for another sale = %v, want 403", err)
	}
	if res.Card.CurrentBalance != 6 {
		t.Fatalf("balance = %v, want 6", res.Card.CurrentBalance)
	}
}

func TestVerifyCardRejectsCardsThatCannotBeSpent(t *testing.T) {
	repo := newGiftCardRepoStub()
	svc := newGiftCardService(repo)
	ctx := giftCardCashierCtx()
	issued, err := svc.IssueForReference(ctx, "tenant-1", types.IssueRequest{Amount: 10, ReferenceType: "sale", ReferenceID: "s-2:0"})
	if err != nil {
		t.Fatal(err)
	}
	card := issued.Card
	card.Status = "CANCELLED"
	if _, err := svc.VerifyCard(ctx, "tenant-1", card.Code, issued.PIN); err == nil || !strings.Contains(err.Error(), "not active") {
		t.Fatalf("cancelled card verification: %v", err)
	}
	card.Status = "ACTIVE"
	expired := time.Now().AddDate(0, 0, -2)
	card.ExpiresAt = &expired
	if _, err := svc.VerifyCard(ctx, "tenant-1", card.Code, issued.PIN); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expired card verification: %v", err)
	}
}

func TestChargeCardByIDNeedsTheCardsRedemptionToken(t *testing.T) {
	repo := newGiftCardRepoStub()
	card := giftCardForCompany("CODE", 50, "ACTIVE")
	other := giftCardForCompany("OTHER", 50, "ACTIVE")
	repo.put("tenant-1", card)
	repo.put("tenant-1", other)
	svc := newGiftCardService(repo)
	ctx := giftCardCompanyCtx()
	cases := map[string]string{"no token": "", "another card's token": redeemToken(t, other.ID), "not a token": "x.y"}
	for name, token := range cases {
		if err := svc.ChargeCardByID(ctx, "tenant-1", card.ID, token, 5, "sale", "sale-1"); apperr.HTTPStatus(err) != http.StatusForbidden {
			t.Errorf("%s: error = %v, want 403", name, err)
		}
	}
	if err := svc.ChargeCardByID(ctx, "tenant-1", card.ID, redeemToken(t, card.ID), 5.005, "sale", "sale-1"); err == nil || !strings.Contains(err.Error(), "whole number of USD minor units") {
		t.Errorf("fractional cents error = %v", err)
	}
	if card.CurrentBalance != 50 || repo.chargeCalls != 0 {
		t.Fatalf("refused charges moved value: balance %v, calls %d", card.CurrentBalance, repo.chargeCalls)
	}
}

func TestGiftCardsStayInTheBaseCurrency(t *testing.T) {
	repo := newGiftCardRepoStub()
	eur := giftCardForCompany("EUR1", 50, "ACTIVE")
	eur.Currency = "EUR"
	repo.put("tenant-1", eur)
	svc := newGiftCardService(repo)
	ctx := giftCardCompanyCtx()
	if err := svc.ChargeCardByID(ctx, "tenant-1", eur.ID, redeemToken(t, eur.ID), 5, "sale", "sale-1"); err == nil || !strings.Contains(err.Error(), "trades in USD") {
		t.Errorf("charge of a EUR card = %v", err)
	}
	if _, err := svc.LoadCard(ctx, "tenant-1", types.LoadRequest{
		Code: "EUR1", Amount: 5, ReferenceType: "topup", ReferenceID: "t-1", Funding: types.Funding{PaymentMethod: "card"},
	}); err == nil || !strings.Contains(err.Error(), "trades in USD") {
		t.Errorf("load of a EUR card = %v", err)
	}
	if _, err := svc.Create(ctx, map[string]any{"currency": "EUR"}); err == nil || !strings.Contains(err.Error(), "company currency USD") {
		t.Errorf("create in EUR = %v", err)
	}
}

func TestIssueCardRequiresAnIdempotencyKey(t *testing.T) {
	svc := newGiftCardService(newGiftCardRepoStub())
	_, err := svc.IssueCard(giftCardCompanyCtx(), "tenant-1", types.ManualIssueRequest{Amount: 10, Funding: types.Funding{PaymentMethod: "card"}})
	if err == nil || !strings.Contains(err.Error(), "idempotency_key") {
		t.Fatalf("error = %v, want idempotency_key required", err)
	}
}

func TestChargeAndLoadRequireReference(t *testing.T) {
	repo := newGiftCardRepoStub()
	card := giftCardForCompany("CODE", 50, "ACTIVE")
	repo.put("tenant-1", card)
	svc := newGiftCardService(repo)
	ctx := giftCardCompanyCtx()
	calls := []struct {
		name string
		run  func() error
	}{
		{"ChargeCardByID", func() error { return svc.ChargeCardByID(ctx, "tenant-1", card.ID, "tok", 5, "", "") }},
		{"ChargeCardByID missing id", func() error { return svc.ChargeCardByID(ctx, "tenant-1", card.ID, "tok", 5, "sale", " ") }},
		{"LoadCard", func() error {
			_, err := svc.LoadCard(ctx, "tenant-1", types.LoadRequest{Code: "CODE", Amount: 5, ReferenceID: "x", Funding: types.Funding{PaymentMethod: "cash"}})
			return err
		}},
	}
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			if err := c.run(); err == nil || !strings.Contains(err.Error(), "reference") {
				t.Fatalf("error = %v, want reference validation", err)
			}
		})
	}
	if card.CurrentBalance != 50 || repo.chargeCalls != 0 {
		t.Fatalf("card was debited without a reference: %v", card.CurrentBalance)
	}
}

func TestExpiryUsesCompanyTimezoneWholeDay(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*3600)
	now := time.Now().UTC()
	y, m, d := now.In(loc).Date()
	todayMidnightUTC := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	yesterdayMidnightUTC := todayMidnightUTC.AddDate(0, 0, -1)
	exact := now.Add(-time.Minute)

	tests := []struct {
		name    string
		expiry  time.Time
		expired bool
	}{
		{name: "date-only expiry today stays valid all company day", expiry: todayMidnightUTC, expired: false},
		{name: "date-only expiry yesterday is expired", expiry: yesterdayMidnightUTC, expired: true},
		{name: "exact instant in the past is expired", expiry: exact, expired: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newGiftCardRepoStub()
			repo.companyLoc = loc
			svc := newDefaultServiceForTest(repo)
			expiry := tt.expiry
			card := giftCardForCompany("CODE", 10, "ACTIVE")
			card.ExpiresAt = &expiry
			expired, cutoff := svc.expiryCheck(giftCardCompanyCtx(), "tenant-1", card, now)
			if expired != tt.expired {
				t.Fatalf("expired = %v, want %v", expired, tt.expired)
			}
			if !expired && !expiry.After(cutoff) {
				t.Fatalf("cutoff %v would make the atomic UPDATE reject expiry %v", cutoff, expiry)
			}
		})
	}
}
