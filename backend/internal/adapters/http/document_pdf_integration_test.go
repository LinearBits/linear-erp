//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/attachments"
	authcap "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	"github.com/LinearBits/linear-erp/internal/modules/finance"
	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	"github.com/LinearBits/linear-erp/internal/modules/purchasing"
	purchasingrepo "github.com/LinearBits/linear-erp/internal/modules/purchasing/repository"
	purchasingservice "github.com/LinearBits/linear-erp/internal/modules/purchasing/service"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// costBlindAuth is the real permission check, with product costs hidden from
// one user as an administrator can set on a role.
type costBlindAuth struct {
	plugincaps.AuthorizationPort
	user string
	// roles reads what another user of the company may do.
	roles plugincaps.AuthorizationPort
	// told are the users who hold every permission, when a test names any.
	told *[]string
}

func (a costBlindAuth) PermissionHolders(ctx context.Context, req plugincaps.AuthorizeRequest) ([]plugincaps.PermissionHolder, error) {
	if a.told == nil || len(*a.told) == 0 {
		return nil, plugincaps.ErrPermissionHoldersUnavailable
	}
	out := make([]plugincaps.PermissionHolder, len(*a.told))
	for i, user := range *a.told {
		out[i] = plugincaps.PermissionHolder{UserID: user, Ctx: tenant.WithScope(ctx, tenant.Scope{
			TenantID: req.TenantID, CompanyID: req.CompanyID, UserID: user, Role: "tenant_admin",
		})}
	}
	return out, nil
}

func (a costBlindAuth) ContextForUser(ctx context.Context, req plugincaps.AuthorizeRequest) (context.Context, error) {
	return plugincaps.ContextForUser(ctx, a.roles, req)
}

func (a costBlindAuth) BranchLimit(ctx context.Context, resource, action string) ([]string, bool) {
	return plugincaps.StrictBranchLimit(ctx, a.AuthorizationPort, resource, action)
}

func (a costBlindAuth) RoleRecordFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return plugincaps.RoleRecordFilters(ctx, a.AuthorizationPort, entity, filters)
}

func (a costBlindAuth) StripReadRestrictedFields(ctx context.Context, entity string, row map[string]any) map[string]any {
	row = a.AuthorizationPort.StripReadRestrictedFields(ctx, entity, row)
	if entity == "Product" && tenant.FromContext(ctx).UserID == a.user {
		delete(row, "cost_price")
	}
	return row
}

// pdfFlow is a company whose documents are read through the row-level security
// of production.
type pdfFlow struct {
	t                 *testing.T
	ctx               context.Context
	owner             *pgxpool.Pool
	deps              pluginkit.ServiceDeps
	fns               http.Handler
	files             plugincaps.AttachmentsPort
	sales             salesservice.Service
	books             financeservice.Service
	registered        *functions.Registry
	holders           []string
	mail              *pdfMailbox
	tenantID, company string
}

