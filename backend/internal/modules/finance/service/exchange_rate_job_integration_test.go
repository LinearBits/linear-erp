//go:build integration

package service

import (
	"context"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type rateOutbox struct {
	events []events.Event
}

func (o *rateOutbox) Enqueue(_ context.Context, ev events.Event) error {
	o.events = append(o.events, ev)
	return nil
}

func TestExchangeRateJobAcrossCompanies(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	a, b, inactive := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, id := range []string{a, b, inactive} {
		exec(`INSERT INTO tenants (id,name,is_active) VALUES ($1::uuid,'FX workspace',$2)`, id, id != inactive)
		for _, code := range []string{"USD", "EGP", "EUR"} {
			exec(`INSERT INTO currencies (id,tenant_id,code,name) VALUES ($1,$2::uuid,$3,$3)`, uuid.NewString(), id, code)
		}
	}
	companies := map[string]string{}
	add := func(tn, base, zone string, active bool) string {
		id := "co-" + uuid.NewString()
		exec(`INSERT INTO companies (id,tenant_id,name,currency,timezone,is_active)
			VALUES ($1,$2::uuid,'FX company',$3,$4,$5)`, id, tn, base, zone, active)
		companies[id] = tn
		return id
	}
	egypt := add(a, "EGP", "Africa/Cairo", true)
	manual := add(a, "EGP", "UTC", true)
	west := add(b, "USD", "America/Chicago", true)
	disabled := add(b, "USD", "UTC", true)
	closed := add(a, "EGP", "UTC", false)
	inactiveCo := add(inactive, "EGP", "UTC", true)
	exec(`INSERT INTO currencies (id,tenant_id,company_id,code,name,is_active)
		VALUES ($1,$2::uuid,$3,'NOK','Krone',true),($4,$2::uuid,$3,'EUR','Euro',false)`, uuid.NewString(), a, egypt, uuid.NewString())
	exec(`INSERT INTO exchange_rates (id,tenant_id,company_id,from_currency,to_currency,rate,effective_date,source)
		VALUES ($1,$2::uuid,$3,'EGP','USD',0.02,'2026-10-02','manual'),
		       ($4,$2::uuid,$3,'EUR','EGP',62,'2026-10-01','manual'),
		       ($5,$2::uuid,$6,'USD','EGP',47,'2026-09-30','manual')`, uuid.NewString(), a, manual, uuid.NewString(), uuid.NewString(), egypt)

	enabled := func(ctx context.Context, tn, plugin string) bool {
		scope := tenant.FromContext(ctx)
		return plugin == "finance" && scope.TenantID == tn && companies[scope.CompanyID] == tn && scope.CompanyID != disabled
	}
	now := time.Date(2026, 10, 2, 0, 15, 0, 0, time.UTC)
	feed := &rateFeedStub{status: http.StatusServiceUnavailable, body: rateFeedFixture}
	outbox := &rateOutbox{}
	registry := crud.NewServiceRegistry()
	registry.SetOutbox(outbox)
	defer crud.SetDefaultRegistryForTest(crud.DefaultRegistry())
	crud.SetDefaultRegistryForTest(registry)
	job := NewExchangeRateJob(pool, postgres.NewTxManager(pool), feed, enabled)
	if err := job.runAt(ctx, now); err == nil {
		t.Fatal("unavailable feed should schedule a retry")
	}
	feed.status = http.StatusOK
	for range 2 {
		if err := job.runAt(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	if feed.calls != 3 {
		t.Fatalf("got %d requests for three runs, want one per run", feed.calls)
	}
	if len(outbox.events) != 4 {
		t.Fatalf("got %d creation events for four new rates", len(outbox.events))
	}
	for _, ev := range outbox.events {
		if ev.Type != events.EntityCreated || ev.EntityID == "" || ev.TenantID != companies[ev.CompanyID] || ev.Payload["source"] != "Frankfurter" {
			t.Errorf("unexpected exchange rate event: %+v", ev)
		}
	}
	check := func(co, from, to, day string, want float64) {
		t.Helper()
		got, date, found, err := job.repo.LatestExchangeRate(ctx, companies[co], co, from, to, now)
		if err != nil || !found || math.Abs(got-want) > 1e-9 || date.Format(time.DateOnly) != day {
			t.Errorf("%s -> %s = %f dated %s, found %t, err %v; want %f dated %s", from, to, got, date, found, err, want, day)
		}
	}
	check(egypt, "USD", "EGP", "2026-10-02", 52)
	check(egypt, "NOK", "EGP", "2026-10-02", 5)
	check(manual, "USD", "EGP", "2026-10-02", 50)
	check(manual, "EUR", "EGP", "2026-10-01", 62)
	check(west, "EGP", "USD", "2026-10-01", 1.0/48)
	for co, want := range map[string]int{egypt: 3, manual: 2, west: 2, disabled: 0, closed: 0, inactiveCo: 0} {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM exchange_rates WHERE tenant_id=$1::uuid AND company_id=$2`, companies[co], co).Scan(&count); err != nil || count != want {
			t.Errorf("company %s got %d rows, want %d: %v", co, count, want, err)
		}
	}
	now = now.AddDate(0, 0, 1)
	feed.body = `[{"date":"2026-10-03","base":"USD","quote":"EGP","rate":54},
		{"date":"2026-10-02","base":"USD","quote":"EGP","rate":52}]`
	if err := job.runAt(ctx, now); err != nil {
		t.Fatal(err)
	}
	check(egypt, "USD", "EGP", "2026-10-03", 54)
	check(manual, "USD", "EGP", "2026-10-03", 54)
	now = now.AddDate(0, 0, -1)
	check(manual, "USD", "EGP", "2026-10-02", 50)
}
