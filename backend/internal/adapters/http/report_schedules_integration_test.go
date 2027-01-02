//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	dashboardmodule "github.com/LinearBits/linear-erp/internal/modules/dashboard"
	dashboardservice "github.com/LinearBits/linear-erp/internal/modules/dashboard/service"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	reportsmodule "github.com/LinearBits/linear-erp/internal/modules/reports"
	reportsservice "github.com/LinearBits/linear-erp/internal/modules/reports/service"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// reportsWorld is a company with a small ledger whose people hold real roles.
type reportsWorld struct {
	*commsWorld
	reports *reportsmodule.Module
	strict  http.Handler
	// broken is the plugin whose state cannot be read, for a passing failure.
	broken string
	off    map[string]bool
}

func newReportsWorld(t *testing.T) *reportsWorld {
	t.Helper()
	r := &reportsWorld{off: map[string]bool{}}
	enabled := func(_ context.Context, _, plugin string) (bool, error) {
		if plugin == r.broken {
			return false, errors.New("the database is away")
		}
		return !r.off[plugin], nil
	}
	r.commsWorld = newCommsWorld(t,
		func(d pluginkit.ServiceDeps) pluginkit.Module {
			repo := finrepo.NewRepository(d.DB)
			svc := financeservice.NewService(d, repo)
			d.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(svc, d.CRUD))
			d.Registry.Register(plugincaps.CapFinanceLookup, financemodule.NewFinanceLookupPort(svc, repo, d.CRUD, nil))
			registerIntegrationCorePorts(d)
			return financemodule.NewModule(svc, d.CRUD, repo, pluginkit.AuthorizationFromRegistry(d.Registry), d.CompanyAccess)
		},
		func(d pluginkit.ServiceDeps) pluginkit.Module {
			svc := dashboardservice.NewService(d)
			return dashboardmodule.NewModule(d, svc, dashboardservice.NewConfigService(d, svc))
		},
		func(d pluginkit.ServiceDeps) pluginkit.Module {
			d.PluginEnabled = enabled
			r.reports = reportsmodule.NewModule(d, reportsservice.NewService(d))
			return r.reports
		},
	)
	// The job serves every tenant: start without other tests' schedules.
	r.exec(`DELETE FROM report_schedules`)
	r.exec(`UPDATE companies SET email = 'books@nile.example.com', timezone = 'Africa/Cairo', currency = 'EGP' WHERE id = $1`, r.companyID)
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo: repository.NewPostgresEntityRepository(r.app), Registry: r.registry, Authz: pluginkit.AuthorizationFromRegistry(r.deps.Registry),
	})
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.Mount("/functions", fh.Routes())
	r.strict = router
	return r
}

// as calls a function the way the API runs it for user, with their own roles.
func (r *reportsWorld) as(user, function string, body any) (int, map[string]any) {
	r.t.Helper()
	return r.asIn(tenant.Scope{TenantID: r.tenantID, CompanyID: r.companyID}, user, function, body)
}

func (r *reportsWorld) asIn(scope tenant.Scope, user, function string, body any) (int, map[string]any) {
	ctx, err := plugincaps.ContextForUser(tenant.WithScope(r.ctx, scope), pluginkit.AuthorizationFromRegistry(r.deps.Registry),
		plugincaps.AuthorizeRequest{UserID: user, TenantID: scope.TenantID, CompanyID: scope.CompanyID})
	if err != nil {
		r.t.Errorf("sign in %s: %v", user, err)
		return 0, nil
	}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/functions/"+function, bytes.NewReader(raw)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.strict.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if data, ok := out["data"].(map[string]any); ok {
		out = data
	}
	return rec.Code, out
}

func (r *reportsWorld) mustAs(user, function string, body any) map[string]any {
	r.t.Helper()
	code, out := r.as(user, function, body)
	if code != http.StatusOK {
		r.t.Fatalf("%s: %d %v", function, code, out)
	}
	return out
}

