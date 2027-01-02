package repository

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestBuildNumericFilter_eqAndNe(t *testing.T) {
	t.Parallel()
	frags, args, err := buildNumericFilter("amount", map[string]any{"$eq": 10}, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(frags) != 1 || frags[0] != "amount = $1" {
		t.Fatalf("$eq: got fragments %v", frags)
	}
	if !reflect.DeepEqual(args, []any{10}) {
		t.Fatalf("$eq: got args %#v", args)
	}

	frags, args, err = buildNumericFilter("amount", map[string]any{"$ne": 0}, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(frags) != 1 || frags[0] != "amount != $1" {
		t.Fatalf("$ne: got fragments %v", frags)
	}
	if !reflect.DeepEqual(args, []any{0}) {
		t.Fatalf("$ne: got args %#v", args)
	}
}

func TestBuildNumericFilter_comparisonOps(t *testing.T) {
	t.Parallel()
	opMap := map[string]any{
		"$gte": 1,
		"$lte": 9,
		"$gt":  0,
		"$lt":  10,
	}
	frags, args, err := buildNumericFilter("qty", opMap, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantFrags := []string{"qty >= $1", "qty <= $2", "qty > $3", "qty < $4"}
	if !reflect.DeepEqual(frags, wantFrags) {
		t.Fatalf("fragments: got %v want %v", frags, wantFrags)
	}
	wantArgs := []any{1, 9, 0, 10}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args: got %#v want %#v", args, wantArgs)
	}
}

func TestBuildNumericFilter_multipleOperatorsOneMap(t *testing.T) {
	t.Parallel()
	opMap := map[string]any{
		"$eq":  100,
		"$ne":  0,
		"$gte": 50,
		"$lte": 200,
		"$gt":  40,
		"$lt":  300,
	}
	frags, args, err := buildNumericFilter("price", opMap, 2, []any{"existing"})
	if err != nil {
		t.Fatal(err)
	}
	wantFrags := []string{
		"price = $3", "price != $4", "price >= $5", "price <= $6", "price > $7", "price < $8",
	}
	if !reflect.DeepEqual(frags, wantFrags) {
		t.Fatalf("fragments: got %v want %v", frags, wantFrags)
	}
	wantArgs := []any{"existing", 100, 0, 50, 200, 40, 300}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args: got %#v want %#v", args, wantArgs)
	}
}

func TestBuildNumericFilter_skipsNilValues(t *testing.T) {
	t.Parallel()
	frags, args, err := buildNumericFilter("x", map[string]any{"$eq": nil, "$ne": 1}, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(frags) != 1 || frags[0] != "x != $1" {
		t.Fatalf("got fragments %v", frags)
	}
	if !reflect.DeepEqual(args, []any{1}) {
		t.Fatalf("got args %#v", args)
	}
}

func TestBuildWhereClauseForEntityMixedOperators(t *testing.T) {
	t.Parallel()
	ops := map[string]any{"$in": []any{"a", "b"}, "$ne": "a"}
	where, args, err := buildWhereClauseForEntity("Sale", map[string]any{"id": ops}, 4)
	if err != nil || !strings.Contains(where, "id IN ($4, $5) AND id != $6") ||
		!reflect.DeepEqual(args, []any{"a", "b", "a"}) {
		t.Fatalf("where %q, arguments %#v, error %v", where, args, err)
	}
	if len(ops) != 2 {
		t.Fatalf("operators mutated: %v", ops)
	}
}

func TestBuildWhereClauseForEntityRejectsUnsupportedOperator(t *testing.T) {
	t.Parallel()
	_, _, err := buildWhereClauseForEntity("Sale", map[string]any{
		"created_at": map[string]any{"$gte": "2026-01-01", "$later": "2026-02-01"},
	}, 1)
	if apperr.ToCode(err) != apperr.CodeBadRequest || !strings.Contains(err.Error(), "unsupported filter operator") {
		t.Fatalf("unsupported operator was ignored: %v", err)
	}
}

func TestScopeFilterEntityRows_stripsOutOfScopeRows(t *testing.T) {
	t.Parallel()
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "ten-1", CompanyID: "cmp-1"})
	rows := []map[string]any{
		{"tenant_id": "ten-1", "company_id": "cmp-1", "id": "ok"},
		{"tenant_id": "ten-2", "company_id": "cmp-1", "id": "bad-tenant"},
		{"tenant_id": "ten-1", "company_id": "cmp-2", "id": "bad-company"},
	}
	out := scopeFilterEntityRows(ctx, "Sale", rows)
	if len(out) != 1 {
		t.Fatalf("expected 1 scoped row, got %d", len(out))
	}
	if out[0]["id"] != "ok" {
		t.Fatalf("unexpected row kept: %#v", out[0])
	}
	// Role assignments are not company-scoped: an administrator reads a
	// person's access in every company of the tenant, never another tenant's.
	roles := scopeFilterEntityRows(ctx, "UserRole", rows)
	if len(roles) != 2 || roles[0]["id"] != "ok" || roles[1]["id"] != "bad-company" {
		t.Fatalf("UserRole rows: %#v", roles)
	}
}

