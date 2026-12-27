package service

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/apikeys/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type fakeAPIKeyRepo struct {
	inserted *types.APIKey
	rolledBy string
	entries  []audit.Entry
}

func (r *fakeAPIKeyRepo) Lock(_ context.Context, id, companyID string) (*types.APIKey, error) {
	return &types.APIKey{ID: id, CompanyID: companyID, TenantID: "tenant-1", Name: "Sync", KeyPrefix: "lb_oldprefix", CreatedBy: "u-old"}, nil
}

func (r *fakeAPIKeyRepo) WithAudit(ctx context.Context, change func(context.Context) (*audit.Entry, error)) error {
	entry, err := change(ctx)
	if err == nil && entry != nil {
		r.entries = append(r.entries, audit.RedactEntry(*entry))
	}
	return err
}

func (r *fakeAPIKeyRepo) Insert(_ context.Context, key *types.APIKey) error {
	cp := *key
	r.inserted = &cp
	return nil
}

func (r *fakeAPIKeyRepo) ListPage(context.Context, string, types.ListFilter) (types.ListPage, error) {
	return types.ListPage{Items: []types.APIKey{}}, nil
}

func (r *fakeAPIKeyRepo) ListByCompany(context.Context, string) ([]types.APIKey, error) {
	return nil, nil
}

func (r *fakeAPIKeyRepo) Delete(context.Context, string, string) error {
	return nil
}

func (r *fakeAPIKeyRepo) Scopes(context.Context, string, string) ([]string, error) {
	return nil, nil
}

func (r *fakeAPIKeyRepo) UpdateHash(_ context.Context, _, _, _, _, rolledBy string) error {
	r.rolledBy = rolledBy
	return nil
}

func (r *fakeAPIKeyRepo) Verify(context.Context, string) (*types.APIKey, error) {
	return nil, nil
}

func (r *fakeAPIKeyRepo) CompanyInTenant(context.Context, string, string) (bool, error) {
	return true, nil
}

func TestCreate_RequiresTenantCompanyAndNameBeforeInsert(t *testing.T) {
	creatorlessCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})
	validCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", UserID: "user-1"})
	tests := []struct {
		name string
		ctx  context.Context
		key  *types.APIKey
		want string
	}{
		{name: "nil key", key: nil, want: "api key is required"},
		{
			name: "missing tenant", key: &types.APIKey{
				TenantID: "forged-tenant", CreatedBy: "forged-user", CompanyID: "co-1", Name: "sync",
				Scopes: []string{types.ScopeReadSales},
			}, want: "tenant_id is required",
		},
		{
			name: "missing creator", ctx: creatorlessCtx,
			key:  &types.APIKey{CompanyID: "co-1", Name: "sync", CreatedBy: "forged-user", Scopes: []string{types.ScopeReadSales}},
			want: "authenticated user is required",
		},
		{
			name: "missing company", ctx: validCtx,
			key: &types.APIKey{Name: "sync", Scopes: []string{types.ScopeReadSales}}, want: "company_id is required",
		},
		{
			name: "missing name", ctx: validCtx,
			key: &types.APIKey{CompanyID: "co-1", Scopes: []string{types.ScopeReadSales}}, want: "name is required",
		},
		{
			name: "no scope", ctx: validCtx,
			key: &types.APIKey{CompanyID: "co-1", Name: "sync"}, want: "at least one scope is required",
		},
		{
			name: "unknown scope", ctx: validCtx,
			key: &types.APIKey{CompanyID: "co-1", Name: "sync", Scopes: []string{"write:everything"}}, want: "unknown scope",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeAPIKeyRepo{}
			ctx := tc.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			raw, err := NewService(repo).Create(ctx, tc.key)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q error, got raw=%q err=%v", tc.want, raw, err)
			}
			// The caller's mistake: a 4xx, never an opaque 500.
			if status := apperr.HTTPStatus(err); status < 400 || status >= 500 {
				t.Fatalf("status=%d for %q, want a client error", status, tc.want)
			}
			if raw != "" {
				t.Fatalf("raw key=%q want empty on validation failure", raw)
			}
			if repo.inserted != nil {
				t.Fatalf("expected no insert on validation failure, got %+v", repo.inserted)
			}
		})
	}
}

