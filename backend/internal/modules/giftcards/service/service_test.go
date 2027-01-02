package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestGenerateCodeUsesExpectedAlphabet(t *testing.T) {
	code, err := generateCode()
	if err != nil {
		t.Fatalf("generateCode() error = %v", err)
	}
	if len(code) != 16 {
		t.Fatalf("code length = %d, want 16", len(code))
	}
	for _, r := range code {
		if !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", r) {
			t.Fatalf("code contains unexpected rune %q", r)
		}
	}
}

func TestDefaultServiceIssueCardCreatesCardAndOpeningLedger(t *testing.T) {
	repo := newGiftCardRepoStub()
	svc := newGiftCardService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})

	res, err := svc.IssueCard(ctx, "tenant-1", types.ManualIssueRequest{
		CustomerID: "customer-1", Amount: 125.50, IdempotencyKey: "k-1", Funding: types.Funding{PaymentMethod: "card"},
	})
	if err != nil {
		t.Fatalf("IssueCard() error = %v", err)
	}
	card := res.Card
	if len(res.PIN) != giftCardPINDigits || res.PaymentID == "" {
		t.Fatalf("issue result = %#v", res)
	}
	if card.TenantID != "tenant-1" || card.CompanyID != "company-1" || card.CustomerID != "customer-1" {
		t.Fatalf("card scope/customer = %#v", card)
	}
	if len(card.Code) != 16 || card.Currency != "USD" || card.Status != "ACTIVE" {
		t.Fatalf("card defaults = %#v", card)
	}
	if card.InitialBalance != 125.50 || card.CurrentBalance != 125.50 {
		t.Fatalf("card balances = initial %.2f current %.2f", card.InitialBalance, card.CurrentBalance)
	}
	if len(repo.ledgers) != 1 {
		t.Fatalf("ledger count = %d, want 1", len(repo.ledgers))
	}
	ledger := repo.ledgers[0]
	if ledger.GiftCardID != card.ID || ledger.TransactionType != "ISSUE" || ledger.Amount != 125.50 || ledger.BalanceAfter != 125.50 {
		t.Fatalf("opening ledger = %#v", ledger)
	}
}

func TestDefaultServiceIssueCardRejectsInvalidAmountAndCollisionExhaustion(t *testing.T) {
	repo := newGiftCardRepoStub()
	svc := newGiftCardService(repo)
	if _, err := svc.IssueCard(context.Background(), "tenant-1", types.ManualIssueRequest{IdempotencyKey: "k-1", Funding: types.Funding{PaymentMethod: "card"}}); err == nil {
		t.Fatal("expected invalid amount error")
	}

	repo.alwaysCollide = true
	if _, err := svc.IssueCard(giftCardCompanyCtx(), "tenant-1", types.ManualIssueRequest{Amount: 10, IdempotencyKey: "k-1", Funding: types.Funding{PaymentMethod: "card"}}); err == nil || !strings.Contains(err.Error(), "unique gift card code") {
		t.Fatalf("collision error = %v", err)
	}
}

func TestDefaultServiceGetBalance(t *testing.T) {
	repo := newGiftCardRepoStub()
	card := giftCardForCompany("CODE", 20, "ACTIVE")
	repo.cardsByCode["tenant-1:CODE"] = card
	svc := newGiftCardService(repo)
	ctx := giftCardCompanyCtx()

	got, err := svc.GetBalance(ctx, "tenant-1", "CODE")
	if err != nil {
		t.Fatalf("GetBalance() error = %v", err)
	}
	if got != card {
		t.Fatalf("GetBalance returned %#v, want original card", got)
	}
	if fromContext, err := svc.GetBalance(ctx, "", "CODE"); err != nil || fromContext != card {
		t.Fatalf("GetBalance with context tenant = %#v, %v; want original card", fromContext, err)
	}
	if _, err := svc.GetBalance(ctx, "tenant-1", "MISSING"); !apperr.IsNotFound(err) {
		t.Fatalf("expected not found error, got %v", err)
	}
}

