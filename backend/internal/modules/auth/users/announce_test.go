package users

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// announcement is a record event in the words a workflow's trigger uses.
type announcement struct{ event, record, id, change, status string }

// recordAnnouncements collects what the services under test tell workflows
// about their records.
func recordAnnouncements(t *testing.T) *testutil.EventRecorder {
	t.Helper()
	recorder := testutil.NewEventRecorder()
	registry, previous := crud.NewServiceRegistry(), crud.DefaultRegistry()
	registry.SetOutbox(testutil.BusOutbox{Bus: recorder.Bus})
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	return recorder
}

// announced lists the events of the recorder, and fails when one of them
// carries a secret.
func announced(t *testing.T, recorder *testutil.EventRecorder) []announcement {
	t.Helper()
	var out []announcement
	for _, e := range recorder.Events() {
		wantNoSecrets(t, string(e.Type), e.Payload)
		change, status := events.RecordChangeOf(e)
		out = append(out, announcement{string(e.Type), conv.AsString(e.Payload["entity_type"]), e.EntityID, change, status})
	}
	return out
}

func wantNoSecrets(t *testing.T, event string, payload map[string]any) {
	t.Helper()
	for key := range payload {
		if slices.ContainsFunc([]string{"password", "hash", "token", "secret", "fingerprint"}, func(word string) bool { return strings.Contains(key, word) }) {
			t.Fatalf("%s carries %q", event, key)
		}
	}
}

func wantAnnounced(t *testing.T, recorder *testutil.EventRecorder, want ...announcement) {
	t.Helper()
	if got := announced(t, recorder); !slices.Equal(got, want) {
		t.Fatalf("announced = %+v\nwant %+v", got, want)
	}
}

// A new account is part of the save that makes it, and is told as a record of
// the workspace: who it is, not what opens it.
func TestAnAccountIsAnnouncedWithTheSaveThatMakesIt(t *testing.T) {
	outbox := &recordingOutbox{}
	svc := newTestService(t, Deps{Outbox: outbox})
	user := &types.User{
		ID: "u-new", TenantID: "t1", DefaultCompanyID: "c1", Email: "new@example.com", FullName: "Ana", Status: "active",
		PasswordHash: "$2a$", BadgeID: "B-1", Barcode: "123", InvitationToken: "tok", EmployeeID: "e-1",
	}
	if err := svc.publishUserCreated(context.Background(), user, "cashier"); err != nil {
		t.Fatal(err)
	}
	if len(outbox.events) != 1 {
		t.Fatalf("events = %+v", outbox.events)
	}
	got := outbox.events[0]
	change, status := events.RecordChangeOf(events.Event{Type: got.Type, Payload: got.Payload})
	if got.Type != events.UserCreated || got.TenantID != "t1" || got.CompanyID != "c1" || got.EntityID != "u-new" ||
		change != events.RecordCreated || status != "active" || got.Payload["full_name"] != "Ana" || got.Payload["role"] != "cashier" {
		t.Fatalf("event = %+v", got)
	}
	wantNoSecrets(t, string(got.Type), got.Payload)
	if got.Payload["badge_id"] != nil || got.Payload["barcode"] != nil {
		t.Fatalf("what opens the till is told: %+v", got.Payload)
	}

	refusal := apperr.Validation("no new accounts this week")
	svc = newTestService(t, Deps{Outbox: refusingOutbox{refusal}})
	if err := svc.publishUserCreated(context.Background(), user, "cashier"); !errors.Is(err, refusal) {
		t.Fatalf("err = %v, want the rule's refusal", err)
	}
}

type refusingOutbox struct{ err error }

func (o refusingOutbox) PublishEventTx(context.Context, events.Type, string, string, string, map[string]any) error {
	return o.err
}