func TestCreate_UsesTenantScopeAndNormalizesBeforePersisting(t *testing.T) {
	repo := &fakeAPIKeyRepo{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-from-context", UserID: "creator-from-context"})
	raw, err := NewService(repo).Create(ctx, &types.APIKey{
		TenantID:  "attacker-tenant",
		CreatedBy: "forged-user",
		CompanyID: " co-1 ",
		Name:      " Sync Key ",
		Scopes:    []string{" READ:sales ", types.ScopeReadSales, types.ScopeWriteSales},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !strings.HasPrefix(raw, "lb_") {
		t.Fatalf("raw key=%q want lb_ prefix", raw)
	}
	if repo.inserted == nil {
		t.Fatal("expected insert")
	}
	if repo.inserted.TenantID != "tenant-from-context" {
		t.Fatalf("tenant_id=%q want tenant-from-context", repo.inserted.TenantID)
	}
	if repo.inserted.CreatedBy != "creator-from-context" {
		t.Fatalf("created_by=%q want creator-from-context", repo.inserted.CreatedBy)
	}
	if repo.inserted.CompanyID != "co-1" || repo.inserted.Name != "Sync Key" {
		t.Fatalf("unexpected normalized key: %+v", repo.inserted)
	}
	if repo.inserted.KeyHash == "" || repo.inserted.KeyHash == raw {
		t.Fatalf("expected stored hash, got %q", repo.inserted.KeyHash)
	}
	if repo.inserted.KeyPrefix != raw[:11] {
		t.Fatalf("key_prefix=%q want %q", repo.inserted.KeyPrefix, raw[:11])
	}
	if len(repo.inserted.Scopes) != 2 || repo.inserted.Scopes[0] != types.ScopeReadSales ||
		repo.inserted.Scopes[1] != types.ScopeWriteSales {
		t.Fatalf("unexpected scopes: %#v", repo.inserted.Scopes)
	}
	if repo.inserted.ID == "" || repo.inserted.CreatedAt.IsZero() || repo.inserted.UpdatedAt.IsZero() {
		t.Fatalf("expected generated metadata: %+v", repo.inserted)
	}
}

type foreignCompanyRepo struct{ fakeAPIKeyRepo }

func (foreignCompanyRepo) CompanyInTenant(context.Context, string, string) (bool, error) {
	return false, nil
}

func TestCreate_RejectsCompanyOutsideTenant(t *testing.T) {
	repo := &foreignCompanyRepo{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-a", UserID: "u1"})
	_, err := NewService(repo).Create(ctx, &types.APIKey{CompanyID: "company-of-b", Name: "k", Scopes: []string{"read:sales"}})
	if err == nil {
		t.Fatal("expected a company from another tenant to be rejected")
	}
	if repo.inserted != nil {
		t.Fatal("no key may be inserted for a foreign company")
	}
}

// Whoever rolls a key holds its new secret: the key becomes theirs, so it
// keeps no more than their permissions and stops when they leave.
func TestRoll_MakesTheCallerTheKeysCreator(t *testing.T) {
	repo := &fakeAPIKeyRepo{}
	svc := NewService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "co-1", UserID: "user-b"})
	if _, err := svc.Roll(ctx, "key-1", "co-1"); err != nil {
		t.Fatal(err)
	}
	if repo.rolledBy != "user-b" {
		t.Fatalf("rolled by %q, want user-b", repo.rolledBy)
	}
	anonymous := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "co-1"})
	if _, err := svc.Roll(anonymous, "key-1", "co-1"); apperr.HTTPStatus(err) != http.StatusUnauthorized {
		t.Fatalf("roll without a user: err = %v, want unauthorized", err)
	}
}

// Every change to a key leaves one entry that names the key and what changed,
// and never the key itself or its hash.
func TestKeyChangesAreAudited(t *testing.T) {
	repo := &fakeAPIKeyRepo{}
	svc := NewService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", UserID: "u-new"})

	key := &types.APIKey{CompanyID: "co-1", Name: "Sync", Scopes: []string{types.ScopeReadSales}}
	first, err := svc.Create(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Roll(ctx, "key-1", "co-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, "key-1", "co-1"); err != nil {
		t.Fatal(err)
	}

	if len(repo.entries) != 3 {
		t.Fatalf("%d entries, want 3", len(repo.entries))
	}
	for i, action := range []string{"create", "roll", "delete"} {
		e := repo.entries[i]
		if e.Action != action || e.EntityName != "Sync" || e.TenantID != "tenant-1" || e.CompanyID != "co-1" || e.UserID != "u-new" || e.Severity != audit.SeverityHigh {
			t.Errorf("entry %d = %+v", i, e)
		}
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{first, second, types.HashKey(first), types.HashKey(second)} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("the %s entry holds a key or its hash: %s", action, raw)
			}
		}
	}
	if got := repo.entries[0].Metadata["starts_with"]; got != first[:11] {
		t.Errorf("a new key is recorded as starting with %v, want %s", got, first[:11])
	}
	changed := map[string]audit.ChangeSet{}
	for _, c := range repo.entries[1].Changes {
		changed[c.Field] = c
	}
	if c := changed["starts_with"]; c.OldValue != "lb_oldprefix" || c.NewValue != second[:11] {
		t.Errorf("roll recorded %+v", c)
	}
	if c := changed["works_as_user"]; c.OldValue != "u-old" || c.NewValue != "u-new" {
		t.Errorf("roll recorded %+v", c)
	}
}

// The company's workflows hear of every key that is made, renewed or removed,
// and never the key, its hash or how it starts.
func TestKeyChangesAreAnnounced(t *testing.T) {
	recorder := testutil.NewEventRecorder()
	registry, previous := crud.NewServiceRegistry(), crud.DefaultRegistry()
	registry.SetOutbox(testutil.BusOutbox{Bus: recorder.Bus})
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })

	svc := NewService(&fakeAPIKeyRepo{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", UserID: "u-new"})
	first, err := svc.Create(ctx, &types.APIKey{CompanyID: "co-1", Name: "Sync", Scopes: []string{types.ScopeReadSales}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Roll(ctx, "key-1", "co-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, "key-1", "co-1"); err != nil {
		t.Fatal(err)
	}

	told := recorder.Events()
	if len(told) != 3 {
		t.Fatalf("announced %+v, want three events", told)
	}
	for i, want := range []struct{ change, worksAs string }{{events.RecordCreated, "u-new"}, {events.RecordUpdated, "u-new"}, {events.RecordDeleted, "u-old"}} {
		change, _ := events.RecordChangeOf(told[i])
		if change != want.change || told[i].TenantID != "tenant-1" || told[i].CompanyID != "co-1" || told[i].Payload["entity_type"] != "ApiKey" ||
			told[i].Payload["name"] != "Sync" || told[i].Payload["created_by"] != want.worksAs {
			t.Errorf("event %d = %+v, want %+v", i, told[i], want)
		}
		raw, err := json.Marshal(told[i])
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{first, second, first[:11], second[:11], "lb_oldprefix", types.HashKey(first), types.HashKey(second)} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("event %d holds a key or part of it: %s", i, raw)
			}
		}
	}
}
