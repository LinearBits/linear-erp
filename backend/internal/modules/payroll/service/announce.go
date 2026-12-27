package service

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// Payroll writes its records through the raw port, because people change them
// only through its functions. Every write is announced with the record as it is
// afterwards, so that a rule of the company may refuse it and a workflow may
// start on it. What follows from a record the rules have judged already, and
// what has happened outside, is announced under rulehooks.Settled: workflows
// hear of it, and no rule stops it.

// createRecord writes a record and announces it.
func createRecord(ctx context.Context, port plugincaps.CRUDPort, entity string, row map[string]any) (map[string]any, error) {
	stored, err := port.Create(ctx, entity, row)
	if err != nil {
		return nil, err
	}
	return stored, crud.PublishCreated(ctx, entity, conv.FirstString(stored, "id"), stored)
}

// updateRecord writes patch on a stored row and announces the change.
func updateRecord(ctx context.Context, port plugincaps.CRUDPort, entity string, row, patch map[string]any) (map[string]any, error) {
	id := conv.FirstString(row, "id")
	stored, err := port.Update(ctx, entity, id, patch)
	if err != nil {
		return nil, err
	}
	return stored, crud.PublishUpdated(ctx, entity, id, row, stored)
}

// publishMove publishes the change of a run or a payslip as an event of
// payroll's own, marked as the record change, so a workflow on any change of
// the record starts on it too. before is the stored row, after the row as
// written, and extra what the event tells besides the record.
func publishMove(ctx context.Context, outbox events.OutboxWriter, eventType events.Type, entity string, before, after, extra map[string]any) error {
	payload := mergeRow(before, after)
	maps.Copy(payload, extra)
	marked := events.MarkRecordChange(payload, events.RecordUpdated, conv.FirstString(before, "status"), conv.FirstString(after, "status"))
	if err := events.PublishDomainEvent(rulehooks.WithBefore(ctx, before), nil, outbox, eventType,
		conv.FirstString(payload, "tenant_id"), conv.FirstString(payload, "company_id"), conv.FirstString(payload, "id"), entity, marked); err != nil {
		return fmt.Errorf("enqueue %s: %w", eventType, err)
	}
	return nil
}

// mergeRow is base with the fields of patch (nil patch: base).
func mergeRow(base, patch map[string]any) map[string]any {
	out := maps.Clone(base)
	if out == nil {
		out = map[string]any{}
	}
	maps.Copy(out, patch)
	return out
}

// releasePayItems gives the pay items of a run that is cancelled or reversed
// to the next one, in one statement, and tells workflows which they are.
func releasePayItems(ctx context.Context, pool db.Pool, tenantID, companyID, runID string) error {
	rows, err := db.Querier(ctx, pool).Query(ctx, `
		UPDATE payroll_pay_items
		SET status = 'approved', paid_in_run_id = NULL, payslip_id = NULL, updated_at = NOW()
		WHERE paid_in_run_id = $1 AND company_id = $2 AND tenant_id = $3::uuid
		RETURNING row_to_json(payroll_pay_items.*)`,
		runID, companyID, tenantID)
	if err != nil {
		return fmt.Errorf("release pay items: %w", err)
	}
	defer rows.Close()
	var released []map[string]any
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return fmt.Errorf("release pay items: %w", err)
		}
		var item map[string]any
		if err := json.Unmarshal(raw, &item); err != nil {
			return fmt.Errorf("release pay items: %w", err)
		}
		released = append(released, item)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("release pay items: %w", err)
	}
	rows.Close()
	was := map[string]any{"status": types.PayItemInRun, "paid_in_run_id": runID}
	for _, item := range released {
		if err := crud.PublishStatusChange(rulehooks.Settled(ctx), types.EntityPayrollPayItem, conv.FirstString(item, "id"), was, item); err != nil {
			return err
		}
	}
	return nil
}
