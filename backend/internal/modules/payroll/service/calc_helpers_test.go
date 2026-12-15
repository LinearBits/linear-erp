package service

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// defaultWeekend is HR's default company weekend (Friday and Saturday).
var defaultWeekend = map[time.Weekday]bool{time.Friday: true, time.Saturday: true}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// testCalendar stands in for HR's work calendar: the default weekend and the
// CompanyHoliday rows of the repository.
type testCalendar struct{ repo plugincaps.CRUDPort }

// CompanyPayPeriod: the calendar month, the default pay period.
func (c testCalendar) CompanyPayPeriod(_ context.Context, _, _ string, d time.Time) (time.Time, time.Time, error) {
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
	return first, first.AddDate(0, 1, -1), nil
}

func (c testCalendar) CompanyWorkCalendar(ctx context.Context, tenantID, companyID string, from, to time.Time) (plugincaps.WorkCalendar, error) {
	cal := plugincaps.WorkCalendar{Weekend: defaultWeekend, Holidays: map[time.Time]bool{}}
	if c.repo == nil {
		return cal, nil
	}
	rows, _, err := c.repo.List(ctx, "CompanyHoliday", map[string]any{"company_id": companyID}, 500, 0)
	if err != nil {
		return cal, err
	}
	for _, h := range rows {
		if d, ok := mapDate(h, "holiday_date"); ok && !d.Before(from) && !d.After(to) {
			cal.Holidays[d] = true
		}
	}
	return cal, nil
}

// newCalcTestService is the payroll service over deps, with HR's calendar
// stubbed when the registry has none.
func newCalcTestService(deps pluginkit.ServiceDeps) *Service {
	if deps.Registry == nil {
		deps.Registry = pluginkit.NewServiceRegistry()
	}
	if _, err := deps.Registry.Get(context.Background(), plugincaps.CapHRCalendar); err != nil {
		deps.Registry.Register(plugincaps.CapHRCalendar, plugincaps.HRCalendarPort(testCalendar{repo: deps.CRUD}))
	}
	return New(deps)
}

func newReadTestService(repo *testutil.MockEntityRepository) *Service {
	r := pluginkit.NewServiceRegistry()
	r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	return newCalcTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: r, TxMgr: testTxManager{}}))
}

func seedTestCompanies(repo *testutil.MockEntityRepository) {
	for id, tenantID := range map[string]string{"c1": "t1", "company-test": "tenant-test", "other-co": "other-tenant"} {
		repo.Seed("Company", map[string]any{"id": id, "tenant_id": tenantID, "currency": "EGP"})
	}
}

// leaveFixture is a company with employee e1 (user staff-user).
func leaveFixture(_ any, _ string, _, _ time.Time) *testutil.MockEntityRepository {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "staff-user"})
	return repo
}

// equalityListFilter filters mock rows on plain equality filters.
func equalityListFilter(_ string, filters map[string]any, items []map[string]any) []map[string]any {
	var out []map[string]any
	for _, it := range items {
		ok := true
		for k, v := range filters {
			if _, isMap := v.(map[string]any); isMap || strings.HasPrefix(k, "__") || k == "include_archived" {
				continue
			}
			if crud.Stringify(it[k]) != crud.Stringify(v) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, it)
		}
	}
	return out
}

type testTxManager struct{}

type testTx struct{ pgx.Tx }

func (testTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("SELECT 1"), nil
}
func (testTx) Commit(context.Context) error   { return nil }
func (testTx) Rollback(context.Context) error { return nil }

func (testTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	if tx := db.TxFromContext(ctx); tx != nil {
		return fn(ctx, tx)
	}
	tx := testTx{}
	return fn(db.ContextWithTx(ctx, tx), tx)
}

func (m testTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.WithTx(ctx, fn)
}
