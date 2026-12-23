//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/attachments"
	"github.com/LinearBits/linear-erp/internal/modules/attachments/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

const pdfBytes = "%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n"

type attachmentsFixture struct {
	t        *testing.T
	router   http.Handler
	funcs    *functions.Registry
	deps     pluginkit.ServiceDeps
	module   *attachments.Module
	dir      string
	tenantID string
	company  string
	log      *recordedAudit
}

func newAttachmentsFixture(t *testing.T, ctx context.Context) *attachmentsFixture {
	t.Helper()
	owner := testutil.OpenIntegrationPool(t, ctx)
	f := &attachmentsFixture{t: t, dir: t.TempDir(), tenantID: uuid.NewString(), company: uuid.NewString(), log: &recordedAudit{}}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, owner, f.tenantID, f.company, "Files", "Files")
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	cfg := testutil.Config()
	cfg.StorageProvider, cfg.FileUploadDir = "local", f.dir
	f.deps = depstest.Complete(pluginkit.ServiceDeps{
		Config: cfg, CRUD: crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), Registry: registry, TxMgr: typedrepo.NewTxManager(pool),
		DB: pool, Audit: audit.NewWriterWithSink(f.log),
	})
	f.module = attachments.NewModule(f.deps)
	r := chi.NewRouter()
	f.module.RegisterRoutes(r)
	f.router = r
	f.funcs = functions.NewRegistry()
	f.module.RegisterFunctions(f.funcs)
	return f
}

type fileCaller struct{ tenantID, company, user, role, roleID, employee string }

func (f *attachmentsFixture) as(role string) fileCaller {
	return fileCaller{tenantID: f.tenantID, company: f.company, user: "it-" + role, role: role}
}

func (f *attachmentsFixture) ctx(c fileCaller) context.Context {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: c.tenantID, CompanyID: c.company, UserID: c.user, Role: c.role, RoleID: c.roleID, EmployeeID: c.employee})
	return platformhttp.WithClaimsForTest(ctx, &platformauth.Claims{UserID: c.user, TenantID: c.tenantID, Role: c.role})
}

func (f *attachmentsFixture) do(c fileCaller, method, path string, body *bytes.Buffer, contentType string) *httptest.ResponseRecorder {
	f.t.Helper()
	if body == nil {
		body = &bytes.Buffer{}
	}
	req := httptest.NewRequest(method, path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req.WithContext(f.ctx(c)))
	return rec
}

func (f *attachmentsFixture) upload(c fileCaller, entity, id, name, content, query string) *httptest.ResponseRecorder {
	f.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		f.t.Fatal(err)
	}
	_, _ = part.Write([]byte(content))
	_ = w.Close()
	return f.do(c, http.MethodPost, "/attachments/"+entity+"/"+id+"/files"+query, &buf, w.FormDataContentType())
}

