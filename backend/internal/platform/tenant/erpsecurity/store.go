package erpsecurity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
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
}

// Store loads and persists tenant_erp_security rows.
type Store struct {
	pool  db.Pool
	mu    sync.RWMutex
	cache map[string]cachedSettings
	sf    singleflight.Group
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
	delete(s.cache, tenantID)
	s.mu.Unlock()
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
		s.mu.RUnlock()

		const q = `SELECT tenant_id, COALESCE(allowed_cidrs, '[]'::jsonb), enforce_on_web, enforce_on_api
			FROM tenant_erp_security WHERE tenant_id = $1`
		// Detach from the leader caller's cancellation so one aborted request does
		// not fail every coalesced concurrent reader waiting on singleflight.
		qctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		var raw []byte
		out := &Settings{TenantID: tenantID}
		err := s.pool.QueryRow(qctx, q, tenantID).Scan(&out.TenantID, &raw, &out.EnforceOnWeb, &out.EnforceOnAPI)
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
		s.cache[tenantID] = cachedSettings{settings: out, expiry: time.Now().Add(settingsCacheTTL)}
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
	s.InvalidateCache(settings.TenantID)
	return nil
}

func (s *Store) save(ctx context.Context, settings Settings, cidrs []byte) error {
	// An operator may change another workspace's list: its row and its audit
	// entry belong to that workspace.
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = settings.TenantID, ""
	ctx = tenant.WithScope(ctx, scope)
	// Read committed: the lock may have waited for a save this one must see.
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if _, err := tx.Exec(ctx, `INSERT INTO tenant_erp_security (tenant_id, allowed_cidrs, enforce_on_web, enforce_on_api, updated_at)
		VALUES ($1, '[]'::jsonb, false, false, NOW()) ON CONFLICT (tenant_id) DO NOTHING`, settings.TenantID); err != nil {
		return err
	}
	var oldRaw []byte
	var old Settings
	if err := tx.QueryRow(ctx, `SELECT COALESCE(allowed_cidrs, '[]'::jsonb), enforce_on_web, enforce_on_api
		FROM tenant_erp_security WHERE tenant_id = $1 FOR UPDATE`, settings.TenantID).Scan(&oldRaw, &old.EnforceOnWeb, &old.EnforceOnAPI); err != nil {
		return err
	}
	if err := json.Unmarshal(oldRaw, &old.AllowedCIDRs); err != nil {
		return fmt.Errorf("stored allowed_cidrs: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE tenant_erp_security
		SET allowed_cidrs = $2, enforce_on_web = $3, enforce_on_api = $4, updated_at = NOW()
		WHERE tenant_id = $1`, settings.TenantID, cidrs, settings.EnforceOnWeb, settings.EnforceOnAPI); err != nil {
		return err
	}
	if changes := audit.Diff(old.auditFields(), settings.auditFields()); len(changes) > 0 {
		entry := audit.NewEntry(ctx, "IPAllowlist", settings.TenantID, "update")
		entry.TenantID, entry.CompanyID = settings.TenantID, ""
		entry.Severity = audit.SeverityHigh
		entry.Changes = changes
		if err := audit.Insert(ctx, tx, entry); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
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
