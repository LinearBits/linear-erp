package erpsecurity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/singleflight"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/ipallowlist"
)

const settingsCacheTTL = 5 * time.Minute

type cachedSettings struct {
	settings *Settings
	expiry   time.Time
}

// Settings holds ERP-wide tenant security configuration.
type Settings struct {
	TenantID     string   `json:"tenant_id"`
	AllowedCIDRs []string `json:"allowed_cidrs"`
	EnforceOnWeb bool     `json:"enforce_on_web"`
	EnforceOnAPI bool     `json:"enforce_on_api"`
	// SignIn is read with the allowlist and saved by SaveSignInRules.
	SignIn SignInRules `json:"-"`
}

// Store loads and persists tenant_erp_security rows.
type Store struct {
	pool       db.Pool
	mu         sync.RWMutex
	cache      map[string]cachedSettings
	soleOwners map[soleOwnerKey]soleOwnerAnswer
	// forgotten counts invalidations: a read that began before one is not kept.
	forgotten uint64
	sf        singleflight.Group
	// hostMethods is set by UseHostSignIn, tellOthers by OnChange.
	hostMethods atomic.Pointer[func() []string]
	tellOthers  atomic.Pointer[func(tenantID string)]
}

func NewStore(pool db.Pool) *Store {
	return &Store{pool: pool, cache: make(map[string]cachedSettings)}
}

// InvalidateCache drops cached settings for a tenant (call after Upsert).
func (s *Store) InvalidateCache(tenantID string) {
	if s == nil || tenantID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgotten++
	delete(s.cache, tenantID)
	for key := range s.soleOwners {
		if key.tenantID == tenantID {
			delete(s.soleOwners, key)
		}
	}
}

// OnChange calls tell with the tenant whose settings were saved here, so other
// server processes forget theirs too.
func (s *Store) OnChange(tell func(tenantID string)) { s.tellOthers.Store(&tell) }

func (s *Store) changed(tenantID string) {
	s.InvalidateCache(tenantID)
	if tell := s.tellOthers.Load(); tell != nil {
		(*tell)(tenantID)
	}
}

// InvalidateAll drops the cached settings of every tenant.
func (s *Store) InvalidateAll() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgotten++
	clear(s.cache)
	clear(s.soleOwners)
}

func (s *Store) Get(ctx context.Context, tenantID string) (*Settings, error) {
	if s == nil {
		return &Settings{TenantID: tenantID}, nil
	}
	s.mu.RLock()
	if entry, ok := s.cache[tenantID]; ok && time.Now().Before(entry.expiry) {
		s.mu.RUnlock()
		return entry.settings, nil
	}
	s.mu.RUnlock()

	v, err, _ := s.sf.Do(tenantID, func() (any, error) {
		// Re-check inside the flight: another goroutine may have populated the
		// cache while this one waited to become the leader.
		s.mu.RLock()
		if entry, ok := s.cache[tenantID]; ok && time.Now().Before(entry.expiry) {
			s.mu.RUnlock()
			return entry.settings, nil
		}
		forgotten := s.forgotten
		s.mu.RUnlock()

		const q = `SELECT tenant_id, COALESCE(allowed_cidrs, '[]'::jsonb), enforce_on_web, enforce_on_api,
			COALESCE(sign_in_methods, '{}'), COALESCE(max_session_hours, 0)
			FROM tenant_erp_security WHERE tenant_id = $1`
		// Detach from the leader caller's cancellation so one aborted request does
		// not fail every coalesced concurrent reader waiting on singleflight.
		// Scoped to the workspace asked about: a caller without a scope (a live
		// connection being opened) would be shown no row, and "no rules" would
		// then be kept for everyone.
		qctx, cancel := context.WithTimeout(tenant.WithScope(context.WithoutCancel(ctx), tenant.Scope{TenantID: tenantID}), 5*time.Second)
		defer cancel()
		var raw []byte
		out := &Settings{TenantID: tenantID}
		err := s.pool.QueryRow(qctx, q, tenantID).Scan(&out.TenantID, &raw, &out.EnforceOnWeb, &out.EnforceOnAPI,
			&out.SignIn.Methods, &out.SignIn.MaxSessionHours)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				out = &Settings{TenantID: tenantID, AllowedCIDRs: nil}
			} else {
				err = fmt.Errorf("get tenant erp security: %w", err)
				logging.LogInfraFailure(qctx, "tenant.erpsecurity.get_failed", "erpsecurity.Store.Get", "query_row", err)
				return nil, err
			}
		} else if len(raw) > 0 {
			if err := json.Unmarshal(raw, &out.AllowedCIDRs); err != nil {
				err = fmt.Errorf("unmarshal tenant allowed_cidrs: %w", err)
				logging.LogInfraFailure(qctx, "tenant.erpsecurity.unmarshal_failed", "erpsecurity.Store.Get", "unmarshal_cidrs", err)
				return nil, err
			}
		}
		out.AllowedCIDRs = ipallowlist.NormalizeCIDRs(out.AllowedCIDRs)

		s.mu.Lock()
		if s.forgotten == forgotten {
			s.cache[tenantID] = cachedSettings{settings: out, expiry: time.Now().Add(settingsCacheTTL)}
		}
		s.mu.Unlock()
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*Settings), nil
}