func TestGiftCardServiceRejectsTenantMismatch(t *testing.T) {
	ctx := giftCardCompanyCtx()
	for _, tc := range []struct {
		name string
		run  func(types.Service) error
	}{
		{"issue", func(s types.Service) error {
			_, err := s.IssueCard(ctx, "tenant-2", types.ManualIssueRequest{Amount: 10, IdempotencyKey: "issue-1", Funding: types.Funding{PaymentMethod: "card"}})
			return err
		}},
		{"balance", func(s types.Service) error { _, err := s.GetBalance(ctx, "tenant-2", "CODE"); return err }},
		{"charge", func(s types.Service) error {
			return s.ChargeCardByID(ctx, "tenant-2", "card-1", "token", 10, "sale", "sale-1")
		}},
		{"load", func(s types.Service) error {
			_, err := s.LoadCard(ctx, "tenant-2", types.LoadRequest{Code: "CODE", Amount: 10, ReferenceType: "sale", ReferenceID: "sale-1", Funding: types.Funding{PaymentMethod: "card"}})
			return err
		}},
		{"refund", func(s types.Service) error { _, err := s.RefundCharges(ctx, "tenant-2", "sale", "sale-1"); return err }},
		{"issue for reference", func(s types.Service) error {
			_, err := s.IssueForReference(ctx, "tenant-2", types.IssueRequest{Amount: 10, ReferenceType: "sale", ReferenceID: "sale-1"})
			return err
		}},
		{"void", func(s types.Service) error { _, err := s.VoidIssue(ctx, "tenant-2", "sale", "sale-1"); return err }},
		{"verify", func(s types.Service) error { _, err := s.VerifyCard(ctx, "tenant-2", "CODE", "123456"); return err }},
		{"reset PIN", func(s types.Service) error {
			_, err := s.ResetPIN(ctx, "tenant-2", types.ResetPINRequest{CardID: "card-1"})
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(newGiftCardService(newGiftCardRepoStub())); !apperr.IsForbidden(err) {
				t.Fatalf("mismatched tenant error = %v, want forbidden", err)
			}
		})
	}
}

func TestDefaultServiceChargeCardDebitsAtomicallyAndRecordsLedger(t *testing.T) {
	repo := newGiftCardRepoStub()
	card := giftCardForCompany("CODE", 50, "ACTIVE")
	repo.put("tenant-1", card)
	svc := newGiftCardService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})

	if err := svc.ChargeCardByID(ctx, "tenant-1", "card-CODE", redeemToken(t, "card-CODE"), 50, "SALE", "sale-1"); err != nil {
		t.Fatalf("ChargeCardByID() error = %v", err)
	}
	if card.CurrentBalance != 0 || card.Status != "EXHAUSTED" {
		t.Fatalf("card after charge = %#v", card)
	}
	if repo.chargeCalls != 1 {
		t.Fatalf("charge calls = %d, want 1", repo.chargeCalls)
	}
	if len(repo.ledgers) != 1 {
		t.Fatalf("ledger count = %d, want 1", len(repo.ledgers))
	}
	ledger := repo.ledgers[0]
	if ledger.TransactionType != "REDEEM" || ledger.Amount != -50 || ledger.BalanceAfter != 0 || ledger.ReferenceType != "SALE" || ledger.ReferenceID != "sale-1" {
		t.Fatalf("redeem ledger = %#v", ledger)
	}
	if ledger.CompanyID != "company-1" {
		t.Fatalf("ledger company = %q", ledger.CompanyID)
	}
}

func TestDefaultServiceLoadCardCreditsAtomicallyAndRecordsLedger(t *testing.T) {
	repo := newGiftCardRepoStub()
	card := giftCardForCompany("CODE", 0, "EXHAUSTED")
	repo.put("tenant-1", card)
	svc := newGiftCardService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})

	if _, err := svc.LoadCard(ctx, "tenant-1", types.LoadRequest{
		Code: "CODE", Amount: 40, ReferenceType: "TOPUP", ReferenceID: "topup-1", Funding: types.Funding{PaymentMethod: "card"},
	}); err != nil {
		t.Fatalf("LoadCard() error = %v", err)
	}
	if card.CurrentBalance != 40 || card.Status != "ACTIVE" {
		t.Fatalf("card after load = %#v", card)
	}
	if len(repo.ledgers) != 1 {
		t.Fatalf("ledger count = %d, want 1", len(repo.ledgers))
	}
	ledger := repo.ledgers[0]
	if ledger.TransactionType != "LOAD" || ledger.Amount != 40 || ledger.BalanceAfter != 40 || ledger.ReferenceType != "TOPUP" || ledger.ReferenceID != "topup-1" {
		t.Fatalf("load ledger = %#v", ledger)
	}
}