// post puts one posted journal of amount on day: cash in, sales revenue.
func (r *reportsWorld) post(day string, amount float64) {
	r.t.Helper()
	account := map[string]string{}
	for code, kind := range map[string][2]string{"1010": {"asset", "bank"}, "4000": {"revenue", "sales"}} {
		id := r.text(`SELECT max(id) FROM chart_of_accounts WHERE company_id = $1 AND account_code = $2`, r.companyID, code)
		if id == "" {
			id = uuid.NewString()
			r.exec(`INSERT INTO chart_of_accounts (id, tenant_id, company_id, account_code, account_name, account_type, account_subtype)
				VALUES ($1, $2, $3, $4, $5, $6, $7)`, id, r.tenantID, r.companyID, code, "Account "+code, kind[0], kind[1])
		}
		account[code] = id
	}
	journal := uuid.NewString()
	r.exec(`WITH entry AS (
			INSERT INTO journals (id, tenant_id, company_id, journal_number, journal_date, status, description, total_debit, total_credit)
			VALUES ($1, $2, $3, 'JE-' || left($1, 8), $4::date, 'posted', 'Takings', $5, $5) RETURNING id
		)
		INSERT INTO transaction_ledgers (id, tenant_id, company_id, journal_id, account_id, transaction_date, debit, credit)
		SELECT gen_random_uuid()::text, $2, $3, entry.id, line.account, $4::date, line.debit, line.credit
		FROM entry, (VALUES ($6, $5::numeric, 0::numeric), ($7, 0, $5::numeric)) AS line(account, debit, credit)`,
		journal, r.tenantID, r.companyID, day, amount, account["1010"], account["4000"])
}

// draft is a daily profit and loss of yesterday at 07:00 in Cairo.
func draft(change map[string]any) map[string]any {
	out := map[string]any{
		"new": true, "id": uuid.NewString(), "name": "Morning figures", "report": "profit_loss", "period": "yesterday",
		"frequency": "daily", "time": "07:00", "time_zone": "Africa/Cairo", "active": true,
		"recipients": []string{"owner@example.test", "books@example.test"},
	}
	for k, v := range change {
		out[k] = v
	}
	return out
}

func (r *reportsWorld) runDue() int {
	r.t.Helper()
	n, err := r.reports.SendDueSchedules(r.ctx)
	if err != nil {
		r.t.Fatal(err)
	}
	return n
}

func (r *reportsWorld) schedules(user string) []any {
	r.t.Helper()
	list, _ := r.mustAs(user, "listReportSchedules", map[string]any{})["schedules"].([]any)
	return list
}

func (r *reportsWorld) lastRun(user string) map[string]any {
	r.t.Helper()
	run, _ := r.schedules(user)[0].(map[string]any)["last_run"].(map[string]any)
	return run
}

func TestReportScheduleSendsOnceAtItsTime(t *testing.T) {
	r := newReportsWorld(t)
	accountant := r.member("accountant")
	r.now = r.inDays(1, 6).UTC()
	yesterday := r.inDays(-1, 0)
	r.post(yesterday.Format(time.DateOnly), 1250.5)
	r.post(yesterday.AddDate(0, 0, 1).Format(time.DateOnly), 999)

	form := draft(nil)
	saved := r.mustAs(accountant, "saveReportSchedule", form)
	if again := r.mustAs(accountant, "saveReportSchedule", form); again["id"] != saved["id"] || len(r.schedules(accountant)) != 1 {
		t.Fatalf("the same form added %d schedules", len(r.schedules(accountant)))
	}
	at := r.inDays(0, 7)
	if saved["next_run_at"] != at.UTC().Format(time.RFC3339) {
		t.Fatalf("next run = %v, want %s", saved["next_run_at"], at.UTC().Format(time.RFC3339))
	}
	if n := r.runDue(); n != 0 {
		t.Fatalf("%d ran before the time", n)
	}

	r.now = at.UTC()
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { _, _ = r.reports.SendDueSchedules(r.ctx) })
	}
	wg.Wait()
	subject := "Nile Repairs: Morning figures, " + yesterday.Format("2 Jan 2006")
	r.wantMails("owner@example.test", subject)
	r.wantMails("books@example.test", subject)
	m := r.box.To("owner@example.test")[0]
	if len(m.To) != 1 || m.FromName != "Nile Repairs" || m.ReplyTo != "books@nile.example.com" {
		t.Fatalf("envelope: %+v", m)
	}
	for _, want := range []string{"Profit and loss", "Amounts are in EGP.", "Net profit | 1,250.50", "every day at 07:00 (Africa/Cairo)"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("mail is missing %q:\n%s", want, m.Text)
		}
	}
	if !strings.Contains(m.HTML, "<table") || strings.Contains(m.HTML, "net_profit") {
		t.Error("the mail is not a readable table")
	}
	if len(m.Attachments) != 1 || !strings.HasSuffix(m.Attachments[0].Filename, ".csv") || !strings.Contains(string(m.Attachments[0].Content), "Net profit,1250.50") {
		t.Fatalf("attachments: %+v", m.Attachments)
	}

	r.runDue()
	r.wantMails("owner@example.test", subject)
	run := r.lastRun(accountant)
	deliveries, _ := run["deliveries"].([]any)
	if run["failed"] != false || len(deliveries) != 2 || deliveries[0].(map[string]any)["status"] != "sent" {
		t.Fatalf("last run = %v", run)
	}

	// Four days without a worker leave one report, of the latest morning.
	r.now = r.inDays(4, 12).UTC()
	latest := r.inDays(-1, 0)
	if n := r.runDue(); n != 1 {
		t.Fatalf("%d ran after the outage, want 1", n)
	}
	r.wantMails("owner@example.test", subject, "Nile Repairs: Morning figures, "+latest.Format("2 Jan 2006"))
}