func (f *attachmentsFixture) id(rec *httptest.ResponseRecorder) string {
	f.t.Helper()
	var out struct {
		Data types.Attachment `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK || out.Data.ID == "" {
		f.t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	return out.Data.ID
}

func (f *attachmentsFixture) call(c fileCaller, fn string, payload map[string]any) (map[string]any, error) {
	f.t.Helper()
	in, err := json.Marshal(payload)
	if err != nil {
		f.t.Fatal(err)
	}
	out, err := f.funcs.Dispatch(f.ctx(c), fn, in)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(out)
	if err != nil {
		f.t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		f.t.Fatal(err)
	}
	return m, nil
}

func (f *attachmentsFixture) stored() []string {
	var out []string
	_ = filepath.WalkDir(f.dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(f.dir, p)
			out = append(out, rel)
		}
		return nil
	})
	return out
}

func (f *attachmentsFixture) expense(createdBy, status string) string {
	f.t.Helper()
	id := uuid.NewString()
	_, err := testutil.OpenIntegrationPool(f.t, context.Background()).Exec(context.Background(),
		`INSERT INTO expenses (id, tenant_id, company_id, category, description, amount, status, created_by_id) VALUES ($1, $2, $3, 'travel', 'Taxi', 10, $4, $5)`,
		id, f.tenantID, f.company, status, createdBy)
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

// A claimant keeps the receipt with their own claim. Whoever may open the
// claim downloads it, as a download and never as a page; nobody else does, by
// any address.
func TestAttachments_ReadOnlyThroughTheirRecord(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	f := newAttachmentsFixture(t, ctx)
	owner, colleague := fileCaller{tenantID: f.tenantID, company: f.company, user: "it-owner", role: "sales_rep"}, fileCaller{tenantID: f.tenantID, company: f.company, user: "it-other", role: "sales_rep"}
	expense := f.expense("it-owner", "draft")

	id := f.id(f.upload(owner, "Expense", expense, "../../Taxi \u202egpj.pdf", pdfBytes, "?kind=receipt"))
	rec := f.do(owner, http.MethodGet, "/attachments/"+id+"/file", nil, "")
	if rec.Code != http.StatusOK || rec.Body.String() != pdfBytes {
		t.Fatalf("download: %d %q", rec.Code, rec.Body.String())
	}
	for header, want := range map[string]string{
		"Content-Type": "application/pdf", "X-Content-Type-Options": "nosniff", "Cache-Control": "private, no-store",
		"Content-Security-Policy": "default-src 'none'; sandbox", "Content-Disposition": `attachment; filename="Taxi gpj.pdf"`,
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if rec := f.do(f.as("accountant"), http.MethodGet, "/attachments/"+id+"/file", nil, ""); rec.Code != http.StatusOK {
		t.Fatalf("the accountant who approves it reads the receipt: %d %s", rec.Code, rec.Body.String())
	}
	opened := 0
	for _, item := range f.log.items {
		if raw, _ := json.Marshal(item); strings.Contains(string(raw), "file_opened") {
			opened++
		}
	}
	if opened != 2 {
		t.Errorf("downloads in the audit log = %d, want 2", opened)
	}

	otherCompany, otherTenant := uuid.NewString(), uuid.NewString()
	pool := testutil.OpenIntegrationPool(t, ctx)
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, f.tenantID, otherCompany, "Files", "Files 2")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, otherTenant, uuid.NewString(), "Other", "Other")
	for who, c := range map[string]fileCaller{
		"a colleague who sees only their own claims": colleague,
		"a role without expenses":                    {tenantID: f.tenantID, company: f.company, user: "it-c", role: "customer"},
		"an admin in another company":                {tenantID: f.tenantID, company: otherCompany, user: "it-a", role: "tenant_admin"},
		"an admin of another tenant":                 {tenantID: otherTenant, company: f.company, user: "it-a", role: "tenant_admin"},
	} {
		if rec := f.do(c, http.MethodGet, "/attachments/"+id+"/file", nil, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s downloaded it: %d", who, rec.Code)
		}
		if out, err := f.call(c, "listAttachments", map[string]any{"entity_type": "Expense", "entity_id": expense}); err == nil {
			t.Errorf("%s listed it: %v", who, out)
		}
		if rec := f.upload(c, "Expense", expense, "x.pdf", pdfBytes, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s added a file: %d", who, rec.Code)
		}
		if _, err := f.call(c, "removeAttachment", map[string]any{"id": id, "reason": "x"}); err == nil {
			t.Errorf("%s removed it", who)
		}
	}

	stored := f.stored()
	if len(stored) != 1 || !strings.HasPrefix(stored[0], "private/"+f.tenantID+"/"+f.company+"/") {
		t.Fatalf("stored = %v", stored)
	}
	files := platformhttp.NewFilesHandler(storage.NewLocalStorage(f.dir), 1<<20)
	public := chi.NewRouter()
	public.Get("/api/v1/public/files/*", files.HandlePublicFile)
	for _, key := range []string{stored[0], strings.TrimPrefix(stored[0], "private/"), stored[0] + ".pdf", "x/../" + stored[0]} {
		rec := httptest.NewRecorder()
		public.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/public/files/"+key, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("the public file route served %s: %d", key, rec.Code)
		}
	}

	// Another tenant's rows are not there at all, whatever the query.
	var n int
	if err := f.deps.DB.QueryRow(tenant.WithScope(ctx, tenant.Scope{TenantID: otherTenant, CompanyID: f.company}),
		`SELECT count(*) FROM record_attachments`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("another tenant counts %d files, err %v", n, err)
	}
	if err := f.deps.DB.QueryRow(f.ctx(owner), `SELECT count(*) FROM record_attachments`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("own tenant counts %d files, err %v", n, err)
	}
}

func TestAttachments_LimitsAndRetries(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	f := newAttachmentsFixture(t, ctx)
	owner := fileCaller{tenantID: f.tenantID, company: f.company, user: "it-owner", role: "sales_rep"}
	expense := f.expense("it-owner", "draft")

	for name, tc := range map[string]struct {
		file, content, query string
		want                 int
	}{
		"a page":                   {"x.html", "<html></html>", "", http.StatusUnprocessableEntity},
		"a page named as an image": {"x.png", "<html></html>", "", http.StatusUnprocessableEntity},
		"an empty file":            {"x.txt", "", "", http.StatusUnprocessableEntity},
		"too large":                {"x.txt", strings.Repeat("a", 21<<20), "", http.StatusRequestEntityTooLarge},
		"an issued copy":           {"x.pdf", pdfBytes, "?kind=issued", http.StatusUnprocessableEntity},
	} {
		if rec := f.upload(owner, "Expense", expense, tc.file, tc.content, tc.query); rec.Code != tc.want {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if got := f.stored(); len(got) != 0 {
		t.Fatalf("refused files were stored: %v", got)
	}

	// The same upload sent several times at once is one file.
	ids := make([]string, 6)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ids[i] = f.id(f.upload(owner, "Expense", expense, "r.pdf", pdfBytes, "?upload_id=u1"))
		}()
	}
	wg.Wait()
	for _, id := range ids {
		if id != ids[0] {
			t.Fatalf("one upload made several files: %v", ids)
		}
	}
	if got := f.stored(); len(got) != 1 {
		t.Fatalf("stored = %v, want one file", got)
	}
	if rec := f.upload(owner, "Expense", expense, "r.txt", "another file", "?upload_id=u1"); rec.Code != http.StatusConflict {
		t.Fatalf("an upload id reused for other bytes: %d", rec.Code)
	}

	for i := 1; i < types.MaxFilesPerRecord-1; i++ {
		f.id(f.upload(owner, "Expense", expense, fmt.Sprintf("n%d.txt", i), "x", ""))
	}
	codes := make([]int, 4)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = f.upload(owner, "Expense", expense, "last.txt", "x", "").Code
		}()
	}
	wg.Wait()
	ok := 0
	for _, code := range codes {
		if code == http.StatusOK {
			ok++
		} else if code != http.StatusConflict {
			t.Errorf("past the limit: %d", code)
		}
	}
	if ok != 1 || len(f.stored()) != types.MaxFilesPerRecord {
		t.Fatalf("%d of the last uploads were kept and %d files are stored", ok, len(f.stored()))
	}
}

// A file leaves an open record with a reason and is deleted a month later. The
// files of a decided record stay, except for an administrator, and the issued
// copy of a document always stays.
func TestAttachments_RemovalAndPurge(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	f := newAttachmentsFixture(t, ctx)
	owner := fileCaller{tenantID: f.tenantID, company: f.company, user: "it-owner", role: "sales_rep"}
	expense := f.expense("it-owner", "draft")
	pool := testutil.OpenIntegrationPool(t, ctx)
	list := func(c fileCaller) map[string]any {
		t.Helper()
		out, err := f.call(c, "listAttachments", map[string]any{"entity_type": "Expense", "entity_id": expense})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	first := f.id(f.upload(owner, "Expense", expense, "a.pdf", pdfBytes, ""))
	second := f.id(f.upload(owner, "Expense", expense, "b.pdf", pdfBytes, ""))
	if _, err := f.call(owner, "removeAttachment", map[string]any{"id": first}); err == nil {
		t.Fatal("removed without a reason")
	}
	if _, err := f.call(owner, "removeAttachment", map[string]any{"id": first, "reason": "Wrong receipt"}); err != nil {
		t.Fatal(err)
	}
	if rec := f.do(owner, http.MethodGet, "/attachments/"+first+"/file", nil, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("a removed file is still served: %d", rec.Code)
	}
	if out := list(owner); len(out["items"].([]any)) != 1 || out["can_remove"] != true {
		t.Fatalf("list = %v", out)
	}
	var actions []string
	rows, err := pool.Query(ctx, `SELECT action FROM audit_logs WHERE tenant_id = $1 AND entity_id = $2 ORDER BY seq_id`, f.tenantID, expense)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var a string
		_ = rows.Scan(&a)
		actions = append(actions, a)
	}
	if strings.Join(actions, " ") != "file_added file_added file_removed" {
		t.Fatalf("audit = %v", actions)
	}

	if _, err := pool.Exec(ctx, `UPDATE expenses SET status = 'pending' WHERE id = $1`, expense); err != nil {
		t.Fatal(err)
	}
	if out := list(owner); out["can_remove"] != false || !strings.Contains(fmt.Sprint(out["keep_reason"]), "pending") {
		t.Fatalf("a submitted claim's files: %v", out)
	}
	if _, err := f.call(owner, "removeAttachment", map[string]any{"id": second, "reason": "x"}); err == nil {
		t.Fatal("the claimant took the receipt off a submitted claim")
	}
	if _, err := f.call(f.as("tenant_admin"), "removeAttachment", map[string]any{"id": second, "reason": "Someone else's paper"}); err != nil {
		t.Fatal(err)
	}

	port, err := pluginkit.NewPort(func() pluginkit.ServiceRegistry {
		f.module.RegisterCapabilities(f.deps.Registry, nil)
		return f.deps.Registry
	}(), pluginkit.AttachmentsCapability).Resolve(f.ctx(owner))
	if err != nil {
		t.Fatal(err)
	}
	doc := plugincaps.IssuedDocument{TenantID: f.tenantID, CompanyID: f.company, EntityType: "Expense", EntityID: expense, FileName: "claim.pdf", ContentType: "application/pdf", Content: []byte(pdfBytes)}
	kept, err := port.KeepIssuedDocument(f.ctx(owner), doc)
	if err != nil {
		t.Fatal(err)
	}
	doc.Content = []byte(pdfBytes + "changed")
	again, err := port.KeepIssuedDocument(f.ctx(owner), doc)
	if err != nil || again.ID != kept.ID {
		t.Fatalf("a second issue replaced the copy: %v %v", again, err)
	}
	if _, body, err := port.IssuedDocument(f.ctx(owner), f.tenantID, f.company, "Expense", expense); err != nil || string(body) != pdfBytes {
		t.Fatalf("issued copy = %q, %v", body, err)
	}
	if _, err := f.call(f.as("tenant_admin"), "removeAttachment", map[string]any{"id": kept.ID, "reason": "x"}); err == nil {
		t.Fatal("an administrator removed the issued copy")
	}
	if counts, err := port.CountRecordFiles(f.ctx(owner), f.tenantID, f.company, "expense", []string{expense, "none"}); err != nil || counts[expense] != 1 || len(counts) != 1 {
		t.Fatalf("counts = %v, %v", counts, err)
	}

	purge := func(now time.Time) {
		t.Helper()
		if err := f.module.Purge(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	purge(time.Now().Add(types.PurgeAfter - time.Hour))
	if n := len(f.stored()); n != 3 {
		t.Fatalf("%d files stored before the month is over, want 3", n)
	}
	purge(time.Now().Add(types.PurgeAfter + time.Hour))
	purge(time.Now().Add(types.PurgeAfter + time.Hour))
	if n := len(f.stored()); n != 1 {
		t.Fatalf("%d files stored after the purge, want the issued copy only", n)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "private")); err != nil {
		t.Fatal(err)
	}
}

// What a role does not see on a record it does not see in its files either.
func TestAttachments_FollowWhatTheRoleSees(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	f := newAttachmentsFixture(t, ctx)
	pool := testutil.OpenIntegrationPool(t, ctx)
	employee := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Mona Ali')`,
		employee, f.tenantID, f.company); err != nil {
		t.Fatal(err)
	}
	admin := f.as("tenant_admin")
	if rec := f.upload(admin, "Employee", employee, "id.pdf", pdfBytes, ""); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "Documents") {
		t.Fatalf("a personal document went on the staff directory record: %d %s", rec.Code, rec.Body.String())
	}
	out, err := f.call(admin, "listAttachments", map[string]any{"entity_type": "Employee", "entity_id": employee})
	if err != nil || out["can_add"] != false || out["refused"] == nil {
		t.Fatalf("employee files = %v, %v", out, err)
	}
	if rec := f.upload(admin, "NoSuchThing", employee, "id.pdf", pdfBytes, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("an unknown record type: %d", rec.Code)
	}
	if rec := f.upload(admin, "Expense", uuid.NewString(), "id.pdf", pdfBytes, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("a record that is not there: %d", rec.Code)
	}
}
