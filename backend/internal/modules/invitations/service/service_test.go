package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	invtypes "github.com/LinearBits/linear-erp/internal/modules/invitations/types"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// fakeRepo keeps invitations by raw token and records the tenant each
// tenant-confined call ran in.
type fakeRepo struct {
	byToken  map[string]*invtypes.Invitation
	created  []*invtypes.Invitation
	tenants  []string
	accepted []string
	reissued []string
}

func newFakeRepo() *fakeRepo { return &fakeRepo{byToken: map[string]*invtypes.Invitation{}} }

func (r *fakeRepo) Create(ctx context.Context, inv *invtypes.Invitation) error {
	inv.ID, inv.Token, inv.TenantID, inv.Status = "inv-new", "raw-token", tenant.FromContext(ctx).TenantID, "pending"
	r.created = append(r.created, inv)
	return nil
}

func (r *fakeRepo) GetByToken(_ context.Context, token string) (*invtypes.Invitation, error) {
	return r.byToken[token], nil
}

func (r *fakeRepo) ListByCompany(context.Context, string, bool) ([]invtypes.Invitation, error) {
	return nil, nil
}

func (r *fakeRepo) MarkAccepted(ctx context.Context, id string, _ time.Time) error {
	r.tenants = append(r.tenants, tenant.FromContext(ctx).TenantID)
	for _, inv := range r.byToken {
		if inv.ID == id {
			if inv.Status != "pending" {
				return apperr.Conflict("invitation is no longer pending")
			}
			inv.Status = "accepted"
		}
	}
	r.accepted = append(r.accepted, id)
	return nil
}

func (r *fakeRepo) Delete(context.Context, string, string) error { return nil }

func (r *fakeRepo) GetByID(_ context.Context, id, companyID string) (*invtypes.Invitation, error) {
	for _, inv := range r.byToken {
		if inv.ID == id && inv.CompanyID == companyID {
			return inv, nil
		}
	}
	return nil, nil
}

// Reissue moves the invitation to a new token, as the database does: the
// old token no longer finds it.
func (r *fakeRepo) Reissue(_ context.Context, id, companyID, invitedBy string, linkShared bool) (*invtypes.Invitation, error) {
	for token, inv := range r.byToken {
		if inv.ID == id && inv.CompanyID == companyID && inv.Status == "pending" {
			delete(r.byToken, token)
			next := *inv
			next.Token = "reissued-token"
			next.LinkShared = linkShared
			next.InvitedBy = invitedBy
			next.ExpiresAt = time.Now().Add(7 * 24 * time.Hour)
			r.byToken[next.Token] = &next
			r.reissued = append(r.reissued, id)
			return &next, nil
		}
	}
	return nil, nil
}

func (r *fakeRepo) GetPendingByEmail(_ context.Context, addr, companyID string) (*invtypes.Invitation, error) {
	for _, inv := range r.byToken {
		if inv.Email == addr && inv.CompanyID == companyID && inv.Status == "pending" {
			return inv, nil
		}
	}
	return nil, nil
}

type fakeUsers struct {
	accounts      map[string]*plugincaps.UserWriteInfo
	passwords     map[string]string
	companyTenant map[string]string
	lookupScopes  []tenant.Scope
	created       []plugincaps.UserCreateInput
	access        []plugincaps.UserCompanyAccessWrite
	accessTenants []string
	// members lists "userID/companyID" pairs holding an active role.
	members map[string]bool
	// companyLookupErr fails GetCompanyTenantID (a database outage).
	companyLookupErr error
}

func (u *fakeUsers) SyncEmployeeLoginStatus(context.Context, string, string) error { return nil }

func (u *fakeUsers) CheckEmployeeLoginStatus(context.Context, string, string) error { return nil }

func (u *fakeUsers) IsCompanyMember(_ context.Context, userID, companyID string) (bool, error) {
	return u.members[userID+"/"+companyID], nil
}

