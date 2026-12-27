package service

import (
	"context"
	"log/slog"
	"maps"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// bookEntry writes the entry a sale or an invoice makes and announces it. It
// returns nothing when a rule of the company refuses the entry: nothing was
// earned then, and an event delivered again would get the same answer.
func (s *Service) bookEntry(ctx context.Context, payload map[string]any) (map[string]any, error) {
	var booked map[string]any
	var refusal error
	err := db.WithSavepoint(ctx, func(ctx context.Context) error {
		created, err := s.deps.CRUD.Create(ctx, entityCommissionEntry, payload)
		if err != nil {
			return err
		}
		if booked = created; booked == nil {
			booked = payload
		}
		refusal = crud.PublishCreated(ctx, entityCommissionEntry, conv.FirstString(booked, "id"), booked)
		return refusal
	})
	if refusal != nil && apperr.IsClientStatus(refusal) {
		logging.DomainEvent(ctx, "commissions.entry_refused",
			slog.String("employee_id", conv.FirstString(payload, "employee_id")),
			slog.String("sale_id", conv.FirstString(payload, "sale_id")),
			slog.String("invoice_id", conv.FirstString(payload, "invoice_id")),
			slog.String("reason", errorMessage(refusal)),
		)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return booked, nil
}

// changeEntries runs an update of commission entries and announces each entry
// it changed. was is what the columns it sets held before.
func changeEntries(ctx context.Context, q db.DBTX, was map[string]any, update string, args ...any) error {
	rows, err := q.Query(ctx, update+` RETURNING row_to_json(commission_entries.*)`, args...)
	if err != nil {
		return err
	}
	changed, err := pgx.CollectRows(rows, pgx.RowTo[map[string]any])
	if err != nil {
		return err
	}
	for _, row := range changed {
		before := maps.Clone(row)
		maps.Copy(before, was)
		if err := crud.PublishUpdated(ctx, entityCommissionEntry, conv.FirstString(row, "id"), before, row); err != nil {
			return err
		}
	}
	return nil
}
