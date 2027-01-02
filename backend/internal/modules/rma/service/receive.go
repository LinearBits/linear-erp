package service

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type receivedPartInput struct {
	Quantity      float64                 `json:"quantity"`
	Condition     string                  `json:"condition"`
	Disposition   string                  `json:"disposition"`
	SerialNumbers []string                `json:"serial_numbers,omitempty"`
	Batches       []plugincaps.StockBatch `json:"batches,omitempty"`
}

type receiveRmaLine struct {
	ItemID string              `json:"item_id"`
	Parts  []receivedPartInput `json:"parts"`
}

type receiveRmaRequest struct {
	ID    string           `json:"id"`
	Lines []receiveRmaLine `json:"lines"`
}

// Receive records what arrived of an approved request: how much of each line,
// in what condition, and where it goes. A line named again replaces what was
// recorded of it, so a repeat changes nothing and a mistake can be corrected
// until the request is settled. Nothing moves in stock yet: the goods come in
// with the return or credit note that settles the request.
func (s *Service) Receive(ctx context.Context, req receiveRmaRequest) (map[string]any, error) {
	if len(req.Lines) == 0 {
		return nil, apperr.Validation("say what arrived")
	}
	var out map[string]any
	err := s.withLockedRequest(ctx, req.ID, func(ctx context.Context, request map[string]any, items []map[string]any) error {
		status := requestStatus(request)
		if status != rmatypes.StatusApproved && status != rmatypes.StatusReceived {
			return apperr.Conflict("goods are received on an approved RMA request; this one is " + status)
		}
		parts := map[string][]receivedPart{}
		for _, line := range req.Lines {
			at := slices.IndexFunc(items, func(item map[string]any) bool { return conv.AsString(item["id"]) == line.ItemID })
			if at < 0 {
				return apperr.Validation("a line is not on this RMA request; reload the page and try again")
			}
			if _, twice := parts[line.ItemID]; twice {
				return apperr.Validation(itemName(items[at]) + " is listed twice")
			}
			checked, err := checkReceivedParts(items[at], line.Parts)
			if err != nil {
				return err
			}
			parts[line.ItemID] = checked
		}
		total, news := 0.0, false
		for _, item := range items {
			came, named := parts[conv.AsString(item["id"])]
			if !named {
				total += conv.ToFloat64(item["received_quantity"])
				continue
			}
			quantity := partsTotal(came)
			total += quantity
			recorded, err := partsOf(item)
			if err != nil {
				return err
			}
			if reflect.DeepEqual(recorded, came) {
				continue
			}
			news = true
			patch := map[string]any{"received": came, "received_quantity": quantity}
			if came == nil {
				patch["received"] = []receivedPart{}
			}
			if err := s.writeItem(ctx, item, patch); err != nil {
				return err
			}
		}
		if !news && (total > 0) == (status == rmatypes.StatusReceived) {
			out = request
			return nil
		}
		patch, verb := map[string]any{}, "receive"
		if total > 0 {
			patch["status"] = rmatypes.StatusReceived
			if request["received_at"] == nil {
				patch["received_at"] = s.deps.Now(ctx)
				patch["received_by_id"] = nilIfBlank(tenant.FromContext(ctx).UserID)
			}
		} else {
			patch["status"], patch["received_at"], patch["received_by_id"] = rmatypes.StatusApproved, nil, nil
			verb = "receive_undone"
		}
		var err error
		out, err = s.writeRequest(ctx, request, patch, verb)
		return err
	})
	return out, err
}

func partsTotal(parts []receivedPart) float64 {
	total := 0.0
	for _, p := range parts {
		total += p.Quantity
	}
	return money.Round(total, money.MaxDecimals)
}

// checkReceivedParts holds what arrived of a line to what was approved, and
// names each unit once.
func checkReceivedParts(item map[string]any, in []receivedPartInput) ([]receivedPart, error) {
	name := itemName(item)
	var out []receivedPart
	seen := map[string]bool{}
	for _, p := range in {
		if p.Quantity == 0 {
			continue
		}
		if p.Quantity < 0 || !validate.NumericFitsScale(p.Quantity, 10, 4) {
			return nil, apperr.Validation("enter how many of " + name + " arrived, with at most four decimals")
		}
		part := receivedPart{
			Quantity: money.Round(p.Quantity, money.MaxDecimals), Condition: strings.ToLower(strings.TrimSpace(p.Condition)),
			Disposition: strings.ToLower(strings.TrimSpace(p.Disposition)),
		}
		if _, ok := allowedRmaItemConditions[part.Condition]; !ok {
			return nil, apperr.Validation("choose the condition " + name + " arrived in")
		}
		if _, ok := allowedRmaItemDispositions[part.Disposition]; !ok {
			return nil, apperr.Validation("choose where " + name + " goes")
		}
		for _, sn := range p.SerialNumbers {
			if sn = strings.TrimSpace(sn); sn == "" {
				continue
			}
			if seen[sn] {
				return nil, apperr.Validation("serial number " + sn + " is listed twice")
			}
			seen[sn] = true
			part.SerialNumbers = append(part.SerialNumbers, sn)
		}
		if n := len(part.SerialNumbers); n > 0 && math.Abs(float64(n)-part.Quantity) > quantityEpsilon {
			return nil, apperr.Validation(fmt.Sprintf("choose the %s serial number(s) of %s that arrived", quantityText(part.Quantity), name))
		}
		batched := 0.0
		seenBatches := map[string]bool{}
		for _, b := range p.Batches {
			b.BatchNumber = strings.TrimSpace(b.BatchNumber)
			if b.BatchNumber == "" || b.Quantity == 0 {
				continue
			}
			if b.Quantity < 0 || !validate.NumericFitsScale(b.Quantity, 10, 4) {
				return nil, apperr.Validation("enter a valid batch quantity for " + name)
			}
			if seenBatches[b.BatchNumber] {
				return nil, apperr.Validation("batch " + b.BatchNumber + " is listed twice")
			}
			seenBatches[b.BatchNumber] = true
			qty := money.Round(b.Quantity, money.MaxDecimals)
			batched += qty
			part.Batches = append(part.Batches, plugincaps.StockBatch{BatchNumber: b.BatchNumber, Quantity: qty})
		}
		if len(part.Batches) > 0 && math.Abs(batched-part.Quantity) > quantityEpsilon {
			return nil, apperr.Validation("the batches of " + name + " must add up to the " + quantityText(part.Quantity) + " that arrived")
		}
		out = append(out, part)
	}
	if approved := conv.ToFloat64(item["quantity"]); partsTotal(out) > approved+quantityEpsilon {
		return nil, apperr.Validation(fmt.Sprintf("%s of %s was approved, and %s arrived; send the rest back or ask for another return request",
			quantityText(approved), name, quantityText(partsTotal(out))))
	}
	return out, nil
}
