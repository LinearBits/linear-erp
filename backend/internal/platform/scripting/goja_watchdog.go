package scripting

import (
	"context"
	"runtime/metrics"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"
	"github.com/dop251/goja"
)

const heapObjectsMetric = "/memory/classes/heap/objects:bytes"

// readHeapObjectsBytes samples live Go heap object bytes lock-free via
// runtime/metrics, avoiding runtime.ReadMemStats Stop-The-World pauses.
func readHeapObjectsBytes() uint64 {
	samples := [1]metrics.Sample{{Name: heapObjectsMetric}}
	metrics.Read(samples[:])
	if samples[0].Value.Kind() == metrics.KindUint64 {
		return samples[0].Value.Uint64()
	}
	return 0
}

func (e *JSExecutor) startHeapWatchdog(
	runCtx context.Context,
	vm *goja.Runtime,
	memLimit uint64,
	pollInterval time.Duration,
	baselineBytes uint64,
	stopWatch <-chan struct{},
) {
	safe.Go(runCtx, "erp.scripting.heap_watchdog", func(runCtx context.Context) {
		ticker := time.NewTicker(pollInterval)
		defer ticker.Stop()
		samples := [1]metrics.Sample{{Name: heapObjectsMetric}}
		for {
			select {
			case <-stopWatch:
				return
			case <-runCtx.Done():
				return
			case <-ticker.C:
				metrics.Read(samples[:])
				if samples[0].Value.Kind() != metrics.KindUint64 {
					continue
				}
				current := samples[0].Value.Uint64()
				n := e.inflight.Load()
				if n < 1 {
					n = 1
				}
				effectiveLimit := memLimit * uint64(n)
				if effectiveLimit > globalHeapCapBytes {
					effectiveLimit = globalHeapCapBytes
				}
				if current > baselineBytes && current-baselineBytes > effectiveLimit {
					vm.Interrupt(ErrMemoryLimit)
					return
				}
			}
		}
	})
}
