package templates

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const resetRule = "sales.discount_approval"

// ruleRevision is one code_revisions row of the rule under test.
type ruleRevision struct {
	id          string
	status      coderevision.RevisionStatus
	submittedBy string
	reason      string
}

// revisionTable stands in for code_revisions: it serves the rule's open
// revisions to the revision store and applies the status changes it executes.
type revisionTable struct {
	revisions []*ruleRevision
}

func (p *revisionTable) status(id string) coderevision.RevisionStatus {
	for _, rev := range p.revisions {
		if rev.id == id {
			return rev.status
		}
	}
	return ""
}

func (p *revisionTable) Query(context.Context, string, ...any) (pgx.Rows, error) {
	rows := &revisionRows{}
	for _, rev := range p.revisions {
		if rev.status == coderevision.StatusPublished || rev.status == coderevision.StatusPendingApproval {
			rows.revs = append(rows.revs, rev)
		}
	}
	return rows, nil
}

func (p *revisionTable) QueryRow(context.Context, string, ...any) pgx.Row { return noRow{} }

func (p *revisionTable) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	switch {
	case strings.Contains(sql, "SET status = 'superseded'"):
		for _, rev := range p.revisions {
			if rev.status == coderevision.StatusPublished {
				rev.status = coderevision.StatusSuperseded
			}
		}
	case strings.Contains(sql, "SET status = 'rejected'"):
		for _, rev := range p.revisions {
			if rev.id == args[1] && rev.status == coderevision.StatusPendingApproval {
				rev.status = coderevision.StatusRejected
				rev.reason, _ = args[0].(string)
			}
		}
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (p *revisionTable) Begin(context.Context) (pgx.Tx, error) { return nil, nil }

func (p *revisionTable) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

type noRow struct{}

func (noRow) Scan(...any) error { return pgx.ErrNoRows }

type revisionRows struct {
	revs []*ruleRevision
	next int
}

func (r *revisionRows) Close()                                       {}
func (r *revisionRows) Err() error                                   { return nil }
func (r *revisionRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *revisionRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *revisionRows) Values() ([]any, error)                       { return nil, nil }
func (r *revisionRows) RawValues() [][]byte                          { return nil }
func (r *revisionRows) Conn() *pgx.Conn                              { return nil }
func (r *revisionRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }

func (r *revisionRows) Next() bool {
	r.next++
	return r.next <= len(r.revs)
}

func (r *revisionRows) Scan(dest ...any) error {
	rev := r.revs[r.next-1]
	*dest[0].(*string) = rev.id
	*dest[1].(*coderevision.RevisionStatus) = rev.status
	*dest[2].(*string) = rev.submittedBy
	return nil
}

// permissions is an AuthorizationPort that allows exactly the listed
// "resource.action" permissions.
type permissions struct {
	plugincaps.AuthorizationPort
	allowed map[string]bool
}

func (p permissions) CheckPermission(_ context.Context, resource, action string) error {
	if p.allowed[resource+"."+action] {
		return nil
	}
	return apperr.Forbidden("missing permission " + resource + "." + action)
}

// draftRows is the company's draft of the rule: present or not.
type draftRows struct {
	Repository
	present bool
}

func (d *draftRows) DeleteCompanyLogicOverride(context.Context, string) error {
	if !d.present {
		return errTestNotFound
	}
	d.present = false
	return nil
}

func TestResetCompanyLogicToInherited(t *testing.T) {
	const (
		edit    = "workflowlogic.edit"
		publish = "workflowlogic.publish"
		approve = "workflowlogic.approve"
		live    = "rev-live"
		pending = "rev-pending"
	)
	liveRevision := ruleRevision{id: live, status: coderevision.StatusPublished, submittedBy: "author"}
	pendingRevision := ruleRevision{id: pending, status: coderevision.StatusPendingApproval, submittedBy: "author"}
	gate := func(on bool) func(context.Context) bool {
		return func(context.Context) bool { return on }
	}

	tests := []struct {
		name        string
		revisions   []ruleRevision
		draft       bool
		permissions []string
		// gate is the tenant's approval gate; nil leaves the lookup unwired.
		gate          func(context.Context) bool
		wantForbidden bool
		wantNotFound  bool
	}{
		{
			name:      "an editor cannot take a live revision out of production",
			revisions: []ruleRevision{liveRevision}, draft: true,
			permissions: []string{edit}, gate: gate(false), wantForbidden: true,
		},
		{
			name:      "a publisher resets a published rule",
			revisions: []ruleRevision{liveRevision}, draft: true,
			permissions: []string{edit, publish}, gate: gate(false),
		},
		{
			name:      "with the approval gate on a publisher alone cannot reset a published rule",
			revisions: []ruleRevision{liveRevision}, draft: true,
			permissions: []string{edit, publish}, gate: gate(true), wantForbidden: true,
		},
		{
			name:      "an unwired gate lookup counts as gate on",
			revisions: []ruleRevision{liveRevision}, draft: true,
			permissions: []string{edit, publish}, wantForbidden: true,
		},
		{
			name:      "with the approval gate on a publisher who may approve resets a published rule",
			revisions: []ruleRevision{liveRevision}, draft: true,
			permissions: []string{edit, publish, approve}, gate: gate(true),
		},
		{
			name:  "an editor discards a draft that was never published",
			draft: true, permissions: []string{edit}, gate: gate(true),
		},
		{
			name:      "an editor cannot discard a draft someone submitted for approval",
			revisions: []ruleRevision{pendingRevision}, draft: true,
			permissions: []string{edit}, gate: gate(true), wantForbidden: true,
		},
		{
			name:      "a reset closes the pending revision with the live one",
			revisions: []ruleRevision{liveRevision, pendingRevision}, draft: true,
			permissions: []string{edit, publish, approve}, gate: gate(true),
		},
		{
			name:        "a live revision without draft rows is still reset",
			revisions:   []ruleRevision{liveRevision},
			permissions: []string{edit, publish}, gate: gate(false),
		},
		{
			name:        "a rule without an override is not found",
			permissions: []string{edit, publish, approve}, gate: gate(false), wantNotFound: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table := &revisionTable{}
			for i := range tt.revisions {
				rev := tt.revisions[i]
				table.revisions = append(table.revisions, &rev)
			}
			allowed := map[string]bool{}
			for _, permission := range tt.permissions {
				allowed[permission] = true
			}
			revs := coderevision.NewStore(table, testutil.NoOpTxManager{}).WithAuthz(permissions{allowed: allowed})
			drafts := &draftRows{present: tt.draft}
			hooks := testCatalogHooks(nil)
			hooks.ApprovalGateEnabled = tt.gate
			svc := NewService(drafts, revs, nil, hooks, errTestNotFound)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "editor"})

			err := svc.ResetCompanyLogicToInherited(ctx, resetRule)

			switch {
			case tt.wantForbidden:
				if !apperr.IsForbidden(err) {
					t.Fatalf("want Forbidden, got %v", err)
				}
				for _, rev := range tt.revisions {
					if got := table.status(rev.id); got != rev.status {
						t.Fatalf("a refused reset must leave revision %s %s, got %s", rev.id, rev.status, got)
					}
				}
				if drafts.present != tt.draft {
					t.Fatal("a refused reset must leave the draft rows alone")
				}
			case tt.wantNotFound:
				if !errors.Is(err, errTestNotFound) {
					t.Fatalf("want not found, got %v", err)
				}
			default:
				if err != nil {
					t.Fatalf("reset: %v", err)
				}
				for _, rev := range table.revisions {
					if rev.status == coderevision.StatusPublished || rev.status == coderevision.StatusPendingApproval {
						t.Fatalf("revision %s is still %s after the reset", rev.id, rev.status)
					}
					if rev.status == coderevision.StatusRejected && rev.reason != resetReason {
						t.Fatalf("the closed pending revision must record why, got %q", rev.reason)
					}
				}
				if drafts.present {
					t.Fatal("the draft rows must be removed")
				}
			}
		})
	}
}