type staleCodeReadRepo struct {
	*giftCardRepoStub
	locked bool
}

func (r *staleCodeReadRepo) GetByCode(ctx context.Context, tenantID, companyID, code string) (*types.GiftCard, error) {
	if !r.locked {
		return nil, nil
	}
	return r.giftCardRepoStub.GetByCode(ctx, tenantID, companyID, code)
}

func (r *staleCodeReadRepo) LockKey(ctx context.Context, key string) error {
	r.locked = true
	return r.giftCardRepoStub.LockKey(ctx, key)
}

func TestLoadCardLooksUpCardAfterEnteringTransaction(t *testing.T) {
	base := newGiftCardRepoStub()
	card := giftCardForCompany("CODE", 0, "EXHAUSTED")
	base.put("tenant-1", card)
	repo := &staleCodeReadRepo{giftCardRepoStub: base}
	svc := newGiftCardService(repo)
	_, err := svc.LoadCard(giftCardCompanyCtx(), "tenant-1", types.LoadRequest{
		Code: card.Code, Amount: 40, ReferenceType: "TOPUP", ReferenceID: "topup-1",
		Funding: types.Funding{PaymentMethod: "card"},
	})
	if err != nil || card.CurrentBalance != 40 || len(base.ledgers) != 1 {
		t.Fatalf("load after stale code read: err=%v balance=%v ledgers=%d", err, card.CurrentBalance, len(base.ledgers))
	}
}

func TestLoadCardReferenceCannotFundAnotherCard(t *testing.T) {
	repo := newGiftCardRepoStub()
	first := giftCardForCompany("FIRST", 0, "EXHAUSTED")
	second := giftCardForCompany("SECOND", 0, "EXHAUSTED")
	repo.put("tenant-1", first)
	repo.put("tenant-1", second)
	svc := newGiftCardService(repo)
	ctx := giftCardCompanyCtx()
	req := types.LoadRequest{
		Code: first.Code, Amount: 10, ReferenceType: "topup", ReferenceID: "topup-1",
		Funding: types.Funding{PaymentMethod: "card"},
	}
	if _, err := svc.LoadCard(ctx, "tenant-1", req); err != nil {
		t.Fatalf("first load: %v", err)
	}
	req.Code = second.Code
	if _, err := svc.LoadCard(ctx, "tenant-1", req); !apperr.IsConflict(err) {
		t.Fatalf("reuse of top-up reference for another card: got %v, want conflict", err)
	}
	if len(repo.ledgers) != 1 || first.CurrentBalance != 10 || second.CurrentBalance != 0 {
		t.Fatalf("reference funded twice: ledgers=%d, first=%v, second=%v", len(repo.ledgers), first.CurrentBalance, second.CurrentBalance)
	}
}

func giftCardCompanyCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})
}

func giftCardForCompany(code string, balance float64, status string) *types.GiftCard {
	return &types.GiftCard{
		Base:           types.Base{CompanyID: "company-1"},
		Code:           code,
		CurrentBalance: balance,
		Currency:       "USD",
		Status:         status,
	}
}

