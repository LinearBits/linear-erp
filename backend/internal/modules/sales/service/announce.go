package service

import (
	"context"
	"slices"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// Sales writes most of its records through the raw port, because people change
// them only through its functions. Each write is announced with the record as
// it is afterwards, so that a rule of the company may refuse it and a workflow
// may start on it. What only follows from a record the rules have judged (the
// payment, the invoice and the receipt of a sale), and what has happened
// already (a sale of an offline till, a refund paid on the card terminal), is
// announced under rulehooks.Settled: workflows hear of it, and no rule stops it.

// createRecord writes a record and announces it.
func createRecord(ctx context.Context, repo plugincaps.CRUDPort, entity string, row map[string]any) (map[string]any, error) {
	stored, err := repo.Create(ctx, entity, row)
	if err != nil {
		return nil, err
	}
	if stored == nil {
		stored = row
	}
	return stored, crud.PublishCreated(ctx, entity, crud.Stringify(row["id"]), stored)
}

// updateRecord writes patch on the record of a stored row and announces it.
func updateRecord(ctx context.Context, repo plugincaps.CRUDPort, entity string, row, patch map[string]any) (map[string]any, error) {
	id := crud.Stringify(row["id"])
	stored, err := repo.Update(ctx, entity, id, patch)
	if err != nil {
		return nil, err
	}
	if stored == nil {
		stored = patch
	}
	return stored, crud.PublishUpdated(ctx, entity, id, row, stored)
}

// giftCardNumberField is where a line of a sale names the gift card it tops up.
const giftCardNumberField = "gift_card_number"

// withoutCardNumbers takes that number off what an event tells of a sale or of
// its invoice: whoever reads the number can try to spend the card.
func withoutCardNumbers(_ context.Context, payload map[string]any) {
	for _, field := range []string{"items", "raw_payload"} {
		if value, ok := payload[field]; ok {
			payload[field] = dropCardNumbers(value)
		}
	}
}

// dropCardNumbers copies what it changes: the row the event tells of keeps it.
func dropCardNumbers(value any) any {
	switch value := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(value))
		for key, inner := range value {
			if key != giftCardNumberField {
				out[key] = dropCardNumbers(inner)
			}
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, inner := range value {
			out[i] = dropCardNumbers(inner)
		}
		return out
	}
	return value
}

// refundedOutside reports whether the cashier has given a part of the money
// back already, on the card terminal or through the bank.
func refundedOutside(confirmed bool, refunds []returnRefundTender) bool {
	return confirmed && slices.ContainsFunc(refunds, func(t returnRefundTender) bool {
		return t.Amount > 0 && !voidTenderGivenBack(t.Method)
	})
}

// announceReturn tells the company's rules and workflows of the return just
// written. A rule may refuse it, unless it has happened before the ERP heard of
// it: then the return is booked with what the rules say against it.
func (s *DefaultService) announceReturn(ctx context.Context, repo plugincaps.CRUDPort, row map[string]any, happened bool) error {
	err := s.outbox.Enqueue(ctx, returnCompletedEvent(ctx, row))
	if err == nil || !happened {
		return err
	}
	var said []types.RuleObjection
	if err = keepObjection(&said, err); err != nil {
		return err
	}
	event := returnCompletedEvent(ctx, row)
	event.Payload[ruleObjectionsField] = said
	if err := s.outbox.Enqueue(rulehooks.Settled(ctx), event); err != nil {
		return err
	}
	return s.recordObjections(ctx, repo, objectedReturn(row), said)
}

// announceSale tells the company's rules and workflows of the sale checkout has
// just written. A rule may refuse it. A sale an offline till has made is booked
// all the same, with what the rules say against it.
func (s *DefaultService) announceSale(ctx context.Context, repo plugincaps.CRUDPort, p saleParams, sale *types.Sale) error {
	publish := func(ctx context.Context) error {
		payload := saleCreatedPayload(p)
		if p.Objections != nil && len(*p.Objections) > 0 {
			payload[ruleObjectionsField] = *p.Objections
		}
		return s.PublishEventTx(ctx, events.SaleCreated, p.TenantID, p.CompanyID, sale.ID,
			events.MarkRecordChange(payload, events.RecordCreated, "", sale.Status))
	}
	if err := publish(ctx); err != nil {
		if err = keepObjection(p.Objections, err); err != nil {
			return err
		}
		if err = publish(rulehooks.Settled(ctx)); err != nil {
			return err
		}
	}
	if p.Objections == nil || len(*p.Objections) == 0 {
		return nil
	}
	return s.recordObjections(ctx, repo, objectedSale(sale.ID, sale.SaleNumber), *p.Objections)
}
