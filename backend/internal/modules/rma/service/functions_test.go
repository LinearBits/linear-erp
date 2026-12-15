package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// dispatchRma runs fn with payload on a stored RMA request "rma-1" in status.
func dispatchRma(t *testing.T, ctx context.Context, status, fn string, payload map[string]any, withoutItems ...bool) (map[string]any, error) {
	t.Helper()
	deps, repo := depstest.Stored(t, "RmaRequest", map[string]any{"id": "rma-1", "reason": "Defective unit", "status": status})
	if len(withoutItems) == 0 {
		repo.Seed(rmatypes.EntityRmaItem, map[string]any{"id": "i1", "rma_request_id": "rma-1", "product_id": "p1", "quantity": 1})
	}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	body := map[string]any{"id": "rma-1"}
	for k, v := range payload {
		body[k] = v
	}
	raw, _ := json.Marshal(body)
	out, err := reg.Dispatch(ctx, fn, raw)
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return m, nil
}

func TestRegisterFunctions_submitRmaRequest(t *testing.T) {
	m, err := dispatchRma(t, context.Background(), "draft", "submitRmaRequest", nil)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if m["status"] != "submitted" || m["submitted_at"] == nil {
		t.Fatalf("unexpected result: %#v", m)
	}
}

func TestRegisterFunctions_approveRmaRequest_recordsApprover(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u-approver"})
	m, err := dispatchRma(t, ctx, "submitted", "approveRmaRequest", nil)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if m["status"] != "approved" || m["approved_at"] == nil || m["approved_by_id"] != "u-approver" {
		t.Fatalf("unexpected result: %#v", m)
	}
}

func TestRmaCannotSubmitOrApproveWithoutItems(t *testing.T) {
	for status, action := range map[string]string{"draft": "submitRmaRequest", "submitted": "approveRmaRequest"} {
		if _, err := dispatchRma(t, context.Background(), status, action, nil, true); err == nil || !strings.Contains(err.Error(), "at least one item") {
			t.Fatalf("%s with no items = %v", action, err)
		}
	}
}

func TestRegisterFunctions_rejectRmaRequest(t *testing.T) {
	m, err := dispatchRma(t, context.Background(), "submitted", "rejectRmaRequest", map[string]any{"reason": "Out of warranty"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if m["status"] != "rejected" || m["rejection_reason"] != "Out of warranty" || m["rejected_at"] == nil {
		t.Fatalf("unexpected result: %#v", m)
	}
}

func TestRegisterFunctions_rejectRmaRequest_rejectsDraft(t *testing.T) {
	if _, err := dispatchRma(t, context.Background(), "draft", "rejectRmaRequest", nil); err == nil {
		t.Fatal("expected validation error for draft RMA")
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	spec := rmatypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}

// A request is approved or rejected from its stored status: once rejected, it
// cannot be approved.
func TestRegisterFunctions_rmaReviewUsesStoredStatus(t *testing.T) {
	deps, repo := depstest.Stored(t, "RmaRequest", map[string]any{
		"id": "rma-1", "reason": "Broken", "status": "submitted",
	})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	ctx := context.Background()

	reject, _ := json.Marshal(rejectRmaRequestPayload{ID: "rma-1", Reason: "Out of warranty"})
	if _, err := reg.Dispatch(ctx, "rejectRmaRequest", reject); err != nil {
		t.Fatalf("reject: %v", err)
	}
	if _, err := reg.Dispatch(ctx, "approveRmaRequest", json.RawMessage(`{"id":"rma-1"}`)); err == nil {
		t.Fatal("a rejected request was approved")
	}
	rows, _, _ := repo.List(ctx, "RmaRequest", map[string]any{"id": "rma-1"}, 1, 0)
	if len(rows) != 1 || rows[0]["status"] != "rejected" || rows[0]["rejection_reason"] != "Out of warranty" {
		t.Fatalf("stored = %#v", rows)
	}
}
