package service

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/csvcell"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type scopedAuthz struct {
	authztest.DenyAll
	entity string
}

func (a *scopedAuthz) ApplyDataScopeToFilters(_ context.Context, entity string, filters map[string]any) map[string]any {
	a.entity = entity
	filters["created_by"] = "u-own"
	return filters
}

func (a *scopedAuthz) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	out := make(map[string]any, len(item))
	for k, v := range item {
		if k != "cost_price" {
			out[k] = v
		}
	}
	return out
}

func TestExportCSV_AppliesDataScopeAndFieldPermissions(t *testing.T) {
	var seen map[string]any
	repo := &mockExportRepo{
		listFunc: func(_ context.Context, _ string, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
			seen = filters
			return []map[string]any{{"id": "p1", "name": "Widget", "cost_price": 4.5}}, 1, nil
		},
	}
	authz := &scopedAuthz{}
	svc := &Service{repo: repo, authz: authz, maxRows: 10}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-own"})
	var buf bytes.Buffer
	if err := svc.ExportCSV(ctx, "Product", map[string]any{"company_id": "c1"}, []string{"id", "name", "cost_price"}, &buf); err != nil {
		t.Fatal(err)
	}
	if seen["created_by"] != "u-own" || seen["tenant_id"] != "t1" {
		t.Fatalf("filters = %v, want data scope and tenant applied", seen)
	}
	if strings.Contains(buf.String(), "cost_price") || strings.Contains(buf.String(), "4.5") {
		t.Fatalf("read-restricted field exported: %q", buf.String())
	}

	buf.Reset()
	if err := svc.ExportJSON(ctx, "Product", nil, &buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "cost_price") {
		t.Fatalf("read-restricted field exported as JSON: %q", buf.String())
	}
}

func TestExportCSV_NeutralisesFormulaCells(t *testing.T) {
	repo := &mockExportRepo{
		listFunc: func(_ context.Context, _ string, _ map[string]any, _, offset int32) ([]map[string]any, int64, error) {
			if offset > 0 {
				return nil, 0, nil
			}
			return []map[string]any{{"id": "1", "name": `=HYPERLINK("http://x","y")`, "note": "@SUM(A1)", "qty": "-12.5"}}, 1, nil
		},
	}
	svc := &Service{repo: repo, authz: readAllAuthz{}, maxRows: 10}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	var buf bytes.Buffer
	if err := svc.ExportCSV(ctx, "Product", nil, []string{"name", "note", "qty"}, &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, `"'=HYPERLINK(""http://x"",""y"")"`) || !strings.Contains(out, "'@SUM(A1)") {
		t.Fatalf("formula cells not neutralised: %q", out)
	}
	if !strings.Contains(out, ",-12.5") {
		t.Fatalf("plain negative number altered: %q", out)
	}
}

func TestCSVSafeCell(t *testing.T) {
	cases := map[string]string{
		"":        "",
		"Widget":  "Widget",
		"=1+1":    "'=1+1",
		"+201234": "+201234",
		"+20 12":  "'+20 12",
		"-":       "'-",
		"\t=cmd":  "'\t=cmd",
	}
	for in, want := range cases {
		if got := csvcell.Safe(in); got != want {
			t.Errorf("csvcell.Safe(%q) = %q, want %q", in, got, want)
		}
	}
}

// An export reads full rows from the repository, so it removes the stored
// secrets the entity API never returns (a gift card PIN, a webhook signing
// secret, a password reset token), not only credential hashes.
func TestExport_StripsStoredSecrets(t *testing.T) {
	repo := &mockExportRepo{
		listFunc: func(_ context.Context, _ string, _ map[string]any, _, offset int32) ([]map[string]any, int64, error) {
			if offset > 0 {
				return nil, 0, nil
			}
			return []map[string]any{{
				"id": "g1", "card_number": "GC-1", "pin": "4321", "secret": "whsec", "password_reset_token": "tok", "pin_hash": "h",
			}}, 1, nil
		},
	}
	svc := &Service{repo: repo, authz: readAllAuthz{}, maxRows: 10}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	var csvOut, jsonOut bytes.Buffer
	if err := svc.ExportCSV(ctx, "GiftCard", nil, nil, &csvOut); err != nil {
		t.Fatal(err)
	}
	if err := svc.ExportJSON(ctx, "GiftCard", nil, &jsonOut); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{csvOut.String(), jsonOut.String()} {
		if !strings.Contains(out, "GC-1") {
			t.Fatalf("export lost its data: %q", out)
		}
		for _, leaked := range []string{"pin", "4321", "whsec", "password_reset_token", "tok"} {
			if strings.Contains(out, leaked) {
				t.Fatalf("export contains %q: %q", leaked, out)
			}
		}
	}
}

// Filtering by a field the export leaves out would disclose it through the
// rows the filter selects.
func TestExport_RefusesFiltersOnUnreadableFields(t *testing.T) {
	entitypolicy.Register("Product", entitypolicy.Behavior{
		AllowedFilterFields: entitypolicy.MergeDefaultFilterFields("is_active"),
	})
	listed := false
	repo := &mockExportRepo{
		listFunc: func(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
			listed = true
			return nil, 0, nil
		},
	}
	svc := &Service{repo: repo, authz: &scopedAuthz{}, maxRows: 10}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-own"})
	for _, field := range []string{"pin", "password_hash", "cost_price"} {
		filters := map[string]any{field: map[string]any{"$gte": "5"}}
		var buf bytes.Buffer
		if err := svc.ExportCSV(ctx, "Product", filters, nil, &buf); err == nil {
			t.Errorf("CSV export filtered by %s", field)
		}
		if err := svc.ExportJSON(ctx, "Product", filters, &buf); err == nil {
			t.Errorf("JSON export filtered by %s", field)
		}
		if _, _, err := svc.Count(ctx, "Product", filters); err == nil {
			t.Errorf("count filtered by %s", field)
		}
	}
	if listed {
		t.Fatal("a refused filter reached the repository")
	}
	if _, _, err := svc.Count(ctx, "Product", map[string]any{"is_active": true, "company_id": "c1"}); err != nil {
		t.Fatalf("readable filters refused: %v", err)
	}
}

// Excel reads a CSV as UTF-8 only with a byte order mark; Arabic names must
// not open as mojibake.
func TestExportCSV_StartsWithUTF8ByteOrderMark(t *testing.T) {
	repo := &mockExportRepo{
		listFunc: func(_ context.Context, _ string, _ map[string]any, _, offset int32) ([]map[string]any, int64, error) {
			if offset > 0 {
				return nil, 0, nil
			}
			return []map[string]any{{"name": "أرز بسمتي"}}, 1, nil
		},
	}
	svc := &Service{repo: repo, authz: readAllAuthz{}, maxRows: 10}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	var buf bytes.Buffer
	if err := svc.ExportCSV(ctx, "Product", nil, []string{"name"}, &buf); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != "\xEF\xBB\xBFname\nأرز بسمتي\n" {
		t.Fatalf("csv = %q", got)
	}
}
