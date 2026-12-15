package erp

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	invrepo "github.com/LinearBits/linear-erp/internal/modules/invitations/repository"
)

type fakeRow struct {
	vals []any
	err  error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	for i, d := range dest {
		reflect.ValueOf(d).Elem().Set(reflect.ValueOf(r.vals[i]))
	}
	return nil
}

type fakeRowQuerier struct {
	row  fakeRow
	args []any
}

func (q *fakeRowQuerier) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	q.args = args
	return q.row
}

func invitationRow(email, status string, live bool) fakeRow {
	return fakeRow{vals: []any{
		"inv-1", "33333333-3333-3333-3333-333333333333", "Nile Coffee", "nile-hq", "Nile HQ",
		email, "manager", status, time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC), live,
	}}
}

func TestInvitationForTokenLooksUpTheStoredHash(t *testing.T) {
	q := &fakeRowQuerier{row: invitationRow("Ada@Example.com", "pending", true)}
	inv, err := invitationForToken(context.Background(), q, " raw-token ", "ada@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if len(q.args) != 1 || q.args[0] != invrepo.TokenHash("raw-token") {
		t.Fatalf("query args = %v, want the invitations module's hash of the trimmed token", q.args)
	}
	if inv.Status != InvitationStatusPending || !inv.EmailMatches || inv.InvitationID != "inv-1" ||
		inv.TenantName != "Nile Coffee" || inv.CompanyName != "Nile HQ" || inv.InvitedEmail != "Ada@Example.com" {
		t.Fatalf("invitation = %+v", inv)
	}
	if err := inv.AcceptError(); err != nil {
		t.Fatalf("pending invitation to the member's email: AcceptError = %v", err)
	}
}

func TestInvitationForTokenStates(t *testing.T) {
	cases := []struct {
		name       string
		row        fakeRow
		email      string
		wantErr    error
		wantStatus string
		acceptErr  error
	}{
		{"expired", invitationRow("ada@example.com", "pending", false), "ada@example.com", nil, InvitationStatusExpired, ErrInvitationExpired},
		{"accepted", invitationRow("ada@example.com", "accepted", true), "ada@example.com", nil, InvitationStatusAccepted, ErrInvitationAccepted},
		{"another address", invitationRow("bo@example.com", "pending", true), "ada@example.com", nil, InvitationStatusPending, ErrInvitationEmailMismatch},
		{"no member email", invitationRow("bo@example.com", "pending", true), "", nil, InvitationStatusPending, ErrInvitationEmailMismatch},
		{"revoked", invitationRow("ada@example.com", "revoked", true), "ada@example.com", ErrInvitationNotFound, "", nil},
		{"unknown token", fakeRow{err: pgx.ErrNoRows}, "ada@example.com", ErrInvitationNotFound, "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, err := invitationForToken(context.Background(), &fakeRowQuerier{row: tc.row}, "tok", tc.email)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if inv.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", inv.Status, tc.wantStatus)
			}
			if got := inv.AcceptError(); !errors.Is(got, tc.acceptErr) {
				t.Fatalf("AcceptError = %v, want %v", got, tc.acceptErr)
			}
		})
	}

	if _, err := invitationForToken(context.Background(), &fakeRowQuerier{}, "  ", "ada@example.com"); !errors.Is(err, ErrInvitationNotFound) {
		t.Fatalf("blank token err = %v, want ErrInvitationNotFound", err)
	}
}

func TestTokenInvitationOnAnUninitializedRuntime(t *testing.T) {
	if _, err := (&Runtime{}).InvitationForToken(context.Background(), "tok", "ada@example.com"); err == nil {
		t.Fatal("expected an error from a runtime without an application")
	}
}

// An invitation is never accepted onto a workspace account another
// LinearBits member is linked to (its email moved on to someone else).
func TestAccountOfAnotherMember(t *testing.T) {
	member := "3f1c0d2e-6b7a-4c8d-9e0f-112233445566"
	for _, tc := range []struct {
		linked string
		member any
		want   bool
	}{
		{"", member, false},
		{member, member, false},
		{strings.ToUpper(member), member, false},
		{"9a8b7c6d-5e4f-4a3b-8c2d-1e0f99887766", member, true},
		{"9a8b7c6d-5e4f-4a3b-8c2d-1e0f99887766", nil, false},
	} {
		if got := accountOfAnotherMember(tc.linked, tc.member); got != tc.want {
			t.Errorf("accountOfAnotherMember(%q, %v) = %v, want %v", tc.linked, tc.member, got, tc.want)
		}
	}
}
