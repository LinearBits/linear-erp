//go:build integration

package repository_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	entityrepo "github.com/LinearBits/linear-erp/internal/adapters/repository"
	postgresrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/repository"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/service"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestIssueLoadVoidAgainstPostgres runs the sale-line issue path on the real
// schema: server code + PIN hash, company currency, idempotent replay, reload
// under row lock, void refused once spent, and void of an unspent issue.
func TestIssueLoadVoidAgainstPostgres(t *testing.T) {
	pool := openGCPool(t)
	suffix := uuid.New().String()[:8]
	tenantID := uuid.NewString()
	companyID := "integ-gc-issue-" + suffix
	seedGCTenantCompany(t, pool, tenantID, companyID)
	if _, err := pool.Exec(context.Background(), `UPDATE companies SET currency = 'EGP', timezone = 'Africa/Cairo' WHERE id = $1`, companyID); err != nil {
		t.Fatalf("set company currency: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM approval_token_nonces WHERE company_id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM gift_card_transactions WHERE company_id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM gift_card_pins WHERE company_id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM gift_cards WHERE company_id = $1`, companyID)
	})

	registry := pluginkit.NewServiceRegistry()
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(&testutil.StubEntityRepository{}), Registry: registry, TxMgr: postgresrepo.NewTxManager(pool)}), repository.NewRepository(pool))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "cashier-1"})

	issued, err := svc.IssueForReference(ctx, tenantID, types.IssueRequest{Amount: 40, ReferenceType: "sale", ReferenceID: "sale-a:0"})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if issued.PIN == "" || len(issued.Card.Code) != 16 || issued.Card.Currency != "EGP" {
		t.Fatalf("issued = %#v card %#v", issued, issued.Card)
	}
	var pinHash string
	if err := pool.QueryRow(context.Background(), `SELECT pin_hash FROM gift_card_pins WHERE gift_card_id = $1`, issued.Card.ID).Scan(&pinHash); err != nil || pinHash == issued.PIN || !strings.HasPrefix(pinHash, "$2") {
		t.Fatalf("hashed PIN missing or invalid: %v", err)
	}
	verified, err := svc.VerifyCard(ctx, tenantID, issued.Card.Code, issued.PIN)
	if err != nil {
		t.Fatalf("verify right PIN: %v", err)
	}
	if _, err := svc.VerifyCard(ctx, tenantID, issued.Card.Code, "x"+issued.PIN); err == nil {
		t.Fatal("wrong PIN accepted")
	}

	replay, err := svc.IssueForReference(ctx, tenantID, types.IssueRequest{Amount: 40, ReferenceType: "sale", ReferenceID: "sale-a:0"})
	if err != nil || !replay.Idempotent || replay.Card.ID != issued.Card.ID || replay.Card.CurrentBalance != 40 {
		t.Fatalf("replay = %#v, %v", replay, err)
	}

	reload, err := svc.IssueForReference(ctx, tenantID, types.IssueRequest{Amount: 10, CardNumber: issued.Card.Code, ReferenceType: "sale", ReferenceID: "sale-b:0"})
	if err != nil || !reload.Reloaded || reload.Card.CurrentBalance != 50 {
		t.Fatalf("reload = %#v, %v", reload, err)
	}

	if err := svc.ChargeCardByID(ctx, tenantID, issued.Card.ID, verified.RedemptionToken, 45, "sale", "sale-c:"+issued.Card.ID); err != nil {
		t.Fatalf("spend: %v", err)
	}
	var used int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM approval_token_nonces WHERE tenant_id = $1`, tenantID).Scan(&used); err != nil || used != 1 {
		t.Fatalf("spent redemption tokens = %d, %v; want 1", used, err)
	}
	if _, err := svc.VoidIssue(ctx, tenantID, "sale", "sale-a"); err == nil || !strings.Contains(err.Error(), "already been used") {
		t.Fatalf("void of a spent card = %v, want refusal", err)
	}

	fresh, err := svc.IssueForReference(ctx, tenantID, types.IssueRequest{Amount: 25, ReferenceType: "sale", ReferenceID: "sale-d:1"})
	if err != nil {
		t.Fatalf("issue fresh: %v", err)
	}
	voided, err := svc.VoidIssue(ctx, tenantID, "sale", "sale-d")
	if err != nil || voided != 25 {
		t.Fatalf("void = %v, %v", voided, err)
	}
	again, err := svc.VoidIssue(ctx, tenantID, "sale", "sale-d")
	if err != nil || again != 0 {
		t.Fatalf("void replay = %v, %v", again, err)
	}
	var balance float64
	var status string
	if err := pool.QueryRow(context.Background(), `SELECT balance, status FROM gift_cards WHERE id = $1`, fresh.Card.ID).Scan(&balance, &status); err != nil {
		t.Fatalf("read voided card: %v", err)
	}
	if balance != 0 || status != "CANCELLED" {
		t.Fatalf("voided card = %v/%s, want 0/CANCELLED", balance, status)
	}
}

// TestGenericCreateAgainstPostgres covers the CRUD create used by admin
// screens and older tills: a funded create is refused, an empty card is
// created with its currency, no plaintext PIN stored, PIN returned once.
func TestGenericCreateAgainstPostgres(t *testing.T) {
	pool := openGCPool(t)
	suffix := uuid.New().String()[:8]
	tenantID := uuid.NewString()
	companyID := "integ-gc-crud-" + suffix
	seedGCTenantCompany(t, pool, tenantID, companyID)
	if _, err := pool.Exec(context.Background(), `UPDATE companies SET currency = 'EUR' WHERE id = $1`, companyID); err != nil {
		t.Fatalf("set company currency: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM gift_card_transactions WHERE company_id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM gift_card_pins WHERE company_id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM gift_cards WHERE company_id = $1`, companyID)
	})

	originalEntities := entityregistry.DefaultRegistry()
	entities := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(entities)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(originalEntities) })
	entities.Register(entityregistry.EntityDefinition{Name: "GiftCard", TableName: "gift_cards"})
	// New cards read the company's gift card validity (sales settings).
	entities.Register(entityregistry.EntityDefinition{Name: "SystemSetting", TableName: "system_settings"})

	registry := pluginkit.NewServiceRegistry()
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(entityrepo.NewPostgresEntityRepository(pool)), Registry: registry, TxMgr: postgresrepo.NewTxManager(pool)}), repository.NewRepository(pool))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "user-1"})

	// A funded card with a client PIN.
	if _, err := svc.Create(ctx, map[string]any{
		"card_number": "GC-OLD-" + suffix, "pin": "1234", "initial_balance": 30, "balance": 30,
		"status": "active", "currency": "eur", "customer_name": "Anonymous",
	}); err == nil || !strings.Contains(err.Error(), "Gift cards start empty") {
		t.Fatalf("funded generic create = %v, want refusal", err)
	}
	row, err := svc.Create(ctx, map[string]any{
		"card_number": "GC-NEW-" + suffix, "status": "active", "currency": "eur", "customer_name": "Anonymous",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	pin, _ := row["pin"].(string)
	if len(pin) != 6 {
		t.Fatalf("returned pin = %#v, want a server PIN", row["pin"])
	}
	cardID := crud.Stringify(row["id"])
	var currency, status string
	var balance float64
	var rawHasPin bool
	if err := pool.QueryRow(context.Background(), `SELECT currency, status, balance, raw_payload ? 'pin' FROM gift_cards WHERE id = $1`, cardID).Scan(&currency, &status, &balance, &rawHasPin); err != nil {
		t.Fatalf("read card: %v", err)
	}
	if rawHasPin || currency != "EUR" || status != "ACTIVE" || balance != 0 {
		t.Fatalf("stored = raw pin %v currency %s status %s balance %v", rawHasPin, currency, status, balance)
	}
	var issues int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM gift_card_transactions WHERE gift_card_id = $1 AND transaction_type = 'ISSUE' AND amount = 0`, cardID).Scan(&issues); err != nil || issues != 1 {
		t.Fatalf("ISSUE rows = %d, %v", issues, err)
	}
	if _, err := svc.VerifyCard(ctx, tenantID, "GC-NEW-"+suffix, pin); err != nil {
		t.Fatalf("verify returned PIN: %v", err)
	}
	if _, err := svc.Create(ctx, map[string]any{"card_number": "GC-NEW-" + suffix}); err == nil {
		t.Fatal("duplicate card number in the company accepted")
	}
	if _, err := svc.Update(ctx, cardID, map[string]any{"status": "CANCELLED"}); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := svc.Update(ctx, cardID, map[string]any{"status": "ACTIVE"}); err == nil {
		t.Fatal("cancelled card reactivated through generic update")
	}
}
