package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type fakeFinance struct {
	plugincaps.FinancePostPort
	mu        sync.Mutex
	requests  []plugincaps.JournalEntryRequest
	refuse    bool
	failWith  error
	nextEntry int
}

func (f *fakeFinance) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failWith != nil {
		return plugincaps.JournalPostResult{}, f.failWith
	}
	if f.refuse {
		return plugincaps.JournalPostResult{Posted: false, ValidationErrors: []string{"period closed"}}, nil
	}
	f.requests = append(f.requests, req)
	f.nextEntry++
	return plugincaps.JournalPostResult{Posted: true, EntryID: "je-" + string(rune('0'+f.nextEntry))}, nil
}

func (f *fakeFinance) GetAccount(context.Context, string, string) (map[string]any, error) {
	return map[string]any{}, nil
}

// fakeAuthz: the caller is a manager when manager is set; managers lists the
// users whose own role may approve (approval token approvers).
type fakeAuthz struct {
	authztest.DenyAll
	manager  bool
	managers map[string]bool
}

func (a fakeAuthz) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{CanApproveOrders: a.manager}, nil
}

func (a fakeAuthz) RoleLimitsForUser(_ context.Context, req plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{CanApproveOrders: a.managers[req.UserID]}, nil
}

type recordingEntityRepo struct {
	testutil.StubEntityRepository
	mu      sync.Mutex
	created map[string][]map[string]any
	rows    map[string]map[string]any // "Entity/id" -> row
	cards   *giftCardRepoStub         // the gift_cards table, as this module writes it
}

func (r *recordingEntityRepo) Get(_ context.Context, entity, id string) (map[string]any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if row, ok := r.rows[entity+"/"+id]; ok {
		return row, nil
	}
	if card := r.cards.cardsByID[id]; entity == "GiftCard" && card != nil {
		return map[string]any{
			"id": id, "card_number": card.Code, "balance": card.CurrentBalance, "initial_balance": card.InitialBalance,
			"status": card.Status, "currency": card.Currency, "expiry_date": card.ExpiresAt,
		}, nil
	}
	return nil, apperr.NotFound(entity, id)
}

func (r *recordingEntityRepo) Create(_ context.Context, entity string, payload map[string]any) (map[string]any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.created == nil {
		r.created = map[string][]map[string]any{}
	}
	r.created[entity] = append(r.created[entity], payload)
	return payload, nil
}

type reviewHarness struct {
	svc     *DefaultService
	repo    *giftCardRepoStub
	finance *fakeFinance
	crud    *recordingEntityRepo
	now     time.Time
}

func newReviewHarness(t *testing.T, authz fakeAuthz) *reviewHarness {
	t.Helper()
	cards := newGiftCardRepoStub()
	h := &reviewHarness{
		repo:    cards,
		finance: &fakeFinance{},
		crud:    &recordingEntityRepo{cards: cards},
		now:     time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC),
	}
	registry := pluginkit.NewServiceRegistry()
	h.svc = NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(h.crud), Registry: registry}), h.repo).(*DefaultService)
	h.svc.finance = h.finance
	h.svc.authz = authz
	h.svc.now = func() time.Time { return h.now }
	return h
}

func userCtx(userID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: userID})
}

func errDetails(err error) map[string]any {
	var appErr *apperr.AppError
	if errors.As(err, &appErr) {
		if d, ok := appErr.Details.(map[string]any); ok {
			return d
		}
	}
	return nil
}

