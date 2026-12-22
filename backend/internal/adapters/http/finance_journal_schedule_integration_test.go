//go:build integration

package http_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The accounts of the accrual every test uses.
const (
	accrualExpense   = "6900"
	accrualLiability = "2000"
)

func (b *financeBooks) journal(date string, value float64, extra map[string]any) string {
	b.t.Helper()
	row := map[string]any{
		"journal_date": date, "description": "Rent accrual", "journal_type": "adjustment", "created_by_id": "it-author",
		"entries": []any{
			map[string]any{"account_id": b.account(accrualExpense), "debit": value, "credit": 0},
			map[string]any{"account_id": b.account(accrualLiability), "debit": 0, "credit": value},
		},
	}
	for k, v := range extra {
		row[k] = v
	}
	created, err := b.fin.Journals().Create(b.ctx, row)
	b.must("create journal", err)
	return crud.Stringify(created["id"])
}

func (b *financeBooks) postedJournal(date string, value float64, extra map[string]any) string {
	b.t.Helper()
	id := b.journal(date, value, extra)
	b.mustCall("postJournal", map[string]any{"journal_id": id})
	return id
}

// runSchedules runs the daily job as of midday UTC on a day, for this tenant only.
func (b *financeBooks) runSchedules(day string) {
	b.t.Helper()
	b.runSchedulesAt(day + "T12:00:00Z")
}

func (b *financeBooks) runSchedulesAt(at string) {
	b.t.Helper()
	now, err := time.Parse(time.RFC3339, at)
	b.must("job time", err)
	job := financeservice.NewJournalScheduleJob(b.db, b.fin, func(_ context.Context, tenantID, _ string) bool { return tenantID == b.tenantID })
	b.must("journal schedule job "+at, job.RunAt(b.ctx, now))
}

// copies are a repeating journal's copies as "date status amount", oldest first.
func (b *financeBooks) copies(id string) string {
	b.t.Helper()
	rows, err := b.db.Query(b.ctx, `SELECT id, journal_date, status, total_debit::float8 FROM journals
		WHERE tenant_id = $1 AND recurring_source_id = $2 AND deleted_at IS NULL ORDER BY journal_date`, b.tenantID, id)
	b.must("list copies", err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var copyID, status string
		var day time.Time
		var value float64
		b.must("scan copy", rows.Scan(&copyID, &day, &status, &value))
		out = append(out, fmt.Sprintf("%s %s %g", day.Format("01-02"), status, value))
	}
	return strings.Join(out, ", ")
}

func (b *financeBooks) wantCopies(step, id, want string) {
	b.t.Helper()
	if got := b.copies(id); got != want {
		b.t.Fatalf("%s: copies = %q, want %q", step, got, want)
	}
}

func (b *financeBooks) onlyCopy(id string) string {
	b.t.Helper()
	var copyID string
	b.must("find the copy", b.db.QueryRow(b.ctx, `SELECT id FROM journals WHERE tenant_id = $1 AND recurring_source_id = $2 AND deleted_at IS NULL`, b.tenantID, id).Scan(&copyID))
	return copyID
}

func (b *financeBooks) period(start, end, status string) string {
	b.t.Helper()
	id := uuid.NewString()
	b.exec(b.ctx, `INSERT INTO fiscal_periods (id, tenant_id, company_id, name, start_date, end_date, status)
		VALUES ($1, $2, $3, 'Period', $4, $5, $6)`, id, b.tenantID, b.companyID, start, end, status)
	return id
}

func daysOf(v any) string {
	var out []string
	for _, d := range conv.ExtractItems(v) {
		out = append(out, crud.Stringify(d))
	}
	return strings.Join(out, " ")
}

