package logic

import (
	"container/list"
	"crypto/sha256"
	"sync"
	"sync/atomic"

	zen "github.com/gorules/zen-go"
	"golang.org/x/sync/singleflight"
)

// defaultDecisionCacheMax bounds the number of compiled native Zen decisions
// retained in memory. Each entry is keyed by the SHA-256 of its JDM bytes so
// identical published rules and templates share one compiled native graph.
const defaultDecisionCacheMax = 512

var sharedZenEngine = sync.OnceValue(func() zen.Engine {
	return zen.NewEngine(zen.EngineConfig{})
})

// compiledDecision is a validated, compiled zen.Decision and its pre-parsed
// node-type index. Native memory is freed only when refs reaches zero, so an
// eviction while evaluations are in flight never causes a use-after-free.
type compiledDecision struct {
	key       [32]byte
	decision  zen.Decision
	nodeTypes map[string]string
	refs      atomic.Int64
	elem      *list.Element
}

func (c *compiledDecision) retain() {
	c.refs.Add(1)
}

func (c *compiledDecision) release() {
	if c == nil {
		return
	}
	if c.refs.Add(-1) == 0 && c.decision != nil {
		c.decision.Dispose()
	}
}

// DecisionCacheStats reports compiled Zen decision cache activity.
type DecisionCacheStats struct {
	Size      int
	Hits      uint64
	Misses    uint64
	Evictions uint64
}

type decisionCache struct {
	mu        sync.Mutex
	max       int
	entries   map[[32]byte]*compiledDecision
	lru       *list.List
	flight    singleflight.Group
	hits      atomic.Uint64
	misses    atomic.Uint64
	evictions atomic.Uint64
}

func newDecisionCache(max int) *decisionCache {
	if max <= 0 {
		max = defaultDecisionCacheMax
	}
	return &decisionCache{
		max:     max,
		entries: make(map[[32]byte]*compiledDecision, max),
		lru:     list.New(),
	}
}

var defaultDecisionCache = newDecisionCache(defaultDecisionCacheMax)

// GetDecisionCacheStats returns snapshot metrics for the shared Zen decision cache.
func GetDecisionCacheStats() DecisionCacheStats {
	return defaultDecisionCache.stats()
}

// ResetDecisionCache drops every compiled entry from the shared cache. Any
// in-flight evaluations retain their native handle until they complete.
func ResetDecisionCache() {
	defaultDecisionCache.reset()
}

func (c *decisionCache) stats() DecisionCacheStats {
	c.mu.Lock()
	size := len(c.entries)
	c.mu.Unlock()
	return DecisionCacheStats{
		Size:      size,
		Hits:      c.hits.Load(),
		Misses:    c.misses.Load(),
		Evictions: c.evictions.Load(),
	}
}

func (c *decisionCache) reset() {
	c.mu.Lock()
	evicted := make([]*compiledDecision, 0, len(c.entries))
	for _, entry := range c.entries {
		evicted = append(evicted, entry)
	}
	c.entries = make(map[[32]byte]*compiledDecision, c.max)
	c.lru.Init()
	c.mu.Unlock()
	for _, entry := range evicted {
		entry.release()
	}
}

func (c *decisionCache) contains(jdmJSON []byte) bool {
	key := sha256.Sum256(jdmJSON)
	c.mu.Lock()
	_, ok := c.entries[key]
	c.mu.Unlock()
	return ok
}

// acquire returns a retained compiledDecision for jdmJSON. Callers MUST invoke
// entry.release() exactly once when finished with the native handle.
func (c *decisionCache) acquire(jdmJSON []byte) (*compiledDecision, error) {
	key := sha256.Sum256(jdmJSON)
	if entry := c.getRetained(key); entry != nil {
		c.hits.Add(1)
		return entry, nil
	}
	c.misses.Add(1)

	_, err, _ := c.flight.Do(string(key[:]), func() (any, error) {
		// Re-check inside singleflight in case another caller populated it.
		if existing := c.getRetained(key); existing != nil {
			existing.release()
			return nil, nil
		}
		entry, compileErr := compileJDM(key, jdmJSON)
		if compileErr != nil {
			return nil, compileErr
		}
		c.put(entry)
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	if entry := c.getRetained(key); entry != nil {
		return entry, nil
	}
	// Under extreme churn (e.g. cache size 1), our freshly inserted entry may
	// have been evicted before we retained it. Compile an uncached ephemeral
	// handle with refcount 1 so the caller still succeeds cleanly.
	return compileJDM(key, jdmJSON)
}

func (c *decisionCache) getRetained(key [32]byte) *compiledDecision {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return nil
	}
	c.lru.MoveToFront(entry.elem)
	entry.retain()
	return entry
}

func (c *decisionCache) put(entry *compiledDecision) {
	var toRelease []*compiledDecision
	c.mu.Lock()
	if _, exists := c.entries[entry.key]; exists {
		c.mu.Unlock()
		entry.release()
		return
	}
	entry.elem = c.lru.PushFront(entry)
	c.entries[entry.key] = entry
	for len(c.entries) > c.max {
		back := c.lru.Back()
		if back == nil {
			break
		}
		victim := back.Value.(*compiledDecision)
		c.lru.Remove(back)
		delete(c.entries, victim.key)
		c.evictions.Add(1)
		toRelease = append(toRelease, victim)
	}
	c.mu.Unlock()
	for _, victim := range toRelease {
		victim.release()
	}
}

type createDecisionError struct {
	err error
}

func (e *createDecisionError) Error() string { return e.err.Error() }
func (e *createDecisionError) Unwrap() error { return e.err }

func compileJDM(key [32]byte, jdmJSON []byte) (*compiledDecision, error) {
	types, err := parseAndCheckJDMDocument(jdmJSON)
	if err != nil {
		return nil, err
	}
	dec, err := sharedZenEngine().CreateDecision(jdmJSON)
	if err != nil {
		return nil, &createDecisionError{err: err}
	}
	entry := &compiledDecision{
		key:       key,
		decision:  dec,
		nodeTypes: types,
	}
	entry.refs.Store(1)
	return entry, nil
}
