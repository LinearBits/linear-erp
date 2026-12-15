package logic

import (
	"sync"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
)

// snapshotCacheSize bounds the revisions kept in memory: one live revision per
// company rule plus the revisions pinned by in-flight process runs.
const snapshotCacheSize = 512

// snapshot is the decoded content of one logic revision and the scope it
// belongs to.
type snapshot struct {
	tenantID   string
	companyID  string
	workflowID string
	content    workflowbundle.RevisionContent
}

// snapshotCache keeps decoded revisions by id. A revision's content is
// immutable, so entries never go stale; the oldest entry is evicted when the
// cache is full.
type snapshotCache struct {
	mu      sync.Mutex
	max     int
	entries map[string]*snapshot
	order   []string
}

func newSnapshotCache(max int) *snapshotCache {
	return &snapshotCache{max: max, entries: make(map[string]*snapshot, max)}
}

func (c *snapshotCache) get(revisionID string) (*snapshot, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	snap, ok := c.entries[revisionID]
	return snap, ok
}

func (c *snapshotCache) put(revisionID string, snap *snapshot) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[revisionID]; exists {
		return
	}
	if len(c.order) >= c.max {
		delete(c.entries, c.order[0])
		c.order = c.order[1:]
	}
	c.entries[revisionID] = snap
	c.order = append(c.order, revisionID)
}
