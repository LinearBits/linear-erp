package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A delivery sends part or all of a confirmed sales order to the customer. It
// is a pick list while it is a draft; dispatching it takes its goods out of
// stock and it prints as the delivery note; the customer's receipt closes it.
// Cancelling one that was dispatched puts its goods back. The order keeps, per
// line, what was delivered beside what was invoiced (orderbilling), so the
// goods leave stock once whichever document came first.
const (
	entitySalesDelivery = "SalesDelivery"

	deliveryDraft      = "draft"
	deliveryDispatched = "dispatched"
	deliveryDelivered  = "delivered"
	deliveryCancelled  = "cancelled"

	deliveryNumberSeries = "sales_delivery"
	deliveryNumberPrefix = "DN"

	maxDeliveryText = 2000
)

// CreateSalesDeliveryRequest picks goods of one sales order: Lines, or all it
// has left to deliver.
type CreateSalesDeliveryRequest struct {
	// ID is the client's id for the delivery (a UUID): a repeated request
	// answers with the delivery it recorded.
	ID           string              `json:"id"`
	SalesOrderID string              `json:"sales_order_id"`
	WarehouseID  string              `json:"warehouse_id"`
	Lines        []SalesDeliveryLine `json:"lines,omitempty"`
	// ShipTo is where the goods go; the customer's address when left out.
	ShipTo         *string `json:"ship_to,omitempty"`
	DeliveryZone   string  `json:"delivery_zone,omitempty"`
	Carrier        string  `json:"carrier"`
	TrackingNumber string  `json:"tracking_number"`
	Notes          string  `json:"notes"`
	// DispatchNow sends the goods at once instead of leaving a pick list.
	DispatchNow bool `json:"dispatch_now"`
}

// UpdateSalesDeliveryRequest changes what is given: a draft's lines and
// warehouse, and until it is cancelled where it goes and who carries it.
type UpdateSalesDeliveryRequest struct {
	DeliveryID     string               `json:"delivery_id"`
	WarehouseID    *string              `json:"warehouse_id,omitempty"`
	Lines          *[]SalesDeliveryLine `json:"lines,omitempty"`
	ShipTo         *string              `json:"ship_to,omitempty"`
	DeliveryZone   *string              `json:"delivery_zone,omitempty"`
	Carrier        *string              `json:"carrier,omitempty"`
	TrackingNumber *string              `json:"tracking_number,omitempty"`
	Notes          *string              `json:"notes,omitempty"`
}

// SalesDeliveryActionRequest names a delivery.
type SalesDeliveryActionRequest struct {
	DeliveryID string `json:"delivery_id"`
}

// ConfirmSalesDeliveryRequest records that the customer has the goods.
type ConfirmSalesDeliveryRequest struct {
	DeliveryID string `json:"delivery_id"`
	ReceivedBy string `json:"received_by"`
}

// CancelSalesDeliveryRequest cancels a delivery and says why.
type CancelSalesDeliveryRequest struct {
	DeliveryID string `json:"delivery_id"`
	Reason     string `json:"reason"`
}

// SalesDeliveryResult is a delivery after the call.
type SalesDeliveryResult struct {
	DeliveryID     string `json:"delivery_id"`
	DeliveryNumber string `json:"delivery_number"`
	Status         string `json:"status"`
	SalesOrderID   string `json:"sales_order_id"`
	DeliveryZone   string `json:"delivery_zone,omitempty"`
}

func deliveryResult(row map[string]any) *SalesDeliveryResult {
	return &SalesDeliveryResult{
		DeliveryID: conv.AsString(row["id"]), DeliveryNumber: conv.AsString(row["delivery_number"]),
		Status: conv.AsString(row["status"]), SalesOrderID: conv.AsString(row["sales_order_id"]),
		DeliveryZone: conv.AsString(row["delivery_zone"]),
	}
}

// newSalesDeliveryService is the read side of deliveries: the functions below
// write them.
func newSalesDeliveryService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	return crud.NewCompositeServiceFromDeps(crud.EntityConfigFor(entitySalesDelivery, "sales"), deps)
}

