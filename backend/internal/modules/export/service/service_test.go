package service

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/export/types"
	"github.com/LinearBits/linear-erp/internal/pkg/csvcell"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

var _ plugincaps.CRUDPort = (*mockExportRepo)(nil)

// exportTestDeps builds complete deps over the CRUDPort stub.
func exportTestDeps(repo plugincaps.CRUDPort) pluginkit.ServiceDeps {
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, readAllAuthz{})
	return depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: reg})
}

// readAllAuthz lets every field through (the no-auth fallback fails closed).
type readAllAuthz struct{ authztest.DenyAll }

func (readAllAuthz) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	return item
}

func TestExportCSV_EmptyList(t *testing.T) {
	repo := &mockExportRepo{}
	svc := NewService(exportTestDeps(repo), 0)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	var buf bytes.Buffer
	err := svc.ExportCSV(ctx, "Product", nil, nil, &buf)
	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	if buf.Len() != 0 {
		t.Errorf("expected empty output, got %q", buf.String())
	}
}

func TestExportCSV_OneBatch(t *testing.T) {
	repo := &mockExportRepo{
		listFunc: func(_ context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
			if filters["__full_row"] != true {
				t.Fatal("CSV export requested a lean list row")
			}
			if offset > 0 {
				return nil, 1, nil
			}
			return []map[string]any{
				{"id": "p1", "name": "Widget", "sku": "W1"},
			}, 1, nil
		},
	}
	svc := NewService(exportTestDeps(repo), 0)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	var buf bytes.Buffer
	err := svc.ExportCSV(ctx, "Product", nil, nil, &buf)
	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "id,name,sku") {
		t.Errorf("expected header row, got %q", out)
	}
	if !strings.Contains(out, "p1,Widget,W1") {
		t.Errorf("expected data row, got %q", out)
	}
}

func TestExportCSV_MaxRowsCap(t *testing.T) {
	repo := &mockExportRepo{
		listFunc: func(_ context.Context, _ string, _ map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
			return []map[string]any{
				{"id": "1"}, {"id": "2"}, {"id": "3"},
			}, 10, nil
		},
	}
	svc := NewService(exportTestDeps(repo), 2)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	var buf bytes.Buffer
	err := svc.ExportCSV(ctx, "Product", nil, []string{"id"}, &buf)
	if !errors.Is(err, types.ErrTooManyRows) {
		t.Fatalf("ExportCSV: %v, want row limit error", err)
	}
	out := buf.String()
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 3 || lines[0] != csvcell.BOM+"id" || lines[1] != "1" || lines[2] != "2" {
		t.Fatalf("expected header + 2 rows, got %q", out)
	}
}

func TestTrimExportBatch(t *testing.T) {
	items := []map[string]any{{"id": "1"}, {"id": "2"}, {"id": "3"}}
	trimmed, total := trimExportBatch(items, 0, 2)
	if len(trimmed) != 2 || total != 2 {
		t.Fatalf("trimmed=%d total=%d", len(trimmed), total)
	}
}

func TestExportCSV_ListError(t *testing.T) {
	listErr := errors.New("db error")
	repo := &mockExportRepo{
		listFunc: func(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
			return nil, 0, listErr
		},
	}
	svc := NewService(exportTestDeps(repo), 0)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	var buf bytes.Buffer
	err := svc.ExportCSV(ctx, "Product", nil, nil, &buf)
	if err == nil || !errors.Is(err, listErr) {
		t.Errorf("expected list error, got %v", err)
	}
}

// Contact data is exported (field permissions decide what a role reads);
// credential hashes never are.
func TestExportCSV_KeepsContactsDropsCredentials(t *testing.T) {
	repo := &mockExportRepo{
		listFunc: func(_ context.Context, _ string, _ map[string]any, _, offset int32) ([]map[string]any, int64, error) {
			if offset > 0 {
				return nil, 1, nil
			}
			return []map[string]any{{"id": "c1", "email": "amal@example.com", "phone": "+20 100", "password_hash": "$2a$secret"}}, 1, nil
		},
	}
	svc := NewService(exportTestDeps(repo), 0)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	var buf bytes.Buffer
	if err := svc.ExportCSV(ctx, "Customer", nil, nil, &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "amal@example.com") || !strings.Contains(out, "+20 100") || strings.Contains(out, "secret") || strings.Contains(out, "password_hash") {
		t.Fatalf("export = %q", out)
	}
}

// Rows beyond the limit fail the export instead of truncating it silently;
// exactly the limit is complete.
func TestExportCSV_RowLimit(t *testing.T) {
	rows := func(total int32) *mockExportRepo {
		return &mockExportRepo{
			listFunc: func(_ context.Context, _ string, _ map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
				var out []map[string]any
				for i := offset; i < offset+limit && i < total; i++ {
					out = append(out, map[string]any{"id": i})
				}
				return out, int64(total), nil
			},
		}
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	var buf bytes.Buffer
	if err := NewService(exportTestDeps(rows(500)), 500).ExportCSV(ctx, "Product", nil, nil, &buf); err != nil {
		t.Fatalf("exactly the limit: %v", err)
	}
	if err := NewService(exportTestDeps(rows(501)), 500).ExportCSV(ctx, "Product", nil, nil, &buf); !errors.Is(err, types.ErrTooManyRows) {
		t.Fatalf("over the limit: err = %v", err)
	}
	// EXPORT_MAX_ROWS=0 is unlimited.
	if err := NewService(exportTestDeps(rows(10_001)), 0).ExportCSV(ctx, "Product", nil, nil, &buf); err != nil {
		t.Fatalf("no limit: %v", err)
	}
	if _, limit, err := NewService(exportTestDeps(rows(1)), 0).Count(ctx, "Product", nil); err != nil || limit != 0 {
		t.Fatalf("no limit: limit = %d, err = %v", limit, err)
	}
}
