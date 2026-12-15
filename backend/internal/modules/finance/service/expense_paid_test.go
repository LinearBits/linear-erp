package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A shop owner records an expense already paid: it is stored paid, booked Dr
// expense / Cr cash (or bank for a card payment) once, and a retry with the
// same key records nothing more.
func TestRecordPaidExpense(t *testing.T) {
	svc, finance, mock, ctx := pettyCashService(t, &fakeDrawer{})
	finance.accountsByType["bank"] = "bank-1"
	req := types.RecordPaidExpenseRequest{Amount: 40, Description: "Shop rent", Category: "Rent", ExpenseDate: "2026-09-01", IdempotencyKey: "k-1"}
	// A fraction of a minor unit is refused, not rounded into another amount.
	fraction := req
	fraction.Amount, fraction.IdempotencyKey = 40.004, "k-fraction"
	if _, err := svc.RecordPaidExpense(ctx, fraction); !apperr.IsBadRequest(err) || finance.createCalls != 0 {
		t.Fatalf("40.004: got %v (journals %d), want validation error and nothing booked", err, finance.createCalls)
	}

	out, err := svc.RecordPaidExpense(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	exp := out["expense"].(map[string]any)
	stored, _ := crud.NewCRUDPort(mock).Get(ctx, "Expense", crud.Stringify(exp["id"]))
	if stored["status"] != "paid" || stored["amount"] != 40.0 || stored["category"] != "Rent" || stored["approved_by"] != "u1" {
		t.Fatalf("expense = %+v", stored)
	}
	if finance.createCalls != 1 || finance.journal.ReferenceType != "expense" || finance.journal.TotalDebit != 40 {
		t.Fatalf("journal = %+v (calls %d)", finance.journal, finance.createCalls)
	}
	// The reference is the description: the line names it once.
	if lines := string(finance.journal.Entries); !strings.Contains(lines, `"Expense Shop rent"`) || strings.Contains(lines, "Shop rent: Shop rent") {
		t.Fatalf("journal lines = %s, want the expense line noted once as Expense Shop rent", lines)
	}

	again, err := svc.RecordPaidExpense(ctx, req)
	if err != nil || again["already_recorded"] != true || finance.createCalls != 1 {
		t.Fatalf("retry recorded again: %+v %v calls=%d", again, err, finance.createCalls)
	}
	changedAmount := req
	changedAmount.Amount = 41
	changedMethod := req
	changedMethod.PaymentMethod = "card"
	changedAccount := req
	changedAccount.PaymentAccountID = "another-account"
	changedDate := req
	changedDate.ExpenseDate = "2026-09-02"
	for name, changed := range map[string]types.RecordPaidExpenseRequest{
		"amount": changedAmount, "payment method": changedMethod,
		"payment account": changedAccount, "date": changedDate,
	} {
		if _, err := svc.RecordPaidExpense(ctx, changed); apperr.ToCode(err) != apperr.CodeConflict {
			t.Errorf("changed %s with same key: err = %v, want conflict", name, err)
		}
	}
	if finance.createCalls != 1 {
		t.Fatalf("changed retries posted another journal: calls=%d", finance.createCalls)
	}

	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "Pacific/Honolulu"})
	card := types.RecordPaidExpenseRequest{Amount: 15, Description: "Hangers", PaymentMethod: "card", IdempotencyKey: "k-2"}
	cardOut, err := svc.RecordPaidExpense(ctx, card)
	if err != nil {
		t.Fatal(err)
	}
	if finance.createCalls != 2 {
		t.Fatalf("card expense not booked: calls=%d", finance.createCalls)
	}
	cardExpense := cardOut["expense"].(map[string]any)
	paidAt, ok := cardExpense["paid_at"].(time.Time)
	if !ok {
		t.Fatalf("paid_at is not a timestamp: %T", cardExpense["paid_at"])
	}
	wantDate := localAccountingDay(paidAt, time.FixedZone("Honolulu", -10*60*60))
	if got, ok := cardExpense["expense_date"].(time.Time); !ok || !got.Equal(wantDate) {
		t.Fatalf("expense_date = %v, want %v", cardExpense["expense_date"], wantDate)
	}
	if finance.journal.JournalDate == nil || !finance.journal.JournalDate.Equal(wantDate) {
		t.Fatalf("journal date = %v, want %v", finance.journal.JournalDate, wantDate)
	}
}

func TestRecordPaidExpense_Refusals(t *testing.T) {
	svc, _, _, ctx := pettyCashService(t, &fakeDrawer{})
	for name, req := range map[string]types.RecordPaidExpenseRequest{
		"zero amount":    {Description: "x", IdempotencyKey: "k"},
		"no description": {Amount: 5, IdempotencyKey: "k"},
		"no key":         {Amount: 5, Description: "x"},
		"bad method":     {Amount: 5, Description: "x", PaymentMethod: "gift_card", IdempotencyKey: "k"},
		"bad date":       {Amount: 5, Description: "x", ExpenseDate: "01/09/2026", IdempotencyKey: "k"},
	} {
		if _, err := svc.RecordPaidExpense(ctx, req); err == nil {
			t.Errorf("%s: expected a refusal", name)
		}
	}
}

// Recording a paid expense tells workflows: expense.recorded carries the
// amount, category and name.
func TestRecordPaidExpensePublishesRecorded(t *testing.T) {
	svc, _, _, ctx := pettyCashService(t, &fakeDrawer{})
	var got []events.Event
	svc.deps.EventBus.Subscribe(events.ExpenseRecorded, "test.capture", func(_ context.Context, e events.Event) error {
		got = append(got, e)
		return nil
	})
	if _, err := svc.RecordPaidExpense(ctx, types.RecordPaidExpenseRequest{Amount: 120, Description: "Electricity bill", Category: "Utilities", IdempotencyKey: "k-ev"}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("expense.recorded events = %d, want 1", len(got))
	}
	p := got[0].Payload
	if p["amount"] != 120.0 || p["category"] != "Utilities" || p["name"] != "Electricity bill" || p["status"] != "paid" {
		t.Fatalf("payload = %+v", p)
	}
}
