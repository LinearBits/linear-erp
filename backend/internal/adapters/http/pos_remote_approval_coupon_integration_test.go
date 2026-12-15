//go:build integration

package http_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Remote approval against the real approval_workflows table: the request, the
// manager's decision and the requester's one-time claim of the bound token.
func TestPOSRemoteApprovalIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openPOSIntegrationDB(t)
	defer cancel()
	ensurePOSIntegrationFixtures(ctx, t, db, posIntRegisterID, posIntCashierID)
	approval.SetSigningSecret("pos-remote-approval-integration")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	entityRepo := repository.NewPostgresEntityRepository(db)
	svc := posservice.NewService(httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{
		Config: testutil.Config(),
		DB:     db,
		TxMgr:  typedrepo.NewTxManager(db),
	}), posrepo.NewRepository(db)).(*posservice.DefaultService)

	cashierID := uuid.NewString()
	managerID := uuid.NewString()
	scoped := func(userID, role string) context.Context {
		return tenant.WithScope(ctx, tenant.Scope{TenantID: posIntTenantID, CompanyID: posIntCompanyID, UserID: userID, Role: role})
	}
	cashier, manager := scoped(cashierID, "cashier"), scoped(managerID, "manager")

	amount := 6000.0
	created, err := svc.RequestRemoteApproval(cashier, posservice.RemoteApprovalRequestInput{
		ApprovalAction: approval.ActionOpenSession, ApprovalResourceID: posIntRegisterID, ApprovalAmount: &amount,
		Metadata: map[string]any{"reason": "large float", "cashier_name": "POS Cashier"},
	})
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	id, _ := created["id"].(string)

	if got, err := svc.ClaimRemoteApproval(cashier, posservice.RemoteApprovalClaimInput{ID: id}); err != nil || got["status"] != "pending" {
		t.Fatalf("pending claim = %v, %v", got, err)
	}
	if _, err := svc.DecideRemoteApproval(cashier, posservice.RemoteApprovalDecisionInput{
		ID: id, Decision: "approve", ApprovalAction: approval.ActionOpenSession, ApprovalResourceID: posIntRegisterID, ApprovalAmount: &amount,
	}); !apperr.IsForbidden(err) {
		t.Fatalf("self approval = %v, want forbidden", err)
	}
	if _, err := svc.DecideRemoteApproval(manager, posservice.RemoteApprovalDecisionInput{
		ID: id, Decision: "approve", ApprovalAction: approval.ActionOpenSession, ApprovalResourceID: posIntRegisterID, ApprovalAmount: &amount,
		ApproverName: "Maria",
	}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	got, err := svc.ClaimRemoteApproval(cashier, posservice.RemoteApprovalClaimInput{ID: id})
	if err != nil || got["status"] != "approved" || got["approved_by"] != managerID {
		t.Fatalf("claim = %v, %v", got, err)
	}
	token, _ := got["approval_token"].(string)
	if _, err := svc.ClaimRemoteApproval(cashier, posservice.RemoteApprovalClaimInput{ID: id}); !apperr.IsConflict(err) {
		t.Fatalf("second claim = %v, want conflict", err)
	}
	claims, err := approval.Consume(cashier, token, posIntTenantID, posIntCompanyID, approval.Binding{
		Action: approval.ActionOpenSession, ResourceID: posIntRegisterID, Amount: &amount, AmountRequired: true,
	}, time.Now())
	if err != nil || claims.ApproverUserID != managerID {
		t.Fatalf("consume = %+v, %v", claims, err)
	}

	var status string
	var approvals int
	if err := db.QueryRow(ctx, `SELECT status, jsonb_array_length(approvals) FROM approval_workflows WHERE id = $1`, id).Scan(&status, &approvals); err != nil {
		t.Fatal(err)
	}
	if status != "approved" || approvals != 1 {
		t.Fatalf("row status=%s approvals=%d", status, approvals)
	}
}

// Coupon redemption against the real coupons/coupon_redemptions tables: two
// sales racing for the last use of a coupon consume it exactly once.
func TestCouponRedemptionRaceIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openPOSIntegrationDB(t)
	defer cancel()
	ensurePOSIntegrationFixtures(ctx, t, db, posIntRegisterID, posIntCashierID)

	couponID := uuid.NewString()
	// Codes are stored upper-cased (normalizeCouponCode); the till looks them up so.
	code := strings.ToUpper("RACE-" + couponID[:8])
	if _, err := db.Exec(ctx, `INSERT INTO coupons (id, tenant_id, company_id, code, name, discount_type, discount_value, max_uses, current_uses, status)
		VALUES ($1, $2, $3, $4, 'Race', 'fixed_amount', 5, 1, 0, 'active')`, couponID, posIntTenantID, posIntCompanyID, code); err != nil {
		t.Fatalf("insert coupon: %v", err)
	}
	sales := []string{uuid.NewString(), uuid.NewString()}
	for _, id := range sales {
		if _, err := db.Exec(ctx, `INSERT INTO sales (id, tenant_id, company_id, register_id, subtotal, total, status) VALUES ($1, $2, $3, $4, 50, 50, 'completed')`,
			id, posIntTenantID, posIntCompanyID, posIntRegisterID); err != nil {
			t.Fatalf("insert sale: %v", err)
		}
	}

	repo := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	txMgr := typedrepo.NewTxManager(db)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: posIntTenantID, CompanyID: posIntCompanyID, UserID: posIntCashierID, Role: "cashier"})
	var wg sync.WaitGroup
	applied := make([]bool, len(sales))
	errs := make([]error, len(sales))
	for i, saleID := range sales {
		wg.Add(1)
		go func(i int, saleID string) {
			defer wg.Done()
			// Each sale redeems inside its own checkout transaction.
			errs[i] = txMgr.WithTx(scoped, func(txCtx context.Context, _ dbpkg.Tx) error {
				return salesservice.RedeemSaleCoupon(txCtx, repo, posIntTenantID, posIntCompanyID, saleID, "", code, 50)
			})
			applied[i] = errs[i] == nil
		}(i, saleID)
	}
	wg.Wait()
	wins := 0
	for i := range sales {
		switch {
		case applied[i]:
			wins++
		case apperr.HTTPStatus(errs[i]) != 409:
			t.Fatalf("redeem %d: %v, want success or 409", i, errs[i])
		}
	}
	var uses, redemptions int
	if err := db.QueryRow(ctx, `SELECT current_uses FROM coupons WHERE id = $1`, couponID).Scan(&uses); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM coupon_redemptions WHERE coupon_id = $1`, couponID).Scan(&redemptions); err != nil {
		t.Fatal(err)
	}
	if wins != 1 || uses != 1 || redemptions != 1 {
		t.Fatalf("wins=%d uses=%d redemptions=%d, want 1/1/1", wins, uses, redemptions)
	}
}