// newPDFFlow builds the company; setup changes its dependencies before any
// service is made from them.
func newPDFFlow(t *testing.T, setup ...func(*pluginkit.ServiceDeps)) *pdfFlow {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	f := &pdfFlow{t: t, ctx: ctx, owner: testutil.OpenIntegrationPool(t, ctx), tenantID: uuid.NewString(), company: uuid.NewString(), mail: &pdfMailbox{}}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, f.owner, f.tenantID, f.company, "Nile", "Nile")
	f.exec(`UPDATE companies SET legal_name = 'Nile Trading LLC', tax_id = 'TAX-9', currency = 'EGP' WHERE id = $1`, f.company)
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	registry := pluginkit.NewServiceRegistry()
	port := crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool))
	auth := costBlindAuth{authztest.RealAuthorizationPort(), "blind", authcap.NewAuthorizationPort(port, authcap.NewAuthcorePermissionEngine()), &f.holders}
	registry.Register(plugincaps.CapAuthorization, auth)
	cfg := testutil.Config()
	cfg.StorageProvider, cfg.FileUploadDir = "local", t.TempDir()
	cfg.AppBaseURL, cfg.JWTSecret = "https://shop.example.com/erp", "a secret of this test"
	f.deps = depstest.Complete(pluginkit.ServiceDeps{
		Config: cfg, CRUD: port, Registry: registry, TxMgr: typedrepo.NewTxManager(pool), DB: pool, Outbox: outbox.NewPostgresOutbox(pool),
		EmailSvc: f.mail.service(),
	})
	for _, change := range setup {
		change(&f.deps)
	}
	prior := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(prior) })
	attachments.NewModule(f.deps).RegisterCapabilities(registry, nil)
	var err error
	f.files, _, err = pluginkit.ResolveOptional(ctx, registry, pluginkit.AttachmentsCapability)
	require.NoError(t, err)
	registry.Register(plugincaps.CapCustomerLookup, plugincaps.NewCRUDCustomerLookup(port))
	books := financeservice.NewService(f.deps, financerepo.NewRepository(pool))
	registry.Register(plugincaps.CapFinanceReceivables, finance.NewFinanceReceivablesPort(books))
	registry.Register(plugincaps.CapEInvoices, books)
	registered := functions.NewRegistry()
	f.books, f.registered = books, registered
	financeservice.RegisterFunctions(registered, books)
	f.sales = salesservice.NewService(f.deps)
	salesservice.RegisterFunctions(registered, f.sales)
	orders := purchasingservice.NewService(f.deps)
	rfqs, _ := purchasingservice.NewRFQServices(f.deps)
	purchasing.NewModule(f.deps, purchasingservice.NewDomain(f.deps, purchasingrepo.NewRepository(pool), orders, rfqs)).RegisterFunctions(registered)
	handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo: repository.NewPostgresEntityRepository(pool), Registry: registered, Authz: auth,
	})
	require.NoError(t, err)
	f.fns = handler.Routes()
	return f
}

func (f *pdfFlow) exec(q string, args ...any) {
	f.t.Helper()
	_, err := f.owner.Exec(f.ctx, q, args...)
	require.NoError(f.t, err, q)
}

func (f *pdfFlow) scope(user, role string) tenant.Scope {
	return tenant.Scope{TenantID: f.tenantID, CompanyID: f.company, UserID: user, Role: role}
}

func (f *pdfFlow) as(sc tenant.Scope) context.Context {
	return platformhttp.WithClaimsForTest(tenant.WithScope(f.ctx, sc), &platformauth.Claims{UserID: sc.UserID, TenantID: sc.TenantID, Role: sc.Role})
}

func (f *pdfFlow) call(sc tenant.Scope, fn string, payload map[string]any) (int, map[string]any) {
	f.t.Helper()
	raw, err := json.Marshal(payload)
	require.NoError(f.t, err)
	rec := httptest.NewRecorder()
	f.fns.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/"+fn, bytes.NewReader(raw)).WithContext(f.as(sc)))
	var out struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Data == nil {
		out.Data = map[string]any{"body": rec.Body.String()}
	}
	return rec.Code, out.Data
}

// pdf downloads a document and returns its name and bytes.
func (f *pdfFlow) pdf(sc tenant.Scope, fn string, payload map[string]any) (string, []byte) {
	f.t.Helper()
	code, out := f.call(sc, fn, payload)
	require.Equal(f.t, http.StatusOK, code, out)
	require.Equal(f.t, documents.ContentType, out["content_type"])
	content, err := base64.StdEncoding.DecodeString(out["content"].(string))
	require.NoError(f.t, err)
	require.True(f.t, bytes.HasPrefix(content, []byte("%PDF-1.7")), "not a PDF")
	return out["file_name"].(string), content
}

const teaLine = `[{"product_name":"Tea","quantity":2,"unit_price":50,"subtotal":100,"tax_amount":14}]`

func (f *pdfFlow) customer(createdBy string) string {
	id := uuid.NewString()
	f.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name, email, tax_id, created_by_id, created_by) VALUES ($1, $2, $3, 'Ada', 'ada@example.test', '77', $4, $4)`,
		id, f.tenantID, f.company, createdBy)
	return id
}

func (f *pdfFlow) supplier() string {
	id := uuid.NewString()
	f.exec(`INSERT INTO vendors (id, tenant_id, company_id, name) VALUES ($1, $2, $3, $4)`, id, f.tenantID, f.company, "Supplier "+id[:4])
	return id
}

func (f *pdfFlow) invoice(kind, status, party string) string {
	id := uuid.NewString()
	f.exec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, supplier_id, invoice_number, invoice_type, status, items, subtotal, tax, total, amount_paid, balance_due, currency, invoice_date, issued_at)
		VALUES ($1, $2, $3, CASE WHEN $6 = 'purchase' THEN NULL ELSE $4 END, CASE WHEN $6 = 'purchase' THEN $4 END, $5, $6, $7, $8::jsonb, 100, 14, 114, 0, 114, 'EGP', now(), now())`,
		id, f.tenantID, f.company, party, "INV-"+id[:4], kind, status, teaLine)
	return id
}

