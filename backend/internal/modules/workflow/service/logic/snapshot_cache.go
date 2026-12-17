package logic

import (
	"container/list"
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

type snapshotEntry struct {
	id   string
	snap *snapshot
}

// snapshotCache keeps decoded revisions by id using bounded LRU eviction. A
// revision's content is immutable, so entries never go stale.
type snapshotCache struct {
	mu      sync.Mutex
	max     int
	entries map[string]*list.Element
	lru     *list.List
}

func newSnapshotCache(max int) *snapshotCache {
	if max <= 0 {
		max = snapshotCacheSize
	}
	return &snapshotCache{
		max:     max,
		entries: make(map[string]*list.Element, max),
		lru:     list.New(),
	}
}

func (c *snapshotCache) get(revisionID string) (*snapshot, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.entries[revisionID]
	if !ok {
		return nil, false
	}
	c.lru.MoveToFront(el)
	return el.Value.(snapshotEntry).snap, true
}

func (c *snapshotCache) put(revisionID string, snap *snapshot) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, exists := c.entries[revisionID]; exists {
		c.lru.MoveToFront(el)
		return
	}
	el := c.lru.PushFront(snapshotEntry{id: revisionID, snap: snap})
	c.entries[revisionID] = el
	for len(c.entries) > c.max {
		back := c.lru.Back()
		if back == nil {
			break
		}
		evicted := back.Value.(snapshotEntry)
		c.lru.Remove(back)
		delete(c.entries, evicted.id)
	}
}
