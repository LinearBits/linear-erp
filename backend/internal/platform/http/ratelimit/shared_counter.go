package ratelimit

import (
	"net/http"
	"time"

	"github.com/go-chi/httprate"

	"github.com/LinearBits/linear-erp/internal/platform/cluster"
)

// sharedCounter is httprate's in-memory counter plus what the other server
// processes counted for the same policy.
type sharedCounter struct {
	httprate.LimitCounter
	policy string
	window time.Duration
}

func limitBy(policy string, limit int, window time.Duration, key httprate.KeyFunc) func(http.Handler) http.Handler {
	return httprate.Limit(limit, window, httprate.WithKeyFuncs(key), httprate.WithLimitCounter(
		&sharedCounter{LimitCounter: httprate.NewLocalLimitCounter(window), policy: policy, window: window},
	))
}

func (c *sharedCounter) key(key string) string { return "http:" + c.policy + ":" + key }

func (c *sharedCounter) Increment(key string, currentWindow time.Time) error {
	return c.IncrementBy(key, currentWindow, 1)
}

func (c *sharedCounter) IncrementBy(key string, currentWindow time.Time, amount int) error {
	for range amount {
		cluster.CountHit(c.key(key), c.window)
	}
	return c.LimitCounter.IncrementBy(key, currentWindow, amount)
}

func (c *sharedCounter) Get(key string, currentWindow, previousWindow time.Time) (current, previous int, err error) {
	current, previous, err = c.LimitCounter.Get(key, currentWindow, previousWindow)
	current += cluster.HitsElsewhereBetween(c.key(key), currentWindow, currentWindow.Add(c.window))
	previous += cluster.HitsElsewhereBetween(c.key(key), previousWindow, currentWindow)
	return current, previous, err
}
