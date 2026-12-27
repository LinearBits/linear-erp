package logic

import (
	"bytes"
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
)

const (
	// DefaultCrossRequestCacheTTL matches features.companyFlagCacheTTL: a change
	// is announced to every replica at once, and one that misses it picks it up
	// within this window.
	DefaultCrossRequestCacheTTL = 15 * time.Second
	defaultSourceCacheMax       = 2048
)

// sourceCache keeps resolved production rule sources, published workflow table
// JDM documents and the list of what a company has live between requests, until
// one of them changes (rulecache.Shared).
type sourceCache struct {
	sources         *rulecache.Shared[*Source]
	publishedTables *rulecache.Shared[[]byte]
	inheritedTables *rulecache.Shared[[]byte]
	live            *rulecache.Shared[map[string]struct{}]
}

func newSourceCache(ttl time.Duration, maxEntries int) *sourceCache {
	if ttl <= 0 {
		ttl = DefaultCrossRequestCacheTTL
	}
	if maxEntries <= 0 {
		maxEntries = defaultSourceCacheMax
	}
	return &sourceCache{
		sources:         rulecache.NewShared[*Source](ttl, maxEntries),
		publishedTables: rulecache.NewShared[[]byte](ttl, maxEntries),
		inheritedTables: rulecache.NewShared[[]byte](ttl, maxEntries),
		live:            rulecache.NewShared[map[string]struct{}](ttl, maxEntries),
	}
}

func (sc *sourceCache) getOrLoadSource(ctx context.Context, logicKey string, load func() (*Source, error)) (*Source, error) {
	if sc == nil {
		return load()
	}
	return sc.sources.Load(ctx, logicKey, load)
}

func (sc *sourceCache) getOrLoadPublishedTable(ctx context.Context, tableID string, load func() ([]byte, error)) ([]byte, error) {
	if sc == nil {
		return load()
	}
	raw, err := sc.publishedTables.Load(ctx, tableID, load)
	return bytes.Clone(raw), err
}

func (sc *sourceCache) getOrLoadInheritedTable(ctx context.Context, logicKey string, load func() ([]byte, error)) ([]byte, error) {
	if sc == nil {
		return load()
	}
	raw, err := sc.inheritedTables.Load(ctx, logicKey, load)
	return bytes.Clone(raw), err
}

// getOrLoadLive is what of one kind a company has live. The set is shared by
// every reader and never written.
func (sc *sourceCache) getOrLoadLive(ctx context.Context, kind string, load func() (map[string]struct{}, error)) (map[string]struct{}, error) {
	if sc == nil {
		return load()
	}
	return sc.live.Load(ctx, kind, load)
}

func (sc *sourceCache) close() {
	if sc == nil {
		return
	}
	sc.sources.Close()
	sc.publishedTables.Close()
	sc.inheritedTables.Close()
	sc.live.Close()
}
