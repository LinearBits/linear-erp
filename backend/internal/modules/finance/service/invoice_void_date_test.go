package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A void is dated the day it happens, as statements and aging date it, but
// never before the journal it reverses: a credit note dated ahead is reversed
// on its own day.
func TestInvoiceVoidDatedOnVoidDayNeverBeforeOriginal(t *testing.T) {
	today := localAccountingDay(time.Now(), time.UTC)
	for name, c := range map[string]struct {
		original time.Time
		want     time.Time
	}{
		"closed-month original": {today.AddDate(0, -3, 0), today},
		"open-period original":  {today.AddDate(0, 0, -5), today},
		"dated ahead":           {today.AddDate(0, 0, 20), today.AddDate(0, 0, 20)},
	} {
		t.Run(name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			mock.Seed("FiscalPeriod", map[string]any{"id": "p-closed", "tenant_id": "t1", "company_id": "c1",
				"name": "closed", "start_date": today.AddDate(0, -4, 0).Format(time.DateOnly),
				"end_date": today.AddDate(0, -2, 0).Format(time.DateOnly), "status": "closed"})
			mock.Seed("Invoice", map[string]any{"id": "cn-v", "tenant_id": "t1", "company_id": "c1", "invoice_number": "CN-V",
				"invoice_type": "credit_note", "customer_id": "cu", "total": 50.0, "amount_paid": 0.0, "status": "sent",
				"invoice_date": c.original})
			mock.Seed("TransactionLedger", map[string]any{"id": "l1", "tenant_id": "t1", "company_id": "c1", "journal_id": "j-cn", "account_id": "rev", "debit": 50.0, "credit": 0.0})
			mock.Seed("TransactionLedger", map[string]any{"id": "l2", "tenant_id": "t1", "company_id": "c1", "journal_id": "j-cn", "account_id": "ar", "debit": 0.0, "credit": 50.0})
			orig := c.original
			finance := &stubFinanceRepo{journalsByKey: map[string]*types.Journal{"invoice:cn-v": {BaseModel: store.BaseModel{ID: "j-cn"}, Status: "posted", JournalDate: &orig}}}
			svc, ctx := newHookTestService(t, mock, finance)
			if _, err := svc.Invoices().Update(ctx, "cn-v", map[string]any{"status": "cancelled"}); err != nil {
				t.Fatalf("cancel credit note: %v", err)
			}
			if finance.createdJournal == nil || finance.createdJournal.DedupeKey != "invoice_void:cn-v" {
				t.Fatalf("no reversal journal: %+v", finance.createdJournal)
			}
			if d := finance.createdJournal.JournalDate; d == nil || !d.Equal(c.want) {
				t.Fatalf("reversal dated %v, want %v", d, c.want.Format(time.DateOnly))
			}
		})
	}
}
