//go:build integration

package http_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/modules/returns"
	salesmodule "github.com/LinearBits/linear-erp/internal/modules/sales"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// refundQueue is a paid restaurant whose till takes prepaid orders back, which
// queues what the guest paid to go back to the card.
type refundQueue struct {
	*paidRestaurant
	sales interface {
		ProcessReturn(context.Context, salesservice.ProcessReturnRequest) (*salesservice.ProcessReturnResponse, error)
		ListPendingRefunds(context.Context, salesservice.ListPendingRefundsRequest) (*salesservice.ListPendingRefundsResponse, error)
		MarkPendingRefundManual(context.Context, salesservice.PendingRefundActionRequest) (map[string]any, error)
	}
}

// queued is one order that was paid online, sold and brought back.
type queued struct {
	order                placed
	intent, job, payment string
}

func newRefundQueue(t *testing.T) *refundQueue {
	t.Helper()
	q := &refundQueue{paidRestaurant: newPaidRestaurant(t, "online")}
	q.flags["pos_returns"] = true
	// The workspace is shared, and refunds other tests left open fill its list.
	q.exec(`UPDATE payments SET status = 'completed', paid_at = now(), refund_status = 'manual'
		WHERE tenant_id = $1 AND payment_method = 'prepaid_order' AND status = 'pending'`, q.tenantID)
	deps := q.till.services.deps
	deps.Registry.Register(plugincaps.CapSalesLookup, salesmodule.NewSalesLookupPort(q.till.services.crud, q.till.db))
	deps.Registry.Register(plugincaps.CapSalesPolicy, salesmodule.NewPolicyPort())
	deps.Registry.Register(plugincaps.CapPOSSessionOps, &returnCashOps{})
	deps.Registry.Register(plugincaps.CapReturnsProcess, returns.NewReturnsProcessPort(deps))
	q.sales = q.till.services.sales.(interface {
		ProcessReturn(context.Context, salesservice.ProcessReturnRequest) (*salesservice.ProcessReturnResponse, error)
		ListPendingRefunds(context.Context, salesservice.ListPendingRefundsRequest) (*salesservice.ListPendingRefundsResponse, error)
		MarkPendingRefundManual(context.Context, salesservice.PendingRefundActionRequest) (map[string]any, error)
	})
	return q
}

// bringBack pays, sells and returns an order of 80.
func (q *refundQueue) bringBack() queued {
	q.t.Helper()
	out := queued{order: q.place(q.meal("", false))}
	out.intent, _ = q.paid(out.order)
	q.accept(out.order)
	sale, err := q.sell(q.prepaidSale(out.order))
	if err != nil {
		q.t.Fatalf("sell the order: %v", err)
	}
	back, err := q.sales.ProcessReturn(q.till.scoped, salesservice.ProcessReturnRequest{
		SaleID: sale, RegisterID: q.till.register, SessionID: q.till.session, IdempotencyKey: uuid.NewString(),
		Items: []salesservice.ProcessReturnItem{{ProductID: q.soup, Quantity: 2}},
	})
	if err != nil {
		q.t.Fatalf("take the order back: %v", err)
	}
	out.job = q.text(`SELECT id FROM online_payment_refund_jobs WHERE tenant_id = $1 AND return_id = $2`, q.tenantID, back.ReturnID)
	out.payment = q.text(`SELECT id FROM payments WHERE tenant_id = $1 AND reference_id = $2 AND payment_type = 'return_refund'`, q.tenantID, sale)
	return out
}

func (q *refundQueue) job(b queued) string {
	q.t.Helper()
	return q.text(`SELECT status FROM online_payment_refund_jobs WHERE id = $1`, b.job)
}

func (q *refundQueue) givenBack(b queued) int64 {
	q.stripe.mu.Lock()
	defer q.stripe.mu.Unlock()
	return q.stripe.refunds[b.intent]
}

func (q *refundQueue) stripeIs(change func(*stripeSim)) {
	q.stripe.mu.Lock()
	defer q.stripe.mu.Unlock()
	change(q.stripe)
}

func (q *refundQueue) byHand(b queued) error {
	_, err := q.sales.MarkPendingRefundManual(q.till.scoped, salesservice.PendingRefundActionRequest{PaymentID: b.payment, Reference: "BANK-1"})
	return err
}

