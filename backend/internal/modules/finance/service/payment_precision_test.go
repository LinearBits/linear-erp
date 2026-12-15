package service

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestProcessPaymentAccounting_FractionalInstallmentsSettleExactly(t *testing.T) {
	for _, tc := range []struct {
		name    string
		total   float64
		amounts []float64
	}{
		{"negative binary remainder", 0.30, []float64{0.10, 0.20}},
		{"positive binary remainder", 0.80, []float64{0.10, 0.70}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
			mock := newCompanyMock()
			mock.Seed("Invoice", map[string]any{"id": "inv-fraction", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-FRACTION", "customer_id": "customer-1", "total": tc.total, "amount_paid": 0.0, "balance_due": tc.total, "status": "sent"})
			finance := &financeRepoForAccountingTests{issuedInvoicesJournaled: true, accountsByType: map[string]string{"cash": "cash-1", "accounts_receivable": "ar-1"}, entityRepo: crud.NewCRUDPort(mock)}
			registry := pluginkit.NewServiceRegistry()
			svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: &stubEntityRepo{CRUDPort: crud.NewCRUDPort(mock), finance: finance}, Registry: registry, EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}}), finance)
			for i, amount := range tc.amounts {
				id := fmt.Sprintf("pay-fraction-%d", i)
				mock.Seed("Payment", map[string]any{"status": "completed", "id": id, "tenant_id": "t1", "company_id": "c1", "amount": amount, "payment_method": "cash", "reference_type": "invoice", "reference_id": "inv-fraction"})
				if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: id}); err != nil {
					t.Fatalf("installment %d: %v", i, err)
				}
			}
			invoice, err := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-fraction")
			if err != nil {
				t.Fatal(err)
			}
			if invoice["amount_paid"] != tc.total || invoice["balance_due"] != float64(0) || invoice["payment_status"] != "paid" || invoice["status"] != "paid" {
				t.Fatalf("fully paid invoice remains unsettled: %#v", invoice)
			}
			mock.Seed("Payment", map[string]any{"status": "completed", "id": "pay-over", "tenant_id": "t1", "company_id": "c1", "amount": 0.01, "payment_method": "cash", "reference_type": "invoice", "reference_id": "inv-fraction"})
			_, err = svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-over"})
			if apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
				t.Fatalf("a one-cent overpayment must be a validation error: %v", err)
			}
		})
	}
}

// The ledger holds cents: a sub-cent payment is refused before it is saved,
// and a sub-cent journal line is refused at posting.
func TestLedgerCents(t *testing.T) {
	for _, tc := range []struct {
		amount float64
		cents  int64
		ok     bool
	}{
		{0.1 + 0.2, 30, true},
		{19.99, 1999, true},
		{0.2001, 20, false},
	} {
		if cents, ok := ledgerMinor(tc.amount, 2); cents != tc.cents || ok != tc.ok {
			t.Errorf("ledgerMinor(%v, 2) = %d, %v; want %d, %v", tc.amount, cents, ok, tc.cents, tc.ok)
		}
	}
	if err := requireWholeMinorUnits(map[string]any{"amount": 0.2001}, 2, "amount"); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("sub-cent amount: %v", err)
	}
	for _, amount := range []any{"not-a-number", true} {
		if err := requireWholeMinorUnits(map[string]any{"amount": amount}, 2, "amount"); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
			t.Fatalf("malformed amount %v was accepted: %v", amount, err)
		}
	}
	if err := requireWholeMinorUnits(map[string]any{"amount": "1.23"}, 2, "amount"); err != nil {
		t.Fatalf("numeric string was rejected: %v", err)
	}
	if err := requireWholeMinorUnits(map[string]any{"amount": "1.0000000000000001"}, 2, "amount"); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("sub-cent numeric string rounded into a valid amount: %v", err)
	}
	// Whole units for JPY, thousandths for KWD.
	if err := requireWholeMinorUnits(map[string]any{"amount": 100.5}, 0, "amount"); apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("half a yen: %v", err)
	}
	if err := requireWholeMinorUnits(map[string]any{"amount": 1.234}, 3, "amount"); err != nil {
		t.Fatalf("1.234 KWD is whole fils: %v", err)
	}
	if got := allocateReceiptValue(1000, []float64{1, 2}, []float64{0, 0}, 0); got[0] != 333 || got[1] != 667 {
		t.Fatalf("JPY receipt allocation = %v, want [333 667]", got)
	}
	if got := halfMinor(3); got != 0.0005 {
		t.Fatalf("halfMinor(3) = %v", got)
	}
	lines := []types.TransactionLedger{{AccountID: "a", Debit: 0.1 + 0.2}, {AccountID: "b", Credit: 0.3}}
	if err := verifyLedgerEntriesBalanced(lines, 2); err != nil || lines[0].Debit != 0.3 {
		t.Fatalf("0.1+0.2 against 0.3: %v (debit stored as %v)", err, lines[0].Debit)
	}
	if err := verifyLedgerEntriesBalanced([]types.TransactionLedger{{AccountID: "a", Debit: 10}, {AccountID: "b", Credit: 9.99}}, 2); err == nil {
		t.Fatal("a one-cent imbalance must be refused")
	}
}

// The ledger holds whole minor units of the company currency: thousandths
// of a dinar, whole yen.
func TestLedgerMinorUnitsFollowTheCurrency(t *testing.T) {
	kwd := []types.TransactionLedger{{AccountID: "a", Debit: 1.235}, {AccountID: "b", Credit: 1.235}}
	if err := verifyLedgerEntriesBalanced(kwd, 3); err != nil {
		t.Fatalf("KWD fils: %v", err)
	}
	if err := verifyLedgerEntriesBalanced([]types.TransactionLedger{{AccountID: "a", Debit: 1.2355}, {AccountID: "b", Credit: 1.2355}}, 3); err == nil {
		t.Fatal("a sub-fils KWD line must be refused")
	}
	if err := verifyLedgerEntriesBalanced([]types.TransactionLedger{{AccountID: "a", Debit: 100.5}, {AccountID: "b", Credit: 100.5}}, 0); err == nil {
		t.Fatal("a fractional-yen line must be refused")
	}
}