// redeemToken signs the redemption token a correct PIN at POST
// /giftcards/verify returns for the card.
func redeemToken(t *testing.T, cardID string) string {
	t.Helper()
	approval.SetSigningSecret("giftcards-test")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	tok, err := approval.Issue("cashier-1", "tenant-1", "company-1", approval.Binding{
		Action: approval.ActionRedeemGiftCard, ResourceID: cardID,
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestDefaultServiceChargeCardIsIdempotentByReference(t *testing.T) {
	repo := newGiftCardRepoStub()
	card := giftCardForCompany("CODE", 50, "ACTIVE")
	repo.put("tenant-1", card)
	repo.ledgers = append(repo.ledgers, &types.GiftCardLedger{
		GiftCardID:      card.ID,
		TransactionType: "REDEEM",
		Amount:          -25,
		ReferenceType:   "SALE",
		ReferenceID:     "sale-1",
	})
	svc := newGiftCardService(repo)

	if err := svc.ChargeCardByID(giftCardCompanyCtx(), "tenant-1", "card-CODE", redeemToken(t, "card-CODE"), 25, "SALE", "sale-1"); err != nil {
		t.Fatalf("ChargeCardByID() error = %v", err)
	}
	if err := svc.ChargeCardByID(giftCardCompanyCtx(), "tenant-1", "card-CODE", redeemToken(t, "card-CODE"), 30, "SALE", "sale-1"); !apperr.IsConflict(err) {
		t.Fatalf("replay with a different amount = %v, want conflict", err)
	}
	if card.CurrentBalance != 50 {
		t.Fatalf("balance changed on idempotent retry: %.2f", card.CurrentBalance)
	}
	if repo.chargeCalls != 0 || len(repo.ledgers) != 1 {
		t.Fatalf("idempotent retry charged=%d ledgers=%d", repo.chargeCalls, len(repo.ledgers))
	}
}

func TestDefaultServiceChargeCardRejectsInvalidCardStates(t *testing.T) {
	t.Run("invalid amount", func(t *testing.T) {
		repo := newGiftCardRepoStub()
		svc := newGiftCardService(repo)
		if err := svc.ChargeCardByID(context.Background(), "tenant-1", "card-CODE", redeemToken(t, "card-CODE"), 0, "", ""); err == nil {
			t.Fatal("expected invalid amount error")
		}
	})

	t.Run("not found", func(t *testing.T) {
		repo := newGiftCardRepoStub()
		svc := newGiftCardService(repo)
		if err := svc.ChargeCardByID(context.Background(), "tenant-1", "card-CODE", redeemToken(t, "card-CODE"), 1, "sale", "sale-1"); err == nil {
			t.Fatal("expected not found error")
		}
	})

	t.Run("inactive", func(t *testing.T) {
		repo := newGiftCardRepoStub()
		card := giftCardForCompany("CODE", 50, "CANCELLED")
		repo.put("tenant-1", card)
		svc := newGiftCardService(repo)
		if err := svc.ChargeCardByID(giftCardCompanyCtx(), "tenant-1", "card-CODE", redeemToken(t, "card-CODE"), 1, "sale", "sale-1"); err == nil || !strings.Contains(err.Error(), "not active") {
			t.Fatalf("inactive error = %v", err)
		}
	})

	t.Run("expired", func(t *testing.T) {
		repo := newGiftCardRepoStub()
		expired := time.Now().Add(-time.Hour)
		card := giftCardForCompany("CODE", 50, "ACTIVE")
		card.ExpiresAt = &expired
		repo.put("tenant-1", card)
		svc := newGiftCardService(repo)
		if err := svc.ChargeCardByID(giftCardCompanyCtx(), "tenant-1", "card-CODE", redeemToken(t, "card-CODE"), 1, "sale", "sale-1"); err == nil || !strings.Contains(err.Error(), "expired") {
			t.Fatalf("expired error = %v", err)
		}
		// Expiry flips status only; a full-row Update would write back the
		// stale balance and revert concurrent charges.
		if card.Status != "EXPIRED" || repo.markExpiredCalls != 1 {
			t.Fatalf("expired: status=%s markExpired=%d", card.Status, repo.markExpiredCalls)
		}
	})

	t.Run("insufficient balance precheck", func(t *testing.T) {
		repo := newGiftCardRepoStub()
		card := giftCardForCompany("CODE", 5, "ACTIVE")
		repo.put("tenant-1", card)
		svc := newGiftCardService(repo)
		if err := svc.ChargeCardByID(giftCardCompanyCtx(), "tenant-1", "card-CODE", redeemToken(t, "card-CODE"), 10, "sale", "sale-1"); err == nil || !strings.Contains(err.Error(), "insufficient") {
			t.Fatalf("insufficient error = %v", err)
		}
		if repo.chargeCalls != 0 {
			t.Fatalf("precheck should avoid ChargeAtomic, got %d calls", repo.chargeCalls)
		}
	})

	t.Run("atomic charge failure", func(t *testing.T) {
		repo := newGiftCardRepoStub()
		card := giftCardForCompany("CODE", 50, "ACTIVE")
		repo.put("tenant-1", card)
		repo.chargeErr = types.ErrChargeNotApplied
		svc := newGiftCardService(repo)
		err := svc.ChargeCardByID(giftCardCompanyCtx(), "tenant-1", "card-CODE", redeemToken(t, "card-CODE"), 10, "sale", "sale-1")
		if err == nil || apperr.HTTPStatus(err) >= 500 || !strings.Contains(err.Error(), "could not be charged") {
			t.Fatalf("atomic error = %v (want a 4xx business error, not a 500)", err)
		}
	})
}

func TestDefaultServiceRejectsMissingCompanyScope(t *testing.T) {
	repo := newGiftCardRepoStub()
	card := giftCardForCompany("CODE", 50, "ACTIVE")
	repo.put("tenant-1", card)
	svc := newGiftCardService(repo)

	if _, err := svc.IssueCard(context.Background(), "tenant-1", types.ManualIssueRequest{CustomerID: "customer-1", Amount: 10, IdempotencyKey: "k-1", Funding: types.Funding{PaymentMethod: "card"}}); err == nil {
		t.Fatal("expected company_id required on issue")
	}
	if _, err := svc.GetBalance(context.Background(), "tenant-1", "CODE"); err == nil {
		t.Fatal("expected company scope required on get balance")
	}
	if err := svc.ChargeCardByID(context.Background(), "tenant-1", "card-CODE", redeemToken(t, "card-CODE"), 1, "", ""); err == nil {
		t.Fatal("expected company scope required on charge")
	}

	otherCompany := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-2"})
	if err := svc.ChargeCardByID(otherCompany, "tenant-1", "card-CODE", redeemToken(t, "card-CODE"), 1, "", ""); err == nil {
		t.Fatal("expected cross-company charge to fail")
	}
	if card.CurrentBalance != 50 {
		t.Fatalf("cross-company charge mutated balance: %.2f", card.CurrentBalance)
	}
}

// Repair 106: card_number is unique per tenant, not per company, so a
// company-scoped lookup for a card that exists under a *different* company
// in the *same* tenant must miss, not silently operate on the other
// company's card.
func TestDefaultServiceGetByCode_SameTenantDifferentCompanyMisses(t *testing.T) {
	repo := newGiftCardRepoStub()
	card := giftCardForCompany("SHARED-CODE", 50, "ACTIVE")
	repo.put("tenant-1", card)
	svc := newGiftCardService(repo)

	otherCompanySameTenant := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-2"})

	if _, err := svc.GetBalance(otherCompanySameTenant, "tenant-1", "SHARED-CODE"); err == nil {
		t.Fatal("expected GetBalance to miss for a different company in the same tenant")
	}
	if err := svc.ChargeCardByID(otherCompanySameTenant, "tenant-1", "card-SHARED-CODE", redeemToken(t, "card-SHARED-CODE"), 1, "", ""); err == nil {
		t.Fatal("expected ChargeCard to miss for a different company in the same tenant")
	}
	if card.CurrentBalance != 50 {
		t.Fatalf("cross-company (same tenant) charge mutated balance: %.2f", card.CurrentBalance)
	}

	// The owning company still finds it.
	got, err := svc.GetBalance(giftCardCompanyCtx(), "tenant-1", "SHARED-CODE")
	if err != nil || got == nil {
		t.Fatalf("GetBalance for owning company failed: err=%v got=%v", err, got)
	}
}

func newGiftCardService(repo types.Repository) types.Service {
	registry := pluginkit.NewServiceRegistry()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(&testutil.StubEntityRepository{}), Registry: registry}), repo).(*DefaultService)
	finance := &fakeFinance{}
	svc.finance = finance
	return svc
}

