package coderevision

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// retirePool serves the open revisions of one resource and records every
// statement that would change them.
type retirePool struct {
	open      []openRevision
	queryArgs []any
	execSQL   []string
	execArgs  [][]any
}

func (p *retirePool) Query(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
	p.queryArgs = args
	return &openRevisionRows{revs: p.open}, nil
}

func (p *retirePool) QueryRow(context.Context, string, ...any) pgx.Row {
	return errRow{err: pgx.ErrNoRows}
}

func (p *retirePool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "pg_advisory_xact_lock") || strings.Contains(sql, "SET status = status") {
		return pgconn.NewCommandTag("SELECT 1"), nil
	}
	p.execSQL = append(p.execSQL, sql)
	p.execArgs = append(p.execArgs, args)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (p *retirePool) Begin(context.Context) (pgx.Tx, error) { return nil, nil }

func (p *retirePool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

// wrote reports whether a statement setting the given status was executed.
func (p *retirePool) wrote(status string) bool {
	for _, sql := range p.execSQL {
		if strings.Contains(sql, "SET status = '"+status+"'") {
			return true
		}
	}
	return false
}

type openRevisionRows struct {
	revs []openRevision
	next int
}

func (r *openRevisionRows) Close()                                       {}
func (r *openRevisionRows) Err() error                                   { return nil }
func (r *openRevisionRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *openRevisionRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *openRevisionRows) Values() ([]any, error)                       { return nil, nil }
func (r *openRevisionRows) RawValues() [][]byte                          { return nil }
func (r *openRevisionRows) Conn() *pgx.Conn                              { return nil }
func (r *openRevisionRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }

func (r *openRevisionRows) Next() bool {
	r.next++
	return r.next <= len(r.revs)
}

func (r *openRevisionRows) Scan(dest ...any) error {
	rev := r.revs[r.next-1]
	*dest[0].(*string) = rev.id
	*dest[1].(*RevisionStatus) = rev.status
	*dest[2].(*string) = rev.submittedBy
	return nil
}

// grants is an AuthorizationPort that allows exactly the listed
// "resource.action" permissions.
type grants struct {
	plugincaps.AuthorizationPort
	allowed map[string]bool
}

func granting(permissions ...string) grants {
	g := grants{allowed: map[string]bool{}}
	for _, permission := range permissions {
		g.allowed[permission] = true
	}
	return g
}

func (g grants) CheckPermission(_ context.Context, resource, action string) error {
	if g.allowed[resource+"."+action] {
		return nil
	}
	return apperr.Forbidden("missing permission " + resource + "." + action)
}

func TestRetire_PermissionsFollowWhatTheRetireChanges(t *testing.T) {
	const (
		edit    = "workflowlogic.edit"
		publish = "workflowlogic.publish"
		approve = "workflowlogic.approve"
	)
	live := openRevision{id: "rev-live", status: StatusPublished, submittedBy: "someone"}
	ownPending := openRevision{id: "rev-pending", status: StatusPendingApproval, submittedBy: "user-1"}
	othersPending := openRevision{id: "rev-pending", status: StatusPendingApproval, submittedBy: "someone"}

	tests := []struct {
		name             string
		open             []openRevision
		permissions      []string
		approvalRequired bool
		wantForbidden    bool
		want             Retirement
	}{
		{name: "nothing open needs no permission", permissions: []string{edit}},
		{name: "edit permission cannot retire a live revision", open: []openRevision{live}, permissions: []string{edit}, wantForbidden: true},
		{name: "publish permission retires a live revision", open: []openRevision{live}, permissions: []string{publish}, want: Retirement{Published: true}},
		{
			name: "with approval required the publish permission is not enough", open: []openRevision{live},
			permissions: []string{publish}, approvalRequired: true, wantForbidden: true,
		},
		{
			name: "with approval required the approve permission alone is not enough", open: []openRevision{live},
			permissions: []string{approve}, approvalRequired: true, wantForbidden: true,
		},
		{
			name: "with approval required publish and approve retire a live revision", open: []openRevision{live},
			permissions: []string{publish, approve}, approvalRequired: true, want: Retirement{Published: true},
		},
		{name: "the submitter closes their own pending revision", open: []openRevision{ownPending}, permissions: []string{publish}, want: Retirement{Pending: true}},
		{name: "someone else's pending revision needs an approver", open: []openRevision{othersPending}, permissions: []string{publish}, wantForbidden: true},
		{name: "an approver closes someone else's pending revision", open: []openRevision{othersPending}, permissions: []string{approve}, want: Retirement{Pending: true}},
		{
			name: "one failed check stops the whole retire", open: []openRevision{live, othersPending},
			permissions: []string{publish}, wantForbidden: true,
		},
		{
			name: "live and pending revisions are retired together", open: []openRevision{live, othersPending},
			permissions: []string{publish, approve}, want: Retirement{Published: true, Pending: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := &retirePool{open: tt.open}
			store := NewStore(pool, testutil.NoOpTxManager{}).WithAuthz(granting(tt.permissions...))

			got, err := store.Retire(companyCtx("company-a"), ResourceLogic, "sales.credit_check",
				RetireOptions{ApprovalRequired: tt.approvalRequired, Reason: "reset"})

			if tt.wantForbidden {
				if !apperr.IsForbidden(err) {
					t.Fatalf("want Forbidden, got %v", err)
				}
				if len(pool.execSQL) != 0 {
					t.Fatalf("a refused retire must not write anything, got %v", pool.execSQL)
				}
				return
			}
			if err != nil {
				t.Fatalf("retire: %v", err)
			}
			if got != tt.want {
				t.Fatalf("retirement = %+v, want %+v", got, tt.want)
			}
			if pool.wrote("superseded") != tt.want.Published || pool.wrote("rejected") != tt.want.Pending {
				t.Fatalf("statements do not match %+v: %v", tt.want, pool.execSQL)
			}
		})
	}
}

func TestRetire_ActsOnTheCallerScopeAndRecordsTheReason(t *testing.T) {
	pool := &retirePool{open: []openRevision{
		{id: "rev-live", status: StatusPublished},
		{id: "rev-pending", status: StatusPendingApproval, submittedBy: "user-1"},
	}}
	store := NewStore(pool, testutil.NoOpTxManager{}).WithAuthz(granting("workflowlogic.publish"))

	if _, err := store.Retire(companyCtx("company-a"), ResourceLogic, "sales.credit_check", RetireOptions{Reason: "reset to template"}); err != nil {
		t.Fatal(err)
	}
	wantScope := []any{"tenant-1", "company-a", ResourceLogic, "sales.credit_check"}
	for i, arg := range wantScope {
		if pool.queryArgs[i] != arg {
			t.Fatalf("open revisions must be read in the caller's scope: arg %d = %v, want %v", i, pool.queryArgs[i], arg)
		}
	}
	for i, sql := range pool.execSQL {
		args := pool.execArgs[i]
		switch {
		case strings.Contains(sql, "SET status = 'rejected'"):
			if args[0] != "reset to template" || args[1] != "rev-pending" {
				t.Fatalf("the pending revision must be rejected with the reason, got %v", args)
			}
		case strings.Contains(sql, "SET status = 'superseded'"):
			for j, arg := range wantScope {
				if args[j] != arg {
					t.Fatalf("the live revision must be superseded in the caller's scope: arg %d = %v, want %v", j, args[j], arg)
				}
			}
		default:
			t.Fatalf("unexpected statement %q", sql)
		}
	}
	if len(pool.execSQL) != 2 {
		t.Fatalf("want one reject and one supersede, got %v", pool.execSQL)
	}
}