// A journal set to repeat gets one draft per date, however often the job runs,
// keeps to its own day of the month, and starts again from a date moved by hand.
func TestJournalRepeatsOncePerDate(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	id := b.postedJournal("2025-01-30", 100, nil)
	set := b.mustCall("setJournalRecurrence", map[string]any{"journal_id": id, "frequency": "monthly", "next_date": "2025-02-28"})
	if got := daysOf(set["upcoming"]); got != "2025-02-28 2025-03-30 2025-04-30" {
		t.Fatalf("upcoming = %q, want the 30th of each month", got)
	}
	b.runSchedules("2025-04-01")
	b.runSchedules("2025-04-01")
	b.wantCopies("after two runs", id, "02-28 draft 100, 03-30 draft 100")
	b.wantBalance("drafts post nothing", accrualExpense, "", 100)

	moved := b.mustCall("setJournalRecurrence", map[string]any{"journal_id": id, "frequency": "monthly", "next_date": "2025-04-15"})
	if got := daysOf(moved["upcoming"]); got != "2025-04-15 2025-05-15 2025-06-15" {
		t.Fatalf("upcoming after moving the date = %q, want the 15th", got)
	}
	again := b.mustCall("setJournalRecurrence", map[string]any{"journal_id": id, "frequency": "quarterly", "next_date": "2025-04-15", "end_date": "2025-07-31"})
	if got := daysOf(again["upcoming"]); got != "2025-04-15 2025-07-15" || again["last_written"] != "2025-03-30" {
		t.Fatalf("quarterly until July = %+v", again)
	}

	b.mustCall("stopJournalRecurrence", map[string]any{"journal_id": id})
	b.mustCall("stopJournalRecurrence", map[string]any{"journal_id": id})
	b.runSchedules("2025-12-31")
	b.wantCopies("after stopping", id, "02-28 draft 100, 03-30 draft 100")
	if n := b.count(`SELECT count(*) FROM audit_logs WHERE tenant_id = $1 AND entity_id = $2 AND action IN ('repeat', 'stop_repeat')`, b.tenantID, id); n != 4 {
		t.Fatalf("audit rows = %d, want 3 changes and one stop", n)
	}

	lists := b.mustCall("getJournalSchedules", map[string]any{})
	if len(conv.ExtractItems(lists["repeating"])) != 0 || len(conv.ExtractItems(lists["unposted"])) != 2 {
		t.Fatalf("schedules = %+v, want no repeat and two drafts", lists)
	}
}

// With auto_post the copies of a posted journal post in the same run, once,
// even when two runs overlap. Those of a draft, and a copy someone edited, wait.
func TestJournalRepeatPostsItself(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	id := b.postedJournal("2025-01-31", 100, nil)
	repeat := map[string]any{"journal_id": id, "frequency": "monthly", "next_date": "2025-02-28", "auto_post": true}
	b.mustCall("setJournalRecurrence", repeat)

	var wg sync.WaitGroup
	errs := make([]error, 3)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			job := financeservice.NewJournalScheduleJob(b.db, b.fin, func(_ context.Context, tenantID, _ string) bool { return tenantID == b.tenantID })
			errs[i] = job.RunAt(b.ctx, time.Date(2025, 4, 2, 1, 0, 0, 0, time.UTC))
		}()
	}
	wg.Wait()
	for _, err := range errs {
		b.must("overlapping run", err)
	}
	b.wantCopies("three runs at once", id, "02-28 posted 100, 03-31 posted 100")
	b.wantBalance("each copy posted once", accrualExpense, "", 300)
	if n := b.count(`SELECT count(DISTINCT journal_number) FROM journals WHERE tenant_id = $1 AND status = 'posted'`, b.tenantID); n != 3 {
		t.Fatalf("%d journal numbers for 3 posted journals", n)
	}

	draft := b.journal("2025-01-31", 40, nil)
	b.mustCall("setJournalRecurrence", map[string]any{"journal_id": draft, "frequency": "monthly", "next_date": "2025-02-28", "end_date": "2025-02-28", "auto_post": true})
	b.runSchedules("2025-03-01")
	b.wantCopies("the journal itself was never posted", draft, "02-28 draft 40")

	edited := b.onlyCopy(draft)
	b.exec(b.ctx, `UPDATE journals SET recurring_auto_post = true WHERE id = $1`, edited)
	if _, err := b.fin.Journals().Update(b.ctx, edited, map[string]any{"description": "Changed by hand"}); err != nil {
		t.Fatal(err)
	}
	b.runSchedules("2025-03-02")
	b.wantCopies("an edited copy", draft, "02-28 draft 40")
}

