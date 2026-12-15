package testutil

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var ErrNotFound = apperr.NotFound("entity", "id")

// MockEntityRepository is a thread-safe in-memory implementation of
// repository.EntityRepository for use in unit tests. It stores entities
// as maps keyed by entity name, then by TenantID, then by ID.
type MockEntityRepository struct {
	mu   sync.RWMutex
	data map[string]map[string]map[string]any

	// ListFilterFunc optionally narrows List/ListData results using filters (e.g. category+key+tenant_id).
	// When nil, List returns all rows for the entity.
	ListFilterFunc func(entity string, filters map[string]any, items []map[string]any) []map[string]any
}

var _ repository.EntityRepository = (*MockEntityRepository)(nil)

func NewMockEntityRepository() *MockEntityRepository {
	return &MockEntityRepository{data: make(map[string]map[string]map[string]any)}
}

// Seed pre-populates entities. Useful in test setup.
func (m *MockEntityRepository) Seed(entity string, items ...map[string]any) {
	entity = entitypolicy.NormalizeEntity(entity)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.data[entity] == nil {
		m.data[entity] = make(map[string]map[string]any)
	}
	for _, item := range items {
		id, _ := item["id"].(string)
		if id == "" {
			continue
		}
		tenantID := asString(item["tenant_id"])
		if tenantID == "" {
			tenantID = "global"
		}
		if m.data[entity][tenantID] == nil {
			m.data[entity][tenantID] = make(map[string]any)
		}
		cpy := make(map[string]any, len(item))
		for k, v := range item {
			cpy[k] = v
		}
		m.data[entity][tenantID][id] = cpy
	}
}

func (m *MockEntityRepository) allItems(entity string) []map[string]any {
	bucket := m.data[entity]
	var items []map[string]any
	for _, tenantBucket := range bucket {
		for _, v := range tenantBucket {
			if m, ok := v.(map[string]any); ok {
				items = append(items, m)
			}
		}
	}
	return items
}

func (m *MockEntityRepository) itemsForTenant(entity string, tenantID string) []map[string]any {
	res := make(map[string]map[string]any)

	if m.data == nil {
		return nil
	}
	entityData := m.data[entity]
	if entityData == nil {
		return nil
	}

	// Add global items first
	for id, v := range entityData["global"] {
		if item, ok := v.(map[string]any); ok {
			res[id] = item
		}
	}

	// Add tenant-specific items (overwrites global if ID overlaps)
	if tenantID != "" && tenantID != "global" {
		for id, v := range entityData[tenantID] {
			if item, ok := v.(map[string]any); ok {
				res[id] = item
			}
		}
	}

	out := make([]map[string]any, 0, len(res))
	for _, item := range res {
		out = append(out, item)
	}
	return out
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

func (m *MockEntityRepository) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	m.mu.RLock()
	defer m.mu.RUnlock()
	tenantID := tenant.FromContext(ctx).TenantID
	if tenantID == "" {
		tenantID = "global"
	}

	if m.data[entity] == nil || m.data[entity][tenantID] == nil || m.data[entity][tenantID][id] == nil {
		// Fallback to check other tenants if it's a global entity or we are in a test that doesn't set context
		for _, bucket := range m.data[entity] {
			if item, ok := bucket[id]; ok {
				return m.clone(item), nil
			}
		}
		return nil, ErrNotFound
	}
	return m.clone(m.data[entity][tenantID][id]), nil
}

func (m *MockEntityRepository) clone(original any) map[string]any {
	origMap, ok := original.(map[string]any)
	if !ok {
		return nil
	}
	cpy := make(map[string]any, len(origMap))
	for k, v := range origMap {
		cpy[k] = v
	}
	return cpy
}

func (m *MockEntityRepository) Create(
	ctx context.Context,
	entity string,
	payload map[string]any,
) (map[string]any, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	m.mu.Lock()
	defer m.mu.Unlock()

	scope := tenant.FromContext(ctx)
	if scope.TenantID != "" || scope.CompanyID != "" {
		payload = scope.InjectData(payload)
	}

	tenantID := scope.TenantID
	if tenantID == "" {
		tenantID = "global"
	}
	if m.data[entity] == nil {
		m.data[entity] = make(map[string]map[string]any)
	}
	if m.data[entity][tenantID] == nil {
		m.data[entity][tenantID] = make(map[string]any)
	}
	if entity == "salepromotionclaim" {
		saleID := conv.AsString(payload["sale_id"])
		promoID := conv.AsString(payload["promotion_id"])
		for _, existing := range m.data[entity][tenantID] {
			row, ok := existing.(map[string]any)
			if !ok {
				continue
			}
			if conv.AsString(row["sale_id"]) == saleID && conv.AsString(row["promotion_id"]) == promoID {
				return nil, &pgconn.PgError{Code: "23505"}
			}
		}
	}
	id, _ := payload["id"].(string)
	cpy := make(map[string]any, len(payload))
	for k, v := range payload {
		cpy[k] = v
	}
	m.data[entity][tenantID][id] = cpy
	return cpy, nil
}

