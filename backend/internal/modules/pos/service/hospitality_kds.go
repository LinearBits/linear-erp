package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type posModifierGroup struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	SelectionMode string   `json:"selection_mode"`
	Required      bool     `json:"required"`
	MinSelect     int      `json:"min_select"`
	MaxSelect     *int     `json:"max_select,omitempty"`
	ProductIDs    []string `json:"product_ids"`
	CategoryIDs   []string `json:"category_ids"`
	DisplayOrder  int      `json:"display_order"`
	IsActive      bool     `json:"is_active"`
}

type posModifierOption struct {
	ID           string  `json:"id"`
	GroupID      string  `json:"group_id"`
	Name         string  `json:"name"`
	PriceDelta   float64 `json:"price_delta"`
	DisplayOrder int     `json:"display_order"`
	IsActive     bool    `json:"is_active"`
}

type posKitchenTicket struct {
	ID            string  `json:"id"`
	TicketNumber  string  `json:"ticket_number"`
	RegisterID    string  `json:"register_id,omitempty"`
	SessionID     string  `json:"session_id,omitempty"`
	SaleID        string  `json:"sale_id,omitempty"`
	TableLayoutID string  `json:"table_layout_id,omitempty"`
	TableLabel    string  `json:"table_label"`
	OrderType     string  `json:"order_type,omitempty"`
	GuestCount    int     `json:"guest_count"`
	Course        string  `json:"course"`
	Status        string  `json:"status"`
	Station       string  `json:"station"`
	Notes         string  `json:"notes"`
	FiredByName   string  `json:"fired_by_name"`
	FiredAt       string  `json:"fired_at"`
	StartedAt     *string `json:"started_at,omitempty"`
	ReadyAt       *string `json:"ready_at,omitempty"`
	ServedAt      *string `json:"served_at,omitempty"`
}

type posKitchenTicketItem struct {
	ID           string           `json:"id"`
	TicketID     string           `json:"ticket_id"`
	ProductID    string           `json:"product_id"`
	VariantID    string           `json:"variant_id,omitempty"`
	ProductName  string           `json:"product_name"`
	Quantity     float64          `json:"quantity"`
	SeatNumber   int              `json:"seat_number"`
	Course       string           `json:"course"`
	Modifiers    []map[string]any `json:"modifiers"`
	KitchenNotes string           `json:"kitchen_notes"`
	Status       string           `json:"status"`
}

func validateModifierGroupBounds(data map[string]any) error {
	mode := crud.Stringify(data["selection_mode"])
	if mode != "" && mode != "single" && mode != "multiple" {
		return apperr.Validation("selection_mode must be single or multiple")
	}
	minSel := conv.ToInt(data["min_select"])
	if minSel < 0 {
		return apperr.Validation("min_select cannot be negative")
	}
	if rawMax, ok := data["max_select"]; ok && rawMax != nil {
		maxSel := conv.ToInt(rawMax)
		if maxSel < 0 {
			return apperr.Validation("max_select cannot be negative")
		}
		if maxSel > 0 && minSel > maxSel {
			return apperr.Validation("min_select cannot exceed max_select")
		}
		if mode == "single" && maxSel > 1 {
			return apperr.Validation("single selection mode allows at most 1 option")
		}
	}
	return nil
}