func (q *refundQueue) wantRefused(when string, b queued, says string) {
	q.t.Helper()
	if err := q.byHand(b); !apperr.IsClientStatus(err) || !strings.Contains(err.Error(), says) {
		q.t.Fatalf("%s: marking it given back by hand answered %v, want a refusal saying %q", when, err, says)
	}
	if got := q.text(`SELECT status FROM payments WHERE id = $1`, b.payment); got != "pending" {
		q.t.Fatalf("%s: the refund is %s", when, got)
	}
}

// A refund that staff gave back by hand must not go to the card as well.
func TestOnlineRefundJobGivenBackByHandNeverRuns(t *testing.T) {
	q := newRefundQueue(t)
	b := q.bringBack()
	q.stripeIs(func(s *stripeSim) { s.refuseRefunds = true })
	q.sweep()
	if got := q.job(b); got != "failed" {
		t.Fatalf("a refused job is %s", got)
	}
	if err := q.byHand(b); err != nil {
		t.Fatalf("mark a refused refund given back: %v", err)
	}
	q.stripeIs(func(s *stripeSim) { s.refuseRefunds = false })
	q.later(b)
	q.sweep()
	_, err := q.deps.OnlinePay.RetryRefundJob(q.till.scoped, b.job)
	if got := q.givenBack(b); got != 0 {
		t.Fatalf("the guest got %d on the card on top of the money given by hand", got)
	}
	if !apperr.IsClientStatus(err) || q.job(b) != "cancelled" {
		t.Fatalf("retrying it answered %v, the job is %s", err, q.job(b))
	}
}

// byHandBefore marks a refund as given back by hand the way servers did that
// left its card refund in the queue.
func (q *refundQueue) byHandBefore(b queued) {
	q.t.Helper()
	q.exec(`UPDATE payments SET status = 'completed', paid_at = now(), refund_status = 'manual' WHERE id = $1`, b.payment)
}

// A server of the last version may still mark a refund as given back while this
// one runs. The card refund asks for nothing then, by itself or by Retry.
func TestOnlineRefundJobGivenBackByHandElsewhereNeverRuns(t *testing.T) {
	q := newRefundQueue(t)
	swept, retried := q.bringBack(), q.bringBack()
	q.byHandBefore(swept)
	q.byHandBefore(retried)
	_, err := q.deps.OnlinePay.RetryRefundJob(q.till.scoped, retried.job)
	q.sweep()
	for name, b := range map[string]queued{"swept": swept, "retried": retried} {
		if got := q.givenBack(b); got != 0 || q.job(b) != "cancelled" {
			t.Fatalf("%s: the guest got %d on the card on top of the money given by hand, the job is %s", name, got, q.job(b))
		}
	}
	if !apperr.IsClientStatus(err) {
		t.Fatalf("retrying it answered %v", err)
	}
}