// Upsert saves the workspace's allowlist and, in the same transaction, who
// changed it from what to what: a change nobody can account for is not made.
func (s *Store) Upsert(ctx context.Context, settings Settings) error {
	settings.AllowedCIDRs = ipallowlist.NormalizeCIDRs(settings.AllowedCIDRs)
	raw, err := json.Marshal(settings.AllowedCIDRs)
	if err != nil {
		logging.LogInfraFailure(ctx, "tenant.erpsecurity.marshal_failed", "erpsecurity.Store.Upsert", "marshal_cidrs", err)
		return err
	}
	if err := s.save(ctx, settings, raw); err != nil {
		err = fmt.Errorf("upsert tenant erp security: %w", err)
		logging.LogInfraFailure(ctx, "tenant.erpsecurity.upsert_failed", "erpsecurity.Store.Upsert", "exec", err)
		return err
	}
	s.changed(settings.TenantID)
	return nil
}

func (s *Store) save(ctx context.Context, settings Settings, cidrs []byte) error {
	return s.change(ctx, settings.TenantID, func(ctx context.Context, tx pgx.Tx) (*audit.Entry, error) {
		var oldRaw []byte
		var old Settings
		if err := tx.QueryRow(ctx, `SELECT COALESCE(allowed_cidrs, '[]'::jsonb), enforce_on_web, enforce_on_api
			FROM tenant_erp_security WHERE tenant_id = $1 FOR UPDATE`, settings.TenantID).Scan(&oldRaw, &old.EnforceOnWeb, &old.EnforceOnAPI); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(oldRaw, &old.AllowedCIDRs); err != nil {
			return nil, fmt.Errorf("stored allowed_cidrs: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE tenant_erp_security
			SET allowed_cidrs = $2, enforce_on_web = $3, enforce_on_api = $4, updated_at = NOW()
			WHERE tenant_id = $1`, settings.TenantID, cidrs, settings.EnforceOnWeb, settings.EnforceOnAPI); err != nil {
			return nil, err
		}
		return securityEntry(ctx, "IPAllowlist", settings.TenantID, old.auditFields(), settings.auditFields()), nil
	})
}

// change runs one change of the workspace's security row with the audit entry
// it returns (nil: nothing changed), both or neither.
func (s *Store) change(ctx context.Context, tenantID string, apply func(context.Context, pgx.Tx) (*audit.Entry, error)) error {
	// An operator may change another workspace's list: its row and its audit
	// entry belong to that workspace.
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = tenantID, ""
	ctx = tenant.WithScope(ctx, scope)
	// Read committed: the lock may have waited for a save this one must see.
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if _, err := tx.Exec(ctx, `INSERT INTO tenant_erp_security (tenant_id, allowed_cidrs, enforce_on_web, enforce_on_api, updated_at)
		VALUES ($1, '[]'::jsonb, false, false, NOW()) ON CONFLICT (tenant_id) DO NOTHING`, tenantID); err != nil {
		return err
	}
	entry, err := apply(ctx, tx)
	if err != nil {
		return err
	}
	if entry != nil {
		if err := audit.Insert(ctx, tx, *entry); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func securityEntry(ctx context.Context, entityType, tenantID string, before, after map[string]any) *audit.Entry {
	changes := audit.Diff(before, after)
	if len(changes) == 0 {
		return nil
	}
	entry := audit.NewEntry(ctx, entityType, tenantID, "update")
	entry.TenantID, entry.CompanyID = tenantID, ""
	entry.Severity = audit.SeverityHigh
	entry.Changes = changes
	return &entry
}

func (s Settings) auditFields() map[string]any {
	cidrs := make([]any, 0, len(s.AllowedCIDRs))
	for _, cidr := range ipallowlist.NormalizeCIDRs(s.AllowedCIDRs) {
		cidrs = append(cidrs, cidr)
	}
	return map[string]any{"allowed_ranges": cidrs, "enforce_on_web": s.EnforceOnWeb, "enforce_on_api": s.EnforceOnAPI}
}

// AllowsClientIP checks enforcement flags for the request surface.
func (s Settings) AllowsClientIP(clientIP string, surface string) bool {
	if len(s.AllowedCIDRs) == 0 {
		return true
	}
	switch surface {
	case "web":
		if !s.EnforceOnWeb {
			return true
		}
	case "api":
		if !s.EnforceOnAPI {
			return true
		}
	}
	return ipallowlist.IsAllowed(clientIP, s.AllowedCIDRs)
}
