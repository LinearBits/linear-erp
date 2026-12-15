package repository_test

import (
	"context"
	"strings"
	"testing"
	"time"

	loyaltysvc "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestReverseSale(t *testing.T) {
	const (
		tenantID   = "tenant-1"
		companyID  = "company-1"
		customerID = "customer-1"
		saleID     = "sale-1"
	)
	tests := []struct {
		name        string
		start       float64
		ledger      []types.LoyaltyLedger
		wantBalance float64
	}{
		{
			name:  "earned points are taken back",
			start: 150,
			ledger: []types.LoyaltyLedger{
				{TransactionType: "EARN", Points: 50, ReferenceType: "SALE", ReferenceID: saleID},
			},
			wantBalance: 100,
		},
		{
			name:  "redeemed points are given back",
			start: 60,
			ledger: []types.LoyaltyLedger{
				{TransactionType: "REDEEM", Points: -40, ReferenceType: "sale", ReferenceID: saleID},
			},
			wantBalance: 100,
		},
		{
			name:  "earn and redeem net out",
			start: 80,
			ledger: []types.LoyaltyLedger{
				{TransactionType: "EARN", Points: 10, ReferenceType: "SALE", ReferenceID: saleID},
				{TransactionType: "REDEEM", Points: -30, ReferenceType: "sale", ReferenceID: saleID},
				{TransactionType: "EARN", Points: 99, ReferenceType: "SALE", ReferenceID: "sale-2"},
			},
			wantBalance: 100,
		},
		{
			name:  "balance never goes negative",
			start: 5,
			ledger: []types.LoyaltyLedger{
				{TransactionType: "EARN", Points: 50, ReferenceType: "SALE", ReferenceID: saleID},
			},
			wantBalance: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newMemRepository()
			now := time.Now().UTC()
			base := store.BaseModel{ID: "acc-1", TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now}
			if _, _, err := repo.CreateAccount(context.Background(), &types.LoyaltyAccount{BaseModel: base, CustomerID: customerID, TotalPoints: tt.start}); err != nil {
				t.Fatal(err)
			}
			for i := range tt.ledger {
				entry := tt.ledger[i]
				entry.TenantID, entry.CompanyID, entry.CustomerID = tenantID, companyID, customerID
				if err := repo.AddLedgerEntry(context.Background(), &entry); err != nil {
					t.Fatal(err)
				}
			}
			reg := pluginkit.NewServiceRegistry()
			svc := loyaltysvc.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg}), repo)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tenantID, CompanyID: companyID})

			if err := svc.ReverseSale(ctx, tenantID, customerID, saleID); err != nil {
				t.Fatalf("ReverseSale: %v", err)
			}
			if got := repo.totalPoints(tenantID, companyID, customerID); got != tt.wantBalance {
				t.Fatalf("balance = %v, want %v", got, tt.wantBalance)
			}
			// The VOID row is what the balance moved by, so the ledger adds up
			// to the balance even when it stopped at zero.
			void, err := repo.FindLedgerByReference(ctx, tenantID, companyID, customerID, "VOID", "SALE", saleID)
			if err != nil || void == nil {
				t.Fatalf("VOID row = %v, %v", void, err)
			}
			if want := tt.wantBalance - tt.start; void.Points != want {
				t.Fatalf("VOID row points = %v, want %v (the balance's change)", void.Points, want)
			}
			if err := svc.ReverseSale(ctx, tenantID, customerID, saleID); err != nil {
				t.Fatalf("second ReverseSale: %v", err)
			}
			if got := repo.totalPoints(tenantID, companyID, customerID); got != tt.wantBalance {
				t.Fatalf("retry reversed twice: balance = %v, want %v", got, tt.wantBalance)
			}
			if err := svc.AwardPoints(ctx, tenantID, customerID, 25, "SALE", saleID); err != nil {
				t.Fatalf("late AwardPoints: %v", err)
			}
			if got := repo.totalPoints(tenantID, companyID, customerID); got != tt.wantBalance {
				t.Fatalf("late earn for voided sale credited: balance = %v, want %v", got, tt.wantBalance)
			}
		})
	}
}