func (f *pdfFlow) quotation() string {
	id := uuid.NewString()
	f.exec(`INSERT INTO quotations (id, tenant_id, company_id, quotation_number, status, items, subtotal, tax_amount, total, currency)
		VALUES ($1, $2, $3, 'QT-1', 'draft', $4::jsonb, 100, 14, 114, 'EGP')`, id, f.tenantID, f.company, teaLine)
	return id
}

func (f *pdfFlow) salesOrder(createdBy string) string {
	id := uuid.NewString()
	f.exec(`INSERT INTO sales_orders (id, tenant_id, company_id, order_number, status, items, subtotal, tax_amount, total, created_by_id, created_by)
		VALUES ($1, $2, $3, 'SO-1', 'confirmed', $4::jsonb, 100, 14, 114, $5, $5)`, id, f.tenantID, f.company, teaLine, createdBy)
	return id
}

func (f *pdfFlow) order() string {
	id := uuid.NewString()
	f.exec(`INSERT INTO purchase_orders (id, tenant_id, company_id, supplier_id, order_number, status, subtotal, tax_total, total, currency)
		VALUES ($1, $2, $3, $4, 'PO-1', 'approved', 100, 14, 114, 'EGP')`, id, f.tenantID, f.company, f.supplier())
	f.exec(`INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, description, quantity, unit_price, line_total) VALUES ($1, $2, $3, $4, 'Cola', 2, 50, 100)`,
		uuid.NewString(), f.tenantID, f.company, id)
	return id
}

func TestDocumentPDF_EveryDocumentDownloads(t *testing.T) {
	f := newPDFFlow(t)
	manager := f.scope("boss", "manager")
	customer := f.customer("boss")
	invoice, note := f.invoice("sales", "sent", customer), f.invoice("credit_note", "sent", customer)
	for _, tc := range []struct {
		fn      string
		payload map[string]any
		name    string
	}{
		{"getSalesDocumentPdf", map[string]any{"document": "invoice", "id": invoice}, "Invoice INV-" + invoice[:4] + ".pdf"},
		{"getSalesDocumentPdf", map[string]any{"document": "invoice", "id": note}, "Credit note INV-" + note[:4] + ".pdf"},
		{"getSalesDocumentPdf", map[string]any{"document": "quotation", "id": f.quotation()}, "Quotation QT-1.pdf"},
		{"getSalesDocumentPdf", map[string]any{"document": "sales_order", "id": f.salesOrder("boss")}, "Sales order SO-1.pdf"},
		{"getSalesDocumentPdf", map[string]any{"document": "statement", "id": customer}, "Statement of account.pdf"},
		{"getPurchaseOrderPdf", map[string]any{"purchase_order_id": f.order()}, "Purchase order PO-1.pdf"},
	} {
		if name, _ := f.pdf(manager, tc.fn, tc.payload); name != tc.name {
			t.Errorf("%v is saved as %q, want %q", tc.payload, name, tc.name)
		}
	}
	bill := f.invoice("purchase", "sent", f.supplier())
	if code, out := f.call(manager, "getSalesDocumentPdf", map[string]any{"document": "invoice", "id": bill}); code != http.StatusUnprocessableEntity {
		t.Errorf("a supplier's bill as our paper: %d %v", code, out)
	}
}

