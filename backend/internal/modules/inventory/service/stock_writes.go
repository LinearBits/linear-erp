package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// stockWrites holds the stock row and movement writes of a batch until send,
// which makes them in the order they were added. Anything else that locks rows
// must send them first, so rows stay locked in the order of the lines.
type stockWrites struct {
	port    plugincaps.CRUDPort
	pending []plugincaps.EntityWrite
	failed  []func(error) error
}

// add queues write; failed turns its error into the caller's.
func (w *stockWrites) add(write plugincaps.EntityWrite, failed func(error) error) {
	w.pending = append(w.pending, write)
	w.failed = append(w.failed, failed)
}

func (w *stockWrites) send(ctx context.Context) error {
	pending, failed := w.pending, w.failed
	w.pending, w.failed = nil, nil
	if len(pending) == 0 {
		return nil
	}
	i, err := plugincaps.WriteEach(ctx, w.port, pending)
	if err != nil && i < len(failed) {
		return failed[i](err)
	}
	return err
}