func newPosModifierGroupService(deps pluginkit.ServiceDeps) *crud.BaseService[posModifierGroup] {
	cfg := crud.EntityConfigFor("POSModifierGroup", "pos")
	cfg.NormalizeCreate = func(_ context.Context, data map[string]any) error {
		if strings.TrimSpace(crud.Stringify(data["name"])) == "" {
			return apperr.Validation("modifier group name is required")
		}
		if _, ok := data["selection_mode"]; !ok || strings.TrimSpace(crud.Stringify(data["selection_mode"])) == "" {
			data["selection_mode"] = "multiple"
		}
		if err := validateModifierGroupBounds(data); err != nil {
			return err
		}
		if _, ok := data["is_active"]; !ok {
			data["is_active"] = true
		}
		return nil
	}
	cfg.NormalizeUpdate = func(_ context.Context, _ string, data map[string]any) error {
		if rawName, ok := data["name"]; ok && strings.TrimSpace(crud.Stringify(rawName)) == "" {
			return apperr.Validation("modifier group name cannot be blank")
		}
		if rawMode, ok := data["selection_mode"]; ok {
			mode := crud.Stringify(rawMode)
			if mode != "single" && mode != "multiple" {
				return apperr.Validation("selection_mode must be single or multiple")
			}
		}
		if rawMin, ok := data["min_select"]; ok && conv.ToInt(rawMin) < 0 {
			return apperr.Validation("min_select cannot be negative")
		}
		if rawMax, ok := data["max_select"]; ok && rawMax != nil && conv.ToInt(rawMax) < 0 {
			return apperr.Validation("max_select cannot be negative")
		}
		return nil
	}
	cfg.BeforeUpdate = crud.UpdateHookFromHook(func(_ context.Context, data map[string]any) error {
		return validateModifierGroupBounds(data)
	})
	return crud.NewBaseServiceFromDeps[posModifierGroup](cfg, deps)
}

func newPosModifierOptionService(deps pluginkit.ServiceDeps) *crud.BaseService[posModifierOption] {
	cfg := crud.EntityConfigFor("POSModifierOption", "pos")
	cfg.NormalizeCreate = func(_ context.Context, data map[string]any) error {
		if strings.TrimSpace(crud.Stringify(data["group_id"])) == "" {
			return apperr.Validation("group_id is required")
		}
		if strings.TrimSpace(crud.Stringify(data["name"])) == "" {
			return apperr.Validation("modifier option name is required")
		}
		d := conv.ToFloat64(data["price_delta"])
		if math.IsNaN(d) || math.IsInf(d, 0) || d < 0 {
			return apperr.Validation("price_delta cannot be negative")
		}
		if _, ok := data["is_active"]; !ok {
			data["is_active"] = true
		}
		return nil
	}
	cfg.NormalizeUpdate = func(_ context.Context, _ string, data map[string]any) error {
		if rawGroup, ok := data["group_id"]; ok && strings.TrimSpace(crud.Stringify(rawGroup)) == "" {
			return apperr.Validation("group_id cannot be blank")
		}
		if rawName, ok := data["name"]; ok && strings.TrimSpace(crud.Stringify(rawName)) == "" {
			return apperr.Validation("modifier option name cannot be blank")
		}
		if rawDelta, ok := data["price_delta"]; ok {
			d := conv.ToFloat64(rawDelta)
			if math.IsNaN(d) || math.IsInf(d, 0) || d < 0 {
				return apperr.Validation("price_delta cannot be negative")
			}
		}
		return nil
	}
	return crud.NewBaseServiceFromDeps[posModifierOption](cfg, deps)
}

func newPosKitchenTicketService(deps pluginkit.ServiceDeps) *crud.BaseService[posKitchenTicket] {
	cfg := crud.EntityConfigFor("POSKitchenTicket", "pos")
	return crud.NewBaseServiceFromDeps[posKitchenTicket](cfg, deps)
}

func newPosKitchenTicketItemService(deps pluginkit.ServiceDeps) *crud.BaseService[posKitchenTicketItem] {
	cfg := crud.EntityConfigFor("POSKitchenTicketItem", "pos")
	return crud.NewBaseServiceFromDeps[posKitchenTicketItem](cfg, deps)
}

var validKitchenCourses = map[string]bool{
	"drinks": true, "starter": true, "main": true, "dessert": true, "other": true,
}

var validKitchenStatuses = map[string]bool{
	"new": true, "in_prep": true, "ready": true, "served": true, "cancelled": true,
}

type FireKitchenTicketItemInput struct {
	ProductID    string           `json:"product_id"`
	VariantID    string           `json:"variant_id,omitempty"`
	ProductName  string           `json:"product_name"`
	Quantity     float64          `json:"quantity"`
	SeatNumber   int              `json:"seat_number,omitempty"`
	Course       string           `json:"course,omitempty"`
	Modifiers    []map[string]any `json:"modifiers,omitempty"`
	KitchenNotes string           `json:"kitchen_notes,omitempty"`
}

