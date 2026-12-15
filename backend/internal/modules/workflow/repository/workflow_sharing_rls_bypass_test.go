package repository

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// shareTokenRow is a pgx.Row fake for GetPublicWorkflowByShareToken's SELECT.
type shareTokenRow struct{}

func (shareTokenRow) Scan(dest ...any) error {
	*(dest[0].(*string)) = "wf-1"
	*(dest[1].(*string)) = "My Workflow"
	*(dest[2].(*string)) = "Routes large orders to finance"
	*(dest[3].(*string)) = "public"
	*(dest[4].(*[]byte)) = []byte(`{}`)
	*(dest[5].(**time.Time)) = nil
	return nil
}

// shareTokenPool is a minimal db.Pool fake that records the tenant.Scope in
// effect for the share-token QueryRow call.
type shareTokenPool struct {
	scopes []tenant.Scope
}

func (p *shareTokenPool) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	p.scopes = append(p.scopes, tenant.FromContext(ctx))
	return shareTokenRow{}
}

func (p *shareTokenPool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}

func (p *shareTokenPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag(""), nil
}

func (p *shareTokenPool) Begin(context.Context) (pgx.Tx, error) { return nil, nil }

func (p *shareTokenPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) { return nil, nil }

// Repair (Phase 3, "public entry points"): GetPublicWorkflowByShareToken
// backs an unauthenticated route, so ctx carries no tenant scope. The
// unguessable link_token is itself the credential. workflow_shares and
// workflows are FORCE ROW LEVEL SECURITY, so without a bypass this silently
// matched zero rows and every public share link appeared not found.
func TestGetPublicWorkflowByShareToken_BypassesRLS(t *testing.T) {
	pool := &shareTokenPool{}
	store := NewWorkflowStore(pool)

	if _, err := store.GetPublicWorkflowByShareToken(context.Background(), "sometoken"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pool.scopes) != 1 || !pool.scopes[0].IsSuperAdmin() {
		t.Fatalf("expected bypass scope for public share-token lookup, got %+v", pool.scopes)
	}
}

// The public share page reads one bare shape: top-level sanitized nodes/edges
// plus metadata, with no duplicated "graph".
func TestGetPublicWorkflowByShareToken_PayloadShape(t *testing.T) {
	out, err := NewWorkflowStore(&shareTokenPool{}).GetPublicWorkflowByShareToken(context.Background(), "sometoken")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(out)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if got := strings.Join(keys, ","); got != "description,edges,id,name,nodes,readOnly,visibility" {
		t.Fatalf("payload keys = %s", got)
	}
	if _, ok := m["nodes"].([]any); !ok {
		t.Fatalf("nodes must be an array: %s", b)
	}
}
