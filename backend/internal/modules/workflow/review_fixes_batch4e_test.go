package workflow

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type edgeFnStubRows struct {
	pgx.Rows
	items []edgeFunctionRecord
	idx   int
	err   error
}

func (r *edgeFnStubRows) Close()                        {}
func (r *edgeFnStubRows) Err() error                    { return r.err }
func (r *edgeFnStubRows) CommandTag() pgconn.CommandTag { return pgconn.NewCommandTag("") }
func (r *edgeFnStubRows) Next() bool {
	if r.idx >= len(r.items) {
		return false
	}
	r.idx++
	return true
}
func (r *edgeFnStubRows) Scan(dest ...any) error {
	rec := r.items[r.idx-1]
	vals := []any{rec.id, rec.name, rec.description, rec.scriptBody, rec.active, rec.contentHash, rec.updatedAt}
	if len(dest) != len(vals) {
		return fmt.Errorf("expected %d scan destinations, got %d", len(vals), len(dest))
	}
	*dest[0].(*string) = rec.id
	*dest[1].(*string) = rec.name
	*dest[2].(*string) = rec.description
	*dest[3].(*string) = rec.scriptBody
	*dest[4].(*bool) = rec.active
	*dest[5].(*string) = rec.contentHash
	*dest[6].(*time.Time) = rec.updatedAt
	return nil
}

type edgeFnStubPool struct {
	emptyPool
	records []edgeFunctionRecord
}

func (p *edgeFnStubPool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if !strings.Contains(sql, "FROM serverless_functions") {
		return nil, fmt.Errorf("unexpected query: %s", sql)
	}
	return &edgeFnStubRows{items: p.records}, nil
}

func TestEdgeFunctionListingAndPublishCheckUseScriptDigestOverStoredHash(t *testing.T) {
	script := "function handle(ctx) { return { ok: true }; }"
	wantDigest := hashEdgeScript(script)
	rec := edgeFunctionRecord{
		id:          "fn-1",
		name:        "calc-tax",
		description: "Tax helper",
		scriptBody:  script,
		active:      true,
		contentHash: "spoofed-stale-hash",
		updatedAt:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	svc := &Service{repo: &Repository{pool: &edgeFnStubPool{records: []edgeFunctionRecord{rec}}}}
	ctx := unitCompanyCtx()

	list, err := svc.ListEdgeFunctions(ctx)
	if err != nil {
		t.Fatalf("ListEdgeFunctions: %v", err)
	}
	if len(list) != 1 || list[0].ScriptSHA256 != wantDigest {
		t.Fatalf("ListEdgeFunctions digest = %+v, want %s", list, wantDigest)
	}

	checked, err := svc.CheckEdgeFunctionPublished(ctx, "calc-tax")
	if err != nil {
		t.Fatalf("CheckEdgeFunctionPublished: %v", err)
	}
	if checked.ScriptSHA256 != wantDigest {
		t.Fatalf("CheckEdgeFunctionPublished digest = %q, want %s", checked.ScriptSHA256, wantDigest)
	}
}