type FireKitchenTicketRequest struct {
	RegisterID    string                       `json:"register_id,omitempty"`
	SessionID     string                       `json:"session_id,omitempty"`
	SaleID        string                       `json:"sale_id,omitempty"`
	TableLayoutID string                       `json:"table_layout_id,omitempty"`
	TableLabel    string                       `json:"table_label,omitempty"`
	OrderType     string                       `json:"order_type,omitempty"`
	GuestCount    int                          `json:"guest_count,omitempty"`
	Course        string                       `json:"course,omitempty"`
	Station       string                       `json:"station,omitempty"`
	Notes         string                       `json:"notes,omitempty"`
	FiredByName   string                       `json:"fired_by_name,omitempty"`
	Items         []FireKitchenTicketItemInput `json:"items"`
}

func (s *DefaultService) FireKitchenTicket(ctx context.Context, req FireKitchenTicketRequest) (map[string]any, error) {
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if scope.CompanyID == "" {
		return nil, apperr.Validation("company scope is required")
	}
	if len(req.Items) == 0 {
		return nil, apperr.Validation("at least one kitchen item is required")
	}
	if len(req.Items) > maxKitchenTicketItems {
		return nil, apperr.Validation(fmt.Sprintf("kitchen ticket cannot exceed %d items", maxKitchenTicketItems))
	}
	if req.GuestCount > 500 {
		return nil, apperr.Validation("guest_count cannot exceed 500")
	}
	for _, it := range req.Items {
		if strings.TrimSpace(it.ProductID) == "" || strings.TrimSpace(it.ProductName) == "" {
			return nil, apperr.Validation("each kitchen item needs product_id and product_name")
		}
		if math.IsNaN(it.Quantity) || math.IsInf(it.Quantity, 0) || !(it.Quantity > 0) {
			return nil, apperr.Validation("each kitchen item needs a positive quantity")
		}
	}
	course := strings.ToLower(strings.TrimSpace(req.Course))
	if course == "" {
		course = "main"
	}
	if !validKitchenCourses[course] {
		return nil, apperr.Validation("course must be drinks, starter, main, dessert, or other")
	}
	orderType, ok := possettings.OrderType(req.OrderType)
	if !ok {
		return nil, apperr.Validation("order_type must be dine_in, takeaway or delivery")
	}
	station := strings.TrimSpace(req.Station)
	if station == "" {
		station = "kitchen"
	}
	guests := req.GuestCount
	if guests < 1 {
		guests = 1
	}
	now := time.Now().UTC()
	ticketID := uuid.NewString()

	registerID := strings.TrimSpace(req.RegisterID)
	sessionID := strings.TrimSpace(req.SessionID)
	saleID := strings.TrimSpace(req.SaleID)
	tableLayoutID := strings.TrimSpace(req.TableLayoutID)

	if err := s.requireOptionalScopedEntity(ctx, scope, "Register", registerID, "register_id"); err != nil {
		return nil, err
	}
	if err := s.requireOptionalScopedEntity(ctx, scope, "CashierSession", sessionID, "session_id"); err != nil {
		return nil, err
	}
	if err := s.requireOptionalScopedEntity(ctx, scope, "Sale", saleID, "sale_id"); err != nil {
		return nil, err
	}
	if err := s.requireOptionalScopedEntity(ctx, scope, "TableLayout", tableLayoutID, "table_layout_id"); err != nil {
		return nil, err
	}

	ticketPayload := map[string]any{
		"id":            ticketID,
		"tenant_id":     scope.TenantID,
		"company_id":    scope.CompanyID,
		"table_label":   strings.TrimSpace(req.TableLabel),
		"guest_count":   guests,
		"course":        course,
		"status":        "new",
		"station":       station,
		"notes":         strings.TrimSpace(req.Notes),
		"fired_by_name": strings.TrimSpace(req.FiredByName),
		"fired_at":      now,
	}
	if orderType != "" {
		ticketPayload["order_type"] = orderType
	}
	if registerID != "" {
		ticketPayload["register_id"] = registerID
	}
	if sessionID != "" {
		ticketPayload["session_id"] = sessionID
	}
	if saleID != "" {
		ticketPayload["sale_id"] = saleID
	}
	if tableLayoutID != "" {
		ticketPayload["table_layout_id"] = tableLayoutID
	}
	// The ticket and its items are written together: a failed item must not
	// leave the kitchen a partial ticket that a retry then fires again.
	var ticketRow map[string]any
	var itemsOut []map[string]any
	err = s.withTx(ctx, func(txCtx context.Context, tx db.Tx) error {
		ticketNumber, numErr := s.nextKitchenTicketNumber(txCtx, tx, scope, ticketID, now)
		if numErr != nil {
			return numErr
		}
		ticketPayload["ticket_number"] = ticketNumber
		ticketRow, itemsOut, err = s.createKitchenTicket(txCtx, scope, ticketID, course, ticketPayload, req.Items)
		return err
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ticket": ticketRow, "items": itemsOut}, nil
}

type KitchenTicketStatusRequest struct {
	TicketID string `json:"ticket_id"`
	Status   string `json:"status,omitempty"`
	Complete bool   `json:"complete,omitempty"`
}

func (s *DefaultService) UpdateKitchenTicketStatus(ctx context.Context, req KitchenTicketStatusRequest) (map[string]any, error) {
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.TicketID)
	if id == "" {
		return nil, apperr.Validation("ticket_id is required")
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if !validKitchenStatuses[status] {
		return nil, apperr.Validation("status must be new, in_prep, ready, served, or cancelled")
	}
	return s.transitionKitchenTicket(ctx, scope, id, func(curStatus string) (string, error) {
		if curStatus == "cancelled" && status != "cancelled" {
			return "", apperr.Validation("cancelled kitchen tickets cannot be reopened")
		}
		return status, nil
	})
}

func (s *DefaultService) BumpKitchenTicket(ctx context.Context, req KitchenTicketStatusRequest) (map[string]any, error) {
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.TicketID)
	if id == "" {
		return nil, apperr.Validation("ticket_id is required")
	}
	return s.transitionKitchenTicket(ctx, scope, id, func(cur string) (string, error) {
		if cur == "cancelled" {
			return "", apperr.Validation("cannot bump a cancelled kitchen ticket")
		}
		if req.Complete {
			return "served", nil
		}
		switch cur {
		case "new", "":
			return "in_prep", nil
		case "in_prep":
			return "ready", nil
		default:
			return "served", nil
		}
	})
}

func (s *DefaultService) RecallKitchenTicket(ctx context.Context, req KitchenTicketStatusRequest) (map[string]any, error) {
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.TicketID)
	if id == "" {
		return nil, apperr.Validation("ticket_id is required")
	}
	return s.transitionKitchenTicket(ctx, scope, id, func(cur string) (string, error) {
		if cur == "cancelled" || cur == "new" {
			return "", apperr.Validation("only active, ready, or served kitchen tickets can be recalled")
		}
		return "in_prep", nil
	})
}

