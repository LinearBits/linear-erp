package ratelimit

import (
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/cluster"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// keyedBucket holds count and window start for one key.
type keyedBucket struct {
	count       int
	windowStart time.Time
}

// keyedRateLimiter is an in-memory rate limiter keyed by string (e.g. "rl:fn:name:tenant").
type keyedRateLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*keyedBucket
	window   time.Duration
	maxSize  int
	stopCh   chan struct{}
	doneCh   chan struct{}
	stopOnce sync.Once
}

func newKeyedRateLimiter(window time.Duration) *keyedRateLimiter {
	if window <= 0 {
		window = time.Minute
	}
	k := &keyedRateLimiter{
		buckets: make(map[string]*keyedBucket),
		window:  window,
		maxSize: 50_000,
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
	}
	// Periodic background sweep handles global GC of expired buckets so the
	// hot path (allow) no longer scans the whole map on every request.
	safe.GoFunc("erp.ratelimit.memory_sweep", k.sweepLoop)
	return k
}

// Close stops the background sweeper goroutine. Safe to call multiple times.
func (k *keyedRateLimiter) Close() {
	if k == nil {
		return
	}
	k.stopOnce.Do(func() {
		if k.stopCh != nil {
			close(k.stopCh)
		}
	})
}

// sweepLoop periodically evicts expired buckets so the allow() hot path can
// expire lazily per-key instead of scanning all buckets on every call.
func (k *keyedRateLimiter) sweepLoop() {
	defer close(k.doneCh)
	ticker := time.NewTicker(k.window)
	defer ticker.Stop()
	for {
		select {
		case <-k.stopCh:
			return
		case now := <-ticker.C:
			k.sweep(now)
		}
	}
}

func (k *keyedRateLimiter) sweep(now time.Time) {
	defer logging.Recover(logging.RootContext("ratelimit", "sweep"), "ratelimit.keyed_sweep")
	k.mu.Lock()
	defer k.mu.Unlock()
	for bucketKey, bucket := range k.buckets {
		if now.Sub(bucket.windowStart) > k.window {
			delete(k.buckets, bucketKey)
		}
	}
}

func (k *keyedRateLimiter) allow(key string, limit int) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now()
	if len(k.buckets) >= k.maxSize {
		for bucketKey := range k.buckets {
			delete(k.buckets, bucketKey)
			break
		}
	}
	b, ok := k.buckets[key]
	fresh := !ok || now.Sub(b.windowStart) > k.window
	elsewhere := cluster.HitsElsewhere(key, k.window)
	if fresh {
		// The first use here is refused only for what other servers counted.
		if elsewhere > 0 && elsewhere >= limit {
			return false
		}
		k.buckets[key] = &keyedBucket{count: 1, windowStart: now}
	} else {
		if b.count+elsewhere >= limit {
			return false
		}
		b.count++
	}
	cluster.CountHit(key, k.window)
	return true
}
