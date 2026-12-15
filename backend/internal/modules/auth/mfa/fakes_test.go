package mfa

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/preferences"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

var testSecrets = secretbox.New(testutil.EncryptionKey, "mfa-secrets")

func sealTestSecret(userID, seed string) string {
	sealed, err := testSecrets.Seal(seed, userID)
	if err != nil {
		panic(err)
	}
	return sealed
}

func mustJSON(v map[string]any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

func prefKey(tenantID, userID string) string {
	return tenantID + ":" + userID
}

func newTestRepo(user *types.User) *mfaTestUserRepo {
	return &mfaTestUserRepo{prefs: &mfaPrefsRepo{byKey: map[string]*types.UserPreferences{}}, user: user}
}

// newTestService wires repo with stores that accept every first claim.
func newTestService(repo *mfaTestUserRepo) *Service {
	return newTestServiceWith(repo, allowLimiter{}, &fakeTOTPLedger{used: map[string]bool{}})
}

func newTestServiceWith(repo *mfaTestUserRepo, rl RateLimiter, steps StepLedger) *Service {
	return NewService(Deps{
		Users:       repo,
		Preferences: preferences.NewService(repo),
		Secrets:     testSecrets,
		RateLimiter: rl,
		Steps:       steps,
		Audit:       platformaudit.NullWriter{},
	})
}

type allowLimiter struct{}

func (allowLimiter) Allow(context.Context, string, int, time.Duration) (bool, error) {
	return true, nil
}

type fakeTOTPLedger struct {
	mu   sync.Mutex
	down bool
	used map[string]bool
}

func (f *fakeTOTPLedger) Claim(_ context.Context, userID, _ string, step int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return false, errStoreDown
	}
	k := userID + ":" + strconv.FormatInt(step, 10)
	if f.used[k] {
		return false, nil
	}
	f.used[k] = true
	return true, nil
}

type mfaPrefsRepo struct {
	mu    sync.Mutex
	byKey map[string]*types.UserPreferences
}

func (r *mfaPrefsRepo) get(_ context.Context, tenantID, userID string) (*types.UserPreferences, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.byKey[prefKey(tenantID, userID)]
	if !ok {
		return nil, nil
	}
	cp := *p
	return &cp, nil
}

func (r *mfaPrefsRepo) seed(_ context.Context, tenantID, userID string, _ *types.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := prefKey(tenantID, userID)
	if _, ok := r.byKey[key]; ok {
		return nil
	}
	r.byKey[key] = &types.UserPreferences{TenantID: tenantID, UserID: userID}
	return nil
}

func (r *mfaPrefsRepo) merge(
	_ context.Context,
	tenantID, userID string,
	patch types.UserPreferencesPatch,
) (*types.UserPreferences, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := prefKey(tenantID, userID)
	p := r.byKey[key]
	if p == nil {
		p = &types.UserPreferences{TenantID: tenantID, UserID: userID}
		r.byKey[key] = p
	}
	if patch.SecuritySettings != nil {
		merged := map[string]any{}
		if len(p.SecuritySettings) > 0 {
			_ = json.Unmarshal(p.SecuritySettings, &merged)
		}
		incoming := map[string]any{}
		_ = json.Unmarshal(*patch.SecuritySettings, &incoming)
		for k, v := range incoming {
			if v == nil {
				delete(merged, k)
			} else {
				merged[k] = v
			}
		}
		p.SecuritySettings, _ = json.Marshal(merged)
	}
	return p, nil
}

type mfaTestUserRepo struct {
	// Calls outside the preferences and user lookups panic.
	authrepo.UserRepository
	prefs *mfaPrefsRepo
	user  *types.User
	// noTenantRoles makes ResolveTenantForUser find no tenant, as for a
	// platform operator.
	noTenantRoles bool
}

func (r *mfaTestUserRepo) FindByID(_ context.Context, id string) (*types.User, error) {
	if r.user != nil && r.user.ID == id {
		cp := *r.user
		return &cp, nil
	}
	return nil, types.ErrUserNotFound
}

func (r *mfaTestUserRepo) GetUserPreferences(ctx context.Context, tenantID, userID string) (*types.UserPreferences, error) {
	return r.prefs.get(ctx, tenantID, userID)
}

func (r *mfaTestUserRepo) SeedUserPreferencesFromUser(ctx context.Context, tenantID, userID string, u *types.User) error {
	return r.prefs.seed(ctx, tenantID, userID, u)
}

func (r *mfaTestUserRepo) MergeUserPreferences(
	ctx context.Context,
	tenantID, userID string,
	patch types.UserPreferencesPatch,
) (*types.UserPreferences, error) {
	return r.prefs.merge(ctx, tenantID, userID, patch)
}

func (r *mfaTestUserRepo) ResolveTenantForUser(_ context.Context, _ string) (string, error) {
	if r.noTenantRoles {
		return "", nil
	}
	return "t1", nil
}

func (r *mfaTestUserRepo) RemoveSecurityListItem(_ context.Context, tenantID, userID, key, item string) (int, bool, error) {
	return r.prefs.removeSecurityListItem(tenantID, userID, key, item)
}

// removeSecurityListItem mirrors the repository's conditional update: one
// item leaves the list under one lock, every other key is kept.
func (r *mfaPrefsRepo) removeSecurityListItem(tenantID, userID, key, item string) (int, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.byKey[prefKey(tenantID, userID)]
	if p == nil {
		return 0, false, nil
	}
	settings := map[string]any{}
	_ = json.Unmarshal(p.SecuritySettings, &settings)
	list, _ := settings[key].([]any)
	rest, removed := []any{}, false
	for _, v := range list {
		if v == item {
			removed = true
			continue
		}
		rest = append(rest, v)
	}
	if !removed {
		return 0, false, nil
	}
	settings[key] = rest
	p.SecuritySettings, _ = json.Marshal(settings)
	return len(rest), true, nil
}