type GetActiveKitchenTicketsRequest struct {
	Station       string `json:"station,omitempty"`
	RegisterID    string `json:"register_id,omitempty"`
	TableLayoutID string `json:"table_layout_id,omitempty"`
	IncludeServed bool   `json:"include_served,omitempty"`
}

func (s *DefaultService) GetActiveKitchenTickets(ctx context.Context, req GetActiveKitchenTicketsRequest) (map[string]any, error) {
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	// Served and cancelled tickets pile up; the 200-row page must hold the
	// open ones, not the newest tickets of any status.
	statuses := []any{"new", "in_prep", "ready"}
	if req.IncludeServed {
		statuses = append(statuses, "served")
	}
	filter := map[string]any{"tenant_id": scope.TenantID, "status": map[string]any{"$in": statuses}, "__skip_total": true}
	if scope.CompanyID != "" {
		filter["company_id"] = scope.CompanyID
	}
	if st := strings.TrimSpace(req.Station); st != "" {
		filter["station"] = st
	}
	if reg := strings.TrimSpace(req.RegisterID); reg != "" {
		filter["register_id"] = reg
	}
	if tbl := strings.TrimSpace(req.TableLayoutID); tbl != "" {
		filter["table_layout_id"] = tbl
	}
	filter = plugincaps.RoleRecordFilters(ctx, s.authz, "POSKitchenTicket", filter)
	tickets, _, err := s.deps.CRUD.List(ctx, "POSKitchenTicket", filter, 200, 0)
	if err != nil {
		return nil, err
	}
	visible := make([]map[string]any, 0, len(tickets))
	ticketIDs := make([]string, 0, len(tickets))
	for _, t := range tickets {
		st := strings.ToLower(strings.TrimSpace(crud.Stringify(t["status"])))
		if st == "cancelled" || (!req.IncludeServed && st == "served") {
			continue
		}
		visible = append(visible, t)
		if ticketID := crud.Stringify(t["id"]); ticketID != "" {
			ticketIDs = append(ticketIDs, ticketID)
		}
	}
	itemsByTicket, err := s.loadKitchenTicketItemsByTicketIDs(ctx, scope, ticketIDs)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(visible))
	for _, t := range visible {
		ticketID := crud.Stringify(t["id"])
		items := itemsByTicket[ticketID]
		if items == nil {
			items = []map[string]any{}
		}
		row := make(map[string]any, len(t)+1)
		for k, v := range t {
			row[k] = v
		}
		row["items"] = items
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return crud.Stringify(out[i]["fired_at"]) < crud.Stringify(out[j]["fired_at"])
	})
	return map[string]any{"tickets": out}, nil
}