func TestReportScheduleFollowsItsOwnersAccess(t *testing.T) {
	r := newReportsWorld(t)
	owner := r.member("accountant")
	watcher := r.member("accountant")
	r.now = r.inDays(1, 6).UTC()
	r.mustAs(owner, "saveReportSchedule", draft(map[string]any{"recipients": []string{"owner@example.test"}}))

	// Demoted: the report stops, and the page says why.
	r.exec(`UPDATE user_roles SET role_type = 'cashier' WHERE member_id = $1`, owner)
	r.now = r.inDays(0, 7).UTC()
	r.runDue()
	r.wantMails("owner@example.test")
	run := r.lastRun(watcher)
	if reason, _ := run["error"].(string); run["failed"] != true || !strings.Contains(reason, "may no longer read this report") {
		t.Fatalf("run = %v", run)
	}

	// Gone from the company: the same.
	r.exec(`UPDATE user_roles SET is_active = false WHERE member_id = $1`, owner)
	r.now = r.inDays(1, 7).UTC()
	r.runDue()
	r.wantMails("owner@example.test")

	// Whoever saves it next lends it their own access.
	form := r.schedules(watcher)[0].(map[string]any)
	for _, answered := range []string{"last_run", "next_run_at", "runs_as"} {
		delete(form, answered)
	}
	saved := r.mustAs(watcher, "saveReportSchedule", form)
	if name, _ := saved["runs_as"].(string); name != r.text(`SELECT full_name FROM workspace_members WHERE id = $1`, watcher) {
		t.Fatalf("runs as %q", name)
	}
	r.now = r.inDays(1, 7).UTC()
	r.runDue()
	r.deliver()
	if got := len(r.box.To("owner@example.test")); got != 1 {
		t.Fatalf("%d mails after a new owner saved it, want 1", got)
	}
}

func TestReportScheduleIsRefusedToWhoMayNotReadIt(t *testing.T) {
	r := newReportsWorld(t)
	accountant, seller, cashier := r.member("accountant"), r.member("sales_rep"), r.member("cashier")
	form := draft(nil)
	id := r.mustAs(accountant, "saveReportSchedule", form)["id"]

	// A sales rep exports reports but may not read the ledger's.
	if code, out := r.as(seller, "saveReportSchedule", draft(nil)); code != http.StatusForbidden {
		t.Fatalf("a sales rep scheduled a statement: %d %v", code, out)
	}
	if list := r.schedules(seller); len(list) != 0 {
		t.Fatalf("a sales rep sees %v", list)
	}
	form["new"], form["recipients"] = false, []string{"seller@example.test"}
	for function, body := range map[string]any{
		"saveReportSchedule": form, "deleteReportSchedule": map[string]any{"id": id}, "listReportScheduleRuns": map[string]any{"id": id},
		"setReportScheduleActive": map[string]any{"id": id, "active": false},
		"sendReportSchedule":      map[string]any{"id": id, "request_id": uuid.NewString()},
	} {
		if code, out := r.as(seller, function, body); code < 400 || code >= 500 {
			t.Errorf("a sales rep called %s: %d %v", function, code, out)
		}
		if code, out := r.as(cashier, function, body); code != http.StatusForbidden {
			t.Errorf("a cashier called %s: %d %v", function, code, out)
		}
	}
	for _, bad := range []map[string]any{
		{"recipients": []string{"not an address"}}, {"recipients": []string{}}, {"time_zone": "Mars/Base"}, {"report": "payroll"}, {"id": "x"},
	} {
		if code, out := r.as(accountant, "saveReportSchedule", draft(bad)); code < 400 || code >= 500 {
			t.Errorf("%v: %d %v", bad, code, out)
		}
	}
	if got := r.text(`SELECT recipients[1] FROM report_schedules WHERE id = $1`, id); got != "owner@example.test" {
		t.Fatalf("recipient = %s", got)
	}

	// The sales report is theirs to send, and theirs alone to see when their
	// role covers one branch.
	held := r.member("manager", uuid.NewString())
	own := r.mustAs(held, "saveReportSchedule", draft(map[string]any{"report": "sales"}))
	r.mustAs(seller, "saveReportSchedule", draft(map[string]any{"report": "sales"}))
	if list := r.schedules(held); len(list) != 1 || list[0].(map[string]any)["id"] != own["id"] {
		t.Fatalf("a manager of one branch sees %v", list)
	}
}

