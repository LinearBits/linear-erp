//go:build integration

package repository_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	entityrepo "github.com/LinearBits/linear-erp/internal/adapters/repository"
	postgresrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/repository"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/service"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type itFinance struct {
	plugincaps.FinancePostPort
	mu              sync.Mutex
	refuse          bool
	refuseOnRequest int
	requests        []plugincaps.JournalEntryRequest
}

func (f *itFinance) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuse || f.refuseOnRequest == len(f.requests)+1 {
		return plugincaps.JournalPostResult{Posted: false, ValidationErrors: []string{"period closed"}}, nil
	}
	f.requests = append(f.requests, req)
	return plugincaps.JournalPostResult{Posted: true, EntryID: uuid.NewString()}, nil
}

func (f *itFinance) GetAccount(context.Context, string, string) (map[string]any, error) {
	return map[string]any{}, nil
}

type itAuthz struct {
	authztest.DenyAll
	manager bool
}

func (a itAuthz) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{CanApproveOrders: a.manager}, nil
}

func newReviewITService(t *testing.T, pool *pgxpool.Pool, manager bool, finance *itFinance) types.Service {
	t.Helper()
	originalEntities := entityregistry.DefaultRegistry()
	entities := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(entities)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(originalEntities) })
	entities.Register(entityregistry.EntityDefinition{Name: "GiftCard", TableName: "gift_cards"})
	// New cards read the company's gift card validity (sales settings).
	entities.Register(entityregistry.EntityDefinition{Name: "SystemSetting", TableName: "system_settings"})
	entities.Register(entityregistry.EntityDefinition{Name: "Payment", TableName: "payments"})

	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, itAuthz{manager: manager})
	registry.Register(plugincaps.CapFinancePost, finance)
	return service.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(entityrepo.NewPostgresEntityRepository(pool)), Registry: registry, TxMgr: postgresrepo.NewTxManager(pool)}), repository.NewRepository(pool))
}