type giftCardRepoStub struct {
	pinHashes          map[string]string
	pinStates          map[string]types.PinState
	companyCurrency    string
	companyLoc         *time.Location
	cardsByCode        map[string]*types.GiftCard
	cardsByID          map[string]*types.GiftCard
	ledgers            []*types.GiftCardLedger
	alwaysCollide      bool
	chargeErr          error
	markExpiredCalls   int
	markExpiredCutoffs []time.Time
	chargeCalls        int
	refundOrder        []string
	refundCutoffs      []time.Time
}

func newGiftCardRepoStub() *giftCardRepoStub {
	return &giftCardRepoStub{
		companyCurrency: "USD",
		pinHashes:       map[string]string{},
		pinStates:       map[string]types.PinState{},
		cardsByCode:     map[string]*types.GiftCard{},
		cardsByID:       map[string]*types.GiftCard{},
	}
}

func (r *giftCardRepoStub) key(tenantID, code string) string {
	return tenantID + ":" + code
}

func (r *giftCardRepoStub) put(tenantID string, card *types.GiftCard) {
	if card.ID == "" {
		card.ID = "card-" + card.Code
	}
	card.TenantID = tenantID
	r.cardsByCode[r.key(tenantID, card.Code)] = card
	r.cardsByID[card.ID] = card
}

