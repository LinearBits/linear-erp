package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	kitchenTicketNumberSeries = "kitchen_ticket"
	kitchenTicketNumberPrefix = "KDS"
	maxKitchenTicketItems     = 200
	kitchenItemListPageSize   = 1000
	kitchenItemBulkUpdateSize = 500
)

func (s *DefaultService) nextKitchenTicketNumber(ctx context.Context, _ db.Tx, scope tenant.ResolvedScope, ticketID string, now time.Time) (string, error) {
	var q db.DBTX
	if dbTx := db.TxFromContext(ctx); dbTx != nil {
		q = dbTx
	} else if s.deps.DB != nil {
		q = s.deps.DB
	}
	if q != nil {
		return docnumber.NextFormatted(ctx, q, scope.TenantID, scope.CompanyID, kitchenTicketNumberSeries, kitchenTicketNumberPrefix)
	}
	// Fallback for in-memory unit tests without a SQL database: 8 uppercase hex
	// characters from the UUIDv4 ticket id avoid UnixNano()%10000 collisions.
	suffix := strings.ToUpper(strings.ReplaceAll(ticketID, "-", ""))
	if len(suffix) > 8 {
		suffix = suffix[:8]
	}
	return fmt.Sprintf("KDS-%s-%s", now.Format("1504"), suffix), nil
}

func (s *DefaultService) requireOptionalScopedEntity(ctx context.Context, scope tenant.ResolvedScope, entity, id, label string) error {
	if id == "" {
		return nil
	}
	row, err := s.deps.CRUD.Get(ctx, entity, id)
	if err != nil {
		if apperr.IsNotFound(err) {
			return apperr.Validation(fmt.Sprintf("%s does not belong to this company", label))
		}
		return err
	}
	if row == nil || crud.Stringify(row["tenant_id"]) != scope.TenantID || crud.Stringify(row["company_id"]) != scope.CompanyID {
		return apperr.Validation(fmt.Sprintf("%s does not belong to this company", label))
	}
	return nil
}

func (s *DefaultService) createKitchenTicket(
	ctx context.Context,
	scope tenant.ResolvedScope,
	ticketID, course string,
	ticketPayload map[string]any,
	items []FireKitchenTicketItemInput,
) (map[string]any, []map[string]any, error) {
	ticketRow, err := s.deps.CRUD.Create(ctx, "POSKitchenTicket", ticketPayload)
	if err != nil {
		return nil, nil, err
	}

	itemsOut := make([]map[string]any, 0, len(items))
	for _, it := range items {
		itemCourse := strings.ToLower(strings.TrimSpace(it.Course))
		if itemCourse == "" {
			itemCourse = course
		}
		if !validKitchenCourses[itemCourse] {
			itemCourse = "other"
		}
		seat := it.SeatNumber
		if seat < 1 {
			seat = 1
		}
		mods := it.Modifiers
		if mods == nil {
			mods = []map[string]any{}
		}
		itemRow, ierr := s.deps.CRUD.Create(ctx, "POSKitchenTicketItem", map[string]any{
			"id":            uuid.NewString(),
			"tenant_id":     scope.TenantID,
			"company_id":    scope.CompanyID,
			"ticket_id":     ticketID,
			"product_id":    strings.TrimSpace(it.ProductID),
			"variant_id":    nullIfEmpty(it.VariantID),
			"product_name":  strings.TrimSpace(it.ProductName),
			"quantity":      it.Quantity,
			"seat_number":   seat,
			"course":        itemCourse,
			"modifiers":     mods,
			"kitchen_notes": strings.TrimSpace(it.KitchenNotes),
			"status":        "new",
		})
		if ierr != nil {
			return nil, nil, ierr
		}
		itemsOut = append(itemsOut, itemRow)
	}
	return ticketRow, itemsOut, crud.PublishCreated(ctx, "POSKitchenTicket", ticketID, ticketRow)
}

// lockKitchenTicket reads and row-locks a single ticket inside the active
// transaction (SELECT ... FOR UPDATE) and verifies tenant/company ownership.
func (s *DefaultService) lockKitchenTicket(txCtx context.Context, scope tenant.ResolvedScope, id string) (map[string]any, error) {
	filter := map[string]any{
		"id":           id,
		"tenant_id":    scope.TenantID,
		"__skip_total": true,
	}
	if scope.CompanyID != "" {
		filter["company_id"] = scope.CompanyID
	}
	rows, _, err := s.deps.CRUD.ListForUpdate(txCtx, "POSKitchenTicket", filter, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("kitchen ticket", id)
	}
	row := rows[0]
	if crud.Stringify(row["tenant_id"]) != scope.TenantID || (scope.CompanyID != "" && crud.Stringify(row["company_id"]) != scope.CompanyID) {
		return nil, apperr.NotFound("kitchen ticket", id)
	}
	return row, nil
}