// CheckRolesToGive holds the caller to the rank rule; the rest of the rules are
// auth/rbac's, tested there and against the database.
func (u *fakeUsers) CheckRolesToGive(ctx context.Context, _ string, roles []plugincaps.CompanyRole) ([]plugincaps.CompanyRole, error) {
	for i := range roles {
		roles[i].RoleType = strings.ToLower(strings.TrimSpace(roles[i].RoleType))
		if rolelevel.AssignmentLevel(roles[i].RoleType) >= 999 || tenant.IsTenantAdminRole(roles[i].RoleType) {
			return nil, apperr.Validation("role must be a company role")
		}
		if !rolelevel.CanAssign(tenant.FromContext(ctx).Role, roles[i].RoleType) {
			return nil, apperr.Forbidden("you cannot give a role at or above your own")
		}
	}
	return roles, nil
}

func (u *fakeUsers) FindByEmail(ctx context.Context, addr string) (*plugincaps.UserWriteInfo, error) {
	u.lookupScopes = append(u.lookupScopes, tenant.FromContext(ctx))
	if acct, ok := u.accounts[addr]; ok {
		return acct, nil
	}
	return nil, plugincaps.ErrUserNotFound
}

func (u *fakeUsers) VerifyPassword(_ context.Context, addr, password string) error {
	if want, ok := u.passwords[addr]; !ok || want != password {
		return apperr.Forbidden("incorrect password for this account")
	}
	return nil
}

func (u *fakeUsers) FindByIDForAuth(context.Context, string) (*plugincaps.UserWriteInfo, error) {
	return nil, plugincaps.ErrUserNotFound
}

func (u *fakeUsers) AddCompanyAccess(ctx context.Context, access plugincaps.UserCompanyAccessWrite) error {
	u.access = append(u.access, access)
	u.accessTenants = append(u.accessTenants, tenant.FromContext(ctx).TenantID)
	return nil
}

func (u *fakeUsers) GetCompanyTenantID(_ context.Context, companyID string) (string, error) {
	if u.companyLookupErr != nil {
		return "", u.companyLookupErr
	}
	return u.companyTenant[companyID], nil
}

func (u *fakeUsers) GetCompanyDisplayName(context.Context, string) (string, error) {
	return "Acme", nil
}

func (u *fakeUsers) CreateUser(ctx context.Context, in plugincaps.UserCreateInput) (*plugincaps.UserWriteInfo, error) {
	if tenant.FromContext(ctx).TenantID != in.TenantID {
		return nil, errors.New("user created outside the invitation's tenant")
	}
	u.created = append(u.created, in)
	return &plugincaps.UserWriteInfo{ID: "user-new", Email: in.Email}, nil
}

type fakeEmail struct {
	mu   sync.Mutex
	sent []email.InvitationData
	done chan struct{}
	// unconfigured makes Available report no outbound email.
	unconfigured bool
}

func (e *fakeEmail) Available() bool { return !e.unconfigured }

func (e *fakeEmail) SendInvitation(_ context.Context, _ string, data email.InvitationData) error {
	e.mu.Lock()
	e.sent = append(e.sent, data)
	e.mu.Unlock()
	close(e.done)
	return nil
}

func newTestService(repo *fakeRepo, users *fakeUsers, mail invtypes.EmailSender) *DefaultService {
	return NewService(repo, users, testutil.NoOpTxManager{}, mail, "app.example.com").
		WithInviterAuthorization(&inviterAuth{roles: map[string]string{"admin": "company_admin"}})
}

func pendingInvitation(addr string) *invtypes.Invitation {
	return &invtypes.Invitation{
		ID: "inv-1", Email: addr, CompanyID: "co-1", TenantID: "tenant-b", Role: "cashier",
		Status: "pending", ExpiresAt: time.Now().Add(time.Hour), InvitedBy: "admin",
	}
}

func adminCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-b", UserID: "admin", Role: "company_admin"})
}

