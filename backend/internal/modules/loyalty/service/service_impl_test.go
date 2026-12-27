package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type retryLedgerRepository struct {
	types.Repository
	account        *types.LoyaltyAccount
	ledger         *types.LoyaltyLedger
	writtenLedger  *types.LoyaltyLedger
	getTenantID    string
	lockTenantID   string
	atomicTenantID string
	lockScope      tenant.Scope
	awards         int
	redeems        int
	reverses       int
	ledgerWrites   int
	reverseErr     error
	salePointsSet  bool
	saleEarned     float64
	saleRedeemed   float64
}

// serviceOver is the service on repo, in a company without any programme.
func serviceOver(repo types.Repository) *DefaultService {
	return NewService(depstest.Complete(pluginkit.ServiceDeps{}), repo).(*DefaultService)
}

func (r *retryLedgerRepository) GetAccount(ctx context.Context, tenantID, _, _ string) (*types.LoyaltyAccount, error) {
	r.getTenantID = tenantID
	return r.account, nil
}

func (r *retryLedgerRepository) GetAccountForUpdate(ctx context.Context, tenantID, _, _ string) (*types.LoyaltyAccount, error) {
	r.lockTenantID = tenantID
	r.lockScope = tenant.FromContext(ctx)
	return r.account, nil
}

func (r *retryLedgerRepository) FindLedgerByReference(_ context.Context, _, _, _, transactionType, referenceType, referenceID string) (*types.LoyaltyLedger, error) {
	if r.ledger != nil && r.ledger.TransactionType == transactionType &&
		(r.ledger.ReferenceType == "" || r.ledger.ReferenceType == referenceType) &&
		(r.ledger.ReferenceID == "" || r.ledger.ReferenceID == referenceID) {
		return r.ledger, nil
	}
	return nil, nil
}

func TestLoyaltyReferenceCaseAndWhitespaceDoNotDuplicatePoints(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, method := range []string{"award", "redeem"} {
		t.Run(method, func(t *testing.T) {
			txType, recorded := "EARN", 10.0
			if method == "redeem" {
				txType, recorded = "REDEEM", -10
			}
			repo := &retryLedgerRepository{
				account: &types.LoyaltyAccount{Status: "active"},
				ledger: &types.LoyaltyLedger{
					TransactionType: txType, ReferenceType: "SALE", ReferenceID: "sale-1", Points: recorded,
				},
			}
			svc := &DefaultService{repo: repo, txMgr: testutil.NoOpTxManager{}}
			var err error
			if method == "award" {
				err = svc.AwardPoints(ctx, "t1", "customer-1", 10, " sale ", " sale-1 ")
			} else {
				err = svc.RedeemPoints(ctx, "t1", "customer-1", 10, " sale ", " sale-1 ")
			}
			if err != nil || repo.awards != 0 || repo.redeems != 0 || repo.ledgerWrites != 0 {
				t.Fatalf("%s retry err=%v awards=%d redeems=%d ledgers=%d", method, err, repo.awards, repo.redeems, repo.ledgerWrites)
			}
			fresh := &retryLedgerRepository{account: &types.LoyaltyAccount{Status: "active"}}
			freshSvc := serviceOver(fresh)
			if method == "award" {
				err = freshSvc.AwardPoints(ctx, "t1", "customer-1", 10, " sale ", " sale-1 ")
			} else {
				err = freshSvc.RedeemPoints(ctx, "t1", "customer-1", 10, " sale ", " sale-1 ")
			}
			if err != nil || fresh.writtenLedger == nil || fresh.writtenLedger.ReferenceType != "SALE" || fresh.writtenLedger.ReferenceID != "sale-1" {
				t.Fatalf("%s new reference err=%v ledger=%+v", method, err, fresh.writtenLedger)
			}
		})
	}
}

