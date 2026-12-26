package service

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type exportDenyDeleteAuthz struct{ authztest.DenyAll }

func (exportDenyDeleteAuthz) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	return item
}

func (exportDenyDeleteAuthz) CheckPermission(_ context.Context, _, action string) error {
	if action == plugincaps.ActionDelete {
		return apperr.Forbidden("no delete")
	}
	return nil
}

func TestExportScopeFiltersRejectDangerousFilters(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, exportDenyDeleteAuthz{})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: &mockExportRepo{}, Registry: reg}), 0).(*Service)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "viewer"})

	for name, filters := range map[string]map[string]any{
		"internal key":        {"__full_row": false},
		"json arrow":          {"raw_payload->>'secret'": "x"},
		"json hash arrow":     {"raw_payload#>>'{a,b}'": "x"},
		"include_deleted":     {"include_deleted": true},
		"only_deleted":        {"only_deleted": true},
		"unindexed filter":    {"unindexed_secret_column": "x"},
		"unknown custom key":  {customfields.Prefix + "hidden_bonus": "100"},
	} {
		if _, err := svc.scopeFilters(ctx, "Product", filters); err == nil {
			t.Errorf("%s: expected rejection, got nil", name)
		}
	}
}

func TestExportJSONStripsRestrictedCustomFields(t *testing.T) {
	repo := &mockExportRepo{
		listFunc: func(_ context.Context, _ string, _ map[string]any, _, offset int32) ([]map[string]any, int64, error) {
			if offset > 0 {
				return nil, 1, nil
			}
			return []map[string]any{
				{"id": "p1", "name": "Widget", customfields.Column: map[string]any{"secret_note": "classified"}},
			}, 1, nil
		},
	}
	svc := NewService(exportTestDeps(repo), 0)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	var buf bytes.Buffer
	if err := svc.ExportJSON(ctx, "Product", nil, &buf); err != nil {
		t.Fatalf("ExportJSON: %v", err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rows); err != nil {
		t.Fatalf("unmarshal: %v (%s)", err, buf.String())
	}
	if len(rows) != 1 || strings.Contains(buf.String(), "classified") {
		t.Fatalf("restricted custom field leaked in JSON export: %s", buf.String())
	}
}
