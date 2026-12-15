package vendors

import (
	"context"
	"testing"

	vendorsservice "github.com/LinearBits/linear-erp/internal/modules/vendors/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestVendorLookupPort_GetVendor(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Vendor", map[string]any{
		"id": "v-1", "name": "Acme Supply", "email": "buy@acme.test", "status": "active",
	})
	reg := pluginkit.NewServiceRegistry()

	port := NewVendorLookupPort(vendorsservice.New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock), Registry: reg})))
	info, err := port.GetVendor(context.Background(), "v-1")
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "Acme Supply" || !info.Active {
		t.Fatalf("info=%+v", info)
	}
}

// Archiving a vendor sets its archived flag and leaves its status: an
// archived vendor is not active, so no new order or RFQ goes to it.
func TestVendorLookupPort_ArchivedVendorIsNotActive(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Vendor", map[string]any{
		"id": "v-old", "name": "Old Supply", "status": "active", "archived": true,
	})
	port := NewVendorLookupPort(vendorsservice.New(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(mock), Registry: pluginkit.NewServiceRegistry(),
	})))
	info, err := port.GetVendor(context.Background(), "v-old")
	if err != nil {
		t.Fatal(err)
	}
	if info.Active || info.Status != "active" {
		t.Fatalf("archived vendor info = %+v, want status active but not Active", info)
	}
}

func TestVendorLookupPort_GetVendorValidation(t *testing.T) {
	port := NewVendorLookupPort(vendorsservice.New(depstest.Complete(pluginkit.ServiceDeps{})))
	if _, err := port.GetVendor(context.Background(), ""); err == nil {
		t.Fatal("expected validation error for empty vendor_id")
	}
}

func TestVendorLookupPort_GetVendorNotFound(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	reg := pluginkit.NewServiceRegistry()
	port := NewVendorLookupPort(vendorsservice.New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock), Registry: reg})))
	_, err := port.GetVendor(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected not found error")
	}
	if !apperr.IsNotFound(err) {
		t.Fatalf("expected not found, got %v", err)
	}
}
