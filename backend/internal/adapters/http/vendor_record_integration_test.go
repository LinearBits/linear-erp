//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	vendorsservice "github.com/LinearBits/linear-erp/internal/modules/vendors/service"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type recordedAudit struct{ items []audit.WorkItem }

func (r *recordedAudit) Submit(item audit.WorkItem) bool {
	r.items = append(r.items, item)
	return true
}
func (r *recordedAudit) Stats() audit.Stats { return audit.Stats{} }

// A supplier keeps its tax number, address and bank details over the API.
// Only a role with supplier bank rights reads or changes the bank details,
// the audit log records that they changed and not the numbers, and another
// company sees nothing of the supplier.
func TestVendorRecord_TaxAndBankDetails(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, otherCompanyID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Vendor record", "Vendor record")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, otherCompanyID, "Vendor record", "Vendor record other")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"vendors", "tax_zones"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE tenant_id = $1`, tenantID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	port := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	tx := typedrepo.NewTxManager(db)
	log := &recordedAudit{}
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	deps := depstest.Complete(pluginkit.ServiceDeps{
		Config: testutil.Config(), CRUD: port, Registry: registry, TxMgr: tx, DB: db, Audit: audit.NewWriterWithSink(log),
	})
	vendors := vendorsservice.New(deps)
	cfg := crud.EntityConfigFor("Vendor", "vendors")
	cfg.NormalizeCreate, cfg.NormalizeUpdate = vendors.NormalizeCreate, vendors.NormalizeUpdate
	reg := crud.NewServiceRegistry()
	reg.Register("Vendor", crud.NewCompositeServiceFromDeps(cfg, deps))
	entities := adaptershttp.NewEntityHandler(port, tx, nil, outbox.NewPostgresOutbox(db), authztest.RealAuthorizationPort()).WithRegistry(reg).Routes()
	call := func(role, company, method, path string, body map[string]any) (*httptest.ResponseRecorder, map[string]any) {
		t.Helper()
		scope := tenant.Scope{TenantID: tenantID, CompanyID: company, UserID: "it-" + role, Role: role}
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := platformhttp.WithClaimsForTest(tenant.WithScope(r.Context(), scope),
				&platformauth.Claims{UserID: scope.UserID, TenantID: tenantID, Role: role})
			entities.ServeHTTP(w, r.WithContext(c))
		})
		rec := doEntityRequestIT(t, h, method, path, body)
		var decoded struct {
			Data map[string]any `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
		return rec, decoded.Data
	}

	const iban = "EG380019000500000000263180002"
	rec, created := call("manager", companyID, http.MethodPost, "/Vendor/", map[string]any{
		"name": "Delta Foods", "currency": "EGP", "tax_id": "444-555", "registration_number": "CR 9", "address": "9 Factory Road",
		"city": "Giza", "country": "Egypt", "tax_treatment": "not_registered", "iban": "EG38 0019 0005 0000 0000 2631 8000 2", "bank_name": "NBE",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	id, _ := created["id"].(string)
	var stored struct{ taxID, city, treatment, iban string }
	if err := db.QueryRow(ctx, `SELECT tax_id, city, tax_treatment, iban FROM vendors WHERE id = $1`, id).
		Scan(&stored.taxID, &stored.city, &stored.treatment, &stored.iban); err != nil {
		t.Fatal(err)
	}
	if stored.taxID != "444-555" || stored.city != "Giza" || stored.treatment != "not_registered" || stored.iban != iban {
		t.Fatalf("stored = %+v", stored)
	}

	if rec, row := call("accountant", companyID, http.MethodGet, "/Vendor/"+id, nil); rec.Code != http.StatusOK || row["iban"] != iban {
		t.Fatalf("the accountant who pays reads the account: %d %v", rec.Code, row["iban"])
	}
	rec, row := call("inventory_manager", companyID, http.MethodGet, "/Vendor/"+id, nil)
	if rec.Code != http.StatusOK || row["tax_id"] != "444-555" || strings.Contains(rec.Body.String(), "EG38") || strings.Contains(rec.Body.String(), "NBE") {
		t.Fatalf("a stock manager reads the supplier without its bank details: %d %s", rec.Code, rec.Body.String())
	}
	for _, role := range []string{"inventory_manager", "accountant"} {
		if rec, _ := call(role, companyID, http.MethodPut, "/Vendor/"+id, map[string]any{"iban": "GB82WEST12345698765432"}); rec.Code != http.StatusForbidden {
			t.Fatalf("%s changed the bank details: %d %s", role, rec.Code, rec.Body.String())
		}
	}
	if rec, _ := call("inventory_manager", companyID, http.MethodPut, "/Vendor/"+id, map[string]any{"phone": "+20 100"}); rec.Code != http.StatusOK {
		t.Fatalf("a stock manager keeps the rest of the supplier: %d %s", rec.Code, rec.Body.String())
	}
	if rec, _ := call("manager", companyID, http.MethodPut, "/Vendor/"+id, map[string]any{"iban": "EG380019000500000000263180020"}); rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a mistyped IBAN was accepted: %d %s", rec.Code, rec.Body.String())
	}

	log.items = nil
	if rec, _ := call("manager", companyID, http.MethodPut, "/Vendor/"+id, map[string]any{"iban": "GB82WEST12345698765432"}); rec.Code != http.StatusOK {
		t.Fatalf("a manager changes the bank details: %d %s", rec.Code, rec.Body.String())
	}
	if len(log.items) == 0 {
		t.Fatal("the bank change was not audited")
	}
	entry, err := json.Marshal(log.items[len(log.items)-1])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(entry), `"iban"`) || strings.Contains(string(entry), "GB82WEST") || strings.Contains(string(entry), "EG38") {
		t.Fatalf("the audit entry must name the changed field and not its value: %s", entry)
	}

	if rec, _ := call("manager", otherCompanyID, http.MethodGet, "/Vendor/"+id, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("another company read the supplier: %d %s", rec.Code, rec.Body.String())
	}
}
