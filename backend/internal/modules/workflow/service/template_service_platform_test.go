package service

import (
	"context"
	"encoding/json"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// platformLogicRepo records which write the service chose.
type platformLogicRepo struct {
	TemplateRepository
	stored  *wftypes.PlatformLogicTemplate
	created []wftypes.PlatformLogicTemplate
	updated []wftypes.PlatformLogicTemplate
	taken   bool
}

func (r *platformLogicRepo) GetPlatformLogicTemplate(context.Context, string) (*wftypes.PlatformLogicTemplate, error) {
	cp := *r.stored
	return &cp, nil
}

func (r *platformLogicRepo) CreatePlatformLogicTemplate(_ context.Context, t *wftypes.PlatformLogicTemplate) error {
	if r.taken {
		return apperr.Conflict("a default platform template for logic key already exists")
	}
	r.created = append(r.created, *t)
	return nil
}

func (r *platformLogicRepo) UpdatePlatformLogicTemplate(_ context.Context, t *wftypes.PlatformLogicTemplate) error {
	r.updated = append(r.updated, *t)
	return nil
}

func allowTemplateWrites(t *testing.T) {
	t.Helper()
	previous := authz.Load()
	SetAuthorizationPort(allowTemplateAuthorization{})
	t.Cleanup(func() { authz.Store(previous) })
}

// A default template has no variant key, which the table's unique key cannot
// match on, so an update that re-inserts the row always failed on the primary key.
func TestUpdatePlatformLogicTemplate_UpdatesTheDefaultTemplateInPlace(t *testing.T) {
	allowTemplateWrites(t)
	repo := &platformLogicRepo{stored: &wftypes.PlatformLogicTemplate{
		ID: "tpl-1", LogicKey: "pricing.resolve", Name: "Pricing", Representation: "hybrid",
		TableContent: json.RawMessage(`{"nodes":[1]}`), Version: 3, Status: "published",
	}}
	ts := NewTemplateService(repo, nil, nil)

	got, err := ts.UpdatePlatformLogicTemplate(context.Background(), "tpl-1", UpsertPlatformLogicTemplateRequest{Name: "Pricing v2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.created) != 0 || len(repo.updated) != 1 {
		t.Fatalf("an update must not create: created=%d updated=%d", len(repo.created), len(repo.updated))
	}
	written := repo.updated[0]
	if written.ID != "tpl-1" || written.VariantKey != "" || written.Name != "Pricing v2" || written.Version != 4 {
		t.Fatalf("written=%+v", written)
	}
	if string(written.TableContent) != `{"nodes":[1]}` || written.Representation != "hybrid" {
		t.Fatalf("members the request leaves out keep their value: %+v", written)
	}
	if got.Name != "Pricing v2" {
		t.Fatalf("got=%+v", got)
	}
}

// platformWorkflowRepo holds one platform workflow template and records the write.
type platformWorkflowRepo struct {
	TemplateRepository
	stored  wftypes.PlatformWorkflowTemplate
	written []wftypes.PlatformWorkflowTemplate
}

func (r *platformWorkflowRepo) GetPlatformWorkflowTemplate(context.Context, string) (*wftypes.PlatformWorkflowTemplate, error) {
	cp := r.stored
	return &cp, nil
}

func (r *platformWorkflowRepo) UpsertPlatformWorkflowTemplate(_ context.Context, t *wftypes.PlatformWorkflowTemplate) error {
	r.written = append(r.written, *t)
	return nil
}

// An emptied description or trigger was read as "not sent" and kept, so the
// edit form could never clear either.
func TestUpdatePlatformWorkflowTemplate_ClearsWhatIsSentEmpty(t *testing.T) {
	allowTemplateWrites(t)
	stored := wftypes.PlatformWorkflowTemplate{
		ID: "tpl-1", TemplateKey: "stock-low-reorder", Name: "Reorder", Description: "Reorders low stock",
		Icon: "Workflow", Tags: []string{"inventory"}, Trigger: "stock.low", Category: "automation",
		Data: json.RawMessage(`{"nodes":[1]}`), Version: 2, Status: "draft",
	}
	update := func(body string) wftypes.PlatformWorkflowTemplate {
		t.Helper()
		repo := &platformWorkflowRepo{stored: stored}
		var req UpsertPlatformWorkflowTemplateRequest
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatal(err)
		}
		if _, err := NewTemplateService(repo, nil, nil).UpdatePlatformWorkflowTemplate(context.Background(), "tpl-1", req); err != nil {
			t.Fatal(err)
		}
		if len(repo.written) != 1 {
			t.Fatalf("writes = %d, want 1", len(repo.written))
		}
		return repo.written[0]
	}

	cleared := update(`{"name":"Reorder","description":"","trigger":""}`)
	if cleared.Description != "" || cleared.Trigger != "" {
		t.Fatalf("description %q and trigger %q were sent empty and must be cleared", cleared.Description, cleared.Trigger)
	}
	if cleared.Icon != "Workflow" || len(cleared.Tags) != 1 || cleared.Category != "automation" || string(cleared.Data) != `{"nodes":[1]}` {
		t.Fatalf("members the request leaves out keep their value: %+v", cleared)
	}

	kept := update(`{"name":"Reorder v2"}`)
	if kept.Name != "Reorder v2" || kept.Description != "Reorders low stock" || kept.Trigger != "stock.low" {
		t.Fatalf("a description and trigger left out keep their value: %+v", kept)
	}
}

// What tenants get is the published revision. A revision of a template without
// a description or trigger records that, so a later edit of the row that
// nobody approved must not show through.
func TestApplyPlatformWorkflowTemplateSnapshot_EmptyDescriptionAndTriggerAreWhatWasApproved(t *testing.T) {
	published := platformWorkflowTemplateSnapshot(&wftypes.PlatformWorkflowTemplate{
		TemplateKey: "order-flow", Name: "Order", Data: json.RawMessage(`{"nodes":[]}`),
	})
	raw, err := json.Marshal(published)
	if err != nil {
		t.Fatal(err)
	}
	row := &wftypes.PlatformWorkflowTemplate{Name: "Order", Description: "pending edit", Trigger: "order.created", Icon: "box"}
	if err := applyPlatformWorkflowTemplateSnapshot(row, raw); err != nil {
		t.Fatal(err)
	}
	if row.Description != "" || row.Trigger != "" {
		t.Fatalf("the unapproved description %q / trigger %q showed through the published revision", row.Description, row.Trigger)
	}
	if row.Icon != "box" {
		t.Fatalf("an icon the revision has none of keeps the row's: %+v", row)
	}

	// Content that does not name the two fields leaves them alone.
	row = &wftypes.PlatformWorkflowTemplate{Description: "kept", Trigger: "manual"}
	if err := applyPlatformWorkflowTemplateSnapshot(row, json.RawMessage(`{"name":"Order"}`)); err != nil {
		t.Fatal(err)
	}
	if row.Description != "kept" || row.Trigger != "manual" {
		t.Fatalf("got %+v", row)
	}
}

func TestCreatePlatformLogicTemplate_ExistingKeyIsAConflict(t *testing.T) {
	allowTemplateWrites(t)
	repo := &platformLogicRepo{taken: true}
	ts := NewTemplateService(repo, nil, nil)

	_, err := ts.CreatePlatformLogicTemplate(context.Background(), UpsertPlatformLogicTemplateRequest{LogicKey: "pricing.resolve", Name: "Pricing"})
	if apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("expected a conflict, got %v", err)
	}

	repo.taken = false
	created, err := ts.CreatePlatformLogicTemplate(context.Background(), UpsertPlatformLogicTemplateRequest{LogicKey: "pricing.resolve", Name: "Pricing"})
	if err != nil || len(repo.created) != 1 || created.Version != 1 || created.Status != "published" {
		t.Fatalf("created=%+v err=%v", created, err)
	}
}
