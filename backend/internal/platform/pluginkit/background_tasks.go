package pluginkit

import (
	"context"
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"
)

// backgroundDrainTimeout caps one module's wait, so a wedged mail server does
// not spend the shutdown time the modules after it need.
const backgroundDrainTimeout = 15 * time.Second

// BackgroundTasks tracks goroutines that outlive the request that started them
// (emails sent after the reply), so the owning module's Shutdown can wait for
// them instead of the process exiting under them. The zero value is ready.
type BackgroundTasks struct {
	mu      sync.Mutex
	running int
	// idle is closed when the last running task finishes; nil while none runs.
	idle chan struct{}
}

// Go runs fn in a tracked goroutine, recovering a panic in it.
func (b *BackgroundTasks) Go(fn func()) {
	b.mu.Lock()
	if b.running == 0 {
		b.idle = make(chan struct{})
	}
	b.running++
	b.mu.Unlock()
	safe.GoFunc("erp.pluginkit.background_task", func() {
		defer b.finish()
		fn()
	})
}

func (b *BackgroundTasks) finish() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.running--
	if b.running == 0 {
		close(b.idle)
		b.idle = nil
	}
}

// Drain blocks until the tracked goroutines finish, ctx ends, or
// backgroundDrainTimeout passes. A sync.WaitGroup does not fit here: a drain
// that gives up leaves its Wait running, and a task started then panics.
func (b *BackgroundTasks) Drain(ctx context.Context) error {
	b.mu.Lock()
	idle := b.idle
	b.mu.Unlock()
	if idle == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, backgroundDrainTimeout)
	defer cancel()
	select {
	case <-idle:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