// noOverrideAuthPort may do everything but post into a closed period, like the
// daily job, which has no user.
type noOverrideAuthPort struct{ permissiveIntegrationAuthPort }

func (noOverrideAuthPort) CheckPermission(_ context.Context, resource, _ string) error {
	if resource == "fiscalperiod" {
		return apperr.Forbidden("fiscalperiod")
	}
	return nil
}

// A copy that cannot be posted stays a draft and says why; a person posts it
// once the reason is gone.
func TestJournalRepeatIntoAClosedPeriod(t *testing.T) {
	b := newFinanceBooks(t, noOverrideAuthPort{})
	id := b.postedJournal("2025-01-31", 100, nil)
	b.mustCall("setJournalRecurrence", map[string]any{"journal_id": id, "frequency": "monthly", "next_date": "2025-02-28", "end_date": "2025-03-31", "auto_post": true})
	period := b.period("2025-02-01", "2025-02-28", "closed")
	b.runSchedules("2025-04-01")
	b.wantCopies("February is closed", id, "02-28 draft 100, 03-31 posted 100")

	lists := b.mustCall("getJournalSchedules", map[string]any{})
	waiting := conv.ExtractItems(lists["unposted"])
	if len(waiting) != 1 {
		t.Fatalf("unposted = %+v, want the February copy", lists["unposted"])
	}
	held := waiting[0].(map[string]any)
	if problem := crud.Stringify(held["problem"]); !strings.Contains(problem, "not posted by itself") || !strings.Contains(problem, "closed") {
		t.Fatalf("problem = %q, want the closed period named", problem)
	}
	if rep := conv.ExtractItems(lists["repeating"]); len(rep) != 1 || rep[0].(map[string]any)["finished"] != true {
		t.Fatalf("repeating = %+v, want it finished", rep)
	}
	b.exec(b.ctx, `UPDATE fiscal_periods SET status = 'open' WHERE id = $1`, period)
	b.runSchedules("2025-04-02")
	b.wantCopies("the job leaves it to a person", id, "02-28 draft 100, 03-31 posted 100")
	b.mustCall("postJournal", map[string]any{"journal_id": held["journal_id"]})
	if row := b.get("JournalEntry", crud.Stringify(held["journal_id"])); row["status"] != "posted" || crud.Stringify(row["schedule_problem"]) != "" {
		t.Fatalf("posted by hand = %v, problem %v", row["status"], row["schedule_problem"])
	}
}

// A copy above the approval threshold waits for its approvers, among whom is
// not the journal's author. Sent back, it is not submitted again by itself.
func TestJournalRepeatGoesThroughApproval(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	id := b.postedJournal("2025-01-31", 100, nil)
	b.mustCall("setJournalRecurrence", map[string]any{"journal_id": id, "frequency": "yearly", "next_date": "2025-02-28", "auto_post": true})
	b.create(approvalchain.Entity, map[string]any{
		"name": "Journals", "record_type": approvalchain.RecordJournalEntry, "min_amount": 50, "is_active": true,
		"stages": []any{map[string]any{"name": "Manager", "approver": map[string]any{"type": "role", "role": "manager"}, "required_approvals": 1}},
	})
	b.runSchedules("2025-03-01")
	b.wantCopies("covered by the chain", id, "02-28 pending 100")
	copyID := b.onlyCopy(id)
	request, err := approvalchain.PendingRequest(b.ctx, b.crud, approvalchain.RecordJournalEntry, copyID)
	if err != nil || request == nil {
		t.Fatalf("approval request = %v, %v", request, err)
	}
	if payload := fmt.Sprint(request["raw_payload"]) + fmt.Sprint(request); !strings.Contains(payload, "it-author") {
		t.Fatalf("the author may approve the copy: %+v", request)
	}
	b.must("reject", approvalchain.ApplyOutcome(b.ctx, request, approvalchain.StatusRejected))
	b.exec(b.ctx, `UPDATE approval_workflows SET status = 'rejected' WHERE id = $1`, request["id"])
	b.runSchedules("2025-03-02")
	b.wantCopies("after a rejection", id, "02-28 draft 100")
	b.wantBalance("nothing more posted", accrualExpense, "", 100)
}

