//go:build integration

package http_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// noRules are the rules of a company that refuse whatever they are about.
type noRules map[string]struct{}

func (r noRules) Live(context.Context) (map[string]struct{}, error) { return r, nil }

func (noRules) Describe(_ context.Context, key string) (rulehooks.Rule, error) {
	return rulehooks.Rule{Key: key, Title: "The owner's rule"}, nil
}

func (noRules) Run(context.Context, string, rulehooks.Question) (map[string]any, error) {
	return map[string]any{"allowed": false, "message": "The owner says no."}, nil
}

// refuse puts these rules in the place of the ones before.
func (r noRules) refuse(keys ...string) {
	clear(r)
	for _, key := range keys {
		r[key] = struct{}{}
	}
}

// told is what the company's workflows were told of a record, and what they
// read there last.
func (f *payFlow) told(id string) (events []string, last map[string]any) {
	f.t.Helper()
	rows, err := f.owner.Query(f.ctx, `SELECT event_type || COALESCE(' to ' || (payload_json->>'new_status'), ''), payload_json
		FROM event_outbox WHERE entity_id = $1 AND payload_json ? 'record_change' ORDER BY created_at`, id)
	require.NoError(f.t, err)
	var event string
	var payload map[string]any
	_, err = pgx.ForEachRow(rows, []any{&event, &payload}, func() error {
		events, last, payload = append(events, event), payload, nil
		return nil
	})
	require.NoError(f.t, err)
	return events, last
}

// A rule of the company is asked before a card gets money back. What the
// provider has done already is booked and told, and no rule refuses it.
func TestOnlinePayment_RulesComeBeforeTheProvider(t *testing.T) {
	rules := noRules{}
	f := newPayFlow(t, func(d *pluginkit.ServiceDeps) {
		judge := rulehooks.New(rulehooks.Config{})
		judge.Use(rules)
		d.Rules, d.Outbox = judge, judge.Outbox(d.Outbox)
	})
	registry, previous := crud.NewServiceRegistry(), crud.DefaultRegistry()
	registry.SetOutbox(f.deps.Outbox)
	financemodule.RegisterCRUDServices(registry.Binder(), f.books)
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	refund := func(status string) (id string) {
		t.Helper()
		return f.text(`SELECT id FROM payments WHERE company_id = $1 AND payment_type = 'customer_refund' AND status = $2`, f.shop.company, status)
	}
	const onPayments, onStatus = "record.payment.create", "record.payment.status"

	rules.refuse(onPayments, onStatus, "record.payment.update", "record.invoice.status", "record.invoice.update")
	invoice := f.paidOnline()
	require.Equal(t, invoiceBooks{status: "paid", paid: 114, payments: 1, journals: 1}, f.booksOf(f.shop, invoice), "a rule kept money out of the books that the customer has paid")
	events, _ := f.told(invoice)
	require.Equal(t, []string{"entity.status_changed to paid"}, events)
	events, last := f.told(f.attempts(f.shop, invoice)[0].payment)
	require.Equal(t, []string{"entity.created to completed"}, events)
	require.Equal(t, []any{"completed", 114.0, "EGP", "receipt", invoice}, []any{last["status"], last["amount"], last["currency"], last["payment_type"], last["reference_id"]})

	rules.refuse()
	f.creditNote(invoice, 40)
	rules.refuse(onPayments)
	code, out := f.refundCard(invoice, 40, "one")
	require.Equal(t, http.StatusUnprocessableEntity, code, out)
	require.Contains(t, fmt.Sprint(out), "The owner says no.")
	require.Zero(t, f.stripe.refundCalls, "the card got its money back before the rule was asked")
	require.InDelta(t, 40, f.creditLeft(), 1e-9, "a refund that a rule refused kept the credit")
	require.Equal(t, "0", f.text(`SELECT count(*)::text FROM payments WHERE company_id = $1 AND payment_type = 'customer_refund'`, f.shop.company))

	rules.refuse(onStatus, "record.payment.update")
	f.stripe.refuseRefunds = true
	code, out = f.refundCard(invoice, 40, "two")
	require.Equal(t, http.StatusUnprocessableEntity, code, out)
	require.Contains(t, fmt.Sprint(out), "balance is too low")
	events, last = f.told(refund("failed"))
	require.Equal(t, []string{"entity.created to pending", "payment.failed to failed"}, events)
	for _, field := range []string{"direction", "payment_number", "reference_number", "payment_method", "amount", "currency"} {
		require.Contains(t, last, field, "a workflow on failed payments reads it")
	}

	f.stripe.refuseRefunds = false
	code, out = f.refundCard(invoice, 40, "three")
	require.Equal(t, http.StatusOK, code, out)
	require.Equal(t, "1 refunds, 1 journals", f.refundsMade())
	events, last = f.told(refund("completed"))
	require.Equal(t, []string{"entity.created to pending", "payment.sent to completed"}, events)
	require.Equal(t, []any{"out", 40.0, out["provider_refund_id"]}, []any{last["direction"], last["amount"], last["reference_number"]})
}