func TestCreateInvitation(t *testing.T) {
	repo := newFakeRepo()
	users := &fakeUsers{companyTenant: map[string]string{"co-1": "tenant-b", "co-other": "tenant-x"}}
	mail := &fakeEmail{done: make(chan struct{})}
	svc := newTestService(repo, users, mail)

	inv, err := svc.CreateInvitation(adminCtx(), CreateInvitationInput{Email: " New@Example.com ", Role: "cashier", CompanyID: "co-1"})
	if err != nil {
		t.Fatal(err)
	}
	if inv.Email != "new@example.com" || inv.InvitedBy != "admin" || inv.TenantID != "tenant-b" {
		t.Fatalf("invitation = %+v", inv)
	}
	select {
	case <-mail.done:
	case <-time.After(5 * time.Second):
		t.Fatal("invitation email not sent")
	}
	if got := mail.sent[0].InviteURL; got != "https://app.example.com/accept-invite?token=raw-token" {
		t.Fatalf("invite URL = %q", got)
	}
	// The emailed link goes to the invitee's mailbox only: whoever sent the
	// invitation must not be able to open it and pick the invitee's password.
	if !inv.EmailQueued || inv.InviteURL != "" || inv.LinkShared || repo.created[0].LinkShared {
		t.Fatalf("an emailed invitation must not hand its link back: %+v", inv)
	}

	for name, in := range map[string]CreateInvitationInput{
		"role above caller":       {Email: "a@example.com", Role: "tenant_admin", CompanyID: "co-1"},
		"tenant-wide role":        {Email: "a@example.com", Role: "owner", CompanyID: "co-1"},
		"caller's own rank":       {Email: "a@example.com", Role: "company_admin", CompanyID: "co-1"},
		"unknown role":            {Email: "a@example.com", Role: "member", CompanyID: "co-1"},
		"no role":                 {Email: "a@example.com", CompanyID: "co-1"},
		"other tenant's company":  {Email: "a@example.com", Role: "cashier", CompanyID: "co-other"},
		"invalid email":           {Email: "not-an-email", Role: "cashier", CompanyID: "co-1"},
		"company scope mismatch ": {Email: "a@example.com", Role: "cashier", CompanyID: "co-2"},
	} {
		ctx := adminCtx()
		if name == "company scope mismatch " {
			ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-b", CompanyID: "co-1", UserID: "admin", Role: "company_admin"})
		}
		if _, err := newTestService(newFakeRepo(), users, nil).CreateInvitation(ctx, in); err == nil {
			t.Errorf("%s: expected refusal", name)
		}
	}
}

