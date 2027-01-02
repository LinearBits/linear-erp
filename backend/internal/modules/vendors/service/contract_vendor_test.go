package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func vendorsServiceWith(t *testing.T, vendors ...map[string]any) (*Service, *testutil.MockEntityRepository) {
	t.Helper()
	// The lifecycle functions lock and persist through the Vendor entity service.
	deps, repo := depstest.Stored(t, "Vendor", vendors...)
	return New(deps), repo
}

func TestNormalizeContract_VendorMustExist(t *testing.T) {
	svc, _ := vendorsServiceWith(t, map[string]any{"id": "v-1", "name": "Acme", "status": "active"})
	cases := []struct {
		name    string
		update  bool
		data    map[string]any
		wantErr string
	}{
		{name: "known vendor", data: map[string]any{"contract_number": "C-1", "vendor_id": "v-1"}},
		{name: "missing vendor on create", data: map[string]any{"contract_number": "C-1"}, wantErr: "choose the vendor"},
		{name: "unknown vendor", data: map[string]any{"contract_number": "C-1", "vendor_id": "v-404"}, wantErr: "vendor v-404 was not found"},
		{name: "update without vendor key", update: true, data: map[string]any{"description": "renewed"}},
		{name: "update clearing vendor", update: true, data: map[string]any{"vendor_id": ""}, wantErr: "choose the vendor"},
		{name: "update to unknown vendor", update: true, data: map[string]any{"vendor_id": "v-404"}, wantErr: "was not found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fn := svc.NormalizeContractCreate
			if tc.update {
				fn = svc.NormalizeContractUpdate
			}
			err := fn(context.Background(), tc.data)
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestActivateVendor_FromStoredStatus(t *testing.T) {
	svc, repo := vendorsServiceWith(t,
		map[string]any{"id": "v-1", "name": "Acme", "status": "suspended"},
		map[string]any{"id": "v-2", "name": "Old", "status": "archived"},
	)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)
	raw, _ := json.Marshal(map[string]any{"id": "v-1"})
	if _, err := reg.Dispatch(context.Background(), "activateVendor", raw); err != nil {
		t.Fatalf("reactivate suspended vendor: %v", err)
	}
	if v, _ := crud.NewCRUDPort(repo).Get(context.Background(), "Vendor", "v-1"); v["status"] != "active" {
		t.Fatalf("status = %v", v["status"])
	}
	raw, _ = json.Marshal(map[string]any{"id": "v-2"})
	if _, err := reg.Dispatch(context.Background(), "activateVendor", raw); err == nil {
		t.Fatal("an archived vendor must not be activated")
	}
}

func TestArchivedFlagBlocksActivateAndSuspendRegardlessOfStatus(t *testing.T) {
	svc, _ := vendorsServiceWith(t,
		map[string]any{"id": "v-arch-inactive", "name": "Old Inactive", "status": "inactive", "archived": true},
		map[string]any{"id": "v-arch-active", "name": "Old Active", "status": "active", "archived": true},
	)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)
	for fn, id := range map[string]string{
		"activateVendor": "v-arch-inactive",
		"suspendVendor":  "v-arch-active",
	} {
		raw, _ := json.Marshal(map[string]any{"id": id})
		err := func() error {
			_, e := reg.Dispatch(context.Background(), fn, raw)
			return e
		}()
		if err == nil || !strings.Contains(err.Error(), "restore it first") {
			t.Fatalf("%s on archived %s = %v, want archived restore error", fn, id, err)
		}
	}
}