func seedReviewCompany(t *testing.T, pool *pgxpool.Pool, prefix string) (string, string, context.Context) {
	t.Helper()
	tenantID := uuid.NewString()
	companyID := prefix + uuid.NewString()[:8]
	seedGCTenantCompany(t, pool, tenantID, companyID)
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM payments WHERE company_id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM gift_card_transactions WHERE company_id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM gift_card_pins WHERE company_id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM gift_cards WHERE company_id = $1`, companyID)
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "user-1"})
	return tenantID, companyID, ctx
}

// TestPINLockoutAgainstPostgres: concurrent wrong PINs are counted one at a
// time under the row lock, so exactly five get through before the lock.
func TestPINLockoutAgainstPostgres(t *testing.T) {
	pool := openGCPool(t)
	tenantID, _, ctx := seedReviewCompany(t, pool, "integ-gc-pin-")
	svc := newReviewITService(t, pool, false, &itFinance{})

	issued, err := svc.IssueForReference(ctx, tenantID, types.IssueRequest{Amount: 20, ReferenceType: "sale", ReferenceID: "sale-pin:0"})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	code := issued.Card.Code
	var wg sync.WaitGroup
	var mu sync.Mutex
	statuses := map[int]int{}
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.VerifyCard(ctx, tenantID, code, "x"+issued.PIN)
			mu.Lock()
			statuses[apperr.HTTPStatus(err)]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if statuses[http.StatusTooManyRequests] != 6 {
		t.Fatalf("statuses = %v, want 4 wrong + 6 locked", statuses)
	}
	var attempts int
	var locked bool
	if err := pool.QueryRow(context.Background(),
		`SELECT failed_attempts, locked_until > now() FROM gift_card_pins WHERE gift_card_id = $1`, issued.Card.ID,
	).Scan(&attempts, &locked); err != nil || attempts != 5 || !locked {
		t.Fatalf("pin row = attempts %d locked %v (%v)", attempts, locked, err)
	}
	if _, err := svc.VerifyCard(ctx, tenantID, code, issued.PIN); apperr.HTTPStatus(err) != http.StatusTooManyRequests {
		t.Fatalf("right PIN while locked = %v", err)
	}

	mgr := newReviewITService(t, pool, true, &itFinance{})
	reset, err := mgr.ResetPIN(ctx, tenantID, types.ResetPINRequest{CardID: issued.Card.ID})
	if err != nil || len(reset.PIN) != 6 {
		t.Fatalf("reset = %+v, %v", reset, err)
	}
	if _, err := svc.VerifyCard(ctx, tenantID, code, issued.PIN); err == nil && reset.PIN != issued.PIN {
		t.Fatal("old PIN still accepted after reset")
	}
	if _, err := svc.VerifyCard(ctx, tenantID, code, reset.PIN); err != nil {
		t.Fatalf("new PIN after reset: %v", err)
	}
	if err := pool.QueryRow(context.Background(),
		`SELECT failed_attempts, locked_until IS NOT NULL FROM gift_card_pins WHERE gift_card_id = $1`, issued.Card.ID,
	).Scan(&attempts, &locked); err != nil || attempts != 0 || locked {
		t.Fatalf("pin row after reset + success = attempts %d locked %v (%v)", attempts, locked, err)
	}
	if _, err := svc.ResetPIN(ctx, tenantID, types.ResetPINRequest{CardID: issued.Card.ID}); !apperr.IsForbidden(err) {
		t.Fatalf("cashier reset without approval = %v, want forbidden", err)
	}
}

// TestFundedTopUpAgainstPostgres: a paid top-up writes the LOAD row, the
// Payment and the journal in one transaction; a refused journal rolls all
// of it back.
func TestFundedTopUpAgainstPostgres(t *testing.T) {
	pool := openGCPool(t)
	tenantID, companyID, ctx := seedReviewCompany(t, pool, "integ-gc-load-")
	finance := &itFinance{}
	svc := newReviewITService(t, pool, false, finance)

	row, err := svc.Create(ctx, map[string]any{"card_number": "GC-LOAD-" + companyID})
	if err != nil {
		t.Fatalf("create empty card: %v", err)
	}
	cardID := crud.Stringify(row["id"])
	code := "GC-LOAD-" + companyID

	req := types.LoadRequest{Code: code, Amount: 30, ReferenceType: "MANUAL_TOPUP", ReferenceID: "ui-1", Funding: types.Funding{PaymentMethod: "card", PaymentReference: "RCPT-9"}}
	res, err := svc.LoadCard(ctx, tenantID, req)
	if err != nil || res.PaymentID == "" || res.Card.CurrentBalance != 30 {
		t.Fatalf("paid load = %+v, %v", res, err)
	}
	var ptype, method, direction, status, refType, refID, refNumber string
	var amount float64
	if err := pool.QueryRow(context.Background(), `
		SELECT payment_type, payment_method, direction, status, reference_type, reference_id, reference_number, amount::float8
		FROM payments WHERE id = $1 AND company_id = $2`, res.PaymentID, companyID,
	).Scan(&ptype, &method, &direction, &status, &refType, &refID, &refNumber, &amount); err != nil {
		t.Fatalf("payment row: %v", err)
	}
	if ptype != "gift_card_load" || method != "card" || direction != "in" || status != "completed" ||
		refType != "gift_card" || refID != cardID || refNumber != "RCPT-9" || amount != 30 {
		t.Fatalf("payment = %s %s %s %s %s %s %s %v", ptype, method, direction, status, refType, refID, refNumber, amount)
	}
	if len(finance.requests) != 1 || finance.requests[0].Lines[0].AccountID != "card_clearing" {
		t.Fatalf("journals = %+v", finance.requests)
	}
	if replay, err := svc.LoadCard(ctx, tenantID, req); err != nil || !replay.Idempotent || len(finance.requests) != 1 {
		t.Fatalf("replay = %+v, %v", replay, err)
	}
	var requestHash string
	if err := pool.QueryRow(context.Background(), `
		SELECT COALESCE(raw_payload->>'funding_request_hash', '')
		FROM gift_card_transactions WHERE gift_card_id = $1 AND transaction_type = 'LOAD'`, cardID,
	).Scan(&requestHash); err != nil || requestHash == "" {
		t.Fatalf("stored funding request hash = %q, %v", requestHash, err)
	}
	stored, err := repository.NewRepository(pool).FindLedgerByReference(ctx, tenantID, cardID, "LOAD", "MANUAL_TOPUP", "ui-1")
	if err != nil || stored == nil || stored.FundingRequestHash != requestHash {
		t.Fatalf("funding ledger lookup = %+v, %v", stored, err)
	}
	req.Funding.PaymentReference = "RCPT-10"
	if _, err := svc.LoadCard(ctx, tenantID, req); !apperr.IsConflict(err) {
		t.Fatalf("changed payment reference replay = %v, want conflict", err)
	}

	finance.refuse = true
	if _, err := svc.LoadCard(ctx, tenantID, types.LoadRequest{
		Code: code, Amount: 5, ReferenceType: "MANUAL_TOPUP", ReferenceID: "ui-2", Funding: types.Funding{PaymentMethod: "card"},
	}); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("load with a refused journal = %v", err)
	}
	var balance float64
	var loads, payments int
	if err := pool.QueryRow(context.Background(), `
		SELECT (SELECT balance::float8 FROM gift_cards WHERE id = $1),
		       (SELECT count(*) FROM gift_card_transactions WHERE gift_card_id = $1 AND transaction_type = 'LOAD'),
		       (SELECT count(*) FROM payments WHERE company_id = $2)`, cardID, companyID,
	).Scan(&balance, &loads, &payments); err != nil {
		t.Fatalf("read after refused load: %v", err)
	}
	if balance != 30 || loads != 1 || payments != 1 {
		t.Fatalf("refused load left balance %v loads %d payments %d", balance, loads, payments)
	}

	if _, err := svc.LoadCard(ctx, tenantID, types.LoadRequest{
		Code: code, Amount: 5, ReferenceType: "MANUAL_TOPUP", ReferenceID: "ui-3", Funding: types.Funding{Mode: "goodwill", Reason: "sorry"},
	}); !apperr.IsForbidden(err) {
		t.Fatalf("cashier goodwill = %v, want forbidden", err)
	}
}