func TestReportSchedulesStayInTheirCompany(t *testing.T) {
	r := newReportsWorld(t)
	accountant := r.member("accountant")
	id := r.mustAs(accountant, "saveReportSchedule", draft(nil))["id"]
	r.mustAs(accountant, "sendReportSchedule", map[string]any{"id": id, "request_id": uuid.NewString()})

	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(r.ctx, t, r.db, otherTenant, otherCompany, "Other", "Other Co")
	sister := uuid.NewString()
	r.exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Sister Co', 'EGP')`, sister, r.tenantID)
	for _, scope := range []tenant.Scope{{TenantID: otherTenant, CompanyID: otherCompany}, {TenantID: r.tenantID, CompanyID: sister}} {
		stranger := uuid.NewString()
		r.exec(`INSERT INTO workspace_members (id, tenant_id, email, full_name, password_hash, status) VALUES ($1, $2, $3, 'Stranger', 'x', 'active')`,
			stranger, scope.TenantID, stranger[:8]+"@other.example.com")
		r.exec(`INSERT INTO user_roles (id, tenant_id, company_id, member_id, role_type, is_active, status)
			VALUES ($1, $2, $3, $4, 'accountant', true, 'active')`, uuid.NewString(), scope.TenantID, scope.CompanyID, stranger)
		if _, page := r.asIn(scope, stranger, "listReportSchedules", map[string]any{}); len(page["schedules"].([]any)) != 0 {
			t.Errorf("%s sees %v", scope.CompanyID, page["schedules"])
		}
		for function, body := range map[string]any{
			"deleteReportSchedule": map[string]any{"id": id}, "listReportScheduleRuns": map[string]any{"id": id},
			"sendReportSchedule": map[string]any{"id": id, "request_id": uuid.NewString()},
			"saveReportSchedule": draft(map[string]any{"id": id, "new": false}),
		} {
			if code, out := r.asIn(scope, stranger, function, body); code != http.StatusNotFound {
				t.Errorf("%s from another company: %d %v", function, code, out)
			}
		}
		// An id that is taken elsewhere adds nothing and changes nothing.
		if code, out := r.asIn(scope, stranger, "saveReportSchedule", draft(map[string]any{"id": id, "name": "Mine now"})); code != http.StatusNotFound {
			t.Errorf("another company's id was taken over: %d %v", code, out)
		}
	}
	if got := r.text(`SELECT name FROM report_schedules WHERE id = $1`, id); got != "Morning figures" {
		t.Fatalf("name = %s", got)
	}
	for _, table := range []string{"report_schedules", "report_schedule_runs"} {
		var seen int
		if err := r.app.QueryRow(tenant.WithScope(r.ctx, tenant.Scope{TenantID: otherTenant}), `SELECT count(*) FROM `+table).Scan(&seen); err != nil || seen != 0 {
			t.Errorf("%s shows another tenant %d rows (%v)", table, seen, err)
		}
	}
}

