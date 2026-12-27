package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	invtypes "github.com/LinearBits/linear-erp/internal/modules/invitations/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func recordAnnouncements(t *testing.T) *testutil.EventRecorder {
	t.Helper()
	recorder := testutil.NewEventRecorder()
	registry, previous := crud.NewServiceRegistry(), crud.DefaultRegistry()
	registry.SetOutbox(testutil.BusOutbox{Bus: recorder.Bus})
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	return recorder
}

// wantInvitation is the one event of the recorder: what happened to the
// invitation, told in its company and without the link that lets somebody in.
func wantInvitation(t *testing.T, recorder *testutil.EventRecorder, change, status string) events.Event {
	t.Helper()
	told := recorder.Events()
	if len(told) != 1 {
		t.Fatalf("announced %+v, want one event", told)
	}
	gotChange, gotStatus := events.RecordChangeOf(told[0])
	if gotChange != change || gotStatus != status || told[0].TenantID != "tenant-b" || told[0].CompanyID != "co-1" || told[0].Payload["entity_type"] != "Invitation" {
		t.Fatalf("announced %+v, want %s %s", told[0], change, status)
	}
	raw, err := json.Marshal(told[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "token") {
		t.Fatalf("the invitation's link is announced: %s", raw)
	}
	return told[0]
}

func TestAnInvitationIsAnnouncedWhenSentAndWhenRevoked(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo, &fakeUsers{companyTenant: map[string]string{"co-1": "tenant-b"}}, nil)

	recorder := recordAnnouncements(t)
	inv, err := svc.CreateInvitation(adminCtx(), CreateInvitationInput{Email: "new@example.com", Role: "cashier", CompanyID: "co-1"})
	if err != nil {
		t.Fatal(err)
	}
	sent := wantInvitation(t, recorder, events.RecordCreated, "pending")
	if sent.EntityID != inv.ID || sent.Payload["email"] != "new@example.com" || sent.Payload["role"] != "cashier" || sent.Payload["invited_by"] != "admin" {
		t.Fatalf("announced %+v", sent)
	}

	repo.byToken["tok"] = pendingInvitation("gone@example.com")
	recorder = recordAnnouncements(t)
	if err := svc.DeleteInvitation(adminCtx(), "inv-1", "co-1"); err != nil {
		t.Fatal(err)
	}
	if revoked := wantInvitation(t, recorder, events.RecordDeleted, ""); revoked.EntityID != "inv-1" || revoked.Payload["status"] != "pending" {
		t.Fatalf("announced %+v", revoked)
	}
}

// The company hears who joined, whichever way they came in.
func TestAnAcceptedInvitationIsAnnounced(t *testing.T) {
	known := func() *fakeUsers {
		return &fakeUsers{
			accounts:  map[string]*plugincaps.UserWriteInfo{"ana@example.com": {ID: "u1", TenantID: "tenant-b", Status: "active"}},
			passwords: map[string]string{"ana@example.com": "Current1234!"},
		}
	}
	for name, tc := range map[string]struct {
		users            *fakeUsers
		password, joined string
		shared           bool
	}{
		"with a new account":              {users: &fakeUsers{}, password: "NewPass1234!", joined: "user-new"},
		"over a link the inviter sent on": {users: &fakeUsers{}, password: "NewPass1234!", joined: "user-new", shared: true},
		"with the account they had":       {users: known(), password: "Current1234!", joined: "u1"},
	} {
		t.Run(name, func(t *testing.T) {
			recorder := recordAnnouncements(t)
			repo := newFakeRepo()
			inv := pendingInvitation("ana@example.com")
			inv.LinkShared = tc.shared
			repo.byToken["tok"] = inv
			svc := newTestService(repo, tc.users, nil).WithAccountSetup(&fakeAccountSetup{})
			if _, err := svc.AcceptInvitation(context.Background(), invtypes.InvitationAcceptRequest{Token: "tok", Password: tc.password}); err != nil {
				t.Fatal(err)
			}
			joined := wantInvitation(t, recorder, events.RecordUpdated, "accepted")
			at, _ := joined.Payload["accepted_at"].(time.Time)
			if joined.EntityID != "inv-1" || joined.Payload["user_id"] != tc.joined || time.Since(at) > time.Minute {
				t.Fatalf("announced %+v", joined)
			}
		})
	}
}
