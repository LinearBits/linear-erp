package service

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// memberRows is a company's users as the member queries return them: id,
// full name, email.
type memberRows struct {
	rows  [][3]string
	calls []memberCall
}

type memberCall struct {
	sql  string
	args []any
}

func (m *memberRows) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	m.calls = append(m.calls, memberCall{sql: sql, args: args})
	return &fakeMemberRows{rows: m.rows}, nil
}

func (m *memberRows) last(t *testing.T) memberCall {
	t.Helper()
	if len(m.calls) == 0 {
		t.Fatal("no member query ran")
	}
	return m.calls[len(m.calls)-1]
}

type fakeMemberRows struct {
	rows [][3]string
	at   int
}

func (r *fakeMemberRows) Close()                                       {}
func (r *fakeMemberRows) Err() error                                   { return nil }
func (r *fakeMemberRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *fakeMemberRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeMemberRows) Values() ([]any, error)                       { return nil, nil }
func (r *fakeMemberRows) RawValues() [][]byte                          { return nil }
func (r *fakeMemberRows) Conn() *pgx.Conn                              { return nil }
func (r *fakeMemberRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }
func (r *fakeMemberRows) Next() bool                                   { r.at++; return r.at <= len(r.rows) }
func (r *fakeMemberRows) Scan(dest ...any) error {
	for i, d := range dest {
		*(d.(*string)) = r.rows[r.at-1][i]
	}
	return nil
}

// directoryReaders may read the user directory (users:view) when they say so.
type directoryReaders struct {
	authztest.DenyAll
	usersView bool
}

func (a directoryReaders) CheckPermission(_ context.Context, resource, action string) error {
	if a.usersView && resource == "user" && action == "view" {
		return nil
	}
	return apperr.Forbidden("no")
}

func memberCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "sales_rep"})
}

var shopMembers = [][3]string{
	{"u2", "Omar   Said", "omar@example.com"},
	{"u3", "", "nadia@example.com"},
	{" ", "No id", "noid@example.com"},
}

// A sales rep has no users:view: they find teammates by name and see no
// email, and a member with no name (only an address) is not offered to them.
func TestMemberLookupWithoutUsersViewNamesPeopleWithoutTheirEmail(t *testing.T) {
	db := &memberRows{rows: shopMembers}
	dir := newMemberDirectory(db, directoryReaders{})

	got, err := dir.Lookup(memberCtx(), MemberLookupRequest{Query: "  om  "})
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if want := []Member{{ID: "u2", Name: "Omar Said"}}; !slices.Equal(got.Items, want) {
		t.Fatalf("members = %#v, want %#v", got.Items, want)
	}
	call := db.last(t)
	if call.sql != searchMembersQuery {
		t.Fatalf("ran %q, want the name search", call.sql)
	}
	if want := []any{"t1", "c1", false, "%om%", "om%", defaultMemberResults}; !slices.Equal(call.args, want) {
		t.Fatalf("search args = %#v, want %#v", call.args, want)
	}
}

// With users:view the caller already reads emails: they get them, and a
// member with no name goes by their email.
func TestMemberLookupWithUsersViewCarriesEmails(t *testing.T) {
	db := &memberRows{rows: shopMembers}
	dir := newMemberDirectory(db, directoryReaders{usersView: true})

	got, err := dir.Lookup(memberCtx(), MemberLookupRequest{Limit: 3})
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	want := []Member{
		{ID: "u2", Name: "Omar Said", Email: "omar@example.com"},
		{ID: "u3", Name: "nadia@example.com"},
	}
	if !slices.Equal(got.Items, want) {
		t.Fatalf("members = %#v, want %#v", got.Items, want)
	}
	if args := db.last(t).args; args[2] != true || args[3] != "%%" || args[5] != 3 {
		t.Fatalf("search args = %#v, want emails readable, every name, 3 rows", args)
	}
}