// CreateSalesDelivery records a pick list for part or all of what an order
// has left to deliver, or sends the goods at once.
func (s *DefaultService) CreateSalesDelivery(ctx context.Context, req CreateSalesDeliveryRequest) (*SalesDeliveryResult, error) {
	orderID := strings.TrimSpace(req.SalesOrderID)
	if orderID == "" {
		return nil, apperr.Validation("sales_order_id is required")
	}
	if req.DispatchNow {
		if err := s.checkDeliveryEdit(ctx); err != nil {
			return nil, err
		}
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = uuid.NewString()
	} else if parsed, err := uuid.Parse(id); err != nil {
		return nil, apperr.Validation("id must be a UUID")
	} else {
		id = parsed.String()
	}
	for _, text := range []string{req.Carrier, req.TrackingNumber, req.Notes} {
		if err := checkDeliveryText(text); err != nil {
			return nil, err
		}
	}
	var out *SalesDeliveryResult
	recorded := false
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		order, err := s.lockOrder(txCtx, orderID)
		if err != nil {
			return err
		}
		if existing, err := s.deliveryByID(txCtx, order, id); err != nil {
			return err
		} else if existing != nil {
			if conv.AsString(existing["sales_order_id"]) != orderID {
				return apperr.Conflict("this delivery id belongs to another sales order")
			}
			out, recorded = deliveryResult(existing), true
			return nil
		}
		if err := checkOrderDeliverable(order); err != nil {
			return err
		}
		plan, err := s.planDelivery(txCtx, order, "")
		if err != nil {
			return err
		}
		items, err := plan.lines(req.Lines)
		if err != nil {
			return err
		}
		warehouseID, err := s.deliveryWarehouse(txCtx, order, items, req.WarehouseID)
		if err != nil {
			return err
		}
		shipTo := ""
		if req.ShipTo != nil {
			shipTo = strings.TrimSpace(*req.ShipTo)
		} else if shipTo, err = s.customerShipTo(txCtx, conv.AsString(order["customer_id"])); err != nil {
			return err
		}
		if err := checkDeliveryText(shipTo); err != nil {
			return err
		}
		tenantID, companyID := conv.AsString(order["tenant_id"]), conv.AsString(order["company_id"])
		n, err := nextDocumentNumber(txCtx, s.deps.DB, tenantID, companyID, deliveryNumberSeries)
		if err != nil {
			return err
		}
		zone := strings.TrimSpace(req.DeliveryZone)
		if zone == "" {
			zone = conv.AsString(order["delivery_zone"])
		}
		created, err := s.Repo().Create(txCtx, entitySalesDelivery, map[string]any{
			"id": id, "tenant_id": tenantID, "company_id": companyID,
			"delivery_number": docnumber.Format(deliveryNumberPrefix, n), "status": deliveryDraft,
			"sales_order_id": orderID, "order_number": conv.AsString(order["order_number"]),
			"customer_id": order["customer_id"], "customer_name": conv.AsString(order["customer_name"]),
			"warehouse_id": orNil(warehouseID), "items": items, "ship_to": shipTo,
			"delivery_zone": zone,
			"carrier":       strings.TrimSpace(req.Carrier), "tracking_number": strings.TrimSpace(req.TrackingNumber),
			"notes": strings.TrimSpace(req.Notes), "created_by_id": orNil(tenant.FromContext(txCtx).UserID),
		})
		if err != nil {
			return fmt.Errorf("record the delivery: %w", err)
		}
		if err := crud.PublishCreated(txCtx, entitySalesDelivery, id, created); err != nil {
			return err
		}
		if req.DispatchNow {
			if created, err = s.dispatchDelivery(audit.OnlyCommitted(txCtx), order, created); err != nil {
				return err
			}
		}
		out = deliveryResult(created)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !recorded {
		s.auditDelivery(ctx, out, "create")
		if req.DispatchNow {
			s.auditDelivery(ctx, out, "dispatch")
		}
	}
	return out, nil
}

