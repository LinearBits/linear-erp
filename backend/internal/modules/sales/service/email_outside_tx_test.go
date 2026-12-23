package service

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type inTxKey struct{}

// markingTxManager marks the context of the work it runs, so a test can tell
// whether something happened inside a transaction.
type markingTxManager struct{}

func (markingTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	return fn(context.WithValue(ctx, inTxKey{}, true), nil)
}

func (markingTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return fn(context.WithValue(ctx, inTxKey{}, true), nil)
}

// txAwareMailer records whether each send ran inside a transaction and fails
// when told to.
type txAwareMailer struct {
	sentInTx   []bool
	fail       error
	duringSend func() error
}

func (m *txAwareMailer) Available() bool { return true }

func (m *txAwareMailer) SendRaw(ctx context.Context, _, _, _ string) error {
	inTx, _ := ctx.Value(inTxKey{}).(bool)
	m.sentInTx = append(m.sentInTx, inTx)
	if m.duringSend != nil {
		return m.duringSend()
	}
	return m.fail
}

func (m *txAwareMailer) SendWithFiles(ctx context.Context, to, subject, html, _ string, _ ...email.Attachment) error {
	return m.SendRaw(ctx, to, subject, html)
}

func TestEmailSalesDocumentKeepsEditedQuoteAsDraft(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	seedEmailDocuments(h)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	h.svc.mailer = &txAwareMailer{duringSend: func() error {
		_, err := h.svc.quotations.Update(ctx, "q1", map[string]any{"notes": "Edited while sending"})
		return err
	}}
	result, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "quotation", ID: "q1"})
	if err != nil || result.DocumentStatus != "draft" {
		t.Fatalf("send old revision: %+v, %v", result, err)
	}
	if rows := listRows(t, h, "Quotation", map[string]any{"id": "q1"}); rows[0]["status"] != "draft" {
		t.Fatalf("edited quote had never been sent: %+v", rows[0])
	}
}

// A receipt or a sales document is mailed after the transaction that holds
// the sale's (or the document's) row lock has ended: a slow mail server must
// not keep a void, a return or a payment waiting on that lock.
func TestEmailsAreSentOutsideTheLockingTransaction(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	seedEmailDocuments(h)
	mailer := &txAwareMailer{}
	h.svc.mailer, h.svc.txMgr = mailer, markingTxManager{}
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")

	if _, err := h.svc.EmailSaleReceipt(ctx, EmailSaleReceiptRequest{SaleID: "s1", To: "buyer@example.com"}); err != nil {
		t.Fatal(err)
	}
	res, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "quotation", ID: "q1"})
	if err != nil || res.DocumentStatus != "sent" {
		t.Fatalf("quotation email: %+v, %v", res, err)
	}
	if len(mailer.sentInTx) != 2 || mailer.sentInTx[0] || mailer.sentInTx[1] {
		t.Fatalf("sends inside a transaction: %v, want two sends outside one", mailer.sentInTx)
	}
	if rows := listRows(t, h, "Quotation", map[string]any{"id": "q1"}); rows[0]["status"] != "sent" {
		t.Fatalf("quotation after the send: %+v", rows[0])
	}
}

// A send that fails leaves nothing behind: no receipt is recorded (the next
// attempt is the original again) and a draft quotation stays a draft.
func TestFailedEmailRecordsNothing(t *testing.T) {
	h, _ := newReceiptHarness(t, cashierReceiptAuth{})
	seedEmailDocuments(h)
	mailer := &txAwareMailer{fail: errors.New("smtp: connection refused")}
	h.svc.mailer = mailer
	cashier := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")

	if _, err := h.svc.EmailSaleReceipt(cashier, EmailSaleReceiptRequest{SaleID: "s1", To: "buyer@example.com"}); err == nil {
		t.Fatal("a failed send was reported as sent")
	}
	if rows := receiptRows(t, h); len(rows) != 0 {
		t.Fatalf("a failed send left %d receipt(s) recorded", len(rows))
	}
	// The cashier may send again: it is still the original, not a copy.
	mailer.fail = nil
	out, err := h.svc.EmailSaleReceipt(cashier, EmailSaleReceiptRequest{SaleID: "s1", To: "buyer@example.com"})
	if err != nil || out.ReceiptType != receiptOriginal {
		t.Fatalf("retry after a failed send: %+v, %v", out, err)
	}

	h.svc.auth = permissiveAuthPort{}
	mailer.fail = errors.New("smtp: timeout")
	manager := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	if _, err := h.svc.EmailSalesDocument(manager, EmailSalesDocumentRequest{Document: "quotation", ID: "q1"}); err == nil {
		t.Fatal("a failed quotation send was reported as sent")
	}
	if rows := listRows(t, h, "Quotation", map[string]any{"id": "q1"}); rows[0]["status"] != "draft" {
		t.Fatalf("quotation after a failed send: %+v, want still a draft", rows[0])
	}
}