func (r *retryLedgerRepository) AwardAtomic(_ context.Context, tenantID, _, _, _ string, _ float64) (string, float64, error) {
	r.atomicTenantID = tenantID
	r.awards++
	return "account-1", 0, nil
}

func (r *retryLedgerRepository) RestoreAtomic(_ context.Context, tenantID, _, _ string, _ float64) (string, float64, error) {
	r.atomicTenantID = tenantID
	r.awards++
	return "account-1", 0, nil
}

func (r *retryLedgerRepository) RedeemAtomic(_ context.Context, tenantID, _, _ string, _ float64) (string, float64, error) {
	r.atomicTenantID = tenantID
	r.redeems++
	return "account-1", 0, nil
}

func (r *retryLedgerRepository) ReverseAtomic(context.Context, string, string, string, float64, float64) (string, float64, error) {
	r.reverses++
	if r.reverseErr != nil {
		return "", 0, r.reverseErr
	}
	return "account-1", 20, nil
}

func TestReverseSaleDoesNotRecordUnappliedPoints(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := &retryLedgerRepository{reverseErr: types.ErrRedeemNotApplied}
	svc := &DefaultService{repo: repo, txMgr: testutil.NoOpTxManager{}}
	err := svc.ReverseSale(ctx, "t1", "customer-1", "sale-1")
	if err == nil || repo.reverses != 1 || repo.ledgerWrites != 0 {
		t.Fatalf("reverse err=%v calls=%d ledger writes=%d", err, repo.reverses, repo.ledgerWrites)
	}
}

func TestReverseSaleZeroPointMarkerKeepsAccountSnapshot(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, withAccount := range []bool{false, true} {
		repo := &retryLedgerRepository{salePointsSet: true}
		if withAccount {
			repo.account = &types.LoyaltyAccount{TotalPoints: 7}
			repo.account.ID = "account-1"
		}
		svc := &DefaultService{repo: repo, txMgr: testutil.NoOpTxManager{}}
		if err := svc.ReverseSale(ctx, "t1", "customer-1", "sale-1"); err != nil {
			t.Fatal(err)
		}
		wantAccount, wantBalance := "", float64(0)
		if withAccount {
			wantAccount, wantBalance = "account-1", 7
		}
		if repo.reverses != 0 || repo.writtenLedger == nil || repo.writtenLedger.AccountID != wantAccount || repo.writtenLedger.BalanceAfter != wantBalance || repo.writtenLedger.Points != 0 {
			t.Fatalf("with account=%v reverse calls=%d marker=%+v", withAccount, repo.reverses, repo.writtenLedger)
		}
	}
}

func (r *retryLedgerRepository) AddLedgerEntry(_ context.Context, ledger *types.LoyaltyLedger) error {
	r.writtenLedger = ledger
	r.ledgerWrites++
	return nil
}

func (r *retryLedgerRepository) SumSalePoints(ctx context.Context, tID, cID, custID, saleID string) (float64, float64, error) {
	return r.SumDocumentPoints(ctx, tID, cID, custID, "SALE", saleID)
}

func (r *retryLedgerRepository) SumDocumentPoints(context.Context, string, string, string, string, string) (float64, float64, error) {
	if r.salePointsSet {
		return r.saleEarned, r.saleRedeemed, nil
	}
	return 10, 5, nil
}

func (r *retryLedgerRepository) SumSaleReturnPoints(context.Context, string, string, string, string) (float64, float64, error) {
	return 0, 0, nil
}

