package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type notifSpyPool struct {
	execSQLs  []string
	querySQLs []string
	rows      [][]string
}

func (p *notifSpyPool) Begin(context.Context) (pgx.Tx, error)                  { return nil, nil }
func (p *notifSpyPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) { return nil, nil }
func (p *notifSpyPool) QueryRow(context.Context, string, ...any) pgx.Row       { return nil }
func (p *notifSpyPool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	p.execSQLs = append(p.execSQLs, sql)
	return pgconn.CommandTag{}, nil
}
func (p *notifSpyPool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	p.querySQLs = append(p.querySQLs, sql)
	return &notifStringRows{rows: p.rows}, nil
}

type notifStringRows struct {
	rows [][]string
	idx  int
}

func (r *notifStringRows) Close()                                       {}
func (r *notifStringRows) Err() error                                   { return nil }
func (r *notifStringRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *notifStringRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *notifStringRows) Next() bool {
	if r.idx >= len(r.rows) {
		return false
	}
	r.idx++
	return true
}
func (r *notifStringRows) Scan(dest ...any) error {
	row := r.rows[r.idx-1]
	for i := range dest {
		*(dest[i].(*string)) = row[i]
	}
	return nil
}
func (r *notifStringRows) Values() ([]any, error) { return nil, nil }
func (r *notifStringRows) RawValues() [][]byte    { return nil }
func (r *notifStringRows) Conn() *pgx.Conn        { return nil }
func (r *notifStringRows) TypeMap() *pgtype.Map   { return pgtype.NewMap() }

var _ db.Pool = (*notifSpyPool)(nil)

func TestNotifications_ScopedGINAndBatchedDeduplication(t *testing.T) {
	pool := &notifSpyPool{rows: [][]string{{"u2"}}}
	n := approvalNotifier{deps: pluginkit.ServiceDeps{DB: pool}}
	ev := events.Event{TenantID: "t1", CompanyID: "c1", EntityID: "apr-1", DedupKey: "evt-1"}

	if err := n.closeWaitingNotifications(context.Background(), ev); err != nil {
		t.Fatalf("closeWaitingNotifications: %v", err)
	}
	if len(pool.execSQLs) != 1 {
		t.Fatalf("expected 1 UPDATE query, got %d", len(pool.execSQLs))
	}
	upd := pool.execSQLs[0]
	for _, want := range []string{"tenant_id = $1::uuid", "company_id = $2", "deleted_at IS NULL", "metadata @> jsonb_build_object('approval_id'"} {
		if !strings.Contains(upd, want) {
			t.Fatalf("closeWaitingNotifications SQL missing %q: %s", want, upd)
		}
	}

	got, err := findExistingSourceEventRecipients(context.Background(), pool, "t1", "c1", []string{"u1", "u2", "u3"}, "evt-1")
	if err != nil || !got["u2"] || got["u1"] || len(pool.querySQLs) != 1 {
		t.Fatalf("batch source_event lookup got=%v queries=%d", got, len(pool.querySQLs))
	}
	q := pool.querySQLs[0]
	for _, want := range []string{"tenant_id = $1::uuid", "company_id = $2", "auth_user_id = ANY($3::text[])", "metadata @> jsonb_build_object('source_event'"} {
		if !strings.Contains(q, want) {
			t.Fatalf("source_event batch SQL missing %q: %s", want, q)
		}
	}

	// Payslip notification batch lookup uses a single scoped ANY query instead of per-slip EXISTS.
	slipPool := &notifSpyPool{rows: [][]string{{"u1", "slip-1"}}}
	pn := payslipNotifier{deps: pluginkit.ServiceDeps{DB: slipPool}}
	slips := []plugincaps.PayslipRecipient{
		{UserID: "u1", PayslipID: "slip-1", PeriodStart: time.Now(), PeriodEnd: time.Now()},
		{UserID: "u2", PayslipID: "slip-2", PeriodStart: time.Now(), PeriodEnd: time.Now()},
	}
	notified, err := pn.existingPayslipNotifications(context.Background(), "t1", "c1", slips)
	if err != nil {
		t.Fatalf("existingPayslipNotifications: %v", err)
	}
	if !notified[payslipNotifKey("u1", "slip-1")] || notified[payslipNotifKey("u2", "slip-2")] {
		t.Fatalf("unexpected payslip map: %v", notified)
	}
	if len(slipPool.querySQLs) != 1 {
		t.Fatalf("expected 1 batch payslip query, got %d", len(slipPool.querySQLs))
	}
	pq := slipPool.querySQLs[0]
	for _, want := range []string{"tenant_id = $1::uuid", "company_id = $2", "auth_user_id = ANY($3::text[])", "entity_id = ANY($5::text[])"} {
		if !strings.Contains(pq, want) {
			t.Fatalf("payslip batch SQL missing %q: %s", want, pq)
		}
	}
}