func (m *MockEntityRepository) Update(
	ctx context.Context,
	entity, id string,
	payload map[string]any,
) (map[string]any, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	m.mu.Lock()
	defer m.mu.Unlock()
	tenantID := tenant.FromContext(ctx).TenantID
	if tenantID == "" {
		tenantID = "global"
	}
	if m.data[entity] == nil || m.data[entity][tenantID] == nil || m.data[entity][tenantID][id] == nil {
		return nil, ErrNotFound
	}
	existing := m.data[entity][tenantID][id].(map[string]any)
	for k, v := range payload {
		existing[k] = v
	}
	return existing, nil
}

func (m *MockEntityRepository) UpdateMany(
	ctx context.Context,
	entity string,
	ids []string,
	payload map[string]any,
) (int64, error) {
	var updated int64
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			continue
		}
		if _, err := m.Update(ctx, entity, id, payload); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, nil
}

func (m *MockEntityRepository) Delete(ctx context.Context, entity, id string) (bool, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	m.mu.Lock()
	defer m.mu.Unlock()
	tenantID := tenant.FromContext(ctx).TenantID
	if tenantID == "" {
		tenantID = "global"
	}
	if m.data[entity] == nil || m.data[entity][tenantID] == nil {
		return false, nil
	}
	_, ok := m.data[entity][tenantID][id]
	delete(m.data[entity][tenantID], id)
	return ok, nil
}

func (m *MockEntityRepository) HardDelete(ctx context.Context, entity, id string) (bool, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	return m.Delete(ctx, entity, id)
}

func (m *MockEntityRepository) Archive(ctx context.Context, entity, id string, _ string) (map[string]any, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	m.mu.Lock()
	defer m.mu.Unlock()
	tenantID := tenant.FromContext(ctx).TenantID
	if tenantID == "" {
		tenantID = "global"
	}
	if m.data[entity] == nil || m.data[entity][tenantID] == nil || m.data[entity][tenantID][id] == nil {
		return nil, ErrNotFound
	}
	item := m.data[entity][tenantID][id].(map[string]any)
	item["archived"] = true
	return m.clone(item), nil
}

func (m *MockEntityRepository) Restore(ctx context.Context, entity, id string) (map[string]any, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	m.mu.Lock()
	defer m.mu.Unlock()
	tenantID := tenant.FromContext(ctx).TenantID
	if tenantID == "" {
		tenantID = "global"
	}
	if m.data[entity] == nil || m.data[entity][tenantID] == nil || m.data[entity][tenantID][id] == nil {
		return nil, ErrNotFound
	}
	item := m.data[entity][tenantID][id].(map[string]any)
	item["archived"] = false
	return m.clone(item), nil
}

func (m *MockEntityRepository) Void(ctx context.Context, entity, id string, _ string) (map[string]any, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	m.mu.Lock()
	defer m.mu.Unlock()
	tenantID := tenant.FromContext(ctx).TenantID
	if tenantID == "" {
		tenantID = "global"
	}
	if m.data[entity] == nil || m.data[entity][tenantID] == nil || m.data[entity][tenantID][id] == nil {
		return nil, ErrNotFound
	}
	item := m.data[entity][tenantID][id].(map[string]any)
	item["voided_at"] = time.Now().Format(time.RFC3339)
	return m.clone(item), nil
}

func (m *MockEntityRepository) ResolveRegisterHome(ctx context.Context, registerID string) (string, string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, bucket := range m.data {
		for _, items := range bucket {
			if itemRaw, ok := items[registerID]; ok {
				item := itemRaw.(map[string]any)
				tid, _ := item["tenant_id"].(string)
				cid, _ := item["company_id"].(string)
				return tid, cid, nil
			}
		}
	}
	return "", "", ErrNotFound
}

func (m *MockEntityRepository) AdjustSessionTotalsForVoid(ctx context.Context, sessionID string, voidedTotal float64) error {
	return nil
}