// A month-end accrual reverses on the first of the next month, on its
// company's calendar, and so does every copy of it.
func TestJournalReversesItself(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	b.exec(b.ctx, `UPDATE companies SET timezone = 'America/Los_Angeles' WHERE id = $1`, b.companyID)
	id := b.postedJournal("2025-01-31", 500, map[string]any{"auto_reverse_on": "2025-02-01"})
	b.mustCall("setJournalRecurrence", map[string]any{"journal_id": id, "frequency": "monthly", "next_date": "2025-02-28", "end_date": "2025-03-31", "auto_post": true})

	b.runSchedulesAt("2025-02-01T01:00:00Z")
	b.wantBalance("still January there", accrualExpense, "", 500)
	b.runSchedulesAt("2025-02-02T01:00:00Z")
	b.runSchedulesAt("2025-02-02T01:00:00Z")
	b.wantBalance("in January's books", accrualExpense, "2025-01-31", 500)
	b.wantBalance("gone on 1 February", accrualExpense, "2025-02-01", 0)

	b.runSchedules("2025-04-01")
	b.wantCopies("copies written after the first reversal", id, "02-28 reversed 500, 03-31 reversed 500")
	for day, want := range map[string]float64{"2025-02-28": 500, "2025-03-01": 0, "2025-03-31": 500, "2025-04-01": 0} {
		b.wantBalance("on "+day, accrualExpense, day, want)
	}
	if n := b.count(`SELECT count(*) FROM journals WHERE tenant_id = $1 AND dedupe_key LIKE 'journal_reversal:%'`, b.tenantID); n != 3 {
		t.Fatalf("%d reversals, want one for each of three journals", n)
	}
}

// A day in a closed period is refused when it is set, and one closed since
// leaves the journal posted with the reason until it opens again.
func TestJournalReversalDayRules(t *testing.T) {
	b := newFinanceBooks(t, noOverrideAuthPort{})
	id := b.postedJournal("2025-01-31", 500, nil)
	february := b.period("2025-02-01", "2025-02-28", "open")
	b.period("2025-03-01", "2025-03-31", "closed")
	set := func(day string) error {
		_, err := b.call(b.ctx, "setJournalReversalDate", map[string]any{"journal_id": id, "reverse_on": day})
		return err
	}
	if err := set("2025-01-31"); !strings.Contains(fmt.Sprint(err), "after its own date") {
		t.Fatalf("reversing on its own date = %v", err)
	}
	if err := set("2025-03-01"); !strings.Contains(fmt.Sprint(err), "closed") {
		t.Fatalf("reversing in a closed period = %v", err)
	}
	b.must("reverse in February", set("2025-02-01"))
	if ok, err := b.fin.ReverseScheduledJournal(context.Background(), financetypes.ScheduledJournal{
		JournalID: id, TenantID: b.tenantID, CompanyID: b.companyID, Day: time.Date(2025, 1, 31, 0, 0, 0, 0, time.UTC),
	}); err != nil || ok {
		t.Fatalf("a day that was changed since = %v, %v; want nothing done", ok, err)
	}

	b.exec(b.ctx, `UPDATE fiscal_periods SET status = 'closed' WHERE id = $1`, february)
	b.runSchedules("2025-02-01")
	b.wantBalance("February closed since", accrualExpense, "", 500)
	waiting := conv.ExtractItems(b.mustCall("getJournalSchedules", map[string]any{})["reversals"])
	if len(waiting) != 1 || !strings.Contains(crud.Stringify(waiting[0].(map[string]any)["problem"]), "not reversed by itself") {
		t.Fatalf("reversals = %+v, want it waiting with the reason", waiting)
	}
	b.exec(b.ctx, `UPDATE fiscal_periods SET status = 'open' WHERE id = $1`, february)
	b.runSchedules("2025-02-02")
	b.wantBalance("tried again", accrualExpense, "2025-02-01", 0)
	if err := set("2025-05-01"); !apperr.IsConflict(err) {
		t.Fatalf("a reversed journal takes another day: %v", err)
	}
}