func TestEvaluatePINLockout(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	type attempt struct {
		pin  string
		at   time.Duration
		want pinOutcome
	}
	tests := []struct {
		name         string
		attempts     []attempt
		wantAttempts int
		wantLocked   bool
	}{
		{
			name: "fifth failure locks, sixth refused even with the right PIN",
			attempts: []attempt{
				{"000000", 0, pinWrong}, {"000000", time.Minute, pinWrong}, {"000000", 2 * time.Minute, pinWrong},
				{"000000", 3 * time.Minute, pinWrong}, {"000000", 4 * time.Minute, pinNowLocked},
				{"123456", 5 * time.Minute, pinStillLocked},
			},
			wantAttempts: 5, wantLocked: true,
		},
		{
			name: "success resets the counter",
			attempts: []attempt{
				{"000000", 0, pinWrong}, {"000000", 0, pinWrong}, {"000000", 0, pinWrong}, {"000000", 0, pinWrong},
				{"123456", time.Minute, pinOK},
				{"000000", 2 * time.Minute, pinWrong}, {"000000", 2 * time.Minute, pinWrong},
				{"000000", 2 * time.Minute, pinWrong}, {"000000", 2 * time.Minute, pinWrong},
			},
			wantAttempts: 4,
		},
		{
			name: "lock expires after 15 minutes and the right PIN clears it",
			attempts: []attempt{
				{"1", 0, pinWrong}, {"1", 0, pinWrong}, {"1", 0, pinWrong}, {"1", 0, pinWrong}, {"1", 0, pinNowLocked},
				{"123456", 14 * time.Minute, pinStillLocked},
				{"123456", 15 * time.Minute, pinOK},
			},
			wantAttempts: 0,
		},
		{
			name: "after an expired lock a wrong PIN counts from one",
			attempts: []attempt{
				{"1", 0, pinWrong}, {"1", 0, pinWrong}, {"1", 0, pinWrong}, {"1", 0, pinWrong}, {"1", 0, pinNowLocked},
				{"1", 16 * time.Minute, pinWrong},
			},
			wantAttempts: 1,
		},
		{
			name: "failures outside the window start a new count",
			attempts: []attempt{
				{"1", 0, pinWrong}, {"1", 0, pinWrong}, {"1", 0, pinWrong}, {"1", 0, pinWrong},
				{"1", 16 * time.Minute, pinWrong},
			},
			wantAttempts: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := &types.PinState{Hash: string(hash)}
			for i, a := range tt.attempts {
				got, _ := evaluatePIN(st, a.pin, t0.Add(a.at))
				if got != a.want {
					t.Fatalf("attempt %d: outcome %v, want %v (state %+v)", i+1, got, a.want, st)
				}
			}
			if st.FailedAttempts != tt.wantAttempts || (st.LockedUntil != nil) != tt.wantLocked {
				t.Fatalf("state = %+v, want attempts %d locked %v", st, tt.wantAttempts, tt.wantLocked)
			}
		})
	}
}

func TestVerifyCardLockoutThroughService(t *testing.T) {
	approval.SetSigningSecret("giftcards-review-test")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	h := newReviewHarness(t, fakeAuthz{})
	card := giftCardForCompany("CODE", 20, "ACTIVE")
	h.repo.put("tenant-1", card)
	hash, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.MinCost)
	h.repo.pinStates[card.ID] = types.PinState{Hash: string(hash)}
	ctx := userCtx("cashier-1")

	for i := 1; i <= 4; i++ {
		_, err := h.svc.VerifyCard(ctx, "tenant-1", "CODE", "999999")
		if err == nil || apperr.HTTPStatus(err) != http.StatusBadRequest && apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
			t.Fatalf("failure %d = %v (status %d)", i, err, apperr.HTTPStatus(err))
		}
		if left := errDetails(err)["attempts_left"]; left != pinMaxFailures-i {
			t.Fatalf("failure %d attempts_left = %v", i, left)
		}
	}
	_, err := h.svc.VerifyCard(ctx, "tenant-1", "CODE", "999999")
	if apperr.HTTPStatus(err) != http.StatusTooManyRequests || !strings.Contains(err.Error(), "locked until") {
		t.Fatalf("fifth failure = %v (status %d), want 429 lock", err, apperr.HTTPStatus(err))
	}
	if d := errDetails(err); d["reason"] != "gift_card_pin_locked" || d["locked_until"] != "2026-09-25T10:15:00Z" {
		t.Fatalf("lock details = %#v", d)
	}
	if _, err := h.svc.VerifyCard(ctx, "tenant-1", "CODE", "123456"); apperr.HTTPStatus(err) != http.StatusTooManyRequests {
		t.Fatalf("right PIN while locked = %v, want 429", err)
	}
	if _, err := h.svc.VerifyCard(ctx, "tenant-1", "CODE", ""); err == nil || h.repo.pinStates[card.ID].FailedAttempts != pinMaxFailures {
		t.Fatalf("a missing PIN = %v; it must be refused without counting an attempt", err)
	}
	h.now = h.now.Add(pinLockDuration)
	if _, err := h.svc.VerifyCard(ctx, "tenant-1", "CODE", "123456"); err != nil {
		t.Fatalf("right PIN after the lock expired = %v", err)
	}
	if st := h.repo.pinStates[card.ID]; st.FailedAttempts != 0 || st.LockedUntil != nil || st.FirstFailedAt != nil {
		t.Fatalf("state after success = %+v, want cleared", st)
	}
}

