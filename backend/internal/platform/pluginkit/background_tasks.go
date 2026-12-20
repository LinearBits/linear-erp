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
	wg sync.WaitGroup
}

// Go runs fn in a tracked goroutine. fn recovers its own panics.
func (b *BackgroundTasks) Go(fn func()) { b.wg.Go(fn) }

// Drain blocks until the tracked goroutines finish, ctx ends, or
// backgroundDrainTimeout passes.
func (b *BackgroundTasks) Drain(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, backgroundDrainTimeout)
	defer cancel()
	done := make(chan struct{})
	safe.GoFunc("erp.pluginkit.background_drain", func() {
		defer close(done)
		b.wg.Wait()
	})
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
