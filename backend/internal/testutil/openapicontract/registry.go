package openapicontract

import (
	"strings"
	"sync"
)

// Registry resolves path/body placeholder values for synthesized requests.
// It is seeded with stable dev fixture identifiers and, as the runner
// exercises entity create operations, records the IDs it creates so
// subsequent get/update/delete operations for that same entity can target a
// real row instead of a random UUID.
type Registry struct {
	mu          sync.RWMutex
	seeds       map[string]string // normalized well-known placeholder/entity name -> value
	referenceID map[string]string // existing row IDs safe to reuse only as foreign-key references
	createdID   map[string]string // entity name -> most recently created row ID
}

// NewRegistry builds a Registry seeded with the given well-known values.
// Callers typically seed at least: tenantID, companyID, customerID. Seed
// keys are normalized to lowercase so callers don't need to guess whether a
// given path param is spelled "tenantId" or "tenantID" (swagger uses both
// conventions depending on template) — ResolvePathParam always looks up by
// lowercase key.
func NewRegistry(seeds map[string]string) *Registry {
	r := &Registry{
		seeds:       make(map[string]string, len(seeds)*2),
		referenceID: make(map[string]string),
		createdID:   make(map[string]string),
	}
	for k, v := range seeds {
		if v == "" {
			continue
		}
		r.seeds[strings.ToLower(k)] = v
		r.seeds[normalizeEntityLookup(strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(k), "_id"), "id"))] = v
	}
	return r
}

// RecordReferenceID stores an existing fixture row for foreign-key synthesis.
// Unlike created IDs, reference IDs are never used for an entity's generic
// {id} update/delete path, so discovering the authenticated user or employee
// cannot make a later lifecycle probe mutate that fixture.
func (r *Registry) RecordReferenceID(entityName, id string) {
	if r == nil || id == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	key := normalizeEntityLookup(entityName)
	if r.referenceID[key] == "" {
		r.referenceID[key] = id
	}
}

// ResolveReferenceID returns a real row ID suitable for an x-ref-entity
// property. Explicit fixture seeds win, followed by safely discovered fixture
// rows and rows created earlier in the same lifecycle sweep.
func (r *Registry) ResolveReferenceID(entityName string) (string, bool) {
	if r == nil {
		return "", false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	key := normalizeEntityLookup(entityName)
	if id := r.seeds[key]; id != "" {
		return id, true
	}
	if id := r.referenceID[key]; id != "" {
		return id, true
	}
	if id := r.createdID[key]; id != "" {
		return id, true
	}
	return "", false
}

// RecordCreatedID stores the ID returned by a successful entity create so a
// later read/update/delete operation for the same entity can reuse it.
func (r *Registry) RecordCreatedID(entityName, id string) {
	if r == nil || id == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.createdID[normalizeEntityLookup(entityName)] = id
}

// ResolvePathParam returns a value for a path parameter name (without the
// surrounding braces), preferring: (1) a well-known seed value, (2) the last
// created ID for the current entity/function context, (3) a generic
// placeholder UUID that will legitimately 404/400 for reads that need a real
// row — an acceptable SOFT outcome for contract coverage.
func (r *Registry) ResolvePathParam(paramName string, entityContext string) string {
	if r == nil {
		return fallbackPlaceholderID
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	// Exact match first (case-insensitive): covers both "tenantId" and
	// "tenantID" spellings used across the spec's scoped-URL templates.
	if v, ok := r.seeds[strings.ToLower(paramName)]; ok && v != "" {
		return v
	}
	// {id} in an /entities/{entityName}/{id} path refers to the entity in
	// context; other resource-scoped ids (e.g. {customerId}) map by stripping
	// the common "Id"/"ID" suffix and matching against seeds/created IDs.
	if strings.EqualFold(paramName, "id") && entityContext != "" {
		if v, ok := r.createdID[normalizeEntityLookup(entityContext)]; ok {
			return v
		}
	}
	key := strings.ToLower(paramName)
	key = strings.TrimSuffix(key, "_id")
	key = strings.TrimSuffix(key, "id")
	if v, ok := r.seeds[normalizeEntityLookup(key)]; ok && v != "" {
		return v
	}
	if v, ok := r.createdID[normalizeEntityLookup(key)]; ok {
		return v
	}
	return fallbackPlaceholderID
}

func normalizeEntityLookup(value string) string {
	value = strings.ToLower(value)
	return strings.NewReplacer("_", "", "-", "", " ", "").Replace(value)
}

// fallbackPlaceholderID is a syntactically valid UUID that never matches a
// real row; used for path params the registry cannot resolve. Operations
// hit with this value are expected to legitimately 400/404, which classify.go
// treats as SOFT (documented-shaped failure), not HARD.
const fallbackPlaceholderID = "00000000-0000-4000-8000-000000000000"