// UpdateSalesDelivery changes a delivery: what it sends and from where while
// it is a draft, where it goes and who carries it until it is cancelled.
func (s *DefaultService) UpdateSalesDelivery(ctx context.Context, req UpdateSalesDeliveryRequest) (*SalesDeliveryResult, error) {
	patch := map[string]any{}
	for field, value := range map[string]*string{
		"ship_to": req.ShipTo, "delivery_zone": req.DeliveryZone, "carrier": req.Carrier, "tracking_number": req.TrackingNumber, "notes": req.Notes,
	} {
		if value == nil {
			continue
		}
		if err := checkDeliveryText(*value); err != nil {
			return nil, err
		}
		patch[field] = strings.TrimSpace(*value)
	}
	return s.onDelivery(ctx, req.DeliveryID, "update", func(txCtx context.Context, order, delivery map[string]any) (map[string]any, error) {
		status := conv.AsString(delivery["status"])
		if status == deliveryCancelled {
			return nil, apperr.Conflict("this delivery is cancelled and can no longer change")
		}
		if req.Lines != nil || req.WarehouseID != nil {
			if status != deliveryDraft {
				return nil, apperr.Conflict("this delivery is " + status + "; its goods and warehouse can no longer change. Cancel it and make a new one")
			}
			items := deliveryItems(delivery)
			if req.Lines != nil {
				plan, err := s.planDelivery(txCtx, order, conv.AsString(delivery["id"]))
				if err != nil {
					return nil, err
				}
				if len(*req.Lines) == 0 {
					return nil, apperr.Validation("a delivery needs at least one line")
				}
				if items, err = plan.lines(*req.Lines); err != nil {
					return nil, err
				}
			}
			warehouseID := conv.AsString(delivery["warehouse_id"])
			if req.WarehouseID != nil {
				warehouseID = *req.WarehouseID
			}
			warehouseID, err := s.deliveryWarehouse(txCtx, order, items, warehouseID)
			if err != nil {
				return nil, err
			}
			patch["items"], patch["warehouse_id"] = items, orNil(warehouseID)
		}
		if len(patch) == 0 {
			return delivery, nil
		}
		return updateRecord(txCtx, s.Repo(), entitySalesDelivery, delivery, patch)
	})
}

// DispatchSalesDelivery sends a draft delivery's goods: they leave stock, and
// the order counts them as delivered. Repeating it changes nothing.
func (s *DefaultService) DispatchSalesDelivery(ctx context.Context, req SalesDeliveryActionRequest) (*SalesDeliveryResult, error) {
	return s.onDelivery(ctx, req.DeliveryID, "dispatch", func(txCtx context.Context, order, delivery map[string]any) (map[string]any, error) {
		switch conv.AsString(delivery["status"]) {
		case deliveryDispatched, deliveryDelivered:
			return delivery, nil
		case deliveryCancelled:
			return nil, apperr.Conflict("this delivery is cancelled; make a new one")
		}
		return s.dispatchDelivery(txCtx, order, delivery)
	})
}

// ConfirmSalesDelivery records that the customer received a dispatched
// delivery. Repeating it keeps the first answer.
func (s *DefaultService) ConfirmSalesDelivery(ctx context.Context, req ConfirmSalesDeliveryRequest) (*SalesDeliveryResult, error) {
	if err := checkDeliveryText(req.ReceivedBy); err != nil {
		return nil, err
	}
	return s.onDelivery(ctx, req.DeliveryID, "confirm", func(txCtx context.Context, _, delivery map[string]any) (map[string]any, error) {
		switch status := conv.AsString(delivery["status"]); status {
		case deliveryDelivered:
			return delivery, nil
		case deliveryDispatched:
		default:
			return nil, apperr.Conflict("only a dispatched delivery can be marked as received; this one is " + status)
		}
		return s.moveDelivery(txCtx, delivery, map[string]any{
			"status": deliveryDelivered, "delivered_at": time.Now(), "received_by": strings.TrimSpace(req.ReceivedBy),
		})
	})
}

// CancelSalesDelivery cancels a delivery. The goods of a dispatched one go
// back to stock and to the order, unless an invoice bills them: that invoice
// is voided first.
func (s *DefaultService) CancelSalesDelivery(ctx context.Context, req CancelSalesDeliveryRequest) (*SalesDeliveryResult, error) {
	reason := strings.TrimSpace(req.Reason)
	if err := checkDeliveryText(reason); err != nil {
		return nil, err
	}
	return s.onDelivery(ctx, req.DeliveryID, "cancel", func(txCtx context.Context, order, delivery map[string]any) (map[string]any, error) {
		status := conv.AsString(delivery["status"])
		if status == deliveryCancelled {
			return delivery, nil
		}
		if status != deliveryDraft {
			if reason == "" {
				return nil, apperr.Validation("say why the delivery is cancelled")
			}
			if err := s.returnDelivery(txCtx, order, delivery); err != nil {
				return nil, err
			}
		}
		return s.moveDelivery(txCtx, delivery, map[string]any{
			"status": deliveryCancelled, "cancelled_at": time.Now(), "cancel_reason": reason,
			"cancelled_by_id": orNil(tenant.FromContext(txCtx).UserID),
		})
	})
}

