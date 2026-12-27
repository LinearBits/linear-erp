package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// A record HR writes through the raw port is announced with its row as it is
// afterwards, so that a rule of the company may refuse the change and a
// workflow may start on it. What follows from a change the rules have judged
// already is announced under rulehooks.Settled.

// createRecord writes a record and announces it.
func createRecord(ctx context.Context, port plugincaps.CRUDPort, entity string, row map[string]any) error {
	stored, err := port.Create(ctx, entity, row)
	if err != nil {
		return err
	}
	return crud.PublishCreated(ctx, entity, conv.AsString(stored["id"]), stored)
}

// updateRecord writes patch on the record of a stored row and announces it.
func updateRecord(ctx context.Context, port plugincaps.CRUDPort, entity string, row, patch map[string]any) error {
	id := conv.AsString(row["id"])
	stored, err := port.Update(ctx, entity, id, patch)
	if err != nil {
		return err
	}
	return crud.PublishUpdated(ctx, entity, id, row, stored)
}