func (r *giftCardRepoStub) GetByCode(_ context.Context, tenantID, companyID, code string) (*types.GiftCard, error) {
	if r.alwaysCollide {
		return &types.GiftCard{Code: code}, nil
	}
	card := r.cardsByCode[r.key(tenantID, code)]
	if card == nil || card.CompanyID != companyID {
		// Mirrors the real repository: card_number is unique per tenant, not
		// per company, so a lookup for the wrong company must miss even when
		// a card with that code exists under a different company.
		return nil, nil
	}
	return card, nil
}

func (r *giftCardRepoStub) GetByID(_ context.Context, tenantID, cardID string) (*types.GiftCard, error) {
	for _, card := range r.cardsByID {
		if card != nil && card.ID == cardID && card.TenantID == tenantID {
			return card, nil
		}
	}
	return nil, nil
}

func (r *giftCardRepoStub) Create(_ context.Context, card *types.GiftCard) error {
	r.put(card.TenantID, card)
	return nil
}

func (r *giftCardRepoStub) AddLedgerEntry(_ context.Context, entry *types.GiftCardLedger) error {
	r.ledgers = append(r.ledgers, entry)
	return nil
}

func (r *giftCardRepoStub) FindLedgerByReference(_ context.Context, _ string, giftCardID, transactionType, referenceType, referenceID string) (*types.GiftCardLedger, error) {
	for _, entry := range r.ledgers {
		if entry.GiftCardID == giftCardID &&
			entry.TransactionType == transactionType &&
			entry.ReferenceType == referenceType &&
			entry.ReferenceID == referenceID {
			return entry, nil
		}
	}
	return nil, nil
}

func (r *giftCardRepoStub) MarkExpired(_ context.Context, _ string, _ string, cutoff time.Time) (bool, error) {
	r.markExpiredCalls++
	r.markExpiredCutoffs = append(r.markExpiredCutoffs, cutoff)
	return true, nil
}

func (r *giftCardRepoStub) ChargeAtomic(ctx context.Context, tenantID, cardID string, amount float64, _ time.Time) (float64, string, error) {
	r.chargeCalls++
	if r.chargeErr != nil {
		return 0, "", r.chargeErr
	}
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	card := r.cardsByID[cardID]
	if card == nil || card.TenantID != tenantID || companyID == "" || card.CompanyID != companyID || card.Status != "ACTIVE" || card.CurrentBalance < amount {
		return 0, "", types.ErrChargeNotApplied
	}
	card.CurrentBalance -= amount
	card.Status = "ACTIVE"
	if card.CurrentBalance <= 0 {
		card.Status = "EXHAUSTED"
	}
	return card.CurrentBalance, card.Status, nil
}

func (r *giftCardRepoStub) LoadAtomic(ctx context.Context, tenantID, cardID string, amount float64, _ time.Time) (float64, string, error) {
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	card := r.cardsByID[cardID]
	if card == nil || card.TenantID != tenantID || companyID == "" || card.CompanyID != companyID {
		return 0, "", types.ErrLoadNotApplied
	}
	status := card.Status
	if status != "ACTIVE" && status != "EXHAUSTED" {
		return 0, "", types.ErrLoadNotApplied
	}
	card.CurrentBalance += amount
	card.Status = "ACTIVE"
	return card.CurrentBalance, card.Status, nil
}

func (r *giftCardRepoStub) ListRedemptionsForReference(ctx context.Context, tenantID, referenceType, referenceID string) ([]types.GiftCardLedger, error) {
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	var out []types.GiftCardLedger
	for _, entry := range r.ledgers {
		if entry.TransactionType != "REDEEM" || entry.ReferenceType != referenceType || entry.CompanyID != companyID {
			continue
		}
		if entry.ReferenceID == referenceID || strings.HasPrefix(entry.ReferenceID, referenceID+":") {
			out = append(out, *entry)
		}
	}
	return out, nil
}

