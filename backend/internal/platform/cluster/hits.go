package cluster

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"
)

const (
	hitsChannel = "hits"
	// Uses of one key within this time go out as one number.
	hitsEvery   = 500 * time.Millisecond
	hitsMaxKeys = 100_000
	hitsPerSend = 150
)

// Hits adds up how often a rate-limited key was used on every server process.
// Each process keeps its own count and is told what the others counted, so a
// limit holds for all of them together, give or take what happened in the last
// half second.
type Hits struct {
	bus *Bus
	now func() time.Time

	mu        sync.Mutex
	pending   map[string]pendingHits
	lastSent  time.Time
	elsewhere map[string]*seenHits
}

type pendingHits struct {
	n      int
	window time.Duration
}

type seenHits struct {
	at     []time.Time
	n      []int
	window time.Duration
}

type hitsMessage struct {
	Key     string `json:"k"`
	N       int    `json:"n"`
	Seconds int    `json:"w"`
}

var sharedHits atomic.Pointer[Hits]

// ShareHits makes the process's rate limiters count what bus's other processes
// counted. Call it before bus.Run; run the result.
func ShareHits(bus *Bus) *Hits {
	if bus == nil {
		sharedHits.Store(nil)
		return nil
	}
	h := newHits(bus)
	sharedHits.Store(h)
	return h
}

func newHits(bus *Bus) *Hits {
	h := &Hits{bus: bus, now: time.Now, pending: map[string]pendingHits{}, elsewhere: map[string]*seenHits{}}
	bus.Handle(hitsChannel, func(_ string, payload []byte) {
		var batch []hitsMessage
		if json.Unmarshal(payload, &batch) == nil {
			h.receive(batch)
		}
	})
	return h
}

// CountHit tells the other processes that key was used once. window is how long
// it counts.
func CountHit(key string, window time.Duration) { sharedHits.Load().count(key, window) }

// HitsElsewhere is how often the other processes used key within window.
func HitsElsewhere(key string, window time.Duration) int {
	h := sharedHits.Load()
	if h == nil {
		return 0
	}
	now := h.now()
	return h.between(key, now.Add(-window), now.Add(time.Second))
}

// HitsElsewhereBetween is HitsElsewhere for a time that need not end now.
func HitsElsewhereBetween(key string, from, until time.Time) int {
	return sharedHits.Load().between(key, from, until)
}

// hashed keeps addresses and user ids out of the messages.
func hashed(key string) string {
	sum := sha256.Sum256([]byte(key))
	return base64.RawURLEncoding.EncodeToString(sum[:12])
}

func (h *Hits) count(key string, window time.Duration) {
	if h == nil || !h.bus.HasPeers() {
		return
	}
	h.mu.Lock()
	p := h.pending[hashed(key)]
	p.n++
	p.window = max(p.window, window)
	h.pending[hashed(key)] = p
	due := h.now().Sub(h.lastSent) >= hitsEvery
	h.mu.Unlock()
	if due {
		h.flush()
	}
}

func (h *Hits) between(key string, from, until time.Time) int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	seen := h.elsewhere[hashed(key)]
	if seen == nil {
		return 0
	}
	total := 0
	for i, at := range seen.at {
		if !at.Before(from) && at.Before(until) {
			total += seen.n[i]
		}
	}
	return total
}

func (h *Hits) receive(batch []hitsMessage) {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, m := range batch {
		if m.Key == "" || m.N < 1 {
			continue
		}
		seen := h.elsewhere[m.Key]
		if seen == nil {
			if len(h.elsewhere) >= hitsMaxKeys {
				continue
			}
			seen = &seenHits{}
			h.elsewhere[m.Key] = seen
		}
		seen.window = max(seen.window, time.Duration(m.Seconds)*time.Second)
		// A busy key keeps one number per half second, not one per message.
		if last := len(seen.at) - 1; last >= 0 && now.Sub(seen.at[last]) < hitsEvery {
			seen.n[last] += m.N
			continue
		}
		seen.at, seen.n = append(seen.at, now), append(seen.n, m.N)
	}
}

func (h *Hits) flush() {
	h.mu.Lock()
	h.lastSent = h.now()
	pending := h.pending
	h.pending = map[string]pendingHits{}
	h.mu.Unlock()
	var batch []hitsMessage
	for key, p := range pending {
		batch = append(batch, hitsMessage{Key: key, N: p.n, Seconds: int(p.window.Round(time.Second).Seconds())})
		if len(batch) == hitsPerSend {
			h.bus.Tell(hitsChannel, batch)
			batch = nil
		}
	}
	if len(batch) > 0 {
		h.bus.Tell(hitsChannel, batch)
	}
}

// forgetOld drops what no longer counts. The two windows are because a sliding
// window also looks at the one before.
func (h *Hits) forgetOld() {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	for key, seen := range h.elsewhere {
		oldest := now.Add(-2 * seen.window)
		drop := 0
		for drop < len(seen.at) && seen.at[drop].Before(oldest) {
			drop++
		}
		if drop == len(seen.at) {
			delete(h.elsewhere, key)
			continue
		}
		seen.at, seen.n = append([]time.Time{}, seen.at[drop:]...), append([]int{}, seen.n[drop:]...)
	}
}

// Run sends what was counted until ctx ends.
func (h *Hits) Run(ctx context.Context) {
	if h == nil {
		return
	}
	send, clean := time.NewTicker(hitsEvery), time.NewTicker(30*time.Second)
	defer send.Stop()
	defer clean.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-send.C:
			h.flush()
		case <-clean.C:
			h.forgetOld()
		}
	}
}
