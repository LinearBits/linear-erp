package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The default zone taxes every sale and bill, and a zone's rates must not be
// left attached to nothing: neither zone can be deleted.
func TestRefuseDeletingZoneInUse(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("TaxZone", map[string]any{"id": "z-default", "tenant_id": "t1", "company_id": "c1", "name": "Standard", "is_default": true})
	mock.Seed("TaxZone", map[string]any{"id": "z-rates", "tenant_id": "t1", "company_id": "c1", "name": "Coast", "is_default": false})
	mock.Seed("TaxZone", map[string]any{"id": "z-empty", "tenant_id": "t1", "company_id": "c1", "name": "Unused", "is_default": false})
	mock.Seed("TaxRule", map[string]any{"id": "r1", "tenant_id": "t1", "company_id": "c1", "tax_zone_id": "z-rates", "name": "City tax", "rate": 1.0})
	repo := crud.NewCRUDPort(mock)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	for _, id := range []string{"z-default", "z-rates"} {
		if err := refuseDeletingZoneInUse(ctx, repo, id); !apperr.IsBadRequest(err) {
			t.Errorf("delete %s: got %v, want validation error", id, err)
		}
	}
	for _, id := range []string{"z-empty", "z-missing"} {
		if err := refuseDeletingZoneInUse(ctx, repo, id); err != nil {
			t.Errorf("delete %s: %v", id, err)
		}
	}
}

func TestDefaultTaxZoneCanOnlyBeReplacedByAnActiveZone(t *testing.T) {
	svc, port := newTaxEntryTestService(t)
	ctx := testutil.AdminContext(t)
	for _, row := range []map[string]any{
		{"id": "default", "name": "Standard", "status": "active", "is_default": true},
		{"id": "inactive", "name": "Inactive zone", "status": "inactive"},
		{"id": "new", "name": "Replacement zone", "status": "active"},
	} {
		if _, err := port.Create(ctx, "TaxZone", row); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		id    string
		patch map[string]any
	}{
		{"default", map[string]any{"status": "inactive"}},
		{"default", map[string]any{"is_default": false}},
		{"inactive", map[string]any{"is_default": true}},
	} {
		if _, err := svc.Update(ctx, tc.id, tc.patch); !apperr.IsBadRequest(err) {
			t.Errorf("update %s %#v: got %v, want validation error", tc.id, tc.patch, err)
		}
	}
	if _, err := svc.Create(ctx, map[string]any{"name": "Disabled", "status": "inactive", "is_default": true}); !apperr.IsBadRequest(err) {
		t.Errorf("create inactive default: got %v, want validation error", err)
	}
	if _, err := svc.Update(ctx, "new", map[string]any{"is_default": true}); err != nil {
		t.Fatal(err)
	}
	old, err := svc.Get(ctx, "default")
	if err != nil || old["is_default"] != false {
		t.Fatalf("former default = %#v, %v", old, err)
	}
	if _, err := svc.Update(ctx, "default", map[string]any{"status": "inactive"}); err != nil {
		t.Fatal(err)
	}
}