func (s *DefaultService) ListTableChecks(ctx context.Context, _ struct{}) (map[string]any, error) {
	// Include served tickets so unpaid tables remain visible until settled.
	res, err := s.GetActiveKitchenTickets(ctx, GetActiveKitchenTicketsRequest{IncludeServed: true})
	if err != nil {
		return nil, err
	}
	tickets, _ := res["tickets"].([]map[string]any)
	type tableCheck struct {
		TableLayoutID string         `json:"table_layout_id"`
		TableLabel    string         `json:"table_label"`
		GuestCount    int            `json:"guest_count"`
		TicketCount   int            `json:"ticket_count"`
		ItemCount     int            `json:"item_count"`
		OldestFiredAt string         `json:"oldest_fired_at"`
		Statuses      map[string]int `json:"statuses"`
	}
	grouped := map[string]*tableCheck{}
	for _, t := range tickets {
		if strings.TrimSpace(crud.Stringify(t["sale_id"])) != "" {
			continue
		}
		key := crud.Stringify(t["table_layout_id"])
		if key == "" {
			key = crud.Stringify(t["table_label"])
		}
		if key == "" {
			continue
		}
		entry, ok := grouped[key]
		if !ok {
			entry = &tableCheck{
				TableLayoutID: crud.Stringify(t["table_layout_id"]),
				TableLabel:    crud.Stringify(t["table_label"]),
				GuestCount:    conv.ToInt(t["guest_count"]),
				OldestFiredAt: crud.Stringify(t["fired_at"]),
				Statuses:      map[string]int{},
			}
			grouped[key] = entry
		}
		entry.TicketCount += 1
		if g := conv.ToInt(t["guest_count"]); g > entry.GuestCount {
			entry.GuestCount = g
		}
		items, _ := t["items"].([]map[string]any)
		entry.ItemCount += len(items)
		st := crud.Stringify(t["status"])
		entry.Statuses[st] = entry.Statuses[st] + 1
	}
	list := make([]tableCheck, 0, len(grouped))
	for _, v := range grouped {
		list = append(list, *v)
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].TableLabel < list[j].TableLabel })
	return map[string]any{"checks": list}, nil
}