func TestLoyaltyReturnReferenceCannotMoveToAnotherSale(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, method := range []string{"reverse", "restore"} {
		t.Run(method, func(t *testing.T) {
			repo := &retryLedgerRepository{
				account: &types.LoyaltyAccount{Status: "active", TotalPoints: 20},
				ledger: &types.LoyaltyLedger{
					TransactionType: returnRestoreTransactionType,
					TransactionID:   "sale-1",
					Points:          5,
				},
			}
			svc := &DefaultService{repo: repo, txMgr: testutil.NoOpTxManager{}}
			var err error
			if method == "reverse" {
				err = svc.ReverseReturn(ctx, "t1", "customer-1", "sale-2", "return-1", 0.5, true)
			} else {
				_, err = svc.RestoreReturnPoints(ctx, "t1", "customer-1", "sale-2", "return-1", 5)
			}
			if !apperr.IsConflict(err) || repo.reverses != 0 || repo.ledgerWrites != 0 {
				t.Fatalf("%s mismatched sale err=%v reverses=%d ledger writes=%d", method, err, repo.reverses, repo.ledgerWrites)
			}
		})
	}
}

func TestRestoreReturnPointsRejectsVoidedSale(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := &retryLedgerRepository{
		account: &types.LoyaltyAccount{Status: "active", TotalPoints: 20},
		ledger: &types.LoyaltyLedger{
			TransactionType: saleVoidTransactionType,
			ReferenceType:   saleReferenceType,
			ReferenceID:     "sale-1",
		},
	}
	svc := &DefaultService{repo: repo, txMgr: testutil.NoOpTxManager{}}
	_, err := svc.RestoreReturnPoints(ctx, "t1", "customer-1", "sale-1", "return-1", 5)
	if !apperr.IsConflict(err) || repo.reverses != 0 || repo.ledgerWrites != 0 {
		t.Fatalf("voided sale restore err=%v reverses=%d ledger writes=%d", err, repo.reverses, repo.ledgerWrites)
	}
}

func TestLoyaltyUsesResolvedTenantScope(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	programs := testutil.NewMockEntityRepository()
	programs.Seed("LoyaltyProgram", map[string]any{
		"id": "program-1", "tenant_id": "t1", "company_id": "c1", "status": "active", "redemption_rate": 0.05,
	})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(programs)})
	for _, method := range []string{"award", "redeem", "balance"} {
		t.Run(method, func(t *testing.T) {
			repo := &retryLedgerRepository{account: &types.LoyaltyAccount{Status: "active"}}
			svc := NewService(deps, repo)
			var err error
			switch method {
			case "award":
				err = svc.AwardPoints(ctx, "", "customer-1", 10, "SALE", "sale-1")
			case "redeem":
				err = svc.RedeemPoints(ctx, "", "customer-1", 10, "SALE", "sale-1")
			case "balance":
				account, balanceErr := svc.GetBalance(ctx, "", "customer-1")
				err = balanceErr
				if balanceErr == nil && account.RedemptionRate != 0.05 {
					t.Fatalf("loyalty balance rate = %v, want 0.05", account.RedemptionRate)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			if method == "balance" {
				if repo.getTenantID != "t1" {
					t.Fatalf("balance tenant=%q, want t1", repo.getTenantID)
				}
				return
			}
			if repo.lockTenantID != "t1" || repo.atomicTenantID != "t1" || repo.writtenLedger == nil || repo.writtenLedger.TenantID != "t1" {
				t.Fatalf("lock=%q atomic=%q ledger=%+v", repo.lockTenantID, repo.atomicTenantID, repo.writtenLedger)
			}
		})
	}
}

func TestLoyaltyRejectsUntrustedBodyTenant(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{CompanyID: "c1"})
	repo := &retryLedgerRepository{account: &types.LoyaltyAccount{Status: "active"}}
	svc := &DefaultService{repo: repo, txMgr: testutil.NoOpTxManager{}}
	if err := svc.AwardPoints(ctx, "t1", "customer-1", 10, "SALE", "sale-1"); !apperr.IsForbidden(err) {
		t.Fatalf("untrusted tenant award err=%v, want forbidden", err)
	}
	if repo.awards != 0 || repo.ledgerWrites != 0 {
		t.Fatalf("untrusted tenant mutated loyalty: awards=%d ledgers=%d", repo.awards, repo.ledgerWrites)
	}
}

