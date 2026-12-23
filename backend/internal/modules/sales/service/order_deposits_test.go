package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestAskedDepositIsAShareOrAnAmountOfTheTotal(t *testing.T) {
	for _, tc := range []struct {
		name            string
		row             map[string]any
		amount, percent float64
	}{
		{"nothing", map[string]any{"total": 99.99}, 0, 0},
		{"a share, rounded", map[string]any{"total": 99.99, "deposit_percent": 30.0}, 30, 30},
		{"an amount", map[string]any{"total": 99.99, "deposit_amount": 25.0}, 25, 0},
		{"never more than the total", map[string]any{"total": 20.0, "deposit_amount": 25.0}, 20, 0},
	} {
		amount, percent := askedDeposit(tc.row, 2)
		if amount != tc.amount || percent != tc.percent {
			t.Errorf("%s: asked %v (%v%%), want %v (%v%%)", tc.name, amount, percent, tc.amount, tc.percent)
		}
	}
}

func TestDepositAskIsOneOrTheOther(t *testing.T) {
	h := salesDocumentHooks{deps: pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository())}, doc: quotationDocument}
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	for _, bad := range []map[string]any{
		{"deposit_percent": 101.0}, {"deposit_percent": -1.0}, {"deposit_amount": -5.0},
		{"deposit_percent": 10.0, "deposit_amount": 5.0},
	} {
		if err := h.normalizeDepositAsk(ctx, "c1", bad); !apperr.IsBadRequest(err) {
			t.Errorf("%v: err = %v, want it refused", bad, err)
		}
	}
	// Choosing one puts away the other that was saved before, and an emptied
	// form field asks for nothing.
	patch := map[string]any{"deposit_percent": "25"}
	if err := h.normalizeDepositAsk(ctx, "c1", patch); err != nil {
		t.Fatal(err)
	}
	if amount, sent := patch["deposit_amount"]; !sent || amount != nil || patch["deposit_percent"] != 25.0 {
		t.Errorf("patch = %v, want 25 percent and the saved amount cleared", patch)
	}
	patch = map[string]any{"deposit_percent": "", "deposit_amount": ""}
	if err := h.normalizeDepositAsk(ctx, "c1", patch); err != nil || patch["deposit_percent"] != nil || patch["deposit_amount"] != nil {
		t.Errorf("emptied: patch %v err %v", patch, err)
	}
}

// A quotation and a pro forma say what is asked ahead; an invoice does not.
func TestPaperSaysTheDepositAsked(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	seedEmailDocuments(h)
	row := func() map[string]any {
		return map[string]any{
			"status": "sent", "quotation_number": "QT-1", "invoice_number": "INV-1", "customer_id": "cust-1", "currency": "EGP",
			"items":    []any{map[string]any{"product_name": "Desk", "quantity": 1.0, "unit_price": 200.0, "subtotal": 200.0}},
			"subtotal": 200.0, "tax": 0.0, "total": 200.0, "deposit_percent": 25.0,
		}
	}
	if got := totalsText(paperFor(t, h, "quotation", row()).Totals); !strings.HasSuffix(got, "Total=EGP 200.00; Deposit asked (25%)=EGP 50.00") {
		t.Errorf("quotation totals = %s", got)
	}
	if got := totalsText(paperFor(t, h, "invoice", row()).Totals); strings.Contains(got, "Deposit") {
		t.Errorf("invoice totals = %s", got)
	}
}