// The migration to claimed jobs ends the card refunds that were given back by
// hand, and takes those up again whose money went back unrecorded. Its role
// owns the tables, and row security holds for it.
func TestOnlineRefundJobsMigrationEndsThoseGivenBackByHand(t *testing.T) {
	q := newRefundQueue(t)
	jobs := map[string]queued{}
	want := map[string]string{
		"waiting, by hand":        "cancelled due false",
		"failed, by hand":         "cancelled due false",
		"card and hand":           "done due false",
		"sent, by hand":           "done due true",
		"sent, not in the books":  "failed due true",
		"sent, in the books":      "done due true",
		"waiting, nobody paid it": "pending due true",
	}
	for name := range want {
		b := q.bringBack()
		jobs[name] = b
		if strings.HasSuffix(name, "hand") {
			q.byHandBefore(b)
		}
		switch name {
		case "failed, by hand":
			q.exec(`UPDATE online_payment_refund_jobs SET status = 'failed', attempts = 40 WHERE id = $1`, b.job)
		case "card and hand":
			q.exec(`UPDATE online_payment_refund_jobs SET status = 'failed', provider_refund_id = 're_1' WHERE id = $1`, b.job)
		case "sent, by hand", "sent, not in the books", "sent, in the books":
			q.exec(`UPDATE online_payment_refund_jobs SET status = 'done', provider_refund_id = 're_1' WHERE id = $1`, b.job)
		}
		if name == "sent, in the books" {
			q.exec(`UPDATE payments SET status = 'completed', paid_at = now(), refund_status = NULL WHERE id = $1`, b.payment)
		}
	}
	files, err := filepath.Glob("../../../../../linear-bits/backend/db/migrations/erp/*_erp_pos_refund_job_claims.sql")
	if err != nil || len(files) != 1 {
		t.Fatalf("the migration: %v, %v", files, err)
	}
	migration, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	tx, err := q.till.db.Begin(q.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	for _, statement := range []string{
		`CREATE ROLE refund_jobs_migrator NOBYPASSRLS`,
		`GRANT USAGE, CREATE ON SCHEMA erp TO refund_jobs_migrator`,
		`ALTER TABLE online_payment_refund_jobs OWNER TO refund_jobs_migrator`,
		`ALTER TABLE payments OWNER TO refund_jobs_migrator`,
		`SET LOCAL app.tenant_id = ''`,
		`SET LOCAL ROLE refund_jobs_migrator`,
		string(migration),
		`RESET ROLE`,
	} {
		if _, err := tx.Exec(q.ctx, statement); err != nil {
			t.Fatalf("%.80s: %v", statement, err)
		}
	}
	for name, b := range jobs {
		var got string
		if err := tx.QueryRow(q.ctx, `SELECT status || ' due ' || (due_at IS NOT NULL) FROM online_payment_refund_jobs WHERE id = $1`, b.job).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want[name] {
			t.Errorf("%s: %s, want %s", name, got, want[name])
		}
	}
	var forced bool
	if err := tx.QueryRow(q.ctx, `SELECT bool_and(relforcerowsecurity) FROM pg_class
		WHERE oid IN ('payments'::regclass, 'online_payment_refund_jobs'::regclass)`).Scan(&forced); err != nil || !forced {
		t.Fatalf("row security is held for the owner again: %v, %v", forced, err)
	}
}

// later makes the job due, as time would.
func (q *refundQueue) later(b queued) {
	q.t.Helper()
	q.exec(`UPDATE online_payment_refund_jobs SET due_at = now() - interval '1 second' WHERE id = $1`, b.job)
}

// Two servers, or a server and a person who presses Retry, never ask the
// provider at the same time.
func TestOnlineRefundJobIsRunByOneAtATime(t *testing.T) {
	q := newRefundQueue(t)
	b := q.bringBack()
	asked, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	q.stripeIs(func(s *stripeSim) {
		s.onRefund = func() {
			first := false
			once.Do(func() { first = true })
			if first {
				close(asked)
				<-release
			}
		}
	})
	first := make(chan error, 1)
	go func() {
		_, err := q.deps.OnlinePay.RetryRefundJob(q.till.scoped, b.job)
		first <- err
	}()
	select {
	case <-asked:
	case <-time.After(20 * time.Second):
		t.Fatal("the provider was never asked")
	}
	q.sweep()
	_, second := q.deps.OnlinePay.RetryRefundJob(q.till.scoped, b.job)
	markErr := q.byHand(b)
	close(release)
	if err := <-first; err != nil {
		t.Fatalf("the first run: %v", err)
	}
	if q.stripe.refundCalls != 1 {
		t.Fatalf("Stripe was asked %d times for one refund", q.stripe.refundCalls)
	}
	if !apperr.IsClientStatus(second) {
		t.Fatalf("a retry beside a running job answered %v", second)
	}
	if !apperr.IsClientStatus(markErr) {
		t.Fatalf("marking a running refund given back answered %v", markErr)
	}
	if got := q.job(b); got != "done" || q.givenBack(b) != 8000 || q.money(b.order) != "paid 80 sale 0 due 0 back 80" {
		t.Fatalf("after the run: job %s, Stripe gave %d, order %s", got, q.givenBack(b), q.money(b.order))
	}
}

// What the provider has given back is booked and told, and no rule of the
// company refuses it.
func TestOnlineRefundThatWentOutIsAFact(t *testing.T) {
	q := newRefundQueue(t)
	rules, judge := noRules{}, rulehooks.New(rulehooks.Config{})
	judge.Use(rules)
	records := crud.DefaultRegistry()
	before := records.Outbox()
	records.SetOutbox(judge.Outbox(outbox.NewPostgresOutbox(q.till.db)))
	t.Cleanup(func() { records.SetOutbox(before) })

	b := q.bringBack()
	rules.refuse("record.payment.status")
	q.later(b)
	q.sweep()
	if got := q.job(b); got != "done" || q.givenBack(b) != 8000 || q.money(b.order) != "paid 80 sale 0 due 0 back 80" {
		t.Fatalf("the job is %s, Stripe gave %d, order %s", got, q.givenBack(b), q.money(b.order))
	}
	if told := q.text(`SELECT string_agg(event_type || ' to ' || (payload_json->>'new_status'), ', ' ORDER BY created_at)
		FROM event_outbox WHERE entity_id = $1 AND payload_json ? 'record_change'`, b.payment); told != "entity.created to pending, entity.status_changed to completed" {
		t.Fatalf("the workflows were told %q of the refund", told)
	}
}

// Money that may already be on its way is not given a second time by hand.
func TestOnlineRefundJobThatMayHaveGoneOutRefusesTheManualMark(t *testing.T) {
	q := newRefundQueue(t)
	b := q.bringBack()
	q.wantRefused("before it was sent", b, "being sent")

	// Stripe takes the refund and the answer is lost.
	q.stripeIs(func(s *stripeSim) { s.loseRefunds = true })
	q.later(b)
	q.sweep()
	if q.givenBack(b) != 8000 || q.job(b) != "failed" {
		t.Fatalf("a lost answer: Stripe gave %d, the job is %s", q.givenBack(b), q.job(b))
	}
	q.wantRefused("with the answer lost", b, "may already")
	list, err := q.sales.ListPendingRefunds(q.till.scoped, salesservice.ListPendingRefundsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(list.Items, func(r salesservice.PendingRefund) bool { return r.PaymentID == b.payment }); i < 0 ||
		list.Items[i].CardRefund != onlinepay.CardRefundUnsure || list.Items[i].CardProblem == "" {
		t.Fatalf("the list of open refunds says %+v", list.Items)
	}

	// A later answer that is not about this refund does not settle it.
	q.stripeIs(func(s *stripeSim) { s.loseRefunds, s.keys[q.key] = false, false })
	if _, err := q.deps.OnlinePay.RetryRefundJob(q.till.scoped, b.job); err == nil {
		t.Fatal("a refund with a key Stripe does not know worked")
	}
	q.wantRefused("with the key refused after that", b, "may already")
	q.stripeIs(func(s *stripeSim) { s.keys[q.key] = true })

	if _, err := q.deps.OnlinePay.RetryRefundJob(q.till.scoped, b.job); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if q.job(b) != "done" || q.givenBack(b) != 8000 || q.text(`SELECT status FROM payments WHERE id = $1`, b.payment) != "completed" {
		t.Fatalf("after the retry: job %s, Stripe gave %d", q.job(b), q.givenBack(b))
	}

	// Nor does Stripe failing by itself say that nothing went back.
	broken := q.bringBack()
	q.stripeIs(func(s *stripeSim) { s.brokenRefunds = true })
	q.sweep()
	q.wantRefused("with Stripe out of order", broken, "may already")
}

// Refunds that cannot be made, whoever's they are, leave room for one that can,
// and are left to a person after a while.
func TestOnlineRefundJobsThatKeepFailingDoNotHoldUpOthers(t *testing.T) {
	q := newRefundQueue(t)
	q.exec(`INSERT INTO online_payment_refund_jobs (tenant_id, company_id, purpose, reference_id, amount, currency, refund_key, created_at)
		SELECT $1, $2, $3, 'gone-' || n, 5, 'USD', 'gone-' || n, now() - interval '2 days'
		FROM generate_series(1, 220) n`, q.tenantID, q.companyID, onlinepay.PurposeOrder)
	b := q.bringBack()
	for range 5 {
		q.sweep()
		q.exec(`UPDATE online_payment_refund_jobs SET updated_at = updated_at - interval '3 minutes', due_at = due_at - interval '3 minutes' WHERE tenant_id = $1`, q.tenantID)
	}
	if got := q.job(b); got != "done" {
		t.Fatalf("after a quarter of an hour the refund that can be made is %s behind the ones that cannot", got)
	}

	q.exec(`DELETE FROM online_payment_refund_jobs WHERE tenant_id = $1 AND reference_id <> 'gone-1' AND id <> $2`, q.tenantID, b.job)
	for range 14 {
		q.exec(`UPDATE online_payment_refund_jobs SET due_at = now() WHERE tenant_id = $1 AND due_at IS NOT NULL AND status = 'failed'`, q.tenantID)
		q.sweep()
	}
	jobs, err := q.deps.OnlinePay.ListRefundJobs(q.till.scoped, "failed")
	if err != nil || len(jobs) != 1 || jobs[0].Attempts != 10 || jobs[0].NextTryAt != nil || jobs[0].Problem == "" {
		t.Fatalf("a refund that never works: %+v, %v", jobs, err)
	}
	if _, err := q.deps.OnlinePay.RetryRefundJob(q.till.scoped, jobs[0].ID); err == nil || strings.Contains(err.Error(), "right now") {
		t.Fatalf("a person's own try of it answered %v", err)
	}
}

// A run whose server died does not keep the job for good.
func TestOnlineRefundJobOfADeadServerIsTakenUpAgain(t *testing.T) {
	q := newRefundQueue(t)
	b := q.bringBack()
	q.exec(`UPDATE online_payment_refund_jobs SET status = 'running', attempts = 1, due_at = now() + interval '5 minutes' WHERE id = $1`, b.job)
	q.sweep()
	if got := q.job(b); got != "running" || q.givenBack(b) != 0 {
		t.Fatalf("a job somebody holds is %s, Stripe gave %d", got, q.givenBack(b))
	}
	q.later(b)
	q.sweep()
	if got := q.job(b); got != "done" || q.givenBack(b) != 8000 {
		t.Fatalf("a job whose claim ran out is %s, Stripe gave %d", got, q.givenBack(b))
	}
}

// A refund is over for good only when no try of it can have moved money. One
// that is let go can be marked given back by hand.
func TestOnlineRefundIsFinalOnlyWhenNoTryMovedMoney(t *testing.T) {
	q := newRefundQueue(t)
	b := q.bringBack()
	order := onlinepay.RefundOrder{
		Purpose: onlinepay.PurposeOrder, ReferenceID: b.order.id,
		Key: q.text(`SELECT refund_key FROM online_payment_refund_jobs WHERE id = $1`, b.job), Amount: decimal.NewFromInt(80),
	}
	want := func(when string, final bool) {
		t.Helper()
		_, err := q.deps.OnlinePay.Refund(q.till.scoped, order)
		var problem *onlinepay.RefundProblem
		if !errors.As(err, &problem) || problem.Final != final {
			t.Fatalf("%s: %+v (%v), want final %v", when, problem, err, final)
		}
	}
	q.stripeIs(func(s *stripeSim) { s.refuseRefunds = true })
	want("refused", true)
	q.stripeIs(func(s *stripeSim) { s.refuseRefunds, s.brokenRefunds = false, true })
	want("Stripe out of order", false)
	q.stripeIs(func(s *stripeSim) { s.brokenRefunds, s.loseRefunds = false, true })
	want("the answer lost", false)
	q.stripeIs(func(s *stripeSim) { s.loseRefunds, s.keys[q.key] = false, false })
	want("then the key refused", false)
	q.stripeIs(func(s *stripeSim) { s.keys[q.key], s.refundKeys = true, map[string]string{} })
	want("then already refunded", false)
	q.exec(`UPDATE online_payment_attempts SET provider = 'revolut' WHERE tenant_id = $1 AND provider_payment_id = $2`, q.tenantID, b.intent)
	want("then the account changed", false)

	q.exec(`UPDATE online_payment_refund_jobs SET status = 'failed' WHERE id = $1`, b.job)
	q.wantRefused("while it may have gone out", b, "may already")
	if err := q.deps.OnlinePay.AbandonRefund(q.till.scoped, order.Key); err != nil {
		t.Fatal(err)
	}
	if err := q.byHand(b); err != nil || q.job(b) != "cancelled" {
		t.Fatalf("a refund that was let go: %v, the job is %s", err, q.job(b))
	}
}
