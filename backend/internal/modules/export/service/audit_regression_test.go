package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/export/types"
	"github.com/LinearBits/linear-erp/internal/pkg/csvcell"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestExportCSVPreservesTypedValues(t *testing.T) {
	repo := &mockExportRepo{listFunc: func(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
		return []map[string]any{{"amount": 12.5, "count": 3, "active": true, "date": time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC), "items": []string{"a", "b"}}}, 1, nil
	}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	var buf bytes.Buffer
	if err := NewService(exportTestDeps(repo), 0).ExportCSV(ctx, "Product", nil, []string{"amount", "count", "active", "date", "items"}, &buf); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != 2 || strings.Join(rows[1], "|") != `12.5|3|true|2026-10-02T00:00:00Z|["a","b"]` {
		t.Fatalf("rows = %v, err = %v", rows, err)
	}
}

func TestExportJSONRequestsCompleteRows(t *testing.T) {
	repo := &mockExportRepo{listFunc: func(_ context.Context, _ string, filters map[string]any, _, offset int32) ([]map[string]any, int64, error) {
		if offset > 0 {
			return nil, 1, nil
		}
		row := map[string]any{"id": "sale-1"}
		if filters["__full_row"] == true {
			row["request_hash"] = "hash-1"
		}
		return []map[string]any{row}, 1, nil
	}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	filters := map[string]any{"status": "completed"}
	var buf bytes.Buffer
	if err := NewService(exportTestDeps(repo), 0).ExportJSON(ctx, "Sale", filters, &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"request_hash":"hash-1"`) {
		t.Fatalf("JSON export omitted a stored sale field: %s", buf.String())
	}
	if len(filters) != 1 || filters["status"] != "completed" {
		t.Fatalf("export mutated caller filters: %v", filters)
	}
}

func TestExportNonAlignedRowLimitFailsIncompleteStream(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := &mockExportRepo{listFunc: func(_ context.Context, _ string, _ map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
		var rows []map[string]any
		for i := offset; i < offset+limit && i < 603; i++ {
			rows = append(rows, map[string]any{"id": i})
		}
		return rows, 603, nil
	}}
	svc := NewService(exportTestDeps(repo), 601)
	var buf bytes.Buffer
	if err := svc.ExportCSV(ctx, "Product", nil, nil, &buf); !errors.Is(err, types.ErrTooManyRows) {
		t.Fatalf("CSV returned success for incomplete export: %v", err)
	}
	buf.Reset()
	if err := svc.ExportJSON(ctx, "Product", nil, &buf); !errors.Is(err, types.ErrTooManyRows) || strings.HasSuffix(buf.String(), "]") {
		t.Fatalf("JSON returned success for incomplete export: %v", err)
	}
}

func TestCSVFormulaInjectionAfterLeadingWhitespace(t *testing.T) {
	for _, value := range []string{" =SUM(1,1)", "\n@SUM(1,1)", "\t +cmd", "\r\n-foo"} {
		if got := csvcell.Safe(value); got != "'"+value {
			t.Errorf("formula escaped to %q", got)
		}
	}
	if got := csvcell.Safe(" -12.5"); got != " -12.5" {
		t.Fatalf("numeric value corrupted: %q", got)
	}
}
