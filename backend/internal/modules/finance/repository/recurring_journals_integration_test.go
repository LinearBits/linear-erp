//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// toldCopies stands in for the finance service: it hears of the copies, or
// refuses them.
type toldCopies struct {
	ids     []string
	refusal error
}

func (c *toldCopies) AnnounceScheduledCopy(_ context.Context, journalID string) error {
	c.ids = append(c.ids, journalID)
	return c.refusal
}

func (c *toldCopies) ScheduledCopiesFailed(_ context.Context, _ types.ScheduledJournal, err error) error {
	return err
}

func TestRecurringJournalJobGeneratesDueDraftCopiesOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)

	tenantID := uuid.NewString()
	companyID := "co-" + uuid.NewString()
	templateID := "tpl-" + uuid.NewString()
	cleanup := func() {
		c := context.Background()
		_ = testutil.DeleteLedger(c, pool, "tenant_id = $1::uuid", tenantID)
		_, _ = pool.Exec(c, `DELETE FROM chart_of_accounts WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(c, `DELETE FROM document_sequences WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(c, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(c, `DELETE FROM tenants WHERE id = $1::uuid`, tenantID)
	}
	t.Cleanup(cleanup)
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Recurring Tenant')`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Recurring Co', 'USD')`, companyID, tenantID); err != nil {
		t.Fatal(err)
	}
	// A journal line names an account of its company (the journals trigger
	// stamps its code and name on the line).
	rent, bank := "acc-"+uuid.NewString(), "acc-"+uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO chart_of_accounts (id, tenant_id, company_id, account_code, account_name, account_type) VALUES
		($1, $3::uuid, $4, '6100', 'Rent', 'expense'), ($2, $3::uuid, $4, '1010', 'Bank', 'asset')`,
		rent, bank, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	entries := `[{"account_id":"` + rent + `","debit":100,"credit":0},{"account_id":"` + bank + `","debit":0,"credit":100}]`
	if _, err := pool.Exec(ctx, `
INSERT INTO journals (id, tenant_id, company_id, journal_number, status, journal_type, description,
	entries, total_debit, total_credit, journal_date, is_recurring, recurring_frequency,
	recurring_next_date, raw_payload)
VALUES ($1, $2::uuid, $3, 'RENT-TPL', 'draft', 'general', 'Monthly rent', $4::jsonb, 100, 100,
	'2026-07-31', true, 'monthly', '2026-07-31',
	'{"currency":"USD","reference_type":"invoice","reference_id":"inv-1","status":"posted"}')`,
		templateID, tenantID, companyID, entries); err != nil {
		t.Fatal(err)
	}

	copies := &toldCopies{refusal: errors.New("a rule of the company says no")}
	job := NewRecurringJournalJob(pool, copies, nil)
	job.now = func() time.Time { return time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC) }
	today := utcDay(job.now())

	due, err := job.listDueTemplates(ctx, today, "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ref := range due {
		if ref.ID == templateID && ref.TenantID == tenantID && ref.CompanyID == companyID {
			found = true
		}
	}
	if !found {
		t.Fatalf("template not listed as due: %+v", due)
	}

	tpl := recurringTemplateRef{ID: templateID, TenantID: tenantID, CompanyID: companyID}
	if n, err := job.generateTemplate(ctx, tpl, today); !errors.Is(err, copies.refusal) || n != 0 {
		t.Fatalf("refused run created %d, err %v; want none", n, err)
	}
	copies.ids, copies.refusal = nil, nil
	n, err := job.generateTemplate(ctx, tpl, today)
	if err != nil || n != 2 || len(copies.ids) != 2 {
		t.Fatalf("first run created %d and told %d, err %v; want 2 (Jul 31, Aug 31)", n, len(copies.ids), err)
	}
	var next time.Time
	var version int64
	if err := pool.QueryRow(ctx, `SELECT recurring_next_date, version FROM journals WHERE id = $1`, templateID).Scan(&next, &version); err != nil {
		t.Fatal(err)
	}
	if next.Format(time.DateOnly) != "2026-09-30" || version != 2 {
		t.Fatalf("template next = %s version = %d; want 2026-09-30, 2", next.Format(time.DateOnly), version)
	}

	// Not due again until Sep 30.
	if n, err := job.generateTemplate(ctx, tpl, today); err != nil || n != 0 {
		t.Fatalf("second run created %d, err %v; want 0", n, err)
	}
	// A schedule moved back (stale edit) never generates a period twice.
	if _, err := pool.Exec(ctx, `UPDATE journals SET recurring_next_date = '2026-07-31' WHERE id = $1`, templateID); err != nil {
		t.Fatal(err)
	}
	if n, err := job.generateTemplate(ctx, tpl, today); err != nil || n != 0 {
		t.Fatalf("rewound run created %d, err %v; want 0", n, err)
	}

	rows, err := pool.Query(ctx, `
SELECT COALESCE(journal_number, ''), status, is_recurring, recurring_period, journal_date, entries, total_debit,
	description, raw_payload, is_auto_generated
FROM journals WHERE recurring_source_id = $1 ORDER BY recurring_period`, templateID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var periods, numbers []string
	for rows.Next() {
		var (
			number, status, desc string
			recurring, auto      bool
			period, date         time.Time
			ents, raw            []byte
			debit                float64
		)
		if err := rows.Scan(&number, &status, &recurring, &period, &date, &ents, &debit, &desc, &raw, &auto); err != nil {
			t.Fatal(err)
		}
		if status != "draft" || recurring || auto || debit != 100 || desc != "Monthly rent" {
			t.Fatalf("copy %s: status=%s recurring=%v auto=%v debit=%v desc=%q", number, status, recurring, auto, debit, desc)
		}
		if !date.Equal(period) {
			t.Fatalf("copy journal_date %s != period %s", date, period)
		}
		var got []map[string]any
		if err := json.Unmarshal(ents, &got); err != nil || len(got) != 2 {
			t.Fatalf("copy entries = %s", ents)
		}
		var payload map[string]any
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatal(err)
		}
		if payload["currency"] != "USD" || payload["reference_type"] != nil || payload["status"] != nil {
			t.Fatalf("copy raw_payload = %s", raw)
		}
		periods = append(periods, period.Format(time.DateOnly))
		numbers = append(numbers, number)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(periods) != 2 || periods[0] != "2026-07-31" || periods[1] != "2026-08-31" {
		t.Fatalf("periods = %v", periods)
	}
	if numbers[0] != "" || numbers[1] != "" {
		t.Fatalf("numbers = %v; drafts are numbered when they are posted", numbers)
	}

	// A cancelled template no longer recurs, even with a period due.
	if _, err := pool.Exec(ctx, `UPDATE journals SET status = 'cancelled', recurring_next_date = '2026-09-25' WHERE id = $1`, templateID); err != nil {
		t.Fatal(err)
	}
	if due, err := job.listDueTemplates(ctx, today, ""); err != nil {
		t.Fatal(err)
	} else {
		for _, ref := range due {
			if ref.ID == templateID {
				t.Fatal("a cancelled template is listed as due")
			}
		}
	}
	if n, err := job.generateTemplate(ctx, tpl, today); err != nil || n != 0 {
		t.Fatalf("cancelled template created %d, err %v; want 0", n, err)
	}
}