// transitionKitchenTicket atomically locks the ticket row, validates the
// transition from its current status, updates the ticket timestamps, and
// moves all of its items to the new status in one transaction.
func (s *DefaultService) transitionKitchenTicket(
	ctx context.Context,
	scope tenant.ResolvedScope,
	id string,
	resolveNext func(curStatus string) (string, error),
) (map[string]any, error) {
	now := time.Now().UTC()
	var updated map[string]any
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		row, err := s.lockKitchenTicket(txCtx, scope, id)
		if err != nil {
			return err
		}
		curStatus := strings.ToLower(strings.TrimSpace(crud.Stringify(row["status"])))
		status, err := resolveNext(curStatus)
		if err != nil {
			return err
		}
		updates := map[string]any{"status": status}
		switch status {
		case "in_prep":
			if row["started_at"] == nil {
				updates["started_at"] = now
			}
		case "ready":
			if row["started_at"] == nil {
				updates["started_at"] = now
			}
			updates["ready_at"] = now
		case "served":
			if row["started_at"] == nil {
				updates["started_at"] = now
			}
			if row["ready_at"] == nil {
				updates["ready_at"] = now
			}
			updates["served_at"] = now
		}
		if updated, err = s.deps.CRUD.Update(txCtx, "POSKitchenTicket", id, updates); err != nil {
			return err
		}
		if err := s.setKitchenTicketsItemsStatus(txCtx, scope, []string{id}, status, now); err != nil {
			return err
		}
		return crud.PublishStatusChange(txCtx, "POSKitchenTicket", id, row, updated)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ticket": updated}, nil
}

// loadKitchenTicketItemsByTicketIDs batch-loads all items belonging to ticketIDs
// within (scope.TenantID, scope.CompanyID) using $in queries instead of N+1 per-ticket reads.
func (s *DefaultService) loadKitchenTicketItemsByTicketIDs(
	ctx context.Context,
	scope tenant.ResolvedScope,
	ticketIDs []string,
) (map[string][]map[string]any, error) {
	out := make(map[string][]map[string]any, len(ticketIDs))
	if len(ticketIDs) == 0 {
		return out, nil
	}
	anyIDs := make([]any, 0, len(ticketIDs))
	for _, id := range ticketIDs {
		if id != "" {
			anyIDs = append(anyIDs, id)
		}
	}
	if len(anyIDs) == 0 {
		return out, nil
	}
	maxRows := len(anyIDs) * maxKitchenTicketItems
	for offset := int32(0); int(offset) < maxRows; offset += kitchenItemListPageSize {
		filter := map[string]any{
			"tenant_id":    scope.TenantID,
			"ticket_id":    map[string]any{"$in": anyIDs},
			"__skip_total": true,
		}
		if scope.CompanyID != "" {
			filter["company_id"] = scope.CompanyID
		}
		page, _, err := s.deps.CRUD.List(ctx, "POSKitchenTicketItem", filter, kitchenItemListPageSize, offset)
		if err != nil {
			return nil, err
		}
		for _, item := range page {
			if scope.CompanyID != "" && crud.Stringify(item["company_id"]) != "" && crud.Stringify(item["company_id"]) != scope.CompanyID {
				continue
			}
			tid := crud.Stringify(item["ticket_id"])
			if tid == "" {
				continue
			}
			out[tid] = append(out[tid], item)
		}
		if len(page) < kitchenItemListPageSize {
			break
		}
	}
	return out, nil
}

// setKitchenTicketsItemsStatus moves every item of ticketIDs to status inside
// the caller's transaction, using BulkStatusRepository when supported.
func (s *DefaultService) setKitchenTicketsItemsStatus(
	ctx context.Context,
	scope tenant.ResolvedScope,
	ticketIDs []string,
	status string,
	now time.Time,
) error {
	if len(ticketIDs) == 0 {
		return nil
	}
	byTicket, err := s.loadKitchenTicketItemsByTicketIDs(ctx, scope, ticketIDs)
	if err != nil {
		return err
	}
	itemIDs := make([]string, 0)
	for _, tid := range ticketIDs {
		for _, item := range byTicket[tid] {
			if itemID := crud.Stringify(item["id"]); itemID != "" {
				itemIDs = append(itemIDs, itemID)
			}
		}
	}
	if len(itemIDs) == 0 {
		return nil
	}
	if bsr, ok := s.deps.CRUD.(crud.BulkStatusRepository); ok {
		for start := 0; start < len(itemIDs); start += kitchenItemBulkUpdateSize {
			end := start + kitchenItemBulkUpdateSize
			if end > len(itemIDs) {
				end = len(itemIDs)
			}
			if _, err := bsr.BulkUpdateStatus(ctx, "POSKitchenTicketItem", status, itemIDs[start:end], now); err != nil {
				return err
			}
		}
		return nil
	}
	for _, itemID := range itemIDs {
		if _, err := s.deps.CRUD.Update(ctx, "POSKitchenTicketItem", itemID, map[string]any{"status": status}); err != nil {
			return err
		}
	}
	return nil
}

func nullIfEmpty(s string) any {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return s
}