func TestReverseReturn(t *testing.T) {
	const (
		tenantID   = "tenant-1"
		companyID  = "company-1"
		customerID = "customer-1"
		saleID     = "sale-1"
	)
	type step struct {
		returnID string
		share    float64
		restore  bool
		// earn, when set, lands the sale's earn (AwardPoints) before the return.
		earn float64
	}
	earn40 := types.LoyaltyLedger{TransactionType: "EARN", Points: 40, ReferenceType: "SALE", ReferenceID: saleID}
	redeem200 := types.LoyaltyLedger{TransactionType: "REDEEM", Points: -200, ReferenceType: "sale", ReferenceID: saleID}
	tests := []struct {
		name         string
		start        float64
		ledger       []types.LoyaltyLedger
		steps        []step
		voidAfter    bool
		wantBalance  float64
		wantNote     string
		wantReturn   float64 // points on ret-1's RETURN row (negative), when checked
		wantRestored float64 // points on ret-1's RETURN_RESTORE row, when checked
	}{
		{
			name:        "quarter return takes a quarter of the earned points; replay is a no-op",
			start:       100,
			ledger:      []types.LoyaltyLedger{earn40},
			steps:       []step{{returnID: "ret-1", share: 0.25}, {returnID: "ret-1", share: 0.25}},
			wantBalance: 90,
			wantReturn:  -10,
		},
		{
			name:        "later returns never take more than was earned",
			start:       100,
			ledger:      []types.LoyaltyLedger{earn40},
			steps:       []step{{returnID: "ret-1", share: 0.75}, {returnID: "ret-2", share: 0.75}},
			wantBalance: 60,
		},
		{
			name:        "spent points: clamp at the balance and record the shortfall",
			start:       5,
			ledger:      []types.LoyaltyLedger{earn40},
			steps:       []step{{returnID: "ret-1", share: 0.5}},
			wantBalance: 0,
			wantNote:    "15.0000 points not reversed",
		},
		{
			name:  "voided sale has nothing left to take or give",
			start: 100,
			ledger: []types.LoyaltyLedger{
				earn40, redeem200,
				{TransactionType: "VOID", Points: 160, ReferenceType: "SALE", ReferenceID: saleID},
			},
			steps:       []step{{returnID: "ret-1", share: 0.5, restore: true}},
			wantBalance: 100,
		},
		{
			name:        "void after a partial return takes only the rest",
			start:       100,
			ledger:      []types.LoyaltyLedger{earn40},
			steps:       []step{{returnID: "ret-1", share: 0.25}},
			voidAfter:   true,
			wantBalance: 60,
		},
		{
			name:        "other sales' points untouched",
			start:       100,
			ledger:      []types.LoyaltyLedger{{TransactionType: "EARN", Points: 40, ReferenceType: "SALE", ReferenceID: "sale-2"}},
			steps:       []step{{returnID: "ret-1", share: 1, restore: true}},
			wantBalance: 100,
		},
		{
			name:         "discount redemption restored pro rata alongside the earn reversal",
			start:        100,
			ledger:       []types.LoyaltyLedger{earn40, redeem200},
			steps:        []step{{returnID: "ret-1", share: 0.25, restore: true}, {returnID: "ret-1", share: 0.25, restore: true}},
			wantBalance:  140, // +50 restored, −10 reversed; the replay moves nothing
			wantReturn:   -10,
			wantRestored: 50,
		},
		{
			name:        "tender redemption is not restored: the refund returned its value",
			start:       100,
			ledger:      []types.LoyaltyLedger{earn40, redeem200},
			steps:       []step{{returnID: "ret-1", share: 0.5, restore: false}},
			wantBalance: 80,
			wantReturn:  -20,
		},
		{
			name:        "two partial returns never restore more than was redeemed",
			start:       0,
			ledger:      []types.LoyaltyLedger{redeem200},
			steps:       []step{{returnID: "ret-1", share: 0.6, restore: true}, {returnID: "ret-2", share: 0.6, restore: true}, {returnID: "ret-2", share: 0.6, restore: true}},
			wantBalance: 200,
		},
		{
			name:         "restored points cover the earn a return takes back",
			start:        0,
			ledger:       []types.LoyaltyLedger{earn40, redeem200},
			steps:        []step{{returnID: "ret-1", share: 1, restore: true}},
			wantBalance:  160,
			wantReturn:   -40,
			wantRestored: 200,
		},
		{
			name:        "void after a restoring return gives back only the unrestored points",
			start:       0,
			ledger:      []types.LoyaltyLedger{earn40, redeem200},
			steps:       []step{{returnID: "ret-1", share: 0.5, restore: true}},
			voidAfter:   true,
			wantBalance: 160, // 0 +100 −20 (return), then +100 −20 (void of the rest)
		},
		{
			name:        "return before the earn lands: the earn's replay reverses it once",
			start:       100,
			steps:       []step{{returnID: "ret-1", share: 0.25}, {earn: 40, returnID: "ret-1", share: 0.25}, {returnID: "ret-1", share: 0.25}},
			wantBalance: 130,
			wantReturn:  -10,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newMemRepository()
			now := time.Now().UTC()
			base := store.BaseModel{ID: "acc-1", TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now}
			if _, _, err := repo.CreateAccount(context.Background(), &types.LoyaltyAccount{BaseModel: base, CustomerID: customerID, TotalPoints: tt.start}); err != nil {
				t.Fatal(err)
			}
			for i := range tt.ledger {
				entry := tt.ledger[i]
				entry.TenantID, entry.CompanyID, entry.CustomerID = tenantID, companyID, customerID
				if err := repo.AddLedgerEntry(context.Background(), &entry); err != nil {
					t.Fatal(err)
				}
			}
			reg := pluginkit.NewServiceRegistry()
			svc := loyaltysvc.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg}), repo)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tenantID, CompanyID: companyID})

			for _, s := range tt.steps {
				if s.earn > 0 {
					if err := svc.AwardPoints(ctx, tenantID, customerID, s.earn, "SALE", saleID); err != nil {
						t.Fatalf("AwardPoints: %v", err)
					}
				}
				if err := svc.ReverseReturn(ctx, tenantID, customerID, saleID, s.returnID, s.share, s.restore); err != nil {
					t.Fatalf("ReverseReturn(%s): %v", s.returnID, err)
				}
			}
			if tt.voidAfter {
				if err := svc.ReverseSale(ctx, tenantID, customerID, saleID); err != nil {
					t.Fatalf("ReverseSale: %v", err)
				}
			}
			if got := repo.totalPoints(tenantID, companyID, customerID); got != tt.wantBalance {
				t.Fatalf("balance = %v, want %v", got, tt.wantBalance)
			}
			if tt.wantNote != "" {
				row, _ := repo.FindLedgerByReference(ctx, tenantID, companyID, customerID, "RETURN", "RETURN", tt.steps[0].returnID)
				if row == nil || !strings.Contains(row.Notes, tt.wantNote) || row.TransactionID != saleID {
					t.Fatalf("return ledger row = %+v, want note containing %q", row, tt.wantNote)
				}
			}
			if tt.wantReturn != 0 {
				row, _ := repo.FindLedgerByReference(ctx, tenantID, companyID, customerID, "RETURN", "RETURN", "ret-1")
				if row == nil || row.Points != tt.wantReturn || row.TransactionID != saleID {
					t.Fatalf("RETURN row = %+v, want points %v", row, tt.wantReturn)
				}
			}
			if tt.wantRestored != 0 {
				row, _ := repo.FindLedgerByReference(ctx, tenantID, companyID, customerID, "RETURN_RESTORE", "RETURN", "ret-1")
				if row == nil || row.Points != tt.wantRestored || row.TransactionID != saleID {
					t.Fatalf("RETURN_RESTORE row = %+v, want points %v", row, tt.wantRestored)
				}
			}
			if count := repo.countLedger("RETURN", "ret-1") + repo.countLedger("RETURN_RESTORE", "ret-1"); count > 2 {
				t.Fatalf("ret-1 wrote %d rows, want at most one of each kind", count)
			}
		})
	}
}

func TestReturnPointsToReverse(t *testing.T) {
	tests := []struct {
		name                   string
		earned, already, share float64
		want                   float64
	}{
		{"pro rata", 40, 0, 0.25, 10},
		{"capped by what is left", 40, 30, 0.5, 10},
		{"nothing left", 40, 40, 0.5, 0},
		{"share above one", 40, 0, 1.5, 40},
		{"rounded to ledger precision", 10, 0, 1.0 / 3, 3.3333},
		{"no earn", 0, 0, 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := loyaltysvc.ReturnPointsToReverse(tt.earned, tt.already, tt.share); got != tt.want {
				t.Fatalf("ReturnPointsToReverse = %v, want %v", got, tt.want)
			}
		})
	}
}