// onDelivery runs change on a delivery with its order and itself locked, the
// order first as every other writer of the two does.
func (s *DefaultService) onDelivery(ctx context.Context, deliveryID, action string, change func(ctx context.Context, order, delivery map[string]any) (map[string]any, error)) (*SalesDeliveryResult, error) {
	id := strings.TrimSpace(deliveryID)
	if id == "" {
		return nil, apperr.Validation("delivery_id is required")
	}
	var out *SalesDeliveryResult
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		found, err := s.Repo().Get(txCtx, entitySalesDelivery, id)
		if err != nil {
			return err
		}
		if found == nil {
			return apperr.NotFound(entitySalesDelivery, id)
		}
		order, err := s.lockOrder(txCtx, conv.AsString(found["sales_order_id"]))
		if err != nil {
			return err
		}
		locked, _, err := s.Repo().ListForUpdate(txCtx, entitySalesDelivery, map[string]any{
			"id": id, "tenant_id": order["tenant_id"], "company_id": order["company_id"],
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return apperr.NotFound(entitySalesDelivery, id)
		}
		row, err := change(audit.OnlyCommitted(txCtx), order, locked[0])
		if err != nil {
			return err
		}
		out = deliveryResult(row)
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.auditDelivery(ctx, out, action)
	return out, nil
}

// moveDelivery writes a delivery's status with patch and publishes the move.
func (s *DefaultService) moveDelivery(ctx context.Context, delivery, patch map[string]any) (map[string]any, error) {
	id := conv.AsString(delivery["id"])
	moved, err := s.Repo().Update(ctx, entitySalesDelivery, id, patch)
	if err != nil {
		return nil, err
	}
	return moved, crud.PublishStatusChange(ctx, entitySalesDelivery, id, delivery, moved)
}

func (s *DefaultService) auditDelivery(ctx context.Context, d *SalesDeliveryResult, action string) {
	logging.LogAuditTrail(ctx, "sales.delivery."+action, entitySalesDelivery, d.DeliveryID, action,
		slog.String("delivery_number", d.DeliveryNumber), slog.String("status", d.Status))
}

func (s *DefaultService) checkDeliveryEdit(ctx context.Context) error {
	return pluginkit.AuthorizationFromRegistry(s.deps.Registry).CheckPermission(ctx, "salesdelivery", plugincaps.ActionEdit)
}

func (s *DefaultService) lockOrder(ctx context.Context, id string) (map[string]any, error) {
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	locked, _, err := s.Repo().ListForUpdate(ctx, entitySalesOrder, map[string]any{
		"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
	}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(locked) == 0 {
		return nil, apperr.NotFound(entitySalesOrder, id)
	}
	return locked[0], nil
}

func (s *DefaultService) deliveryByID(ctx context.Context, order map[string]any, id string) (map[string]any, error) {
	rows, _, err := s.Repo().List(ctx, entitySalesDelivery, map[string]any{
		"id": id, "tenant_id": order["tenant_id"], "company_id": order["company_id"], "__skip_total": true,
	}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

// customerShipTo is the customer's shipping address, else their own, as it
// prints on the delivery note.
func (s *DefaultService) customerShipTo(ctx context.Context, customerID string) (string, error) {
	if customerID == "" {
		return "", nil
	}
	customer, err := s.Repo().Get(ctx, "Customer", customerID)
	if err != nil && !apperr.IsNotFound(err) {
		return "", err
	}
	join := func(fields ...string) string {
		var parts []string
		for _, f := range fields {
			if v := strings.TrimSpace(conv.AsString(customer[f])); v != "" {
				parts = append(parts, v)
			}
		}
		return strings.Join(parts, "\n")
	}
	if strings.TrimSpace(conv.AsString(customer["shipping_address"])) != "" {
		return join("shipping_address", "shipping_city", "shipping_country"), nil
	}
	return join("address", "address_line_2", "city", "postal_code", "country"), nil
}

func checkDeliveryText(v string) error {
	if len([]rune(v)) > maxDeliveryText {
		return apperr.Validation(fmt.Sprintf("text on a delivery must be at most %d characters", maxDeliveryText))
	}
	return nil
}

func orNil(v string) any {
	if v = strings.TrimSpace(v); v == "" {
		return nil
	}
	return v
}