func TestSendReportNow(t *testing.T) {
	r := newReportsWorld(t)
	accountant := r.member("accountant")
	r.now = r.inDays(1, 12).UTC()
	id := r.mustAs(accountant, "saveReportSchedule", draft(map[string]any{"recipients": []string{"owner@example.test"}, "active": false}))["id"]
	press := map[string]any{"id": id, "request_id": uuid.NewString()}
	var attempts [3]struct {
		code int
		body map[string]any
	}
	var wg sync.WaitGroup
	for i := range attempts {
		wg.Go(func() {
			attempts[i].code, attempts[i].body = r.as(accountant, "sendReportSchedule", press)
		})
	}
	wg.Wait()
	var runID string
	for _, attempt := range attempts {
		if attempt.code == http.StatusConflict && attempt.body["reason"] == "this_report_is_already_being_generated" {
			continue
		}
		got, _ := attempt.body["id"].(string)
		if attempt.code != http.StatusOK || got == "" || attempt.body["failed"] != false || (runID != "" && got != runID) {
			t.Fatalf("send now: %d %v, expected one successful run", attempt.code, attempt.body)
		}
		runID = got
	}
	if runID == "" {
		t.Fatal("no concurrent request completed the report")
	}
	if retry := r.mustAs(accountant, "sendReportSchedule", press); retry["id"] != runID || retry["failed"] != false {
		t.Fatalf("retry returned %v, want completed run %s", retry, runID)
	}
	r.deliver()
	if got := r.box.To("owner@example.test"); len(got) != 1 || !strings.Contains(got[0].Text, "Sent on request.") {
		t.Fatalf("one press sent %d mails", len(got))
	}
	for range 4 {
		r.mustAs(accountant, "sendReportSchedule", map[string]any{"id": id, "request_id": uuid.NewString()})
	}
	if code, _ := r.as(accountant, "sendReportSchedule", map[string]any{"id": id, "request_id": uuid.NewString()}); code != http.StatusTooManyRequests {
		t.Fatalf("a sixth press in an hour: %d", code)
	}
	if runs := r.mustAs(accountant, "listReportScheduleRuns", map[string]any{"id": id})["runs"].([]any); len(runs) != 5 {
		t.Fatalf("%d runs, want 5", len(runs))
	}
	r.now = r.now.Add(2 * time.Hour)
	r.box.Off(true)
	if code, out := r.as(accountant, "sendReportSchedule", map[string]any{"id": id, "request_id": uuid.NewString()}); code < 400 || code >= 500 || !strings.Contains(fmt.Sprint(out), "not set up") {
		t.Fatalf("without email: %d %v", code, out)
	}
	if page := r.mustAs(accountant, "listReportSchedules", map[string]any{}); page["email_ready"] != false {
		t.Fatal("the page does not say that email is not set up")
	}
}

func TestPausedAndDeletedSchedulesSendNothing(t *testing.T) {
	r := newReportsWorld(t)
	accountant := r.member("accountant")
	r.now = r.inDays(1, 6).UTC()
	id := r.mustAs(accountant, "saveReportSchedule", draft(map[string]any{"recipients": []string{"owner@example.test"}}))["id"]
	seven := r.inDays(0, 7)

	if paused := r.mustAs(accountant, "setReportScheduleActive", map[string]any{"id": id, "active": false}); paused["next_run_at"] != nil {
		t.Fatalf("paused = %v", paused)
	}
	r.now = seven.Add(time.Hour).UTC()
	r.runDue()
	resumed := r.mustAs(accountant, "setReportScheduleActive", map[string]any{"id": id, "active": true})
	if resumed["next_run_at"] != seven.AddDate(0, 0, 1).UTC().Format(time.RFC3339) {
		t.Fatalf("resumed = %v, want the next morning", resumed)
	}
	r.runDue()
	r.wantMails("owner@example.test")

	// Paused, then deleted, after the report was queued and before it left.
	r.now = seven.AddDate(0, 0, 1).UTC()
	if n := r.runDue(); n != 1 {
		t.Fatalf("%d ran, want 1", n)
	}
	r.mustAs(accountant, "setReportScheduleActive", map[string]any{"id": id, "active": false})
	r.wantMails("owner@example.test")
	r.mustAs(accountant, "sendReportSchedule", map[string]any{"id": id, "request_id": uuid.NewString()})
	r.mustAs(accountant, "deleteReportSchedule", map[string]any{"id": id})
	r.wantMails("owner@example.test")
	if left := r.text(`SELECT count(*)::text FROM report_schedule_runs WHERE tenant_id = $1`, r.tenantID); left != "0" {
		t.Fatalf("%s runs left after the schedule was deleted", left)
	}
	if code, _ := r.as(accountant, "deleteReportSchedule", map[string]any{"id": id}); code != http.StatusNotFound {
		t.Fatalf("a second delete: %d", code)
	}
}

