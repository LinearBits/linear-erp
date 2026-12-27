//go:build integration

package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	assetsservice "github.com/LinearBits/linear-erp/internal/modules/assets/service"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// What a company's rules say holds for the work the server does by itself, too.
func TestFlowsProveFinanceReminders(t *testing.T) {
	mail := newMailbox(t)
	f := booksFlow{newFinanceFlow(t)}
	spared, asked := "spared-"+f.companyID+"@example.test", "asked-"+f.companyID+"@example.test"
	for address, late := range map[string]int{spared: 80, asked: 50} {
		day := time.Now().UTC().AddDate(0, 0, -late)
		f.must("an invoice nobody paid", f.invoice(f.flowCompany, "sent", f.client(map[string]any{"email": address}),
			piece(f.product("Repair", nil), 1, 100), map[string]any{
				"invoice_date": day.Format(time.DateOnly), "due_at": day.AddDate(0, 0, 30).Format(time.DateOnly),
			}), http.StatusCreated)
	}
	f.exec(`UPDATE companies SET timezone = $2 WHERE id = $1`, f.companyID, whereItIsNoon())
	f.exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value, data_type)
		VALUES ($1, $2, $3, 'collections', 'automatic_reminders', 'true'::jsonb, 'string')`, uuid.NewString(), f.tenantID, f.companyID)
	f.platform().refuseWhen("action.sendCollectionNotice", shopSaysNo, map[string]string{"email": fmt.Sprintf("%q", spared), "stage": `"reminder"`})

	f.platform().runJobs("finance")
	f.soon("the reminder no rule keeps back", func() bool { return mail.to(asked) == 1 })
	// The customer who is later with their payment comes first.
	kept := `collection_notices WHERE tenant_id = $1 AND to_email = $2`
	if n := mail.to(spared); n != 0 || f.count(kept, f.tenantID, spared) != 0 {
		t.Fatalf("%d reminders went to a customer whom the rule spares, %d are kept", n, f.count(kept, f.tenantID, spared))
	}
	f.turnOff("action.sendCollectionNotice")
	f.nobodyRuns(jobs.AdvisoryLockKeyCollectionReminders)
	f.platform().runJobs("finance")
	f.soon("the reminder after the rule", func() bool { return mail.to(spared) == 1 })
	if n := mail.to(asked); n != 1 {
		t.Fatalf("the other customer got %d reminders", n)
	}
}

// nobodyRuns waits for the end of a job's run: a second one leaves the work to
// the one that is still at it.
func (f financeFlow) nobodyRuns(lock int64) {
	f.t.Helper()
	f.soon("the end of the run", func() bool {
		return f.count(`pg_locks WHERE locktype = 'advisory' AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
			AND (classid::bigint << 32) | objid::bigint = $1`, lock) == 0
	})
}

// whereItIsNoon is a time zone in which it is between twelve and one now.
func whereItIsNoon() string {
	switch ahead := 12 - time.Now().UTC().Hour(); {
	case ahead > 0:
		return fmt.Sprintf("Etc/GMT-%d", ahead)
	case ahead < 0:
		return fmt.Sprintf("Etc/GMT+%d", -ahead)
	}
	return "Etc/GMT"
}

// The first night of the depreciation run finds more than a year of months due.
const monthsDue = 14

// Neither what a rule holds back nor an asset that went back to its supplier is
// a failure of the night: it would repeat and report both for ever.
func TestFlowsProveFinanceDepreciationAsksTheRules(t *testing.T) {
	f := booksFlow{newFinanceFlow(t)}
	f.platform().runJobs("assets")
	others := f.night()

	lathe, ruled := f.machine("Lathe"), f.machine("Ruled")
	bill := f.must("a bill for a machine", f.purchase(f.flowCompany, "purchase", f.supplier(), 2400, map[string]any{"fixed_asset": true}, map[string]any{
		"invoice_date": monthsAgo(3).Format(time.DateOnly),
	}), http.StatusCreated).data["id"]
	returned := f.depreciates("Returned", f.one("fixed_assets WHERE source_invoice_id = $1", bill), monthsAgo(3))
	f.must("the bill is cancelled", f.edit(f.first, "Invoice", bill, map[string]any{"status": "cancelled"}), http.StatusOK)
	f.platform().refuseWhen("action.postDepreciationEntry", shopSaysNo, map[string]string{"name": `"Ruled"`})

	sister := f
	sister.flowCompany = f.sister("Depreciates by hand")
	theirs := sister.machine("Theirs")
	sister.platform().refuseWhen("action.runDepreciation", shopSaysNo, map[string]string{"period": "null"})

	posted := func(what string, wants map[any]int) {
		f.t.Helper()
		for schedule, months := range wants {
			if n := f.months(schedule); n != months {
				f.t.Errorf("%s: %d months of %v are posted, want %d", what, n, schedule, months)
			}
		}
	}
	if failed := f.night(); failed != others {
		t.Errorf("the night fails with %q, and with %q before there was a rule", failed, others)
	}
	posted("in the night", map[any]int{lathe: monthsDue, ruled: 0, returned: 0, theirs: 0})

	byHand := f.must("the run by hand", f.do(f.first, "runDepreciation", map[string]any{}), http.StatusOK)
	if got := fmt.Sprint(byHand.data["failed"]); strings.Count(got, "error:") != 2 ||
		!strings.Contains(got, fmt.Sprintf("map[error:%s schedule_id:%s]", shopSaysNo, ruled)) || !strings.Contains(got, fmt.Sprint(returned)) {
		t.Errorf("by hand the run reports %s", got)
	}
	f.turnOff("action.postDepreciationEntry")
	f.must("the run without the rule", f.do(f.first, "runDepreciation", map[string]any{}), http.StatusOK)
	posted("without the rule", map[any]int{lathe: monthsDue, ruled: monthsDue, returned: 0})
}

func TestFlowsProveFinanceDepreciationKeepsClosedBooks(t *testing.T) {
	f := booksFlow{newFinanceFlow(t)}
	f.platform().runJobs("assets")
	old := f.machine("Old")
	closed := f.made("FiscalPeriod", map[string]any{
		"name": "Closed", "start_date": monthsAgo(6).Format(time.DateOnly), "end_date": monthsAgo(5).AddDate(0, 0, -1).Format(time.DateOnly),
	})
	f.must("the month is closed", f.do(f.first, "closeFiscalPeriod", map[string]any{"period_id": closed}), http.StatusOK)
	young := f.depreciates("Young", f.inUse("Young", monthsAgo(3)), monthsAgo(3))

	f.night()
	if n := f.count("journals WHERE company_id = $1 AND journal_type = 'depreciation' AND journal_date <= $2", f.companyID, monthsAgo(5).AddDate(0, 0, -1)); n != 0 {
		t.Errorf("the night posted %d journals into closed books", n)
	}
	if months := []int{f.months(old), f.months(young)}; !slices.Equal(months, []int{0, 3}) {
		t.Errorf("months posted: %v, want none of the machine with a closed month and 3 of the other", months)
	}
	byHand := f.must("an accountant's run", f.accountant.do(f.first, "runDepreciation", map[string]any{}), http.StatusOK)
	want := "depreciation journal was not posted: posting date is not covered by an open fiscal period; only a finance administrator can post into it"
	if got := fmt.Sprint(byHand.data["failed"]); got != fmt.Sprintf("[map[error:%s schedule_id:%s]]", want, old) {
		t.Errorf("the accountant reads %s", got)
	}
}

// The server stops in the middle of the run, and two of them start it again at
// the same minute.
func TestFlowsProveFinanceDepreciationPostsOnce(t *testing.T) {
	f := booksFlow{newFinanceFlow(t)}
	const machines = 8
	for i := range machines {
		f.machine(fmt.Sprintf("Machine %d", i))
	}
	entries := func() int { return f.count("depreciation_entries WHERE company_id = $1", f.companyID) }
	one, two := f.depreciation(), f.depreciation()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go func() {
		for entries() == 0 && ctx.Err() == nil {
			time.Sleep(time.Millisecond)
		}
		stop()
	}()
	if err := one.RunDaily(ctx); err == nil || entries() == machines*monthsDue {
		t.Fatalf("the run was not stopped half way: %v, %d months", err, entries())
	}
	var both sync.WaitGroup
	for _, server := range []*assetsservice.DepreciationJob{one, two} {
		both.Go(func() { _ = server.RunDaily(t.Context()) })
	}
	both.Wait()
	if n := entries(); n != machines*monthsDue {
		t.Errorf("%d months are posted, want %d", n, machines*monthsDue)
	}
	if n := f.count("journals WHERE company_id = $1 AND journal_type = 'depreciation'", f.companyID); n != machines*monthsDue {
		t.Errorf("%d journals for %d months", n, machines*monthsDue)
	}
	if n := f.count("fixed_assets WHERE company_id = $1 AND current_value = 2400 - 100 * $2::int", f.companyID, monthsDue); n != machines {
		t.Errorf("%d of %d machines have the right book value", n, machines)
	}
}

// What a rule refuses at the drawer never happened: the audit trail names only
// the cash that moved, and the same request goes through once the rule is gone.
func TestFlowsProveFinanceRefusedCashIsInNoTrail(t *testing.T) {
	f := moneyFlow{booksFlow: booksFlow{newFinanceFlow(t)}}
	f.session = f.drawer()
	refusedFirst := func(what, rule string, when map[string]string, do func() answer) {
		t.Helper()
		f.platform().refuseWhen(rule, shopSaysNo, when)
		f.refused(what, do(), rule, shopSaysNo)
		f.turnOff(rule)
		f.must(what+", without the rule", do(), http.StatusOK)
	}
	refusedFirst("a deposit in cash", "record.payment.create", map[string]string{"amount": `> 100`}, f.calls("takeOrderDeposit", map[string]any{
		"sales_order_id": f.order(4000), "amount": 200, "payment_method": "cash", "session_id": f.session,
		"register_id": f.text(`SELECT register_id::text FROM cashier_sessions WHERE id = $1`, f.session), "idempotency_key": uuid.NewString(),
	}))
	refusedFirst("an expense from the drawer", "record.expense.create", map[string]string{"amount": `> 100`}, f.calls("recordPettyCashExpense", map[string]any{
		"session_id": f.session, "amount": 120, "category": "supplies", "description": "Bought", "idempotency_key": uuid.NewString(),
	}))
	expense := f.one("expenses WHERE company_id = $1", f.companyID)
	refusedFirst("cancelling it", "record.expense.status", becoming("cancelled"), f.calls("cancelExpense", map[string]any{"expense_id": expense, "reason": "Entered twice"}))

	trail := "audit_logs WHERE company_id = $1 AND entity_type = 'CashMovement'"
	f.soon("the audit trail", func() bool { return f.count(trail, f.companyID) >= 3 })
	if n, moved := f.count(trail, f.companyID), f.count("cash_movements WHERE company_id = $1", f.companyID); n != 3 || moved != 3 {
		t.Errorf("the audit trail names %d movements of cash, and %d took place, want 3", n, moved)
	}
	if why := f.text(`SELECT COALESCE(raw_payload->>'cancel_reason', '') FROM expenses WHERE id = $1`, expense); why != "Entered twice" {
		t.Errorf("the expense was cancelled because of %q", why)
	}
}

func monthsAgo(n int) time.Time {
	today := time.Now().UTC()
	return time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -n, 0)
}

// machine is one that has never been depreciated, at 100 a month.
func (f booksFlow) machine(name string) (schedule any) {
	f.t.Helper()
	return f.depreciates(name, f.inUse(name, monthsAgo(monthsDue)), monthsAgo(monthsDue))
}

func (f booksFlow) inUse(name string, since time.Time) any {
	f.t.Helper()
	asset := f.draftAsset(name, 2400, since)
	f.must("put it in use", f.do(f.first, "acquireAsset", map[string]any{"id": asset, "payment_method": "bank"}), http.StatusOK)
	return asset
}

func (f booksFlow) depreciates(name string, asset any, since time.Time) (schedule any) {
	f.t.Helper()
	schedule = f.made("DepreciationSchedule", map[string]any{
		"name": name, "asset_id": asset, "method": "straight_line", "useful_life_months": 24, "salvage_value": 0, "start_date": since.Format(time.DateOnly),
	})
	f.must("its depreciation starts", f.do(f.first, "activateDepreciationSchedule", map[string]any{"id": schedule}), http.StatusOK)
	return schedule
}

func (f booksFlow) months(schedule any) int {
	return f.count("depreciation_entries WHERE schedule_id = $1", schedule)
}

// night runs the nightly depreciation of every company and returns what the
// server notes as its failure.
func (f booksFlow) night() (failure string) {
	f.t.Helper()
	f.soon("the timer of the depreciation", func() bool { return jobs.CanRunNow("depreciation-run") })
	f.nobodyRuns(jobs.AdvisoryLockKeyDepreciation)
	began := time.Now()
	jobs.RunNow("depreciation-run")
	run := "job_runs WHERE job_key = 'depreciation-run' AND finished_at IS NOT NULL AND started_at > $1"
	f.soon("the nightly depreciation", func() bool { return f.count(run, began) > 0 })
	return f.text("SELECT COALESCE(error, '') FROM "+run+" ORDER BY started_at DESC LIMIT 1", began)
}

// depreciation is the nightly run of a server of its own, without the lock that
// keeps a second server out.
func (f booksFlow) depreciation() *assetsservice.DepreciationJob {
	f.t.Helper()
	for name, value := range map[string]string{
		"APP_ENV": "development", "DATABASE_URL": testutil.RequireIntegrationDB(f.t),
		"JWT_SECRET": strings.Repeat("jobs", 12), "APP_ENCRYPTION_KEY": strings.Repeat("0123456789abcdef", 4),
	} {
		f.t.Setenv(name, value)
	}
	server, err := newTestServer(f.pool, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { server.cleanup(context.WithoutCancel(f.t.Context())) })
	return assetsservice.NewDepreciationJob(f.pool, assetsservice.New(server.core.services.Deps), nil)
}