func TestMemberSearchEscapesWildcardsAndCapsTheList(t *testing.T) {
	db := &memberRows{}
	dir := newMemberDirectory(db, directoryReaders{})

	if _, err := dir.Lookup(memberCtx(), MemberLookupRequest{Query: `50%_off\`, Limit: 500}); err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	args := db.last(t).args
	if args[3] != `%50\%\_off\\%` || args[4] != `50\%\_off\\%` || args[5] != maxMemberResults {
		t.Fatalf("search args = %#v, want escaped wildcards and at most %d rows", args, maxMemberResults)
	}
	got, err := dir.Lookup(memberCtx(), MemberLookupRequest{Query: "x"})
	if err != nil || got.Items == nil || len(got.Items) != 0 {
		t.Fatalf("no match = %#v, %v; want an empty list", got.Items, err)
	}
}

// Ids are read in the same company with the same rules: the comment save
// checks mentions through this read.
func TestMembersByIDKeepToTheCompany(t *testing.T) {
	db := &memberRows{rows: shopMembers[:1]}
	dir := newMemberDirectory(db, directoryReaders{})

	found, err := dir.Members(memberCtx(), []string{" u2 ", "u2", "", "u9"})
	if err != nil {
		t.Fatalf("Members: %v", err)
	}
	if len(found) != 1 || found["u2"].Name != "Omar Said" {
		t.Fatalf("members = %#v, want only Omar", found)
	}
	call := db.last(t)
	if call.sql != membersByIDQuery {
		t.Fatalf("ran %q, want the id read", call.sql)
	}
	if ids, _ := call.args[3].([]string); !slices.Equal(ids, []string{"u2", "u9"}) {
		t.Fatalf("ids = %#v, want trimmed and without repeats", call.args[3])
	}
	if _, err := dir.Lookup(memberCtx(), MemberLookupRequest{IDs: make([]string, maxMemberIDs+1)}); !apperr.IsBadRequest(err) {
		t.Fatalf("too many ids: err = %v, want a validation error", err)
	}
}

// The query keeps to the members: active, non-service users with an
// effective, non-customer role in the company or across the tenant.
func TestMemberQueriesKeepToActiveMembersOfTheCompany(t *testing.T) {
	for _, query := range []string{searchMembersQuery, membersByIDQuery} {
		for _, rule := range []string{
			"u.tenant_id = $1::uuid",
			"u.deleted_at IS NULL",
			"COALESCE(u.is_active, TRUE)",
			"= 'active'",
			"NOT COALESCE(u.is_service, FALSE)",
			"ur.company_id = $2 OR ur.company_id IS NULL OR ur.company_id = ''",
			"ur.is_active IS TRUE",
			"ur.expires_at IS NULL OR ur.expires_at > NOW()",
			"<> 'customer'",
			"$3::boolean OR BTRIM(COALESCE(u.full_name, '')) <> ''",
		} {
			if !strings.Contains(query, rule) {
				t.Errorf("member query lacks %q", rule)
			}
		}
	}
}

func TestMemberLookupNeedsACompanyAndADatabase(t *testing.T) {
	db := &memberRows{rows: shopMembers}
	dir := newMemberDirectory(db, directoryReaders{})
	for _, scope := range []tenant.Scope{
		{TenantID: "t1", UserID: "u1"},
		{CompanyID: "c1", UserID: "u1"},
		{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "customer"},
	} {
		got, err := dir.Lookup(tenant.WithScope(context.Background(), scope), MemberLookupRequest{Query: "om"})
		if err != nil || len(got.Items) != 0 {
			t.Fatalf("scope %+v: members = %#v, %v; want none", scope, got.Items, err)
		}
	}
	if len(db.calls) != 0 {
		t.Fatalf("ran %d queries outside a company", len(db.calls))
	}
	if _, err := newMemberDirectory(nil, directoryReaders{}).Lookup(memberCtx(), MemberLookupRequest{}); err == nil {
		t.Fatal("a directory without a database must say it is unavailable")
	}
}
