package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// schedulerScopePool fakes the UpsertScheduledTrigger Exec call, reporting
// zero rows affected when the caller's company does not match ownerCompanyID
// — simulating the ON CONFLICT ... WHERE guard skipping the update.
type schedulerScopePool struct {
	ownerCompanyID string
	lastQuery      string
}

func (p *schedulerScopePool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.lastQuery = sql
	if len(args) < 3 {
		return pgconn.CommandTag{}, errors.New("expected (workflow_id, tenant_id, company_id, ...) args")
	}
	companyID, _ := args[2].(string)
	if companyID != p.ownerCompanyID {
		return pgconn.NewCommandTag("UPDATE 0"), nil
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (p *schedulerScopePool) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}

func (p *schedulerScopePool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected Query")
}

func (p *schedulerScopePool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("unexpected Begin")
}

func (p *schedulerScopePool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("unexpected BeginTx")
}

// Repair 177: ON CONFLICT (workflow_id) DO UPDATE alone let a caller in
// another company repoint or disable this workflow's cron schedule just by
// knowing its id, since the update never checked tenant_id/company_id.
func TestUpsertScheduledTrigger_CompanyMismatchIsError(t *testing.T) {
	pool := &schedulerScopePool{ownerCompanyID: "company-a"}
	repo := NewRepository(pool)

	now := time.Now()
	if err := repo.UpsertScheduledTrigger(context.Background(), &ScheduledTrigger{
		WorkflowID:         "wf-1",
		TenantID:           "t1",
		CompanyID:          "company-a",
		ScheduleExpression: "* * * * *",
		Active:             true,
		CreatedAt:          now,
		UpdatedAt:          now,
	}); err != nil {
		t.Fatalf("owner upsert: %v", err)
	}
	if !strings.Contains(pool.lastQuery, "tenant_id = EXCLUDED.tenant_id") ||
		!strings.Contains(pool.lastQuery, "company_id = EXCLUDED.company_id") {
		t.Fatalf("expected conflict-update WHERE guard on tenant_id/company_id, got query:\n%s", pool.lastQuery)
	}

	err := repo.UpsertScheduledTrigger(context.Background(), &ScheduledTrigger{
		WorkflowID:         "wf-1",
		TenantID:           "t1",
		CompanyID:          "company-b",
		ScheduleExpression: "*/5 * * * *",
		Active:             false,
		CreatedAt:          now,
		UpdatedAt:          now,
	})
	if err == nil {
		t.Fatal("expected error when a different company tries to retarget the scheduled trigger")
	}
}
