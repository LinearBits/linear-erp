//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/attachments"
	_ "github.com/LinearBits/linear-erp/internal/modules/hr"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	hrtypes "github.com/LinearBits/linear-erp/internal/modules/hr/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// papersAuth is the real permission check, and the role each user holds.
type papersAuth struct {
	plugincaps.AuthorizationPort
	users map[string]tenant.Scope
}

func (a papersAuth) ContextForUser(ctx context.Context, req plugincaps.AuthorizeRequest) (context.Context, error) {
	scope, ok := a.users[req.UserID]
	if !ok {
		return nil, errors.New("no role")
	}
	scope.TenantID, scope.CompanyID = req.TenantID, req.CompanyID
	return tenant.WithScope(ctx, scope), nil
}

// papersFlow is a company with an HR manager, a branch-less employee and a
// colleague, reading through the row-level security of production.
type papersFlow struct {
	t                *testing.T
	owner            *pgxpool.Pool
	ctx              context.Context
	tenantID         string
	company          string
	clock            *pluginkit.FixedClock
	papers           *hrservice.StaffRecords
	fns, entities    http.Handler
	files            http.Handler
	hr, staff, other tenant.Scope
}

func newPapersFlow(t *testing.T) *papersFlow {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	f := &papersFlow{
		t: t, ctx: ctx, owner: testutil.OpenIntegrationPool(t, ctx), tenantID: uuid.NewString(), company: uuid.NewString(),
		clock: &pluginkit.FixedClock{Fixed: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)},
	}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, f.owner, f.tenantID, f.company, "Papers", "Papers")
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	scope := func(user, role string) tenant.Scope {
		return tenant.Scope{TenantID: f.tenantID, CompanyID: f.company, UserID: uuid.NewString(), Role: role, EmployeeID: uuid.NewString()}
	}
	f.hr, f.staff, f.other = scope("hr", "manager"), scope("staff", "employee"), scope("other", "employee")
	for name, sc := range map[string]tenant.Scope{"Hana HR": f.hr, "Sami Staff": f.staff, "Omar Other": f.other} {
		f.exec(`INSERT INTO workspace_members (id, tenant_id, email, full_name, created_at, updated_at) VALUES ($1, $2, $3, $4, now(), now())`,
			sc.UserID, f.tenantID, sc.UserID+"@example.test", name)
		f.exec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, user_id) VALUES ($1, $2, $3, $4, 'active', $5)`,
			sc.EmployeeID, f.tenantID, f.company, name, sc.UserID)
		f.exec(`INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, is_active, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, true, now(), now())`,
			uuid.NewString(), sc.UserID, f.tenantID, f.company, sc.Role)
	}

	registry := pluginkit.NewServiceRegistry()
	auth := papersAuth{authztest.RealAuthorizationPort(), map[string]tenant.Scope{f.hr.UserID: f.hr, f.staff.UserID: f.staff, f.other.UserID: f.other}}
	registry.Register(plugincaps.CapAuthorization, auth)
	port := crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool))
	cfg := testutil.Config()
	cfg.StorageProvider, cfg.FileUploadDir = "local", t.TempDir()
	deps := depstest.Complete(pluginkit.ServiceDeps{
		Config: cfg, CRUD: port, Registry: registry, TxMgr: typedrepo.NewTxManager(pool), DB: pool,
		Outbox: outbox.NewPostgresOutbox(pool), Clock: f.clock,
	})
	prior := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(prior) })
	f.papers = hrservice.NewStaffRecords(deps)
	crud.Register(hrtypes.EntityEmployeeDocument, f.papers.Documents())
	crud.Register(hrtypes.EntityEmploymentContract, f.papers.Contracts())
	crud.RegisterConfiguredEntity(crud.EntityConfigFor("Notification", "system"), deps)
	files := chi.NewRouter()
	kept := attachments.NewModule(deps)
	kept.RegisterRoutes(files)
	f.files = files
	registered := functions.NewRegistry()
	kept.RegisterFunctions(registered)
	hrservice.RegisterStaffRecordFunctions(registered, f.papers)
	handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo: repository.NewPostgresEntityRepository(pool), Registry: registered, Authz: auth,
	})
	require.NoError(t, err)
	f.fns = handler.Routes()
	f.entities = adaptershttp.NewEntityHandler(port, typedrepo.NewTxManager(pool), nil, outbox.NewPostgresOutbox(pool), auth).Routes()
	return f
}

func (f *papersFlow) exec(q string, args ...any) {
	f.t.Helper()
	_, err := f.owner.Exec(f.ctx, q, args...)
	require.NoError(f.t, err, q)
}

func (f *papersFlow) as(sc tenant.Scope) context.Context {
	return platformhttp.WithClaimsForTest(tenant.WithScope(f.ctx, sc), &platformauth.Claims{UserID: sc.UserID, TenantID: sc.TenantID, Role: sc.Role})
}

func (f *papersFlow) request(h http.Handler, sc tenant.Scope, method, path string, body map[string]any) (int, map[string]any) {
	f.t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(f.t, err)
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(f.as(sc)))
	var out struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Data == nil {
		out.Data = map[string]any{"body": rec.Body.String()}
	}
	return rec.Code, out.Data
}

func (f *papersFlow) send(sc tenant.Scope, method, path string, body map[string]any) (int, map[string]any) {
	f.t.Helper()
	return f.request(f.entities, sc, method, path, body)
}

func (f *papersFlow) add(sc tenant.Scope, entity string, body map[string]any) string {
	f.t.Helper()
	code, row := f.send(sc, http.MethodPost, "/"+entity, body)
	require.Contains(f.t, []int{http.StatusOK, http.StatusCreated}, code, row)
	return row["id"].(string)
}

func (f *papersFlow) call(sc tenant.Scope, fn string, payload map[string]any) (map[string]any, error) {
	f.t.Helper()
	code, out := f.request(f.fns, sc, http.MethodPost, "/"+fn, payload)
	if code != http.StatusOK {
		return nil, fmt.Errorf("%d %v", code, out["body"])
	}
	return out, nil
}

func (f *papersFlow) count(q string, args ...any) int {
	f.t.Helper()
	var n int
	require.NoError(f.t, f.owner.QueryRow(f.ctx, q, args...).Scan(&n), q)
	return n
}

// notes are the reminders of a user, oldest first.
func (f *papersFlow) notes(sc tenant.Scope) []string {
	f.t.Helper()
	rows, err := f.owner.Query(f.ctx, `SELECT action_url || ' ' || message FROM notifications
		WHERE tenant_id::text = $1 AND auth_user_id = $2 AND type = 'staff_dates' ORDER BY created_at`, f.tenantID, sc.UserID)
	require.NoError(f.t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		require.NoError(f.t, rows.Scan(&s))
		out = append(out, s)
	}
	return out
}

func (f *papersFlow) remind() int {
	f.t.Helper()
	n, err := f.papers.Remind(tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.company}))
	require.NoError(f.t, err)
	return n
}

// An employee adds their own paper and somebody else checks it. A colleague
// and another company never see it, and a change to it is checked again.
func TestStaffDocuments_OwnPapersCheckedBySomebodyElse(t *testing.T) {
	f := newPapersFlow(t)
	permit := map[string]any{"employee_id": f.staff.EmployeeID, "doc_type": "work_permit", "id_number": "WP-77120", "expires_on": "2027-01-20", "status": "verified"}
	id := f.add(f.staff, "EmployeeDocument", permit)
	path := "/EmployeeDocument/" + id

	_, row := f.send(f.staff, http.MethodGet, path, nil)
	require.Equal(t, "pending", row["status"], "a paper starts unchecked whatever was sent")
	require.Equal(t, "WP-77120", row["id_number"])
	code, row := f.send(f.staff, http.MethodPost, "/EmployeeDocument", map[string]any{"employee_id": f.other.EmployeeID, "doc_type": "passport"})
	require.Equal(t, http.StatusForbidden, code, row)

	for name, sc := range map[string]tenant.Scope{
		"a colleague":              f.other,
		"HR of another tenant":     {TenantID: uuid.NewString(), CompanyID: f.company, UserID: "x", Role: "manager"},
		"HR of another company":    {TenantID: f.tenantID, CompanyID: uuid.NewString(), UserID: "x", Role: "manager"},
		"a role without HR papers": {TenantID: f.tenantID, CompanyID: f.company, UserID: "x", Role: "customer"},
	} {
		if code, row := f.send(sc, http.MethodGet, path, nil); code != http.StatusNotFound && code != http.StatusForbidden {
			t.Errorf("%s opened it: %d %v", name, code, row)
		}
		if code, row := f.send(sc, http.MethodPut, path, map[string]any{"id_number": "X"}); code < 400 {
			t.Errorf("%s changed it: %d %v", name, code, row)
		}
	}
	_, list := f.send(f.other, http.MethodPost, "/EmployeeDocument/filter", map[string]any{"filters": map[string]any{}, "response_mode": "paginated", "count_mode": "exact"})
	require.Empty(t, list["items"], "a colleague's list")

	_, err := f.call(f.staff, "verifyEmployeeDocument", map[string]any{"id": id})
	require.Error(t, err, "an employee has no right to check papers")
	own := f.add(f.hr, "EmployeeDocument", map[string]any{"employee_id": f.hr.EmployeeID, "doc_type": "passport", "expires_on": "2030-01-01"})
	_, err = f.call(f.hr, "verifyEmployeeDocument", map[string]any{"id": own})
	require.ErrorContains(t, err, "somebody else checks your documents")
	_, err = f.call(f.hr, "rejectEmployeeDocument", map[string]any{"id": id})
	require.Error(t, err, "a rejection says why")
	_, err = f.call(f.hr, "rejectEmployeeDocument", map[string]any{"id": id, "reason": "The photo is cut off", "version": 1})
	require.NoError(t, err)

	code, row = f.send(f.staff, http.MethodPut, path, map[string]any{"id_number": "WP-77121"})
	require.Equal(t, http.StatusOK, code, row)
	require.Equal(t, "pending", row["status"], "a corrected paper is checked again")
	require.Nil(t, row["rejection_reason"])
	_, err = f.call(f.hr, "verifyEmployeeDocument", map[string]any{"id": id, "version": 1})
	require.ErrorContains(t, err, "changed after you opened it")
	for range 2 {
		out, err := f.call(f.hr, "verifyEmployeeDocument", map[string]any{"id": id})
		require.NoError(t, err)
		require.Equal(t, "verified", out["status"])
	}
	code, row = f.send(f.staff, http.MethodPut, path, map[string]any{"expires_on": "2029-01-20"})
	require.Equal(t, http.StatusConflict, code, row)
	code, row = f.send(f.staff, http.MethodDelete, path, nil)
	require.GreaterOrEqual(t, code, 400, "an employee removes no papers: %v", row)

	require.Zero(t, f.count(`SELECT count(*) FROM event_outbox WHERE payload_json::text LIKE '%WP-7712%'`), "the number leaves through no event")
	require.Zero(t, f.count(`SELECT count(*) FROM audit_logs WHERE tenant_id::text = $1 AND to_jsonb(audit_logs)::text LIKE '%WP-7712%'`, f.tenantID), "the number is in no audit row")
	require.Equal(t, 0, f.rlsCount("employee_documents", uuid.NewString()))
	require.Equal(t, 2, f.rlsCount("employee_documents", f.tenantID))
}

// The scan of a paper opens for its employee and for who checks papers. Once
// it was checked, its employee no longer swaps it.
func TestStaffDocuments_ScanOpensForItsEmployeeAndHR(t *testing.T) {
	f := newPapersFlow(t)
	doc := f.add(f.staff, "EmployeeDocument", map[string]any{"employee_id": f.staff.EmployeeID, "doc_type": "national_id"})
	contract := f.add(f.hr, "EmploymentContract", map[string]any{"employee_id": f.staff.EmployeeID, "starts_on": "2026-01-01"})
	upload := f.upload
	read := func(sc tenant.Scope, id string) int {
		rec := httptest.NewRecorder()
		f.files.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/attachments/"+id+"/file", nil).WithContext(f.as(sc)))
		return rec.Code
	}
	code, scan := upload(f.staff, "EmployeeDocument", doc)
	require.Equal(t, http.StatusOK, code)
	code, signed := upload(f.hr, "EmploymentContract", contract)
	require.Equal(t, http.StatusOK, code)
	for _, id := range []string{scan, signed} {
		require.Equal(t, http.StatusOK, read(f.staff, id))
		require.Equal(t, http.StatusOK, read(f.hr, id))
		require.Equal(t, http.StatusNotFound, read(f.other, id))
	}
	code, _ = upload(f.staff, "EmploymentContract", contract)
	require.Equal(t, http.StatusForbidden, code, "an employee reads their contract and adds nothing to it")
	code, _ = upload(f.other, "EmployeeDocument", doc)
	require.Equal(t, http.StatusNotFound, code)

	_, err := f.call(f.hr, "verifyEmployeeDocument", map[string]any{"id": doc})
	require.NoError(t, err)
	code, _ = upload(f.staff, "EmployeeDocument", doc)
	require.Equal(t, http.StatusForbidden, code, "a checked paper keeps the scan that was checked")
}

// upload keeps a scan with a record and returns its id.
func (f *papersFlow) upload(sc tenant.Scope, entity, id string) (int, string) {
	f.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", "scan.pdf")
	require.NoError(f.t, err)
	_, _ = part.Write([]byte(pdfBytes))
	require.NoError(f.t, w.Close())
	req := httptest.NewRequest(http.MethodPost, "/attachments/"+entity+"/"+id+"/files", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	f.files.ServeHTTP(rec, req.WithContext(f.as(sc)))
	var out struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out.Data.ID
}

// A check decides on the scan that was open: one replaced since is looked at
// again, and a scan and a check at the same moment never both stand.
func TestStaffDocuments_ANewScanEndsAnOpenCheck(t *testing.T) {
	f := newPapersFlow(t)
	doc := f.add(f.staff, "EmployeeDocument", map[string]any{"employee_id": f.staff.EmployeeID, "doc_type": "passport"})
	version := func() any {
		_, row := f.send(f.hr, http.MethodGet, "/EmployeeDocument/"+doc, nil)
		return row["version"]
	}
	stale := func(opened any, what string) {
		t.Helper()
		_, err := f.call(f.hr, "verifyEmployeeDocument", map[string]any{"id": doc, "version": opened})
		require.ErrorContains(t, err, "changed after you opened it", what)
	}
	code, first := f.upload(f.staff, "EmployeeDocument", doc)
	require.Equal(t, http.StatusOK, code)

	opened := version()
	_, err := f.call(f.staff, "removeAttachment", map[string]any{"id": first, "reason": "The wrong page"})
	require.NoError(t, err)
	stale(opened, "the scan was taken away")
	opened = version()
	code, _ = f.upload(f.staff, "EmployeeDocument", doc)
	require.Equal(t, http.StatusOK, code)
	stale(opened, "another scan was added")

	opened = version()
	var uploaded int
	var checked error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); uploaded, _ = f.upload(f.staff, "EmployeeDocument", doc) }()
	go func() {
		defer wg.Done()
		_, checked = f.call(f.hr, "verifyEmployeeDocument", map[string]any{"id": doc, "version": opened})
	}()
	wg.Wait()
	require.NotEqual(t, uploaded == http.StatusOK, checked == nil, "upload %d, check %v", uploaded, checked)
	files := f.count(`SELECT count(*) FROM record_attachments WHERE tenant_id::text = $1 AND entity_id = $2 AND removed_at IS NULL`, f.tenantID, doc)
	require.Equal(t, map[bool]int{true: 1, false: 2}[checked == nil], files)
}

// rlsCount counts a table's rows as a tenant sees them, without a filter.
func (f *papersFlow) rlsCount(table, tenantID string) int {
	f.t.Helper()
	var n int
	err := testutil.OpenIntegrationRLSDBPool(f.t, f.ctx).QueryRow(tenant.WithScope(f.ctx, tenant.Scope{TenantID: tenantID, CompanyID: f.company}),
		`SELECT count(*) FROM `+table).Scan(&n)
	require.NoError(f.t, err)
	return n
}

// Contracts of one employee never overlap, also when two are added at once,
// and nobody writes their own.
func TestEmploymentContracts_OneAtATime(t *testing.T) {
	f := newPapersFlow(t)
	contract := func(from, to string) map[string]any {
		body := map[string]any{"employee_id": f.staff.EmployeeID, "contract_type": "fixed_term", "starts_on": from}
		if to != "" {
			body["ends_on"] = to
		}
		return body
	}
	for name, body := range map[string]map[string]any{
		"no end":            contract("2026-01-01", ""),
		"ends before":       contract("2026-02-01", "2026-01-01"),
		"half a day notice": {"employee_id": f.staff.EmployeeID, "starts_on": "2026-01-01", "notice_days": 1.5},
	} {
		if code, row := f.send(f.hr, http.MethodPost, "/EmploymentContract", body); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %v", name, code, row)
		}
	}
	codes := make([]int, 4)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = f.send(f.hr, http.MethodPost, "/EmploymentContract", contract("2026-01-01", "2026-12-31"))
		}()
	}
	wg.Wait()
	require.Equal(t, 1, f.count(`SELECT count(*) FROM employment_contracts WHERE tenant_id::text = $1`, f.tenantID), "answers %v", codes)
	code, row := f.send(f.hr, http.MethodPost, "/EmploymentContract", contract("2026-12-31", "2027-12-31"))
	require.Equal(t, http.StatusConflict, code, row)
	next := f.add(f.hr, "EmploymentContract", contract("2027-01-01", "2027-12-31"))

	code, row = f.send(f.staff, http.MethodGet, "/EmploymentContract/"+next, nil)
	require.Equal(t, http.StatusOK, code, row)
	code, row = f.send(f.staff, http.MethodPut, "/EmploymentContract/"+next, map[string]any{"ends_on": "2030-12-31"})
	require.GreaterOrEqual(t, code, 400, "%v", row)
	code, row = f.send(f.other, http.MethodGet, "/EmploymentContract/"+next, nil)
	require.GreaterOrEqual(t, code, 400, "%v", row)
	code, row = f.send(f.hr, http.MethodPost, "/EmploymentContract", map[string]any{"employee_id": f.hr.EmployeeID, "starts_on": "2026-01-01"})
	require.Equal(t, http.StatusForbidden, code, row)
	require.Equal(t, 0, f.rlsCount("employment_contracts", uuid.NewString()))
}

// Each date is announced once for each reminder day, to its employee and to
// HR, and again when the date moves. A newer paper ends the reminders.
func TestStaffDates_RemindedOncePerReminderDay(t *testing.T) {
	f := newPapersFlow(t)
	permit := f.add(f.staff, "EmployeeDocument", map[string]any{"employee_id": f.staff.EmployeeID, "doc_type": "work_permit", "expires_on": "2026-12-20"})
	f.add(f.hr, "EmployeeDocument", map[string]any{"employee_id": f.hr.EmployeeID, "doc_type": "passport", "expires_on": "2026-12-20"})
	f.add(f.hr, "EmployeeDocument", map[string]any{"employee_id": f.other.EmployeeID, "doc_type": "insurance", "expires_on": "2026-10-01"})
	f.add(f.hr, "EmploymentContract", map[string]any{"employee_id": f.other.EmployeeID, "contract_type": "fixed_term", "starts_on": "2026-01-01", "ends_on": "2027-01-25"})
	f.exec(`UPDATE employees SET probation_end_date = '2026-12-05', employment_status = 'probation' WHERE id = $1`, f.other.EmployeeID)
	course := uuid.NewString()
	f.exec(`INSERT INTO training_courses (id, tenant_id, company_id, name, course_code) VALUES ($1, $2, $3, 'First aid', 'FA')`, course, f.tenantID, f.company)
	f.exec(`INSERT INTO training_enrollments (id, tenant_id, company_id, course_id, employee_id, status, enrolled_at, completed_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, 'completed', '2024-12-01', '2024-12-03', '2026-12-03')`, uuid.NewString(), f.tenantID, f.company, course, f.staff.EmployeeID)

	var both [2]int
	var wg sync.WaitGroup
	for i := range both {
		wg.Add(1)
		go func() { defer wg.Done(); both[i] = f.remind() }()
	}
	wg.Wait()
	require.Equal(t, 5, both[0]+both[1], "two servers announce each date once")
	require.Zero(t, f.remind(), "a second run the same day tells nobody again")

	mine := strings.Join(f.notes(f.staff), "\n")
	require.Contains(t, mine, "/hr/me Your training First aid expires on 3 December 2026 (in 2 days). Your work permit expires on 20 December 2026 (in 19 days).")
	require.NotContains(t, mine, "Omar")
	hr := strings.Join(f.notes(f.hr), "\n")
	for _, want := range []string{"Sami Staff: work permit expires", "Omar Other: contract ends on 25 January 2027", "Omar Other: probation period ends", "Your passport expires"} {
		require.Contains(t, hr, want)
	}
	require.NotContains(t, hr, "Hana HR", "one's own date comes once, as one's own")
	require.NotContains(t, hr, "insurance", "a date long past is on the list, and announced no more")

	out, err := f.call(f.hr, "getStaffDatesComingUp", map[string]any{"within_days": 60})
	require.NoError(t, err)
	require.Len(t, out["dates"], 6)
	first := out["dates"].([]any)[0].(map[string]any)
	require.Equal(t, []any{"insurance", float64(-61)}, []any{first["what"], first["days_left"]})
	_, err = f.call(f.staff, "getStaffDatesComingUp", map[string]any{})
	require.Error(t, err)

	f.clock.Fixed = f.clock.Fixed.AddDate(0, 0, 13)
	require.Equal(t, 2, f.remind(), "a week before, the permit and the passport are announced again")
	code, row := f.send(f.staff, http.MethodPut, "/EmployeeDocument/"+permit, map[string]any{"expires_on": "2026-12-21"})
	require.Equal(t, http.StatusOK, code, row)
	require.Equal(t, 1, f.remind(), "a moved date is announced again")
	f.add(f.staff, "EmployeeDocument", map[string]any{"employee_id": f.staff.EmployeeID, "doc_type": "work_permit", "expires_on": "2028-12-21"})
	f.exec(`UPDATE employees SET employment_status = 'terminated' WHERE id = $1`, f.other.EmployeeID)
	f.clock.Fixed = f.clock.Fixed.AddDate(0, 0, 7)
	require.Equal(t, 1, f.remind(), "a renewed permit and a leaver's dates are dealt with; the passport ran out")
	require.Contains(t, strings.Join(f.notes(f.hr), "\n"), "Your passport expired on 20 December 2026.")

	require.NoError(t, f.papers.RemindEveryCompany(f.ctx, testutil.OpenIntegrationRLSDBPool(t, f.ctx),
		func(_ context.Context, tenantID, _ string) bool { return tenantID == f.tenantID }))
	require.Equal(t, 0, f.rlsCount("staff_date_reminders", uuid.NewString()))
	require.NotZero(t, f.rlsCount("staff_date_reminders", f.tenantID))
}

// A suspended HR manager keeps their role, and a notice can be emailed: they are
// not told of the staff's papers any more. Nobody is in a deleted workspace.
func TestStaffDates_NotToldToAClosedAccountOrWorkspace(t *testing.T) {
	f := newPapersFlow(t)
	f.add(f.hr, "EmployeeDocument", map[string]any{"employee_id": f.staff.EmployeeID, "doc_type": "passport", "expires_on": "2026-12-10"})
	f.exec(`UPDATE workspace_members SET status = 'suspended' WHERE id = $1`, f.hr.UserID)
	f.exec(`UPDATE tenants SET deleted_at = now() WHERE id::text = $1`, f.tenantID)
	everywhere := func() {
		require.NoError(t, f.papers.RemindEveryCompany(f.ctx, testutil.OpenIntegrationRLSDBPool(t, f.ctx),
			func(_ context.Context, tenantID, _ string) bool { return tenantID == f.tenantID }))
	}
	everywhere()
	require.Empty(t, f.notes(f.staff), "a deleted workspace")
	f.exec(`UPDATE tenants SET deleted_at = NULL WHERE id::text = $1`, f.tenantID)
	everywhere()
	require.Len(t, f.notes(f.staff), 1)
	require.Empty(t, f.notes(f.hr), "a suspended account")
}

func TestStaffDates_ManyInOneNotification(t *testing.T) {
	f := newPapersFlow(t)
	for i := range 7 {
		f.add(f.hr, "EmployeeDocument", map[string]any{
			"employee_id": f.staff.EmployeeID, "doc_type": "other", "title": fmt.Sprintf("Badge %d", i), "expires_on": "2026-12-10",
		})
	}
	require.Equal(t, 7, f.remind())
	notes := f.notes(f.hr)
	require.Len(t, notes, 1)
	require.Contains(t, notes[0], "And 2 more.")
}

func TestStaffDates_NobodyIsToldInASuspendedWorkspace(t *testing.T) {
	f := newPapersFlow(t)
	f.add(f.hr, "EmployeeDocument", map[string]any{"employee_id": f.staff.EmployeeID, "doc_type": "work_permit", "expires_on": "2026-12-10"})
	remind := func() int {
		require.NoError(t, f.papers.RemindEveryCompany(f.ctx, testutil.OpenIntegrationRLSDBPool(t, f.ctx), nil))
		return len(f.notes(f.hr))
	}
	f.exec(`UPDATE tenants SET is_active = false WHERE id = $1`, f.tenantID)
	require.Zero(t, remind())
	f.exec(`UPDATE tenants SET is_active = true WHERE id = $1`, f.tenantID)
	require.Equal(t, 1, remind())
}
