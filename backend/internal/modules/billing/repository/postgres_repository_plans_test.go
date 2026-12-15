package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// planSyncPool answers every row read with no row (a plan taken off sale is
// not found by the on-sale lookup) and records the statements it runs.
type planSyncPool struct {
	db.Pool
	execs []string
}

type noRow struct{}

func (noRow) Scan(...any) error { return pgx.ErrNoRows }

func (p *planSyncPool) QueryRow(context.Context, string, ...any) pgx.Row { return noRow{} }

func (p *planSyncPool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	p.execs = append(p.execs, strings.Join(strings.Fields(sql), " "))
	return pgconn.NewCommandTag("UPDATE 0"), nil
}

// A subscriber whose plan was taken off sale, back to active after a failed
// renewal, gets the modules the lapse suspended back: the restore does not
// require the plan to still be on sale.
func TestSyncPlanModulesRestoresModulesOfAPlanOffSale(t *testing.T) {
	pool := &planSyncPool{}
	repo := NewRepository(pool)
	if err := repo.syncPlanModules(context.Background(), "t1", "growth", "growth", "active"); err != nil {
		t.Fatal(err)
	}
	var restore string
	for _, sql := range pool.execs {
		if strings.Contains(sql, "UPDATE tenant_modules tm SET enabled = true") {
			restore = sql
		}
	}
	if restore == "" {
		t.Fatalf("no restore statement among %q", pool.execs)
	}
	if strings.Contains(restore, "is_active") {
		t.Fatalf("the restore only matches plans on sale: %s", restore)
	}
}