func (r *giftCardRepoStub) RefundAtomic(ctx context.Context, tenantID, cardID string, amount float64, cutoff time.Time) (float64, string, error) {
	r.refundOrder = append(r.refundOrder, cardID)
	r.refundCutoffs = append(r.refundCutoffs, cutoff)
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	card := r.cardsByID[cardID]
	if card == nil || card.TenantID != tenantID || companyID == "" || card.CompanyID != companyID {
		return 0, "", types.ErrRefundNotApplied
	}
	card.CurrentBalance += amount
	if card.Status == "EXHAUSTED" {
		card.Status = "ACTIVE"
	}
	return card.CurrentBalance, card.Status, nil
}

func TestRefundChargesSortsCardsAndUsesCompanyTimezoneCutoff(t *testing.T) {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	repo := newGiftCardRepoStub()
	repo.companyLoc = loc
	// Midnight UTC on June 10 is still June 9 17:00 in LA, so whole-day rule keeps it valid on June 10 LA.
	exp := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	cardB := giftCardForCompany("B", 10, "ACTIVE")
	cardB.ID = "card-b"
	cardB.ExpiresAt = &exp
	cardA := giftCardForCompany("A", 10, "ACTIVE")
	cardA.ID = "card-a"
	repo.put("tenant-1", cardB)
	repo.put("tenant-1", cardA)
	repo.ledgers = []*types.GiftCardLedger{
		{Base: types.Base{ID: "l-b", CompanyID: "company-1"}, GiftCardID: "card-b", TransactionType: "REDEEM", Amount: -15, ReferenceType: "sale", ReferenceID: "sale-1:b"},
		{Base: types.Base{ID: "l-a2", CompanyID: "company-1"}, GiftCardID: "card-a", TransactionType: "REDEEM", Amount: -5, ReferenceType: "sale", ReferenceID: "sale-1:a2"},
		{Base: types.Base{ID: "l-a1", CompanyID: "company-1"}, GiftCardID: "card-a", TransactionType: "REDEEM", Amount: -10, ReferenceType: "sale", ReferenceID: "sale-1:a1"},
	}
	svc := newGiftCardService(repo).(*DefaultService)
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC) // 05:00 LA on June 10
	svc.now = func() time.Time { return now }

	if _, err := svc.RefundCharges(giftCardCompanyCtx(), "tenant-1", "sale", "sale-1"); err != nil {
		t.Fatalf("RefundCharges() error = %v", err)
	}
	wantOrder := []string{"card-a", "card-a", "card-b"}
	if strings.Join(repo.refundOrder, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("refundOrder = %v, want %v", repo.refundOrder, wantOrder)
	}
	wantCutoff := exp.Add(-time.Microsecond)
	if !repo.refundCutoffs[2].Equal(wantCutoff) {
		t.Fatalf("card-b cutoff = %v, want whole-day cutoff %v", repo.refundCutoffs[2], wantCutoff)
	}
	// markExpired must not expire a card still valid under the company-timezone whole-day rule.
	svc.markExpired(giftCardCompanyCtx(), "tenant-1", cardB)
	if repo.markExpiredCalls != 0 {
		t.Fatalf("markExpired called %d times for a card still valid in company timezone", repo.markExpiredCalls)
	}
}

