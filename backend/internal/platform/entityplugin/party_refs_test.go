package entityplugin

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// companyDirectory answers as the tenant- and company-scoped repository does:
// only this company's employees and role holders exist for it.
type companyDirectory struct {
	employees map[string]bool
	users     map[string]bool
	rows      map[string]map[string]any
}

func (d companyDirectory) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if entity == "Employee" {
		if d.employees[id] {
			return map[string]any{"id": id}, nil
		}
		return nil, apperr.NotFound("Employee", id)
	}
	if row, ok := d.rows[id]; ok {
		return row, nil
	}
	return nil, apperr.NotFound(entity, id)
}

func (d companyDirectory) List(_ context.Context, _ string, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	id, _ := filters["auth_user_id"].(string)
	if d.users[id] {
		return []map[string]any{{"auth_user_id": id}}, 1, nil
	}
	return nil, 0, nil
}

func TestPartyRefsAreCheckedWhenSetOrChanged(t *testing.T) {
	dir := companyDirectory{
		employees: map[string]bool{"emp-1": true},
		users:     map[string]bool{"user-1": true},
		rows:      map[string]map[string]any{"tk-1": {"id": "tk-1", "assigned_to_id": "user-gone", "staff_id": "emp-gone"}},
	}
	ctx := context.Background()
	var ran []string
	cfg := crud.EntityConfig{
		BeforeCreate: func(context.Context, map[string]any) error { ran = append(ran, "create"); return nil },
		BeforeUpdate: func(context.Context, string, map[string]any) error { ran = append(ran, "update"); return nil },
	}
	withPartyRefs(dir, "Ticket",
		PartyRef{Field: "assigned_to_id", Kind: PartyUser, Label: "assignee"},
		PartyRef{Field: "staff_id", Kind: PartyEmployee, Label: "staff member"},
	)(&cfg)

	refused := func(err error) bool { return apperr.HTTPStatus(err) == 422 }
	if err := cfg.BeforeCreate(ctx, map[string]any{"subject": "x"}); err != nil {
		t.Fatalf("no reference set: %v", err)
	}
	if err := cfg.BeforeCreate(ctx, map[string]any{"assigned_to_id": "user-1", "staff_id": "emp-1"}); err != nil {
		t.Fatalf("people of the company: %v", err)
	}
	for _, bad := range []map[string]any{{"assigned_to_id": "user-of-another-tenant"}, {"staff_id": "emp-of-another-company"}, {"staff_id": "user-1"}} {
		if err := cfg.BeforeCreate(ctx, bad); !refused(err) {
			t.Errorf("%v was stored: %v", bad, err)
		}
	}
	// Update: an unchanged reference to someone who has left is not re-checked.
	if err := cfg.BeforeUpdate(ctx, "tk-1", map[string]any{"subject": "y", "assigned_to_id": "user-gone", "staff_id": "emp-gone"}); err != nil {
		t.Fatalf("unchanged references must not block an edit: %v", err)
	}
	if err := cfg.BeforeUpdate(ctx, "tk-1", map[string]any{"assigned_to_id": "nobody"}); !refused(err) {
		t.Fatalf("reassigning to an unknown user: %v", err)
	}
	if err := cfg.BeforeUpdate(ctx, "tk-1", map[string]any{"assigned_to_id": "user-1"}); err != nil {
		t.Fatalf("reassigning to a company user: %v", err)
	}
	if len(ran) == 0 || ran[0] != "create" {
		t.Fatalf("the entity's own hooks must still run first: %v", ran)
	}
}
