package service

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/industrypacks"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A pack's receipt template is the company's default when it has none, sits
// beside the default otherwise, and is created once per company.
func TestInstallPackReceiptTemplate(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)
	templates := newReceiptTemplateService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port}), port)
	thermal, ok := industrypacks.All().Bundle("doc.receipt.thermal")
	if !ok {
		t.Fatal("the packs have no thermal receipt")
	}
	a4, _ := industrypacks.All().Bundle("doc.receipt.a4")

	c1 := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	got, err := InstallPackReceiptTemplate(c1, templates, port, thermal)
	if err != nil || got.Status != industrypacks.StatusApplied {
		t.Fatalf("first install = %+v, %v", got, err)
	}
	rows, _, err := port.List(c1, "ReceiptTemplate", map[string]any{"company_id": "c1"}, 10, 0)
	if err != nil || len(rows) != 1 || rows[0]["is_default"] != true || rows[0]["paper_size"] != "80" || rows[0]["name"] != thermal.Name {
		t.Fatalf("templates = %+v, %v", rows, err)
	}
	if again, err := InstallPackReceiptTemplate(c1, templates, port, thermal); err != nil || again.Status != industrypacks.StatusAlreadyPresent {
		t.Fatalf("second install = %+v, %v", again, err)
	}
	if beside, err := InstallPackReceiptTemplate(c1, templates, port, a4); err != nil || beside.Status != industrypacks.StatusApplied {
		t.Fatalf("A4 install = %+v, %v", beside, err)
	}
	rows, _, _ = port.List(c1, "ReceiptTemplate", map[string]any{"company_id": "c1", "is_default": true}, 10, 0)
	if len(rows) != 1 || rows[0]["paper_size"] != "80" {
		t.Fatalf("the thermal receipt must stay the default: %+v", rows)
	}

	c2 := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c2"})
	if other, err := InstallPackReceiptTemplate(c2, templates, port, thermal); err != nil || other.Status != industrypacks.StatusApplied {
		t.Fatalf("another company's install = %+v, %v", other, err)
	}
	if _, err := InstallPackReceiptTemplate(context.Background(), templates, port, thermal); err == nil {
		t.Fatal("an install without a company must be refused")
	}
}

// racingTemplates loses the insert of a receipt template to a concurrent
// apply: that apply's copy lands first, and this insert hits its key.
type racingTemplates struct {
	crud.Service
	repo   *testutil.MockEntityRepository
	winner bool
}

func (r racingTemplates) Create(_ context.Context, data map[string]any) (map[string]any, error) {
	if r.winner {
		r.repo.Seed("ReceiptTemplate", data)
	}
	return nil, &pgconn.PgError{Code: "23505", ConstraintName: "receipt_templates_pkey"}
}

// The company's copy that a concurrent apply created is already present; a
// key conflict without that copy is still an error.
func TestInstallPackReceiptTemplateLosingARace(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)
	templates := newReceiptTemplateService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port}), port)
	thermal, _ := industrypacks.All().Bundle("doc.receipt.thermal")
	c1 := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	got, err := InstallPackReceiptTemplate(c1, racingTemplates{Service: templates, repo: repo, winner: true}, port, thermal)
	if err != nil || got.Status != industrypacks.StatusAlreadyPresent {
		t.Fatalf("losing install = %+v, %v; want already present", got, err)
	}
	c2 := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c2"})
	if got, err := InstallPackReceiptTemplate(c2, racingTemplates{Service: templates, repo: repo}, port, thermal); err == nil {
		t.Fatalf("a conflict without the company's copy = %+v; want the error", got)
	}
}
