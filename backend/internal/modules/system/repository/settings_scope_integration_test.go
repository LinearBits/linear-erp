//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	systemtypes "github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSystemSettingScopeAndMappingOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)
	repo := NewRepository(pool)
	tenantID, companyA, companyB := uuid.NewString(), "co-"+uuid.NewString(), "co-"+uuid.NewString()
	if _, err := tx.Exec(ctx, `INSERT INTO tenants (id,name) VALUES ($1::uuid,'Setting Tenant')`, tenantID); err != nil {
		t.Fatal(err)
	}
	for _, companyID := range []string{companyA, companyB} {
		if _, err := tx.Exec(ctx, `INSERT INTO companies (id,tenant_id,name,currency) VALUES ($1,$2::uuid,$1,'EGP')`, companyID, tenantID); err != nil {
			t.Fatal(err)
		}
	}

	setting := systemtypes.SystemSettings{
		BaseModel: store.BaseModel{ID: uuid.NewString(), TenantID: tenantID, CompanyID: companyA},
		Category:  "general",
		Key:       "theme",
		Value:     json.RawMessage(`{"dark":true}`),
	}
	if err := repo.SetSetting(ctx, &setting); err != nil {
		t.Fatal(err)
	}
	items, err := repo.GetSettings(ctx, tenantID, companyA, "general")
	if err != nil || len(items) != 1 || items[0].Key != "theme" || string(items[0].Value) != `{"dark": true}` {
		t.Fatalf("typed settings=%+v err=%v", items, err)
	}
	setting.Value = json.RawMessage(`{"dark":false}`)
	if err := repo.SetSetting(ctx, &setting); err != nil {
		t.Fatalf("owner update: %v", err)
	}
	items, err = repo.GetSettings(ctx, tenantID, companyA, "general")
	if err != nil || len(items) != 1 || string(items[0].Value) != `{"dark": false}` {
		t.Fatalf("updated value=%+v err=%v", items, err)
	}

	expectFailure := func(label string, candidate systemtypes.SystemSettings) {
		t.Helper()
		savepoint, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = savepoint.Rollback(context.Background()) }()
		if err := repo.SetSetting(db.ContextWithTx(ctx, savepoint), &candidate); err == nil {
			t.Fatalf("%s unexpectedly succeeded", label)
		}
	}
	otherCompanyID := setting
	otherCompanyID.CompanyID = companyB
	expectFailure("cross-company ID", otherCompanyID)
	otherKey := setting
	otherKey.Key = "currency"
	expectFailure("changed key on same ID", otherKey)
	duplicateKey := setting
	duplicateKey.ID = uuid.NewString()
	expectFailure("duplicate active key", duplicateKey)

	otherCompany := setting
	otherCompany.ID = uuid.NewString()
	otherCompany.CompanyID = companyB
	if err := repo.SetSetting(ctx, &otherCompany); err != nil {
		t.Fatalf("same key in another company: %v", err)
	}
	otherCategory := setting
	otherCategory.ID = uuid.NewString()
	otherCategory.Category = "appearance"
	if err := repo.SetSetting(ctx, &otherCategory); err != nil {
		t.Fatalf("same key in another category: %v", err)
	}
	tenantWide := setting
	tenantWide.ID = uuid.NewString()
	tenantWide.CompanyID = ""
	if err := repo.SetSetting(ctx, &tenantWide); err != nil {
		t.Fatalf("tenant-wide key: %v", err)
	}
	global := setting
	global.ID = uuid.NewString()
	global.TenantID, global.CompanyID = "", ""
	if err := repo.SetSetting(ctx, &global); err != nil {
		t.Fatalf("global key: %v", err)
	}
}