func TestResetPIN(t *testing.T) {
	approval.SetSigningSecret("giftcards-review-test")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	mint := func(t *testing.T, approver, cardID string) string {
		t.Helper()
		tok, err := approval.Issue(approver, "tenant-1", "company-1", approval.Binding{
			Action: approval.ActionResetGiftCardPIN, ResourceID: cardID,
		}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	// A remote (off-till) approval is also bound to the cashier who asked.
	mintRemote := func(t *testing.T, requester string) string {
		t.Helper()
		tok, err := approval.Issue("mgr-1", "tenant-1", "company-1", approval.Binding{
			Action: approval.ActionResetGiftCardPIN, ResourceID: "card-CODE", RequesterUserID: requester,
		}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	locked := time.Now().Add(time.Hour)
	tests := []struct {
		name        string
		authz       fakeAuthz
		status      string
		token       func(t *testing.T) string
		wantErr     string
		wantReason  string
		wantApprove string
	}{
		{name: "manager resets", authz: fakeAuthz{manager: true}, wantApprove: "cashier-1"},
		{name: "cashier without approval", wantErr: "manager's approval", wantReason: "approval_required"},
		{
			name: "cashier with a manager's approval", authz: fakeAuthz{managers: map[string]bool{"mgr-1": true}},
			token: func(t *testing.T) string { return mint(t, "mgr-1", "card-CODE") }, wantApprove: "mgr-1",
		},
		{
			name: "approval for another card", authz: fakeAuthz{managers: map[string]bool{"mgr-1": true}},
			token: func(t *testing.T) string { return mint(t, "mgr-1", "card-OTHER") }, wantErr: "different operation", wantReason: "approval_refused",
		},
		{
			name: "remote approval for this cashier", authz: fakeAuthz{managers: map[string]bool{"mgr-1": true}},
			token: func(t *testing.T) string { return mintRemote(t, "cashier-1") }, wantApprove: "mgr-1",
		},
		{
			name: "remote approval for another cashier", authz: fakeAuthz{managers: map[string]bool{"mgr-1": true}},
			token: func(t *testing.T) string { return mintRemote(t, "cashier-2") }, wantErr: "different operation", wantReason: "approval_refused",
		},
		{
			name: "approver is not a manager", authz: fakeAuthz{managers: map[string]bool{}},
			token: func(t *testing.T) string { return mint(t, "cashier-2", "card-CODE") }, wantErr: "not a manager", wantReason: "approval_refused",
		},
		{name: "cancelled card", authz: fakeAuthz{manager: true}, status: "CANCELLED", wantErr: "cancelled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newReviewHarness(t, tt.authz)
			status := tt.status
			if status == "" {
				status = "ACTIVE"
			}
			card := giftCardForCompany("CODE", 20, status)
			h.repo.put("tenant-1", card)
			h.repo.pinStates[card.ID] = types.PinState{Hash: "old", FailedAttempts: 5, LockedUntil: &locked}
			req := types.ResetPINRequest{CardID: "CODE"}
			if tt.token != nil {
				req.ApprovalToken = tt.token(t)
			}
			res, err := h.svc.ResetPIN(userCtx("cashier-1"), "tenant-1", req)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				if tt.wantReason != "" && errDetails(err)["reason"] != tt.wantReason {
					t.Fatalf("details = %#v, want reason %s", errDetails(err), tt.wantReason)
				}
				if st := h.repo.pinStates[card.ID]; st.Hash != "old" {
					t.Fatal("PIN changed although the reset was refused")
				}
				return
			}
			if err != nil {
				t.Fatalf("ResetPIN() = %v", err)
			}
			st := h.repo.pinStates[card.ID]
			if len(res.PIN) != giftCardPINDigits || bcrypt.CompareHashAndPassword([]byte(st.Hash), []byte(res.PIN)) != nil {
				t.Fatalf("new PIN %q does not match the stored hash", res.PIN)
			}
			if st.FailedAttempts != 0 || st.LockedUntil != nil || res.ApprovedBy != tt.wantApprove || res.Card.ID != card.ID {
				t.Fatalf("after reset: state %+v result %+v", st, res)
			}
			if req.ApprovalToken != "" {
				if _, err := h.svc.ResetPIN(userCtx("cashier-1"), "tenant-1", req); err == nil || !strings.Contains(err.Error(), "already been used") {
					t.Fatalf("approval reused: %v", err)
				}
			}
		})
	}
}

func TestLoadCardFunding(t *testing.T) {
	tests := []struct {
		name        string
		authz       fakeAuthz
		funding     types.Funding
		refuse      bool
		wantErr     string
		wantDebit   string
		wantPayment bool
	}{
		{name: "paid cash without a drawer", funding: types.Funding{PaymentMethod: "cash", PaymentReference: "R-1"}, wantErr: "open POS drawer"},
		{name: "paid card", funding: types.Funding{Mode: "payment", PaymentMethod: "visa"}, wantDebit: "card_clearing", wantPayment: true},
		{name: "paid bank", funding: types.Funding{PaymentMethod: "bank_transfer"}, wantDebit: "bank", wantPayment: true},
		{name: "goodwill by a manager", authz: fakeAuthz{manager: true}, funding: types.Funding{Mode: "goodwill", Reason: "late delivery"}, wantDebit: "customer_goodwill_expense"},
		{name: "goodwill by a cashier", funding: types.Funding{Mode: "goodwill", Reason: "late delivery"}, wantErr: "requires a manager"},
		{name: "goodwill without a reason", authz: fakeAuthz{manager: true}, funding: types.Funding{Mode: "goodwill"}, wantErr: "needs a reason"},
		{name: "no funding", wantErr: "choose how"},
		{name: "store credit is not a tender for this", funding: types.Funding{PaymentMethod: "store_credit"}, wantErr: "cash, card or bank"},
		{name: "journal refused", funding: types.Funding{PaymentMethod: "card"}, refuse: true, wantErr: "journal entry was refused"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newReviewHarness(t, tt.authz)
			h.finance.refuse = tt.refuse
			h.repo.companyCurrency = "EGP"
			card := giftCardForCompany("CODE", 10, "ACTIVE")
			card.Currency = "EGP"
			h.repo.put("tenant-1", card)
			req := types.LoadRequest{Code: "CODE", Amount: 40, ReferenceType: "MANUAL_TOPUP", ReferenceID: "t-1", Funding: tt.funding}
			res, err := h.svc.LoadCard(userCtx("user-1"), "tenant-1", req)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				if !tt.refuse && (card.CurrentBalance != 10 || len(h.repo.ledgers) != 0) {
					t.Fatalf("refused top-up changed the card: %v, ledgers %d", card.CurrentBalance, len(h.repo.ledgers))
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadCard() = %v", err)
			}
			if card.CurrentBalance != 50 || res.Card.CurrentBalance != 50 || res.JournalEntryID == "" {
				t.Fatalf("result %+v card balance %v", res, card.CurrentBalance)
			}
			if len(h.finance.requests) != 1 {
				t.Fatalf("journals = %d", len(h.finance.requests))
			}
			je := h.finance.requests[0]
			if je.DedupeKey != "giftcard-load:card-CODE:MANUAL_TOPUP:t-1" || len(je.Lines) != 2 ||
				je.Lines[0].AccountID != tt.wantDebit || je.Lines[0].Debit != 40 ||
				je.Lines[1].AccountID != "gift_card_liability" || je.Lines[1].Credit != 40 {
				t.Fatalf("journal = %+v", je)
			}
			payments := h.crud.created["Payment"]
			if tt.wantPayment {
				if len(payments) != 1 || res.PaymentID == "" {
					t.Fatalf("payments = %#v", payments)
				}
				p := payments[0]
				if p["payment_type"] != "gift_card_load" || p["direction"] != "in" || p["status"] != "completed" ||
					p["reference_type"] != "gift_card" || p["reference_id"] != card.ID || p["amount"] != 40.0 ||
					p["currency"] != "EGP" || p["id"] != res.PaymentID || je.ReferenceID != card.ID {
					t.Fatalf("payment = %#v", p)
				}
			} else if len(payments) != 0 || res.PaymentID != "" {
				t.Fatalf("goodwill recorded a payment: %#v", payments)
			}
			if !strings.Contains(h.repo.ledgers[0].Notes, tt.funding.Reason) {
				t.Fatalf("ledger note %q misses the funding", h.repo.ledgers[0].Notes)
			}

			again, err := h.svc.LoadCard(userCtx("user-1"), "tenant-1", req)
			if err != nil || !again.Idempotent || card.CurrentBalance != 50 || len(h.finance.requests) != 1 || len(h.crud.created["Payment"]) != len(payments) {
				t.Fatalf("replay = %+v, %v; balance %v journals %d", again, err, card.CurrentBalance, len(h.finance.requests))
			}
			req.Amount = 41
			if _, err := h.svc.LoadCard(userCtx("user-1"), "tenant-1", req); !apperr.IsConflict(err) {
				t.Fatalf("same reference, other amount = %v, want conflict", err)
			}
		})
	}
}

func TestLoadCardReplayRejectsChangedFunding(t *testing.T) {
	h := newReviewHarness(t, fakeAuthz{manager: true})
	card := giftCardForCompany("CODE", 0, "EXHAUSTED")
	h.repo.put("tenant-1", card)
	req := types.LoadRequest{
		Code: card.Code, Amount: 20, ReferenceType: "MANUAL_TOPUP", ReferenceID: "topup-1",
		Funding: types.Funding{PaymentMethod: "card", PaymentReference: "receipt-1"},
	}
	if _, err := h.svc.LoadCard(userCtx("mgr-1"), "tenant-1", req); err != nil {
		t.Fatalf("initial load: %v", err)
	}
	if h.repo.ledgers[0].FundingRequestHash == "" {
		t.Fatal("funding request hash was not recorded")
	}
	for name, funding := range map[string]types.Funding{
		"method":    {PaymentMethod: "bank", PaymentReference: "receipt-1"},
		"reference": {PaymentMethod: "card", PaymentReference: "receipt-2"},
		"mode":      {Mode: "goodwill", Reason: "service recovery"},
	} {
		t.Run(name, func(t *testing.T) {
			req.Funding = funding
			if _, err := h.svc.LoadCard(userCtx("mgr-1"), "tenant-1", req); !apperr.IsConflict(err) {
				t.Fatalf("changed funding replay = %v, want conflict", err)
			}
		})
	}
	if card.CurrentBalance != 20 || len(h.repo.ledgers) != 1 || len(h.finance.requests) != 1 || len(h.crud.created["Payment"]) != 1 {
		t.Fatalf("replays changed funding: balance=%v ledgers=%d journals=%d payments=%d",
			card.CurrentBalance, len(h.repo.ledgers), len(h.finance.requests), len(h.crud.created["Payment"]))
	}
	req.Funding = types.Funding{PaymentMethod: "card", PaymentReference: "receipt-1"}
	h.repo.ledgers[0].FundingRequestHash = ""
	if replay, err := h.svc.LoadCard(userCtx("mgr-1"), "tenant-1", req); err != nil || !replay.Idempotent {
		t.Fatalf("existing ledger without a request hash: replay=%+v err=%v", replay, err)
	}
}

func TestManualIssueFundingAndReplay(t *testing.T) {
	h := newReviewHarness(t, fakeAuthz{manager: true})
	req := types.ManualIssueRequest{CustomerID: "cust-1", Amount: 25, IdempotencyKey: "k-1", Funding: types.Funding{Mode: "goodwill", Reason: "apology"}}
	res, err := h.svc.IssueCard(userCtx("mgr-1"), "tenant-1", req)
	if err != nil {
		t.Fatalf("IssueCard() = %v", err)
	}
	if len(res.PIN) != giftCardPINDigits || res.PINWithheld || res.Card.CurrentBalance != 25 || res.JournalEntryID == "" {
		t.Fatalf("issue = %+v", res)
	}
	if len(h.finance.requests) != 1 || h.finance.requests[0].Lines[0].AccountID != "customer_goodwill_expense" {
		t.Fatalf("journals = %+v", h.finance.requests)
	}
	again, err := h.svc.IssueCard(userCtx("mgr-1"), "tenant-1", req)
	if err != nil || !again.Idempotent || !again.PINWithheld || again.PIN != "" || again.Card.ID != res.Card.ID || len(h.finance.requests) != 1 {
		t.Fatalf("replay = %+v, %v", again, err)
	}

	cashier := newReviewHarness(t, fakeAuthz{})
	if _, err := cashier.svc.IssueCard(userCtx("cashier-1"), "tenant-1", req); err == nil || !strings.Contains(err.Error(), "requires a manager") {
		t.Fatalf("cashier goodwill issue = %v", err)
	}
	if len(cashier.repo.cardsByID) != 0 {
		t.Fatal("refused issue created a card")
	}
}

func TestManualIssueReplayRejectsChangedFundingOrCustomer(t *testing.T) {
	h := newReviewHarness(t, fakeAuthz{manager: true})
	req := types.ManualIssueRequest{
		CustomerID: "customer-1", Amount: 25, IdempotencyKey: "issue-1",
		Funding: types.Funding{PaymentMethod: "card", PaymentReference: "receipt-1"},
	}
	issued, err := h.svc.IssueCard(userCtx("mgr-1"), "tenant-1", req)
	if err != nil {
		t.Fatalf("initial issue: %v", err)
	}
	if h.repo.ledgers[0].FundingRequestHash == "" {
		t.Fatal("issue request hash was not recorded")
	}
	issued.Card.CustomerID = "customer-2"
	if replay, err := h.svc.IssueCard(userCtx("mgr-1"), "tenant-1", req); err != nil || !replay.Idempotent {
		t.Fatalf("issue replay after customer reassignment: replay=%+v err=%v", replay, err)
	}
	for name, change := range map[string]func(*types.ManualIssueRequest){
		"customer":  func(r *types.ManualIssueRequest) { r.CustomerID = "customer-2" },
		"reference": func(r *types.ManualIssueRequest) { r.Funding.PaymentReference = "receipt-2" },
		"method":    func(r *types.ManualIssueRequest) { r.Funding.PaymentMethod = "bank" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := req
			change(&changed)
			if _, err := h.svc.IssueCard(userCtx("mgr-1"), "tenant-1", changed); !apperr.IsConflict(err) {
				t.Fatalf("changed issue replay = %v, want conflict", err)
			}
		})
	}
	if len(h.repo.ledgers) != 1 || len(h.finance.requests) != 1 || len(h.crud.created["Payment"]) != 1 {
		t.Fatalf("replays changed funding: ledgers=%d journals=%d payments=%d",
			len(h.repo.ledgers), len(h.finance.requests), len(h.crud.created["Payment"]))
	}
}

