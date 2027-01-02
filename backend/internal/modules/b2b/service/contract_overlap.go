package service

import (
	"context"
	"maps"
	"strings"
	"time"

	b2btypes "github.com/LinearBits/linear-erp/internal/modules/b2b/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const (
	openStart       = "0000-01-01"
	openEnd         = "9999-12-31"
	overlapPageSize = 200
)

// contractDay is a stored or sent contract date as YYYY-MM-DD ("" when unset).
func contractDay(v any) string {
	if t, ok := v.(time.Time); ok {
		if t.IsZero() {
			return ""
		}
		return t.Format(time.DateOnly)
	}
	s := strings.TrimSpace(conv.AsString(v))
	if len(s) > len(time.DateOnly) {
		s = s[:len(time.DateOnly)]
	}
	return s
}

func contractPeriod(c map[string]any) (start, end string) {
	start, end = contractDay(c["start_date"]), contractDay(c["end_date"])
	if start == "" {
		start = openStart
	}
	if end == "" {
		end = openEnd
	}
	return start, end
}

// refuseOverlappingActiveContract: a customer has one active contract on any
// day, so its B2B price never depends on which of two contracts is read. The
// customer row is locked so two of its contracts activated at once are
// checked one after the other.
func (s *Service) refuseOverlappingActiveContract(ctx context.Context, data map[string]any) error {
	customerID := strings.TrimSpace(conv.AsString(data["customer_id"]))
	if customerID == "" || s.deps.CRUD == nil {
		return nil
	}
	if _, _, err := s.deps.CRUD.ListForUpdate(ctx, "Customer", map[string]any{"id": customerID}, 1, 0); err != nil && !apperr.IsNotFound(err) {
		return err
	}
	id := conv.AsString(data["id"])
	start, end := contractPeriod(data)
	for offset := int32(0); ; offset += overlapPageSize {
		rows, _, err := s.deps.CRUD.List(ctx, b2btypes.EntityB2bContract, map[string]any{
			"customer_id": customerID, "status": "active", "__skip_total": true,
		}, overlapPageSize, offset)
		if err != nil {
			return err
		}
		for _, other := range rows {
			if conv.AsString(other["id"]) == id {
				continue
			}
			otherStart, otherEnd := contractPeriod(other)
			if start > otherEnd || otherStart > end {
				continue
			}
			number := strings.TrimSpace(conv.AsString(other["contract_number"]))
			if number == "" {
				number = conv.AsString(other["id"])
			}
			return apperr.Conflict("contract " + number + " of this customer is active over the same days; " +
				"terminate it or end it before this contract starts, then activate this one")
		}
		if len(rows) < int(overlapPageSize) {
			break
		}
	}
	return nil
}

// GuardActiveContractUpdate holds an edit of a contract to its lifecycle rules:
// terminated contracts cannot be edited, and moving an active contract's days
// or customer may not make it overlap another active contract of the customer.
// doc is the merged stored and patch document the update hook receives.
func (s *Service) GuardActiveContractUpdate(ctx context.Context, id string, doc map[string]any) error {
	if s.deps.CRUD == nil {
		return nil
	}
	stored, err := s.deps.CRUD.Get(ctx, b2btypes.EntityB2bContract, id)
	if err != nil {
		return err
	}
	if stored != nil && strings.EqualFold(strings.TrimSpace(conv.AsString(stored["status"])), "terminated") {
		return apperr.Validation("a terminated contract cannot be edited")
	}
	if !strings.EqualFold(strings.TrimSpace(conv.AsString(doc["status"])), "active") {
		return nil
	}
	if stored != nil && strings.EqualFold(strings.TrimSpace(conv.AsString(stored["status"])), "active") {
		storedStart, storedEnd := contractPeriod(stored)
		start, end := contractPeriod(doc)
		sameCustomer := strings.TrimSpace(conv.AsString(stored["customer_id"])) == strings.TrimSpace(conv.AsString(doc["customer_id"]))
		if sameCustomer && start == storedStart && end == storedEnd {
			return nil
		}
	}
	check := maps.Clone(doc)
	check["id"] = id
	return s.refuseOverlappingActiveContract(ctx, check)
}