// Reversing a journal by hand takes its schedule with it.
func TestReversingByHandStopsTheSchedule(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	id := b.postedJournal("2025-01-31", 500, map[string]any{"auto_reverse_on": "2025-02-15"})
	b.mustCall("setJournalRecurrence", map[string]any{"journal_id": id, "frequency": "monthly", "next_date": "2025-02-28", "auto_post": true})
	b.mustCall("reverseJournal", map[string]any{"journal_id": id, "reversal_date": "2025-02-10", "reason": "Not needed"})
	b.runSchedules("2025-06-30")
	b.wantCopies("no copies", id, "")
	b.wantBalance("reversed once", accrualExpense, "2025-02-10", 0)
	b.wantBalance("and only once", accrualExpense, "", 0)
	if _, err := b.call(b.ctx, "setJournalRecurrence", map[string]any{"journal_id": id, "frequency": "monthly", "next_date": "2025-07-31"}); !apperr.IsConflict(err) {
		t.Fatalf("repeating a reversed journal = %v, want a conflict", err)
	}
}

// A cost spread over months posts the whole cost: the last copy carries what
// the equal parts leave over.
func TestSpreadPostsTheWholeAmount(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	id := b.postedJournal("2025-01-31", 333.33, nil)
	b.mustCall("setJournalRecurrence", map[string]any{
		"journal_id": id, "frequency": "monthly", "next_date": "2025-02-28", "end_date": "2025-03-31", "auto_post": true, "last_amount": 333.34,
	})
	b.runSchedules("2025-06-30")
	b.wantCopies("two parts", id, "02-28 posted 333.33, 03-31 posted 333.34")
	b.wantBalance("the whole cost", accrualExpense, "", 1000)
	b.wantBalance("on both sides", accrualLiability, "", -1000)

	// Editing the lines it was worked out from drops it.
	draft := b.journal("2025-01-31", 333.33, nil)
	b.mustCall("setJournalRecurrence", map[string]any{"journal_id": draft, "frequency": "monthly", "next_date": "2025-02-28", "end_date": "2025-02-28", "last_amount": 333.34})
	if _, err := b.fin.Journals().Update(b.ctx, draft, map[string]any{"entries": []any{
		map[string]any{"account_id": b.account(accrualExpense), "debit": 50, "credit": 0},
		map[string]any{"account_id": b.account(accrualLiability), "debit": 0, "credit": 50},
	}}); err != nil {
		t.Fatal(err)
	}
	b.runSchedules("2025-06-30")
	b.wantCopies("after an edit", draft, "02-28 draft 50")
}

// notPosterAuthPort is a role that edits journals but may not post them.
type notPosterAuthPort struct{ permissiveIntegrationAuthPort }

func (notPosterAuthPort) CheckPermission(_ context.Context, resource, action string) error {
	if resource == "journalentry" && action == plugincaps.ActionCreate {
		return apperr.Forbidden("journalentry")
	}
	return nil
}

