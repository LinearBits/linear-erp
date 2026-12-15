package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// companyZonePool is an empty database that knows one company's timezone and
// currency.
type companyZonePool struct {
	emptyPool
	zone     string
	currency string
	err      error
	lookups  int
}

func (p *companyZonePool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if !strings.Contains(sql, "FROM companies") {
		return p.emptyPool.QueryRow(ctx, sql, args...)
	}
	p.lookups++
	return mockRow{scanFunc: func(dest ...any) error {
		if p.err != nil {
			return p.err
		}
		*(dest[0].(*string)) = p.zone
		if len(dest) > 1 {
			*(dest[1].(*string)) = p.currency
		}
		return nil
	}}
}

// The date nodes default to the company timezone, which they can only do when
// the run environment carries it.
func TestEnvForContextCarriesTheCompanyTimezone(t *testing.T) {
	company := tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"}
	tests := []struct {
		name        string
		scope       tenant.Scope
		pool        *companyZonePool
		want        string
		wantLookups int
	}{
		{"company timezone", company, &companyZonePool{zone: "Africa/Cairo"}, "Africa/Cairo", 1},
		{"company without a timezone", company, &companyZonePool{}, "", 1},
		{"a failed lookup leaves the default", company, &companyZonePool{zone: "Africa/Cairo", err: errors.New("connection reset")}, "", 1},
		{"no company in scope", tenant.Scope{TenantID: "tenant-1"}, &companyZonePool{zone: "Africa/Cairo"}, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newUnitService()
			svc.repo = NewRepository(tt.pool)
			svc.exec = NewExecutor(nil, nodes.Env{})

			env := svc.EnvForContext(tenant.WithScope(context.Background(), tt.scope))
			if env.Timezone != tt.want {
				t.Fatalf("Timezone = %q, want %q", env.Timezone, tt.want)
			}
			if tt.pool.lookups != tt.wantLookups {
				t.Fatalf("company lookups = %d, want %d", tt.pool.lookups, tt.wantLookups)
			}
		})
	}
}

// The report node writes money with the decimals of the company's currency,
// which reaches it through the run environment, in the same company read.
func TestEnvForContextCarriesTheCompanyCurrency(t *testing.T) {
	pool := &companyZonePool{zone: "Asia/Kuwait", currency: "KWD"}
	svc := newUnitService()
	svc.repo = NewRepository(pool)
	svc.exec = NewExecutor(nil, nodes.Env{})

	env := svc.EnvForContext(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"}))
	if env.Currency != "KWD" || env.Timezone != "Asia/Kuwait" || pool.lookups != 1 {
		t.Fatalf("currency=%q timezone=%q lookups=%d, want KWD and Asia/Kuwait from one read", env.Currency, env.Timezone, pool.lookups)
	}
}