// A save of an account tells what it changed, once: a sign-in that was closed
// or opened, or other details. A new password alone is nobody else's business.
func TestASavedAccountTellsWhatChanged(t *testing.T) {
	for what, tc := range map[string]struct {
		save       types.UpdateUserRequest
		wantStatus string
		want       []announcement
	}{
		"closed":          {save: types.UpdateUserRequest{Status: "suspended"}, wantStatus: "suspended"},
		"renamed":         {save: types.UpdateUserRequest{FullName: "Ana Lima"}, want: []announcement{{"entity.updated", "User", "admin-2", events.RecordUpdated, ""}}},
		"a new password":  {save: types.UpdateUserRequest{Password: "A-New-Pass-123"}},
		"nothing changed": {save: types.UpdateUserRequest{Status: "active"}},
	} {
		t.Run(what, func(t *testing.T) {
			recorder := recordAnnouncements(t)
			svc, ctx := guardService(t, true)
			svc.userRepo = &writableAccountRepo{svc.userRepo.(*accountRepo)}
			outbox := &recordingOutbox{}
			svc.outbox = outbox
			if _, err := svc.UpdateUser(ctx, "admin-2", tc.save); err != nil {
				t.Fatal(err)
			}
			wantAnnounced(t, recorder, tc.want...)
			if tc.wantStatus == "" {
				if len(outbox.events) != 0 {
					t.Fatalf("status events = %+v, want none", outbox.events)
				}
				return
			}
			if len(outbox.events) != 1 {
				t.Fatalf("status events = %+v, want one", outbox.events)
			}
			got := outbox.events[0]
			change, status := events.RecordChangeOf(events.Event{Type: got.Type, Payload: got.Payload})
			if got.Type != events.UserStatusChanged || change != events.RecordUpdated || status != tc.wantStatus || got.Payload["previous_status"] != "active" {
				t.Fatalf("event = %+v", got)
			}
			wantNoSecrets(t, string(got.Type), got.Payload)
		})
	}
}

// Somebody who leaves loses the sign-in with the employment, and workflows
// hear of both: only the employment was told before.
func TestHRClosingASignInIsAnnounced(t *testing.T) {
	shop := newTillShop(t)
	outbox := &recordingOutbox{}
	shop.svc.outbox = outbox
	shop.svc.userRepo = employeeAccounts{shop.users}
	shop.svc.hrAccounts = func(context.Context) (plugincaps.HRAccountsPort, error) { return nil, nil }
	if err := shop.svc.SyncEmployeeLoginStatus(shop.as("adm", "company_admin"), "e-karim", "terminated"); err != nil {
		t.Fatal(err)
	}
	if len(outbox.events) != 1 || outbox.events[0].Type != events.UserStatusChanged || outbox.events[0].EntityID != "karim" ||
		outbox.events[0].Payload["previous_status"] != "active" || outbox.events[0].Payload["status"] != "inactive" {
		t.Fatalf("events = %+v", outbox.events)
	}
}

type employeeAccounts struct{ *tillAccounts }

func (r employeeAccounts) FindByEmployeeID(context.Context, string) (*types.User, error) {
	return nil, types.ErrUserNotFound
}

func (r employeeAccounts) UpdateStatus(_ context.Context, u *types.User) error {
	r.accounts[u.ID] = u
	return nil
}

// An account that is ended keeps its employment records, and ends the
// employment once: whoever already left is not let go again.
func TestEndingAnAccountEndsTheEmploymentOnce(t *testing.T) {
	recorder := recordAnnouncements(t)
	shop := newTillShop(t)
	for _, id := range []string{"e-karim", "e-gone"} {
		if err := shop.svc.syncEmployeeStatus(shop.as("adm", "company_admin"), id, "terminated"); err != nil {
			t.Fatal(err)
		}
	}
	wantAnnounced(t, recorder, announcement{"entity.updated", "Employee", "e-karim", events.RecordUpdated, ""})
}

func TestADeletedAccountIsAnnounced(t *testing.T) {
	recorder := recordAnnouncements(t)
	shop := newTillShop(t)
	shop.svc.userRepo = employeeAccounts{shop.users}
	if err := shop.svc.DeleteUser(shop.as("adm", "company_admin"), "karim"); err != nil {
		t.Fatal(err)
	}
	if got := announced(t, recorder); !slices.Contains(got, announcement{"entity.deleted", "User", "karim", events.RecordDeleted, ""}) {
		t.Fatalf("announced = %+v", got)
	}
}