func TestDocumentPDF_OnlyForWhoMaySeeTheDocument(t *testing.T) {
	f := newPDFFlow(t)
	customer := f.customer("rep-1")
	invoice, salesOrder, order := f.invoice("sales", "sent", customer), f.salesOrder("rep-1"), f.order()
	otherCompany, otherTenant := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, f.owner, f.tenantID, otherCompany, "Nile", "Nile 2")
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, f.owner, otherTenant, uuid.NewString(), "Other", "Other")
	elsewhere, stranger := f.scope("boss", "tenant_admin"), f.scope("boss", "tenant_admin")
	elsewhere.CompanyID, stranger.TenantID = otherCompany, otherTenant

	f.pdf(f.scope("rep-1", "sales_rep"), "getSalesDocumentPdf", map[string]any{"document": "sales_order", "id": salesOrder})
	for who, tc := range map[string]struct {
		scope   tenant.Scope
		fn      string
		payload map[string]any
		want    int
	}{
		"an admin of another tenant":           {stranger, "getSalesDocumentPdf", map[string]any{"document": "invoice", "id": invoice}, http.StatusNotFound},
		"an admin in another company":          {elsewhere, "getSalesDocumentPdf", map[string]any{"document": "invoice", "id": invoice}, http.StatusNotFound},
		"another tenant's admin, statement":    {stranger, "getSalesDocumentPdf", map[string]any{"document": "statement", "id": customer}, http.StatusNotFound},
		"another tenant's admin, order":        {stranger, "getPurchaseOrderPdf", map[string]any{"purchase_order_id": order}, http.StatusNotFound},
		"a role without invoices":              {f.scope("staff", "employee"), "getSalesDocumentPdf", map[string]any{"document": "invoice", "id": invoice}, http.StatusNotFound},
		"a role without invoices, statement":   {f.scope("staff", "employee"), "getSalesDocumentPdf", map[string]any{"document": "statement", "id": customer}, http.StatusForbidden},
		"a rep, a colleague's order":           {f.scope("rep-2", "sales_rep"), "getSalesDocumentPdf", map[string]any{"document": "sales_order", "id": salesOrder}, http.StatusNotFound},
		"a role without orders":                {f.scope("rep-1", "sales_rep"), "getPurchaseOrderPdf", map[string]any{"purchase_order_id": order}, http.StatusForbidden},
		"a buyer who may not see product cost": {f.scope("blind", "manager"), "getPurchaseOrderPdf", map[string]any{"purchase_order_id": order}, http.StatusForbidden},
	} {
		if code, out := f.call(tc.scope, tc.fn, tc.payload); code != tc.want {
			t.Errorf("%s: %d %.200v, want %d", who, code, out, tc.want)
		}
	}
}

// What the customer was sent is what is downloaded afterwards, until the
// invoice is called off: then the paper says so.
func TestDocumentPDF_KeepsTheCopyThatWasSent(t *testing.T) {
	f := newPDFFlow(t)
	manager := f.scope("boss", "manager")
	invoice := f.invoice("sales", "sent", f.customer("boss"))
	ask := map[string]any{"document": "invoice", "id": invoice}
	_, first := f.pdf(manager, "getSalesDocumentPdf", ask)

	var wg sync.WaitGroup
	ids := make([]string, 5)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			kept, err := f.files.KeepIssuedDocument(f.as(manager), plugincaps.IssuedDocument{
				TenantID: f.tenantID, CompanyID: f.company, EntityType: "Invoice", EntityID: invoice,
				FileName: "Invoice.pdf", ContentType: documents.ContentType, Content: append(bytes.Clone(first), strings.Repeat("%", i)...),
			})
			if err != nil {
				t.Error(err)
				return
			}
			ids[i] = kept.ID
		}()
	}
	wg.Wait()
	for _, id := range ids {
		require.NotEmpty(t, id)
		require.Equal(t, ids[0], id, "one invoice kept two copies")
	}
	f.exec(`UPDATE invoices SET notes = 'Changed since' WHERE id = $1`, invoice)
	_, kept, err := f.files.IssuedDocument(f.as(manager), f.tenantID, f.company, "Invoice", invoice)
	require.NoError(t, err)
	if _, again := f.pdf(manager, "getSalesDocumentPdf", ask); !bytes.Equal(again, kept) {
		t.Error("the download is not the copy that was sent")
	}
	f.exec(`UPDATE invoices SET status = 'voided' WHERE id = $1`, invoice)
	if _, voided := f.pdf(manager, "getSalesDocumentPdf", ask); bytes.Equal(voided, kept) {
		t.Error("a voided invoice still downloads as a good one")
	}
}