func TestBuildRelationFilter_nonEmptyIn(t *testing.T) {
	t.Parallel()
	frag, args, err := buildRelationFilter("category_id", []any{"a", "b"}, 1, []any{"existing"})
	if err != nil {
		t.Fatalf("buildRelationFilter: %v", err)
	}
	if frag != "category_id IN ($2, $3)" {
		t.Fatalf("fragment: got %q", frag)
	}
	wantArgs := []any{"existing", "a", "b"}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args: got %#v want %#v", args, wantArgs)
	}
}

func TestBuildRelationFilterSkipsMissingOwners(t *testing.T) {
	t.Parallel()
	values := []any{noOwnerColumnID, "a", noOwnerColumnID, "b"}
	frag, args, err := buildRelationFilter("id", values, 98, []any{"existing"})
	if err != nil || frag != "id IN ($99, $100)" || !reflect.DeepEqual(args, []any{"existing", "a", "b"}) {
		t.Fatalf("fragment %q, arguments %#v, error %v", frag, args, err)
	}
	if !reflect.DeepEqual(values, []any{noOwnerColumnID, "a", noOwnerColumnID, "b"}) {
		t.Fatalf("input was mutated: %v", values)
	}
	frag, args, err = buildRelationFilter("id", []string{noOwnerColumnID}, 1, args)
	if err != nil || frag != "FALSE" || !reflect.DeepEqual(args, []any{"existing", "a", "b"}) {
		t.Fatalf("missing owners returned %q, arguments %#v, error %v", frag, args, err)
	}
}

func BenchmarkBuildRelationFilter(b *testing.B) {
	for _, size := range []int{3, 50, 500} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			values := make([]any, size)
			for i := range values {
				values[i] = strconv.Itoa(i)
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, _, err := buildRelationFilter("id", values, 1, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestBuildRelationFilter_rejectsEmptySlice(t *testing.T) {
	t.Parallel()
	_, _, err := buildRelationFilter("id", []any{}, 1, nil)
	if err == nil {
		t.Fatal("expected error for empty $in slice")
	}
}

func TestBuildRelationFilter_rejectsNonSlice(t *testing.T) {
	t.Parallel()
	_, _, err := buildRelationFilter("id", "nope", 1, nil)
	if err == nil {
		t.Fatal("expected error for non-slice in value")
	}
}

func TestBuildRelationFilterRejectsOversizedIn(t *testing.T) {
	t.Parallel()
	values := make([]string, 501)
	for i := range values {
		values[i] = "id"
	}
	_, args, err := buildRelationFilter("id", values, 1, []any{"existing"})
	if apperr.ToCode(err) != apperr.CodeBadRequest || !strings.Contains(err.Error(), "exceeds 500 values") {
		t.Fatalf("oversized $in was truncated: %v", err)
	}
	if !reflect.DeepEqual(args, []any{"existing"}) {
		t.Fatalf("args changed on error: %#v", args)
	}
}

func TestBuildWhereParts_globalEntityTenantIDSkipsEmptyStringCompare(t *testing.T) {
	t.Parallel()
	const entity = "fake_global_where_tenant_uuid"
	entitypolicy.Register(entity, entitypolicy.Behavior{
		Global:        true,
		TenantScoped:  true,
		CompanyScoped: true,
	})
	tenantUUID := "a1000001-0001-4001-8001-000000000001"
	where, args, err := buildWhereClauseForEntity(entity, map[string]any{
		"tenant_id": tenantUUID,
	}, 1)
	if err != nil {
		t.Fatalf("buildWhereClauseForEntity: %v", err)
	}
	if strings.Contains(where, "tenant_id = ''") || strings.Contains(where, "= ''") {
		t.Fatalf("global entity tenant_id filter must not compare uuid column to empty string: %q", where)
	}
	if !strings.Contains(where, "tenant_id IS NULL") {
		t.Fatalf("expected OR tenant_id IS NULL in global filter: %q", where)
	}
	if len(args) != 1 || args[0] != tenantUUID {
		t.Fatalf("args: got %#v want [%q]", args, tenantUUID)
	}
}

// $ieq compares text ignoring case and surrounding spaces (SKU clash checks:
// "imp-ml6a" and "IMP-ML6A" are the same code to a person).
func TestBuildNumericFilter_ieqIgnoresCaseAndSpaces(t *testing.T) {
	t.Parallel()
	frags, args, err := buildNumericFilter("sku", map[string]any{"$ieq": " mug-1 "}, 3, []any{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(frags) != 1 || frags[0] != "upper(btrim(sku::text)) = upper(btrim($5::text))" {
		t.Fatalf("$ieq: got fragments %v", frags)
	}
	if !reflect.DeepEqual(args, []any{"a", "b", " mug-1 "}) {
		t.Fatalf("$ieq: got args %#v", args)
	}
}

func TestBuildNumericFilter_NoneOfSeveralTexts(t *testing.T) {
	frags, args, err := buildNumericFilter("status", map[string]any{"$ine": []string{"voided", "cancelled"}}, 3, nil)
	want := "(status IS NULL OR upper(btrim(status::text)) <> ALL (SELECT upper(btrim(t)) FROM unnest($3::text[]) t))"
	if err != nil || len(frags) != 1 || frags[0] != want || len(args) != 1 {
		t.Fatalf("frags = %v, args = %v, err = %v", frags, args, err)
	}
}