func TestRefundChargesRestoresEveryCardOnceAndKeepsTerminalStatus(t *testing.T) {
	tests := []struct {
		name       string
		status     string
		wantStatus string
	}{
		{name: "exhausted card becomes active", status: "EXHAUSTED", wantStatus: "ACTIVE"},
		{name: "expired card stays expired", status: "EXPIRED", wantStatus: "EXPIRED"},
		{name: "cancelled card stays cancelled", status: "CANCELLED", wantStatus: "CANCELLED"},
		{name: "active card stays active", status: "ACTIVE", wantStatus: "ACTIVE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newGiftCardRepoStub()
			byID := giftCardForCompany("BYID", 0, tt.status)
			byID.ID = "card-a"
			byCode := giftCardForCompany("BYCODE", 5, "ACTIVE")
			byCode.ID = "card-b"
			other := giftCardForCompany("OTHER", 0, "EXHAUSTED")
			other.ID = "card-c"
			repo.put("tenant-1", byID)
			repo.put("tenant-1", byCode)
			repo.put("tenant-1", other)
			repo.ledgers = []*types.GiftCardLedger{
				{Base: types.Base{CompanyID: "company-1"}, GiftCardID: "card-a", TransactionType: "REDEEM", Amount: -30, ReferenceType: "sale", ReferenceID: "sale-1:card-a"},
				{Base: types.Base{CompanyID: "company-1"}, GiftCardID: "card-b", TransactionType: "REDEEM", Amount: -20, ReferenceType: "sale", ReferenceID: "sale-1"},
				{Base: types.Base{CompanyID: "company-1"}, GiftCardID: "card-c", TransactionType: "REDEEM", Amount: -99, ReferenceType: "sale", ReferenceID: "sale-10"},
			}
			svc := newGiftCardService(repo)
			restored, err := svc.RefundCharges(giftCardCompanyCtx(), "tenant-1", "sale", "sale-1")
			if err != nil {
				t.Fatalf("RefundCharges() error = %v", err)
			}
			if restored != 50 {
				t.Fatalf("restored = %v, want 50", restored)
			}
			if byID.CurrentBalance != 30 || byID.Status != tt.wantStatus {
				t.Fatalf("card-a = %v/%s, want 30/%s", byID.CurrentBalance, byID.Status, tt.wantStatus)
			}
			if byCode.CurrentBalance != 25 {
				t.Fatalf("card-b balance = %v, want 25", byCode.CurrentBalance)
			}
			if other.CurrentBalance != 0 {
				t.Fatalf("card-c of another sale was refunded: %v", other.CurrentBalance)
			}
			again, err := svc.RefundCharges(giftCardCompanyCtx(), "tenant-1", "sale", "sale-1")
			if err != nil || again != 0 {
				t.Fatalf("second RefundCharges() = %v, %v; want 0, nil", again, err)
			}
			if byID.CurrentBalance != 30 || byCode.CurrentBalance != 25 {
				t.Fatalf("retry refunded twice: card-a=%v card-b=%v", byID.CurrentBalance, byCode.CurrentBalance)
			}
		})
	}
}

func (r *giftCardRepoStub) LockByID(ctx context.Context, tenantID, cardID string) (*types.GiftCard, error) {
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	card := r.cardsByID[cardID]
	if card == nil || card.TenantID != tenantID || card.CompanyID != companyID {
		return nil, nil
	}
	return card, nil
}

func (r *giftCardRepoStub) LockKey(context.Context, string) error { return nil }

func (r *giftCardRepoStub) ListFundingForReference(ctx context.Context, tenantID, referenceType, referenceID string, children bool) ([]types.GiftCardLedger, error) {
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	var out []types.GiftCardLedger
	for _, entry := range r.ledgers {
		if (entry.TransactionType != "ISSUE" && entry.TransactionType != "LOAD") || entry.ReferenceType != referenceType || entry.CompanyID != companyID {
			continue
		}
		if entry.ReferenceID == referenceID || (children && strings.HasPrefix(entry.ReferenceID, referenceID+":")) {
			out = append(out, *entry)
		}
	}
	return out, nil
}

func (r *giftCardRepoStub) VoidFundingAtomic(ctx context.Context, tenantID, cardID string, amount float64, cancel bool) (float64, string, error) {
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	card := r.cardsByID[cardID]
	if card == nil || card.TenantID != tenantID || card.CompanyID != companyID || card.CurrentBalance < amount {
		return 0, "", types.ErrVoidNotApplied
	}
	card.CurrentBalance -= amount
	switch {
	case cancel:
		card.Status = "CANCELLED"
	case card.CurrentBalance <= 0 && card.Status == "ACTIVE":
		card.Status = "EXHAUSTED"
	}
	return card.CurrentBalance, card.Status, nil
}

func (r *giftCardRepoStub) SetPinHash(_ context.Context, _, cardID, pinHash string) error {
	r.pinHashes[cardID] = pinHash
	r.pinStates[cardID] = types.PinState{Hash: pinHash}
	return nil
}

func (r *giftCardRepoStub) LockPinState(_ context.Context, _, cardID string) (*types.PinState, error) {
	st, ok := r.pinStates[cardID]
	if !ok {
		return nil, nil
	}
	return &st, nil
}

func (r *giftCardRepoStub) SavePinAttempts(_ context.Context, _, cardID string, st types.PinState) error {
	r.pinStates[cardID] = st
	return nil
}

func (r *giftCardRepoStub) CompanyDefaults(context.Context, string, string) (string, *time.Location, error) {
	loc := r.companyLoc
	if loc == nil {
		loc = time.UTC
	}
	return r.companyCurrency, loc, nil
}