func TestReportScheduleTriesAgainAfterAPassingFailure(t *testing.T) {
	r := newReportsWorld(t)
	accountant := r.member("accountant")
	r.now = r.inDays(1, 6).UTC()
	r.mustAs(accountant, "saveReportSchedule", draft(map[string]any{"report": "sales", "recipients": []string{"owner@example.test"}}))
	first := r.inDays(0, 7).UTC()

	r.broken = "dashboard"
	r.now = first
	r.runDue()
	r.now = first.Add(4 * time.Minute)
	r.runDue()
	if attempts := r.text(`SELECT attempts::text FROM report_schedules WHERE tenant_id = $1`, r.tenantID); attempts != "1" {
		t.Fatalf("%s attempts within the wait, want 1", attempts)
	}
	r.broken = ""
	r.now = first.Add(6 * time.Minute)
	r.runDue()
	r.deliver()
	if got := r.box.To("owner@example.test"); len(got) != 1 || !strings.Contains(got[0].Text, "Nothing was sold.") {
		t.Fatalf("after the failure passed: %d mails", len(got))
	}

	// It gives up after the third try and is due again the next day.
	r.broken = "dashboard"
	for _, after := range []time.Duration{0, 5 * time.Minute, 25 * time.Minute, 60 * time.Minute} {
		r.now = first.AddDate(0, 0, 1).Add(after)
		r.runDue()
	}
	run := func() map[string]any { r.broken = ""; return r.lastRun(accountant) }()
	if run["failed"] != true || !strings.Contains(fmt.Sprint(run["error"]), "could not be made") {
		t.Fatalf("run = %v", run)
	}
	r.off["dashboard"] = true
	r.now = first.AddDate(0, 0, 2)
	r.runDue()
	if reason := r.text(`SELECT error FROM report_schedule_runs WHERE tenant_id = $1 ORDER BY created_at DESC LIMIT 1`, r.tenantID); !strings.Contains(reason, "switched off") {
		t.Fatalf("reason = %q", reason)
	}
}

func TestAgingReportNamesWhoOwes(t *testing.T) {
	r := newReportsWorld(t)
	accountant := r.member("accountant")
	r.now = time.Now().UTC().Truncate(time.Second)
	customer := uuid.NewString()
	r.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Mona Adel')`, customer, r.tenantID, r.companyID)
	issued := r.now.AddDate(0, 0, -50).Format(time.DateOnly)
	r.exec(`INSERT INTO invoices (id, tenant_id, company_id, invoice_number, invoice_type, status, customer_id, currency, invoice_date, due_at, total, subtotal, amount_paid, balance_due)
		VALUES ($1, $2, $3, 'INV-1', 'sales', 'sent', $4, 'EGP', $5, $6, 700, 700, 0, 700)`,
		uuid.NewString(), r.tenantID, r.companyID, customer, issued, r.now.AddDate(0, 0, -40).Format(time.DateOnly))
	id := r.mustAs(accountant, "saveReportSchedule", draft(map[string]any{"report": "ar_aging", "period": "today", "recipients": []string{"owner@example.test"}}))["id"]
	r.mustAs(accountant, "sendReportSchedule", map[string]any{"id": id, "request_id": uuid.NewString()})
	r.deliver()
	sent := r.box.To("owner@example.test")
	if len(sent) != 1 || !strings.Contains(sent[0].Text, "31-60 days late: 700.00") || !strings.Contains(sent[0].Text, "Mona Adel | 0.00 | 0.00 | 700.00") {
		t.Fatalf("mails: %+v", sent)
	}
}

func TestReportsOfASuspendedWorkspaceWait(t *testing.T) {
	r := newReportsWorld(t)
	accountant := r.member("accountant")
	r.now = r.inDays(1, 6).UTC()
	r.mustAs(accountant, "saveReportSchedule", draft(nil))
	r.now = r.now.Add(2 * time.Hour)
	for name, sql := range map[string]string{
		"suspended": `UPDATE tenants SET is_active = $2 WHERE id = $1`,
		"deleted":   `UPDATE tenants SET deleted_at = CASE WHEN $2 THEN NULL ELSE now() END WHERE id = $1`,
		"closed":    `UPDATE companies SET is_active = $2 WHERE tenant_id = $1`,
	} {
		r.exec(sql, r.tenantID, false)
		if n := r.runDue(); n != 0 {
			t.Errorf("%s: %d reports were made", name, n)
		}
		r.exec(sql, r.tenantID, true)
	}
	if n := r.runDue(); n != 1 {
		t.Fatalf("%d reports after it came back, want 1", n)
	}
}