// Without outbound email the inviter still gets the link to hand over, and is
// told no email was sent. The link is in the create response only: the list
// never carries it.
func TestCreateInvitation_NoEmailConfiguredStillReturnsTheLink(t *testing.T) {
	users := &fakeUsers{companyTenant: map[string]string{"co-1": "tenant-b"}}
	for name, mail := range map[string]invtypes.EmailSender{
		"no mail service": nil,
		"mail not set up": &fakeEmail{done: make(chan struct{}), unconfigured: true},
	} {
		inv, err := newTestService(newFakeRepo(), users, mail).CreateInvitation(adminCtx(), CreateInvitationInput{Email: "x@example.com", Role: "cashier", CompanyID: "co-1"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if inv.EmailQueued || inv.InviteURL != "https://app.example.com/accept-invite?token=raw-token" || !inv.LinkShared {
			t.Fatalf("%s: %+v", name, inv)
		}
	}
	raw, err := json.Marshal(invtypes.Invitation{Token: "secret"})
	if err != nil || strings.Contains(string(raw), "secret") {
		t.Fatalf("an invitation row must never serialize its token: %s %v", raw, err)
	}
}

// The workspace owner (tenant_admin) invites every shop role; a company admin
// invites staff below them but not another admin.
func TestCreateInvitation_ShopRolesByCallerRank(t *testing.T) {
	users := &fakeUsers{companyTenant: map[string]string{"co-1": "tenant-b"}}
	ctxFor := func(role string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-b", UserID: "u", Role: role})
	}
	for _, role := range []string{"cashier", "inventory_staff", "company_admin"} {
		if _, err := newTestService(newFakeRepo(), users, nil).CreateInvitation(ctxFor("tenant_admin"), CreateInvitationInput{Email: "a@example.com", Role: role, CompanyID: "co-1"}); err != nil {
			t.Errorf("tenant_admin inviting %s: %v", role, err)
		}
	}
	for _, role := range []string{"cashier", "inventory_staff"} {
		if _, err := newTestService(newFakeRepo(), users, nil).CreateInvitation(ctxFor("company_admin"), CreateInvitationInput{Email: "a@example.com", Role: role, CompanyID: "co-1"}); err != nil {
			t.Errorf("company_admin inviting %s: %v", role, err)
		}
	}
	if _, err := newTestService(newFakeRepo(), users, nil).CreateInvitation(ctxFor("company_admin"), CreateInvitationInput{Email: "a@example.com", Role: "company_admin", CompanyID: "co-1"}); err == nil {
		t.Error("a company admin must not invite another company admin")
	}
}

// Inviting someone who already works in the company is refused, at invite
// time and, if they joined meanwhile, at accept time: accepting would replace
// their role.
func TestInvitation_RefusesExistingMember(t *testing.T) {
	users := &fakeUsers{
		companyTenant: map[string]string{"co-1": "tenant-b"},
		accounts:      map[string]*plugincaps.UserWriteInfo{"known@example.com": {ID: "u1", TenantID: "tenant-b", Status: "active"}},
		passwords:     map[string]string{"known@example.com": "Current1234!"},
		members:       map[string]bool{"u1/co-1": true},
	}
	_, err := newTestService(newFakeRepo(), users, nil).CreateInvitation(adminCtx(), CreateInvitationInput{Email: "known@example.com", Role: "cashier", CompanyID: "co-1"})
	if !apperr.IsConflict(err) {
		t.Fatalf("invite of a member: err = %v, want conflict", err)
	}

	repo := newFakeRepo()
	repo.byToken["tok"] = pendingInvitation("known@example.com")
	_, err = newTestService(repo, users, nil).AcceptInvitation(context.Background(), invtypes.InvitationAcceptRequest{Token: "tok", Password: "Current1234!"})
	if !apperr.IsConflict(err) {
		t.Fatalf("accept by a member: err = %v, want conflict", err)
	}
	if len(repo.accepted) != 0 || len(users.access) != 0 {
		t.Fatalf("a refused accept wrote: accepted=%v access=%v", repo.accepted, users.access)
	}

	// A member of another company of the tenant may be invited.
	users.members = map[string]bool{"u1/co-2": true}
	if _, err := newTestService(newFakeRepo(), users, nil).CreateInvitation(adminCtx(), CreateInvitationInput{Email: "known@example.com", Role: "cashier", CompanyID: "co-1"}); err != nil {
		t.Fatalf("invite of another company's member: %v", err)
	}
}

func TestCreateInvitation_RefusesDuplicatePending(t *testing.T) {
	repo := newFakeRepo()
	repo.byToken["t"] = pendingInvitation("dup@example.com")
	users := &fakeUsers{companyTenant: map[string]string{"co-1": "tenant-b"}}
	_, err := newTestService(repo, users, nil).CreateInvitation(adminCtx(), CreateInvitationInput{Email: "dup@example.com", Role: "cashier", CompanyID: "co-1"})
	if !apperr.IsConflict(err) {
		t.Fatalf("err = %v, want conflict", err)
	}
}

func TestCreateInvitation_ReplacesExpiredPending(t *testing.T) {
	repo := newFakeRepo()
	expired := pendingInvitation("old@example.com")
	expired.ExpiresAt = time.Now().Add(-time.Hour)
	repo.byToken["t"] = expired
	users := &fakeUsers{companyTenant: map[string]string{"co-1": "tenant-b"}}
	_, err := newTestService(repo, users, nil).CreateInvitation(adminCtx(), CreateInvitationInput{Email: "old@example.com", Role: "cashier", CompanyID: "co-1"})
	if err != nil {
		t.Fatalf("an expired invitation must not block a new one: %v", err)
	}
	if len(repo.created) != 1 {
		t.Fatalf("created = %d, want 1", len(repo.created))
	}
}

// Resending a pending invitation hands out a new link (the old one stops
// working), renews an expired one, and is refused to a caller who could not
// grant its role or when the invitation is no longer pending.
func TestResendInvitation(t *testing.T) {
	users := &fakeUsers{companyTenant: map[string]string{"co-1": "tenant-b"}}
	repo := newFakeRepo()
	expired := pendingInvitation("late@example.com")
	expired.ExpiresAt = time.Now().Add(-time.Hour)
	repo.byToken["old-token"] = expired
	mail := &fakeEmail{done: make(chan struct{})}

	got, err := newTestService(repo, users, mail).ResendInvitation(adminCtx(), "inv-1", "co-1")
	if err != nil {
		t.Fatalf("resend: %v", err)
	}
	if got.InviteURL != "" || !got.EmailQueued || got.LinkShared {
		t.Fatalf("resend response = %+v", got)
	}
	if !got.ExpiresAt.After(time.Now()) {
		t.Fatalf("a resent invitation must be valid again, expires %v", got.ExpiresAt)
	}
	select {
	case <-mail.done:
	case <-time.After(5 * time.Second):
		t.Fatal("resent invitation not emailed")
	}
	if inv, _ := repo.GetByToken(context.Background(), "old-token"); inv != nil {
		t.Fatal("the earlier link must stop working")
	}

	// A cashier-rank caller may not hand out a fresh company-admin link.
	repo = newFakeRepo()
	admin := pendingInvitation("boss@example.com")
	admin.Role = "company_admin"
	repo.byToken["t"] = admin
	if _, err := newTestService(repo, users, nil).ResendInvitation(adminCtx(), "inv-1", "co-1"); err == nil {
		t.Fatal("a company admin must not resend a company-admin invitation")
	}
	if len(repo.reissued) != 0 {
		t.Fatalf("a refused resend reissued the link: %v", repo.reissued)
	}

	// Accepted: nothing to resend.
	repo = newFakeRepo()
	accepted := pendingInvitation("done@example.com")
	accepted.Status = "accepted"
	repo.byToken["t"] = accepted
	if _, err := newTestService(repo, users, nil).ResendInvitation(adminCtx(), "inv-1", "co-1"); !apperr.IsNotFound(err) {
		t.Fatalf("resend of an accepted invitation: err = %v, want not found", err)
	}

	// Another tenant's company.
	if _, err := newTestService(newFakeRepo(), &fakeUsers{companyTenant: map[string]string{"co-1": "tenant-x"}}, nil).
		ResendInvitation(adminCtx(), "inv-1", "co-1"); err == nil {
		t.Fatal("resend in another tenant's company must be refused")
	}
}

func TestCheckCompany_LookupFailureIsNotForbidden(t *testing.T) {
	users := &fakeUsers{companyLookupErr: errors.New("connection refused")}
	_, err := newTestService(newFakeRepo(), users, nil).ResendInvitation(adminCtx(), "inv-1", "co-1")
	if err == nil || apperr.IsForbidden(err) {
		t.Fatalf("a failed company lookup must not read as another tenant's company: %v", err)
	}
}

func TestValidateInvitationToken(t *testing.T) {
	repo := newFakeRepo()
	repo.byToken["tok"] = pendingInvitation("known@example.com")
	expired := pendingInvitation("late@example.com")
	expired.ExpiresAt = time.Now().Add(-time.Minute)
	repo.byToken["old"] = expired
	users := &fakeUsers{accounts: map[string]*plugincaps.UserWriteInfo{
		"known@example.com": {ID: "u1", TenantID: "tenant-b", FullName: "Known User"},
		"other@example.com": {ID: "u2", TenantID: "tenant-a", FullName: "Other Workspace"},
	}}
	repo.byToken["tok-other"] = pendingInvitation("other@example.com")
	svc := newTestService(repo, users, nil)

	// On a tenant host the request scope carries that tenant; the account
	// lookup must still be global.
	hostCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-b"})
	resp, err := svc.ValidateInvitationToken(hostCtx, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Valid || !resp.User.Exists || resp.User.FullName != "Known User" || resp.Company.Name != "Acme" {
		t.Fatalf("resp = %+v user=%+v", resp, resp.User)
	}
	if scope := users.lookupScopes[0]; scope.TenantID != "" {
		t.Fatalf("account lookup ran in tenant %q, want a global lookup", scope.TenantID)
	}

	// An account of another workspace is neither confirmed nor named: the
	// inviter holds the link, and must not learn who is registered elsewhere.
	other, err := svc.ValidateInvitationToken(hostCtx, "tok-other")
	if err != nil {
		t.Fatal(err)
	}
	if !other.Valid || other.User.Exists || other.User.FullName != "other" {
		t.Fatalf("other workspace's account: resp = %+v user=%+v", other, other.User)
	}
	// Opened on another workspace's address, the invitation is not shown.
	wrongHost := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-z"})
	if resp, err := svc.ValidateInvitationToken(wrongHost, "tok"); err != nil || resp.Valid {
		t.Fatalf("on another workspace's host: resp = %+v err = %v, want not valid", resp, err)
	}
	if _, err := svc.AcceptInvitation(wrongHost, invtypes.InvitationAcceptRequest{Token: "tok", Password: "NewPass1234!", FullName: "X"}); err == nil {
		t.Fatal("accepted on another workspace's host")
	}

	for token, want := range map[string]string{"old": "invitation has expired", "nope": "invalid invitation"} {
		resp, err := svc.ValidateInvitationToken(context.Background(), token)
		if err != nil || resp.Valid || resp.Error != want {
			t.Fatalf("%s: resp=%+v err=%v", token, resp, err)
		}
	}
}

func TestAcceptInvitation_NewAccount(t *testing.T) {
	repo := newFakeRepo()
	repo.byToken["tok"] = pendingInvitation("new@example.com")
	users := &fakeUsers{}
	svc := newTestService(repo, users, nil)

	if _, err := svc.AcceptInvitation(context.Background(), invtypes.InvitationAcceptRequest{Token: "tok", Password: "NewPass1234!"}); err != nil {
		t.Fatal(err)
	}
	if len(users.created) != 1 || users.created[0].TenantID != "tenant-b" || users.created[0].Roles[0].RoleType != "cashier" || users.created[0].CompanyID != "co-1" {
		t.Fatalf("created = %+v", users.created)
	}
	// The link reached only the invitee's mailbox: the address is proven.
	if v := users.created[0].EmailVerified; v == nil || !*v {
		t.Fatalf("an emailed link's account must start confirmed, got %v", v)
	}
	if len(repo.tenants) != 1 || repo.tenants[0] != "tenant-b" {
		t.Fatalf("claim ran in tenants %v, want the invitation's tenant", repo.tenants)
	}
	if _, err := svc.AcceptInvitation(context.Background(), invtypes.InvitationAcceptRequest{Token: "tok", Password: "NewPass1234!"}); err == nil {
		t.Fatal("invitation accepted twice")
	}
}

func TestAcceptInvitation_ExistingAccountOfAnotherTenantIsRefused(t *testing.T) {
	repo := newFakeRepo()
	repo.byToken["tok"] = pendingInvitation("known@example.com")
	users := &fakeUsers{
		accounts:  map[string]*plugincaps.UserWriteInfo{"known@example.com": {ID: "u1", TenantID: "tenant-a", Status: "active"}},
		passwords: map[string]string{"known@example.com": "Current1234!"},
	}
	svc := newTestService(repo, users, nil)

	// The other tenant is named only to whoever proves the account is theirs.
	_, err := svc.AcceptInvitation(context.Background(), invtypes.InvitationAcceptRequest{Token: "tok", Password: "Wrong12345!"})
	if !apperr.IsForbidden(err) {
		t.Fatalf("wrong password: err = %v, want forbidden", err)
	}
	_, err = svc.AcceptInvitation(context.Background(), invtypes.InvitationAcceptRequest{Token: "tok", Password: "Current1234!"})
	if !apperr.IsConflict(err) {
		t.Fatalf("account of another tenant: err = %v, want conflict", err)
	}
	if len(repo.accepted) != 0 || len(users.access) != 0 || len(users.created) != 0 {
		t.Fatalf("a refused accept wrote: accepted=%v access=%v created=%v", repo.accepted, users.access, users.created)
	}
}

func TestAcceptInvitation_ExistingAccount(t *testing.T) {
	acceptAsExistingAccount(t, "tenant-b")
}

// A tenant-less account granted a company would sign in to the workspace and
// be refused on every request: it is refused at accept instead, after the
// password, with nothing written.
func TestAcceptInvitation_TenantlessAccountIsRefused(t *testing.T) {
	repo := newFakeRepo()
	repo.byToken["tok"] = pendingInvitation("known@example.com")
	users := &fakeUsers{
		accounts:  map[string]*plugincaps.UserWriteInfo{"known@example.com": {ID: "u1", Status: "active"}},
		passwords: map[string]string{"known@example.com": "Current1234!"},
	}
	_, err := newTestService(repo, users, nil).AcceptInvitation(context.Background(), invtypes.InvitationAcceptRequest{Token: "tok", Password: "Current1234!"})
	if !apperr.IsConflict(err) {
		t.Fatalf("tenant-less account: err = %v, want conflict", err)
	}
	if len(repo.accepted) != 0 || len(users.access) != 0 || len(users.created) != 0 {
		t.Fatalf("a refused accept wrote: accepted=%v access=%v created=%v", repo.accepted, users.access, users.created)
	}
}

type fakeAccountSetup struct {
	sent        []string
	unavailable bool
}

func (a *fakeAccountSetup) SendAccountSetupEmail(_ context.Context, userID string) (bool, error) {
	if a.unavailable {
		return false, nil
	}
	a.sent = append(a.sent, userID)
	return true, nil
}

// A link the inviter was handed proves nothing about the invitee's mailbox:
// the account it creates does not take the password typed on the accept page
// (the link's holder may have typed it) and is emailed a set-password link
// instead. Where no email can be sent, the link creates no account.
func TestAcceptInvitation_SharedLinkSetsThePasswordByEmail(t *testing.T) {
	shared := func() (*fakeRepo, *fakeUsers) {
		repo := newFakeRepo()
		inv := pendingInvitation("new@example.com")
		inv.LinkShared = true
		repo.byToken["tok"] = inv
		return repo, &fakeUsers{}
	}
	req := invtypes.InvitationAcceptRequest{Token: "tok", Password: "NewPass1234!"}

	repo, users := shared()
	setup := &fakeAccountSetup{}
	res, err := newTestService(repo, users, nil).WithAccountSetup(setup).AcceptInvitation(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(users.created) != 1 || users.created[0].Password == req.Password || users.created[0].Password == "" || users.created[0].EmailVerified != nil {
		t.Fatalf("a shared link's account must not take the typed password: %+v", users.created)
	}
	if len(setup.sent) != 1 || setup.sent[0] != "user-new" {
		t.Fatalf("set-password link sent to %v", setup.sent)
	}
	if body, _ := res.(map[string]any); body["password_setup_emailed"] != true {
		t.Fatalf("response must say the password is set from the email: %v", res)
	}

	repo, users = shared()
	if _, err := newTestService(repo, users, nil).AcceptInvitation(context.Background(), req); !apperr.IsConflict(err) {
		t.Fatalf("no way to confirm: err = %v, want conflict", err)
	}
	if len(repo.accepted) != 0 || len(users.created) != 0 {
		t.Fatalf("refused accept wrote: accepted=%v created=%v", repo.accepted, users.created)
	}

	repo, users = shared()
	if _, err := newTestService(repo, users, nil).WithAccountSetup(&fakeAccountSetup{unavailable: true}).AcceptInvitation(context.Background(), req); !apperr.IsConflict(err) {
		t.Fatalf("email not configured: err = %v, want conflict", err)
	}
}

func acceptAsExistingAccount(t *testing.T, accountTenant string) {
	repo := newFakeRepo()
	repo.byToken["tok"] = pendingInvitation("known@example.com")
	users := &fakeUsers{
		accounts:  map[string]*plugincaps.UserWriteInfo{"known@example.com": {ID: "u1", TenantID: accountTenant, Status: "active"}},
		passwords: map[string]string{"known@example.com": "Current1234!"},
	}
	svc := newTestService(repo, users, nil)

	_, err := svc.AcceptInvitation(context.Background(), invtypes.InvitationAcceptRequest{Token: "tok", Password: "Wrong12345!"})
	if !apperr.IsForbidden(err) {
		t.Fatalf("wrong password: err = %v, want forbidden", err)
	}
	if len(repo.accepted) != 0 {
		t.Fatal("invitation claimed despite a wrong password")
	}

	if _, err := svc.AcceptInvitation(context.Background(), invtypes.InvitationAcceptRequest{Token: "tok", Password: "Current1234!"}); err != nil {
		t.Fatal(err)
	}
	if len(users.created) != 0 {
		t.Fatal("a second account was created for an existing email")
	}
	if len(users.access) != 1 || users.access[0].UserID != "u1" || users.access[0].CompanyID != "co-1" || users.accessTenants[0] != "tenant-b" {
		t.Fatalf("access = %+v in tenants %v", users.access, users.accessTenants)
	}
}

func TestAcceptInvitation_RefusesClosedOrPasswordlessAccounts(t *testing.T) {
	for name, acct := range map[string]*plugincaps.UserWriteInfo{
		"suspended":   {ID: "u1", Status: "suspended"},
		"no password": {ID: "u2", Status: "active"},
	} {
		repo := newFakeRepo()
		repo.byToken["tok"] = pendingInvitation("known@example.com")
		users := &fakeUsers{accounts: map[string]*plugincaps.UserWriteInfo{"known@example.com": acct}, passwords: map[string]string{}}
		if acct.ID == "u1" {
			users.passwords["known@example.com"] = "Current1234!"
		}
		_, err := newTestService(repo, users, nil).AcceptInvitation(context.Background(), invtypes.InvitationAcceptRequest{Token: "tok", Password: "Current1234!"})
		if err == nil || len(repo.accepted) != 0 || len(users.access) != 0 {
			t.Fatalf("%s: err=%v accepted=%v access=%v", name, err, repo.accepted, users.access)
		}
	}
}

func TestAccountEligibleForInvitation(t *testing.T) {
	for _, status := range []string{"suspended", "disabled", "deleted", "banned", "inactive", "locked", "terminated", "deactivated"} {
		if accountEligibleForInvitation(status) {
			t.Fatalf("status %q: expected the invite to be refused", status)
		}
	}
	if !accountEligibleForInvitation("active") || !accountEligibleForInvitation("") {
		t.Fatal("active and unset statuses must stay eligible")
	}
}

func TestAcceptInvitation_VerifiesPasswordBeforeAccountStatus(t *testing.T) {
	repo := newFakeRepo()
	repo.byToken["tok"] = pendingInvitation("suspended@example.com")
	users := &fakeUsers{
		accounts:  map[string]*plugincaps.UserWriteInfo{"suspended@example.com": {ID: "u1", Status: "suspended"}},
		passwords: map[string]string{"suspended@example.com": "CorrectPass123!"},
	}
	_, err := newTestService(repo, users, nil).AcceptInvitation(context.Background(), invtypes.InvitationAcceptRequest{
		Token: "tok", Password: "WrongPassword!",
	})
	if err == nil || strings.Contains(strings.ToLower(err.Error()), "not eligible") {
		t.Fatalf("err = %v, want password verification error (must not reveal suspended status)", err)
	}
}

// heldEmail sends once release is closed.
type heldEmail struct {
	fakeEmail
	release chan struct{}
}

func (e *heldEmail) SendInvitation(ctx context.Context, to string, data email.InvitationData) error {
	<-e.release
	return e.fakeEmail.SendInvitation(ctx, to, data)
}

func TestDrainWaitsForInvitationEmails(t *testing.T) {
	users := &fakeUsers{companyTenant: map[string]string{"co-1": "tenant-b"}}
	mail := &heldEmail{fakeEmail: fakeEmail{done: make(chan struct{})}, release: make(chan struct{})}
	svc := newTestService(newFakeRepo(), users, mail)
	if _, err := svc.CreateInvitation(adminCtx(), CreateInvitationInput{CompanyID: "co-1", Email: "new@example.com", Role: "cashier"}); err != nil {
		t.Fatal(err)
	}
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	if err := svc.Drain(ended); err == nil {
		t.Fatal("drain did not wait for the email being sent")
	}
	close(mail.release)
	if err := svc.Drain(context.Background()); err != nil || len(mail.sent) != 1 {
		t.Fatalf("drain = %v with %d emails sent, want the email sent", err, len(mail.sent))
	}
}