func TestGenericCreateRefusesFundedCard(t *testing.T) {
	h := newReviewHarness(t, fakeAuthz{})
	_, err := h.svc.Create(userCtx("cashier-1"), map[string]any{
		"card_number": "GC-OLD", "pin": "1234", "initial_balance": 30, "balance": 30, "status": "active",
	})
	if err == nil || !strings.Contains(err.Error(), fundedGenericCreateMessage) {
		t.Fatalf("funded create = %v", err)
	}
	if errDetails(err)["reason"] != "gift_card_funding_required" {
		t.Fatalf("details = %#v", errDetails(err))
	}
	if len(h.crud.created["GiftCard"]) != 0 {
		t.Fatal("funded card was written")
	}
}

func TestGiftCardTransactionInheritsParentPermissions(t *testing.T) {
	parents := entitypolicy.ParentPermissionResources("GiftCardTransaction")
	if len(parents) == 0 || parents[0] != "giftcard" {
		t.Fatalf("ParentPermissionResources(GiftCardTransaction) = %#v, want [giftcard ...]", parents)
	}
}

func TestRefuseLiveGiftCardDelete(t *testing.T) {
	h := newReviewHarness(t, fakeAuthz{})
	active := giftCardForCompany("GC-LIVE", 10, "ACTIVE")
	h.repo.put("tenant-1", active)
	if err := h.svc.refuseLiveGiftCardDelete(giftCardCompanyCtx(), active.ID); !apperr.IsConflict(err) {
		t.Fatalf("deleting active funded card = %v, want conflict", err)
	}
	cancelled := giftCardForCompany("GC-DEAD", 0, "CANCELLED")
	h.repo.put("tenant-1", cancelled)
	if err := h.svc.refuseLiveGiftCardDelete(giftCardCompanyCtx(), cancelled.ID); err != nil {
		t.Fatalf("deleting cancelled empty card = %v, want nil", err)
	}
}

func TestRecognizeReviewedBreakageNormalizesCurrencyCaseAndWhitespace(t *testing.T) {
	h := newReviewHarness(t, fakeAuthz{manager: true})
	expired := giftCardForCompany("GC-BRK", 12.5, "ACTIVE")
	past := h.svc.now().Add(-48 * time.Hour)
	expired.ExpiresAt = &past
	expired.Currency = "USD"
	h.repo.put("tenant-1", expired)
	h.repo.companyCurrency = "USD"
	res, err := h.svc.RecognizeReviewedBreakage(giftCardCompanyCtx(), "tenant-1", types.BreakageReview{
		Cards: 1, Amount: 12.5, Currency: " usd ",
	})
	if err != nil {
		t.Fatalf("RecognizeReviewedBreakage normalized currency: %v", err)
	}
	if res.Currency != "USD" || res.Amount != 12.5 {
		t.Fatalf("result = %+v", res)
	}
}