// A customer's card that gets a sign-in is told once, however often the account
// is saved.
func TestTheSignInOnACustomersCardIsAnnounced(t *testing.T) {
	recorder := recordAnnouncements(t)
	shop := newTillShop(t)
	shop.repo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Amal Hassan"})
	for range 2 {
		if err := shop.svc.syncCustomerUserLink(shop.as("adm", "company_admin"), "cust-1", "karim"); err != nil {
			t.Fatal(err)
		}
	}
	wantAnnounced(t, recorder, announcement{"entity.updated", "Customer", "cust-1", events.RecordUpdated, ""})
	if card, err := shop.repo.Get(t.Context(), "Customer", "cust-1"); err != nil || card["user_id"] != "karim" {
		t.Fatalf("the card: %v %v", card, err)
	}
}

// Somebody let in at the till is an employee and an account like any other to
// the company's rules and workflows; what opens the till is not told.
func TestTillStaffAreAnnounced(t *testing.T) {
	t.Run("somebody new", func(t *testing.T) {
		recorder := recordAnnouncements(t)
		shop := newTillShop(t)
		out, err := shop.svc.CreatePosStaff(shop.as("mgr", "manager"), types.CreatePosStaffRequest{FullName: "Omar", POSRole: "cashier", BadgeID: "NEW"}, shop.setPIN)
		if err != nil {
			t.Fatal(err)
		}
		wantAnnounced(t, recorder,
			announcement{"entity.created", "User", out.UserID, events.RecordCreated, "active"},
			announcement{"entity.created", "Employee", out.EmployeeID, events.RecordCreated, ""},
		)
		if hired := conv.AsString(shop.employee(t, out.EmployeeID)["hire_date"]); hired != time.Now().UTC().Format(time.DateOnly) {
			t.Fatalf("hired on %q, want today", hired)
		}
	})
	t.Run("another role", func(t *testing.T) {
		recorder := recordAnnouncements(t)
		shop := newTillShop(t)
		role := "supervisor"
		if _, err := shop.svc.UpdatePosStaff(shop.as("mgr", "manager"), types.UpdatePosStaffRequest{EmployeeID: "e-sara", POSRole: &role}); err != nil {
			t.Fatal(err)
		}
		wantAnnounced(t, recorder, announcement{"entity.updated", "Employee", "e-sara", events.RecordUpdated, ""})
	})
	t.Run("out again", func(t *testing.T) {
		recorder := recordAnnouncements(t)
		shop := newTillShop(t)
		if err := shop.svc.RemovePosStaff(shop.as("mgr", "manager"), types.RemovePosStaffRequest{EmployeeID: "e-karim"}); err != nil {
			t.Fatal(err)
		}
		wantAnnounced(t, recorder, announcement{"entity.updated", "Employee", "e-karim", events.RecordUpdated, ""})
	})
}

// Leaving one of several companies ends the roles there; the sign-in stays.
func TestRolesThatEndWithTheEmploymentAreAnnounced(t *testing.T) {
	recorder := recordAnnouncements(t)
	shop := newTillShop(t)
	role := map[string]any{"tenant_id": "t1", "member_id": "karim", "role_type": "cashier", "status": "active", "is_active": true}
	for id, of := range map[string]map[string]any{
		"r-here":  {"company_id": "c1", "is_default": true},
		"r-ended": {"company_id": "c1", "status": "revoked", "is_active": false},
		"r-other": {"company_id": "c2"},
	} {
		row := maps.Clone(role)
		maps.Copy(row, of)
		row["id"] = id
		shop.repo.Seed("UserRole", row)
	}
	if err := shop.svc.endCompanyRoles(shop.as("adm", "company_admin"), shop.users.accounts["karim"], "e-karim", "c1", true); err != nil {
		t.Fatal(err)
	}
	wantAnnounced(t, recorder, announcement{"entity.status_changed", "UserRole", "r-here", events.RecordUpdated, "revoked"})
	// The database refuses a role that is over and still the person's default.
	if role, err := shop.repo.Get(t.Context(), "UserRole", "r-here"); err != nil || role["is_default"] != false {
		t.Fatalf("the ended role: %v %v", role, err)
	}
}
