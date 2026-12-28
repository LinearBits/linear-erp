package workflow

import (
	"errors"
	"testing"
	"time"

	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestWorkflowFromDecisionTable(t *testing.T) {
	ts := time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC)
	wf := WorkflowFromDecisionTable(decisiontable.DecisionTable{
		ID:          "dt-noor-pos_checkout_validate",
		LogicKey:    "pos.checkout.validate",
		Name:        "Pos Checkout Validate",
		Description: "Company override",
		DraftStatus: "published",
		TenantID:    "tenant-1",
		CompanyID:   "company-1",
		CreatedAt:   ts,
		UpdatedAt:   ts,
	})
	if wf.ID != "dt-noor-pos_checkout_validate" {
		t.Fatalf("id = %q", wf.ID)
	}
	if wf.Kind != "logic" || wf.Representation != "table_only" || wf.Trigger != "logic" {
		t.Fatalf("got kind=%q representation=%q trigger=%q", wf.Kind, wf.Representation, wf.Trigger)
	}
	if wf.LogicKey != "pos.checkout.validate" || wf.Status != "published" {
		t.Fatalf("got logicKey=%q status=%q", wf.LogicKey, wf.Status)
	}
	if wf.Name != "Pos Checkout Validate" {
		t.Fatalf("name = %q", wf.Name)
	}
	if !wf.IsTableOnly() {
		t.Fatal("projected decision table must be table-only")
	}
	if wf.TenantID != "tenant-1" || wf.CompanyID != "company-1" {
		t.Fatalf("scope tenant=%q company=%q", wf.TenantID, wf.CompanyID)
	}

	fallback := WorkflowFromDecisionTable(decisiontable.DecisionTable{LogicKey: "sales.discount_approval"})
	if fallback.Name != "sales.discount_approval" {
		t.Fatalf("name fallback = %q", fallback.Name)
	}
	if fallback.Status != "draft" {
		t.Fatalf("empty draft status should become draft, got %q", fallback.Status)
	}
}

func TestWrapDecisionTableNotFound(t *testing.T) {
	missing := apperr.NotFoundMsg("workflow not found")
	if got := wrapDecisionTableNotFound(false, missing); !apperr.IsNotFound(got) {
		t.Fatalf("missing workflow should stay not-found, got %v", got)
	}
	got := wrapDecisionTableNotFound(true, missing)
	if apperr.IsNotFound(got) || !apperr.IsBadRequest(got) {
		t.Fatalf("decision table should become bad request, got %v", got)
	}
	if wrapDecisionTableNotFound(true, nil) != nil {
		t.Fatal("success should pass through")
	}
	other := errors.New("db down")
	if !errors.Is(wrapDecisionTableNotFound(true, other), other) {
		t.Fatal("non-not-found errors should pass through")
	}
}