func TestLoyaltyAdoptsPlatformTenantIntoRepositoryContext(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{Role: "platform_admin", CompanyID: "c1"})
	repo := &retryLedgerRepository{account: &types.LoyaltyAccount{Status: "active"}}
	svc := &DefaultService{repo: repo, txMgr: testutil.NoOpTxManager{}}
	if err := svc.AwardPoints(ctx, "t1", "customer-1", 10, "SALE", "sale-1"); err != nil {
		t.Fatal(err)
	}
	if repo.lockScope.TenantID != "t1" || repo.lockScope.CompanyID != "c1" {
		t.Fatalf("repository scope=%+v, want t1/c1", repo.lockScope)
	}
}

func TestLoyaltyMissingCompanyIsForbidden(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	repo := &retryLedgerRepository{account: &types.LoyaltyAccount{Status: "active"}}
	svc := &DefaultService{repo: repo, txMgr: testutil.NoOpTxManager{}}
	if err := svc.AwardPoints(ctx, "t1", "customer-1", 10, "SALE", "sale-1"); !apperr.IsForbidden(err) {
		t.Fatalf("missing company err=%v, want forbidden", err)
	}
	if repo.awards != 0 || repo.ledgerWrites != 0 {
		t.Fatalf("missing company mutated loyalty: awards=%d ledgers=%d", repo.awards, repo.ledgerWrites)
	}
}

func TestLoyaltyReferenceRetryRequiresSameSignedPoints(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, tc := range []struct {
		name     string
		award    bool
		recorded float64
		status   string
		wantErr  bool
	}{
		{"same award", true, 10, "", false},
		{"same award after suspension", true, 10, "suspended", false},
		{"changed award", true, 20, "", true},
		{"negative award ledger", true, -10, "", true},
		{"same redemption", false, -10, "", false},
		{"positive redemption ledger", false, 10, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transactionType := "REDEEM"
			if tc.award {
				transactionType = "EARN"
			}
			repo := &retryLedgerRepository{ledger: &types.LoyaltyLedger{TransactionType: transactionType, Points: tc.recorded}}
			if tc.status != "" {
				repo.account = &types.LoyaltyAccount{Status: tc.status}
			}
			svc := &DefaultService{repo: repo, txMgr: testutil.NoOpTxManager{}}
			var err error
			if tc.award {
				err = svc.AwardPoints(ctx, "t1", "customer-1", 10, "SALE", "sale-1")
			} else {
				err = svc.RedeemPoints(ctx, "t1", "customer-1", 10, "SALE", "sale-1")
			}
			if tc.wantErr && !apperr.IsConflict(err) || !tc.wantErr && err != nil {
				t.Fatalf("reference retry error=%v, want conflict=%v", err, tc.wantErr)
			}
			if repo.awards != 0 || repo.redeems != 0 {
				t.Fatalf("reference retry changed balance: awards=%d redeems=%d", repo.awards, repo.redeems)
			}
		})
	}
}

func TestAwardPointsRejectsInactiveAccount(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, status := range []string{"active", "inactive", "suspended"} {
		repo := &retryLedgerRepository{account: &types.LoyaltyAccount{Status: status}}
		svc := &DefaultService{repo: repo, txMgr: testutil.NoOpTxManager{}}
		err := svc.AwardPoints(ctx, "t1", "customer-1", 10, "SALE", "sale-1")
		if status == "active" {
			if err != nil || repo.awards != 1 || repo.ledgerWrites != 1 {
				t.Fatalf("active account award: err=%v awards=%d ledger=%d", err, repo.awards, repo.ledgerWrites)
			}
			continue
		}
		if !apperr.IsBadRequest(err) {
			t.Fatalf("status=%s: expected rejection, got %v", status, err)
		}
		if repo.awards != 0 || repo.ledgerWrites != 0 {
			t.Fatalf("status=%s: account or ledger changed", status)
		}
	}
}
