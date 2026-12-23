package service

import (
	"context"
	"encoding/json"
	"testing"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// The person who raised a request neither approves nor rejects it; someone
// else does.
func TestRmaCreatorCannotDecideOwnRequest(t *testing.T) {
	for _, tc := range []struct {
		fn      string
		payload string
	}{
		{"approveRmaRequest", `{"id":"rma-1"}`},
		{"rejectRmaRequest", `{"id":"rma-1","reason":"Out of warranty"}`},
	} {
		deps, repo := depstest.Stored(t, rmatypes.EntityRmaRequest, map[string]any{
			"id": "rma-1", "reason": "Broken", "status": "submitted", "created_by_id": "u-clerk",
		})
		repo.Seed(rmatypes.EntityRmaItem, map[string]any{"id": "i1", "rma_request_id": "rma-1", "product_id": "p1", "quantity": 1})
		reg := functions.NewRegistry()
		RegisterFunctions(reg, New(deps))
		own := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u-clerk"})
		if _, err := reg.Dispatch(own, tc.fn, json.RawMessage(tc.payload)); !apperr.IsForbidden(err) {
			t.Fatalf("%s by the creator = %v, want forbidden", tc.fn, err)
		}
		other := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u-manager"})
		if _, err := reg.Dispatch(other, tc.fn, json.RawMessage(tc.payload)); err != nil {
			t.Fatalf("%s by someone else: %v", tc.fn, err)
		}
	}
}

type otherReviewers struct {
	plugincaps.AuthorizationPort
	count int
}

func (o otherReviewers) CountCompanyApprovers(_ context.Context, req plugincaps.AuthorizeRequest, _ int) (int, error) {
	if req.Resource != "rmarequest" || req.UserID != "u-owner" {
		return 1, nil
	}
	return o.count, nil
}

// The owner of a one-person shop decides the request they raised; with a
// colleague who could, that colleague does.
func TestRmaOnlyAdministratorDecidesOwnRequest(t *testing.T) {
	for others, refused := range map[int]bool{0: false, 1: true} {
		for _, verb := range []string{"approve", "reject"} {
			deps, _ := depstest.Stored(t, rmatypes.EntityRmaRequest)
			svc := New(deps)
			svc.authz = otherReviewers{count: others}
			owner := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-owner", Role: "company_admin"})
			err := svc.refuseOwnRmaDecision(owner, map[string]any{"created_by_id": "u-owner"}, verb)
			if apperr.IsForbidden(err) != refused || (!refused && err != nil) {
				t.Errorf("%s with %d others = %v", verb, others, err)
			}
		}
	}
}

// A decided request keeps its customer and reason; an undecided one may change
// them, and a decided one may be resent unchanged.
func TestRmaDecidedRequestHeaderIsReadOnly(t *testing.T) {
	ctx := context.Background()
	row := func(id, status string) map[string]any {
		return map[string]any{"id": id, "status": status, "reason": "Broken", "customer_id": "c1", "customer_name": "Ada"}
	}
	deps, _ := depstest.Stored(t, rmatypes.EntityRmaRequest,
		row("rma-submitted", "submitted"), row("rma-approved", "approved"), row("rma-rejected", "rejected"))
	svc := New(deps)
	for _, id := range []string{"rma-approved", "rma-rejected"} {
		for field, value := range map[string]any{"reason": "Changed my mind", "customer_id": "c2", "customer_name": "Bob"} {
			if err := svc.guardDecidedRequestHeader(ctx, id, map[string]any{field: value}); !apperr.IsConflict(err) {
				t.Fatalf("%s: changing %s = %v, want conflict", id, field, err)
			}
		}
		if err := svc.guardDecidedRequestHeader(ctx, id, map[string]any{"reason": " Broken ", "customer_id": "c1", "priority": "high"}); err != nil {
			t.Fatalf("%s: unchanged header refused: %v", id, err)
		}
	}
	if err := svc.guardDecidedRequestHeader(ctx, "rma-submitted", map[string]any{"reason": "Changed my mind", "customer_id": "c2"}); err != nil {
		t.Fatalf("a submitted request's header is editable: %v", err)
	}
}