func TestJournalScheduleIsRefused(t *testing.T) {
	b := newFinanceBooks(t, notPosterAuthPort{})
	id := b.journal("2025-01-31", 100, nil)
	repeat := func(change map[string]any) error {
		payload := map[string]any{"journal_id": id, "frequency": "monthly", "next_date": "2025-02-28"}
		for k, v := range change {
			payload[k] = v
		}
		_, err := b.call(b.ctx, "setJournalRecurrence", payload)
		return err
	}
	for want, change := range map[string]map[string]any{
		"monthly, quarterly or yearly": {"frequency": "weekly"},
		"after the journal's own date": {"next_date": "2025-01-31"},
		"before the next one":          {"end_date": "2025-02-01"},
		"needs an end date":            {"last_amount": 5},
		"more decimals":                {"end_date": "2025-12-31", "last_amount": 5.001},
		"YYYY-MM-DD":                   {"next_date": "28/02/2025"},
	} {
		if err := repeat(change); !strings.Contains(fmt.Sprint(err), want) {
			t.Fatalf("%v = %v, want %q", change, err, want)
		}
	}
	if err := repeat(map[string]any{"auto_post": true}); !apperr.IsForbidden(err) {
		t.Fatalf("auto_post without the permission to post = %v, want forbidden", err)
	}
	b.must("repeat as drafts", repeat(nil))
	b.runSchedules("2025-03-01")
	if err := repeat(map[string]any{"journal_id": b.onlyCopy(id), "next_date": "2025-03-31"}); !apperr.IsConflict(err) {
		t.Fatalf("repeating a copy = %v, want a conflict", err)
	}

	customer := b.create("Customer", map[string]any{"full_name": "Someone"})
	b.issue("2025-01-10", 100, map[string]any{"customer_id": customer})
	var system string
	b.must("invoice journal", b.db.QueryRow(b.ctx, `SELECT id FROM journals WHERE tenant_id = $1 AND reference_type = 'invoice'`, b.tenantID).Scan(&system))
	if err := repeat(map[string]any{"journal_id": system}); !apperr.IsConflict(err) {
		t.Fatalf("repeating an invoice's journal = %v, want a conflict", err)
	}

	// The ordinary save keeps what only these functions set.
	if _, err := b.fin.Journals().Update(b.ctx, id, map[string]any{"recurring_auto_post": true, "recurring_last_amount": 9, "schedule_problem": "x"}); err != nil {
		t.Fatal(err)
	}
	if row := b.get("JournalEntry", id); conv.ToBool(row["recurring_auto_post"]) || row["recurring_last_amount"] != nil || crud.Stringify(row["schedule_problem"]) != "" {
		t.Fatalf("a save set the schedule: %+v", row)
	}
	if _, err := b.fin.Journals().Update(b.ctx, id, map[string]any{"auto_reverse_on": "2025-01-31"}); err == nil {
		t.Fatal("a draft took a reversal day on its own date")
	}
}

func TestJournalSchedulesOfAnotherTenantAreNotFound(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	id := b.postedJournal("2025-01-31", 100, map[string]any{"auto_reverse_on": "2025-02-01"})
	b.mustCall("setJournalRecurrence", map[string]any{"journal_id": id, "frequency": "monthly", "next_date": "2025-02-28"})
	other := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	for name, payload := range map[string]map[string]any{
		"setJournalRecurrence":   {"journal_id": id, "frequency": "monthly", "next_date": "2025-02-28"},
		"stopJournalRecurrence":  {"journal_id": id},
		"setJournalReversalDate": {"journal_id": id, "reverse_on": "2025-02-02"},
	} {
		if _, err := other.call(other.ctx, name, payload); !apperr.IsNotFound(err) {
			t.Fatalf("%s from another tenant = %v, want not found", name, err)
		}
		if _, err := other.call(tenant.WithScope(b.ctx, tenant.Scope{TenantID: b.tenantID, CompanyID: other.companyID, UserID: "it"}), name, payload); err == nil {
			t.Fatalf("%s from another company went through", name)
		}
	}
	lists := other.mustCall("getJournalSchedules", map[string]any{})
	for _, list := range []string{"repeating", "unposted", "reversals"} {
		if n := len(conv.ExtractItems(lists[list])); n != 0 {
			t.Fatalf("another tenant sees %d %s", n, list)
		}
	}
}
