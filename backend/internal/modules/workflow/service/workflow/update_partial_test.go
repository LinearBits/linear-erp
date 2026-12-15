package workflowsvc

import (
	"context"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestUpdateWorkflow_PartialFieldsPreserveGraphAndAllowEmptyDescription(t *testing.T) {
	repo := newMemoryRepo()
	svc := New(Config{
		Repo:         repo,
		Crypto:       stubCrypto{},
		NotFound:     errMemoryNotFound,
		SyncTriggers: func(context.Context, *wftypes.Workflow) error { return nil },
	})
	// Plugin catalog lookup requires a UUID tenant id.
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "11111111-1111-1111-1111-111111111111",
		CompanyID: "22222222-2222-2222-2222-222222222222",
		UserID:    "u1",
		Role:      "admin",
	})

	nodes := []wftypes.Node{{ID: "n1", Type: "sticky-note", Name: "Start"}}
	edges := []wftypes.Edge{}
	version := time.Now().UTC().Truncate(time.Microsecond).Add(time.Minute)
	repo.workflows["wf-partial"] = &wftypes.Workflow{
		ID:          "wf-partial",
		Name:        "Original",
		Description: "Existing description",
		Trigger:     wftypes.TriggerManual,
		Enabled:     true,
		Nodes:       nodes,
		Edges:       edges,
		UpdatedAt:   version,
	}

	updated, err := svc.UpdateWorkflow(ctx, "wf-partial", wftypes.UpdateWorkflowRequest{
		Name:    "Renamed Only",
		Version: &version,
		// Trigger/Nodes/Edges omitted (zero values) must not wipe the graph.
	})
	if err != nil {
		t.Fatalf("UpdateWorkflow: %v", err)
	}
	if updated.Name != "Renamed Only" {
		t.Fatalf("name = %q, want Renamed Only", updated.Name)
	}
	if !updated.UpdatedAt.After(version) {
		t.Fatalf("updatedAt=%v did not advance beyond %v", updated.UpdatedAt, version)
	}
	if updated.Trigger != wftypes.TriggerManual {
		t.Fatalf("trigger = %q, want preserved manual", updated.Trigger)
	}
	if len(updated.Nodes) != 1 || updated.Nodes[0].ID != "n1" {
		t.Fatalf("nodes wiped: %+v", updated.Nodes)
	}

	stored, err := repo.GetWorkflow(ctx, "wf-partial")
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Nodes) != 1 || stored.Nodes[0].ID != "n1" {
		t.Fatalf("persisted nodes wiped: %+v", stored.Nodes)
	}
	if stored.Trigger != wftypes.TriggerManual {
		t.Fatalf("persisted trigger changed: %q", stored.Trigger)
	}
	if stored.Description != "Existing description" {
		t.Fatalf("omitted description changed: %q", stored.Description)
	}

	empty := ""
	cleared, err := svc.UpdateWorkflow(ctx, "wf-partial", wftypes.UpdateWorkflowRequest{
		Name:        "Renamed Only",
		Description: &empty,
		Version:     &updated.UpdatedAt,
	})
	if err != nil {
		t.Fatalf("clear description: %v", err)
	}
	if cleared.Description != "" {
		t.Fatalf("description was not cleared: %q", cleared.Description)
	}
	stored, err = repo.GetWorkflow(ctx, "wf-partial")
	if err != nil {
		t.Fatal(err)
	}
	if stored.Description != "" {
		t.Fatalf("persisted description was not cleared: %q", stored.Description)
	}
}

func TestUpdateWorkflow_RejectsStaleVersion(t *testing.T) {
	repo := newMemoryRepo()
	svc := New(Config{Repo: repo, Crypto: stubCrypto{}, NotFound: errMemoryNotFound})
	current := time.Now().UTC()
	stale := current.Add(-time.Minute)
	repo.workflows["wf-1"] = &wftypes.Workflow{ID: "wf-1", Name: "Current", UpdatedAt: current}

	_, err := svc.UpdateWorkflow(context.Background(), "wf-1", wftypes.UpdateWorkflowRequest{
		Name:    "Old tab",
		Version: &stale,
	})
	if !apperr.IsConflict(err) {
		t.Fatalf("expected conflict, got %v", err)
	}
	if repo.workflows["wf-1"].Name != "Current" {
		t.Fatal("stale update changed workflow")
	}
}
