package online

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/defaultwarehouse"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	statusNew       = "new"
	statusAccepted  = "accepted"
	statusReady     = "ready"
	statusCompleted = "completed"
	statusDeclined  = "declined"
	statusCancelled = "cancelled"

	maxReason = 200
	// maxListed is how many orders under way a till shows; maxPerHour and the
	// kitchen keep the real number far below it.
	maxListed = 200
)

var (
	errOrderGone    = apperr.NotFoundMsg("This online order is not at this till.")
	errNoShift      = apperr.Validation("Open your till before you deal with online orders.")
	errOtherBranch  = apperr.Validation("This online order belongs to another branch.")
	errNotForSale   = apperr.Validation("Accept the online order before you take its money.")
	errAlreadyPaid  = apperr.Conflict("This online order was already paid at a till.")
	errOrderIsOver  = apperr.Conflict("This online order was called off, so it cannot be paid.")
	errOrderHandled = apperr.Conflict("Somebody else already dealt with this online order.")
	errNotPaidYet   = apperr.Conflict("The guest has not paid this online order yet.")
	errPayReview    = apperr.Conflict("A payment for this online order could not be recorded. Look at it under Online payments, then decline the order.")
)

// Order is an online order as the tills see it.
type Order struct {
	ID        string `json:"id"`
	Number    string `json:"number"`
	Status    string `json:"status"`
	OrderType string `json:"order_type"`
	GuestName string `json:"guest_name"`
	Phone     string `json:"phone"`
	Address   string `json:"address,omitempty"`
	Note      string `json:"note,omitempty"`
	Priced
	CreatedAt time.Time  `json:"created_at"`
	WantedAt  *time.Time `json:"wanted_at,omitempty"`
	ReadyAt   *time.Time `json:"ready_at,omitempty"`
	Reason    string     `json:"reason,omitempty"`
	TicketID  string     `json:"kitchen_ticket_id,omitempty"`
	Money

	warehouseID, saleID string
}

const orderColumns = `id, order_number, status, order_type, guest_name, phone, address, note, lines, currency, prices_include_tax,
	subtotal::float8, service_charge::float8, tax::float8, total::float8, created_at, wanted_at, ready_at, reason,
	COALESCE(kitchen_ticket_id, ''), COALESCE(warehouse_id, ''), COALESCE(sale_id, ''),
	pay_online, pay_review, pay_expires_at, paid_amount::float8, sale_paid_amount::float8, refund_due_amount::float8,
	refunded_amount::float8, refund_problem`

func scanOrder(row pgx.CollectableRow) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.Number, &o.Status, &o.OrderType, &o.GuestName, &o.Phone, &o.Address, &o.Note, &o.Lines, &o.Currency, &o.PricesIncludeTax,
		&o.Subtotal, &o.ServiceCharge, &o.Tax, &o.Total, &o.CreatedAt, &o.WantedAt, &o.ReadyAt, &o.Reason, &o.TicketID, &o.warehouseID, &o.saleID,
		&o.PayOnline, &o.payReview, &o.payExpiresAt, &o.Paid, &o.salePaid, &o.RefundDue, &o.Refunded, &o.RefundProblem)
	o.stand()
	return o, err
}

// load reads one order of ctx's company. lock holds it for the caller's
// transaction, so only one of two people decides about it.
func (s *Service) load(ctx context.Context, id string, lock bool) (*Order, error) {
	scope := tenant.FromContext(ctx)
	query := `SELECT ` + orderColumns + ` FROM online_orders WHERE tenant_id = $1 AND company_id = $2 AND id = $3`
	if lock {
		query += ` FOR UPDATE`
	}
	rows, err := db.Querier(ctx, s.deps.DB).Query(ctx, query, scope.TenantID, scope.CompanyID, strings.TrimSpace(id))
	if err != nil {
		return nil, fmt.Errorf("read an online order: %w", err)
	}
	o, err := pgx.CollectExactlyOneRow(rows, scanOrder)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errOrderGone
	}
	if err != nil {
		return nil, fmt.Errorf("read an online order: %w", err)
	}
	return &o, nil
}

// TillRequest names an order, the till that deals with it and the session the
// caller runs there: without a shift of their own nobody changes an order. The
// call guard holds the till to the caller's branches, and the order must belong
// to the till's.
type TillRequest struct {
	RegisterID string `json:"register_id"`
	SessionID  string `json:"session_id"`
	OrderID    string `json:"order_id"`
}

// ListRequest asks for the orders a till can take. Without a till, before one is
// open, it asks for those of every branch the caller works in.
type ListRequest struct {
	RegisterID string `json:"register_id"`
}

// OrderList is what a till shows.
type OrderList struct {
	// Open: the company takes online orders, so the till keeps looking for new
	// ones.
	Open bool `json:"open"`
	// PrepMinutes is how long an order usually takes.
	PrepMinutes int     `json:"prep_minutes"`
	Orders      []Order `json:"orders"`
}

// List returns the orders under way that this till can take, the oldest first.
func (s *Service) List(ctx context.Context, req ListRequest) (*OrderList, error) {
	// nil is every branch.
	var branches []string
	if strings.TrimSpace(req.RegisterID) != "" {
		branch, err := s.branchOf(ctx, req.RegisterID)
		if err != nil {
			return nil, err
		}
		branches = []string{branch}
	} else if ids, limited := plugincaps.StrictBranchLimit(ctx, s.auth, pluginID, plugincaps.ActionView); limited {
		branches = make([]string, len(ids))
		copy(branches, ids)
	}
	page, err := s.companyPage(ctx, false)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	// An order that still waits for its guest to pay is nobody's work yet, and
	// one that is over stays until what is owed to its guest went back.
	rows, err := db.Querier(ctx, s.deps.DB).Query(ctx, `SELECT `+orderColumns+` FROM online_orders
		WHERE tenant_id = $1 AND company_id = $2 AND (finished_at IS NULL OR refund_due_amount > 0) AND NOT `+unpaidSQL+`
			AND ($3::text[] IS NULL OR warehouse_id IS NULL OR warehouse_id = ANY($3))
		ORDER BY created_at, id LIMIT $4`, scope.TenantID, scope.CompanyID, branches, maxListed)
	if err != nil {
		return nil, fmt.Errorf("list online orders: %w", err)
	}
	orders, err := pgx.CollectRows(rows, scanOrder)
	if err != nil {
		return nil, fmt.Errorf("list online orders: %w", err)
	}
	out := &OrderList{Open: page.takesOrders(ctx), Orders: append([]Order{}, orders...)}
	if page != nil {
		out.PrepMinutes = page.PrepMinutes
	}
	return out, nil
}

// branchOf is the branch a till sells from.
func (s *Service) branchOf(ctx context.Context, registerID string) (string, error) {
	if registerID = strings.TrimSpace(registerID); registerID == "" {
		return "", apperr.Validation("register_id is required")
	}
	scope := tenant.FromContext(ctx)
	var branch string
	err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `SELECT COALESCE(warehouse_id, '') FROM registers
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND deleted_at IS NULL`, scope.TenantID, scope.CompanyID, registerID).Scan(&branch)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.Validation("the till was not found")
	}
	if err != nil {
		return "", fmt.Errorf("read the till: %w", err)
	}
	if branch != "" {
		return branch, nil
	}
	return defaultwarehouse.ID(ctx, scope.CompanyID, s.inventory.ListWarehouses)
}

// decide locks the order for the till and runs do on it in one transaction. The
// session is locked before the order, as a sale does.
func (s *Service) decide(ctx context.Context, req TillRequest, action string, do func(ctx context.Context, q db.DBTX, o *Order) error) (*Order, error) {
	if strings.TrimSpace(req.SessionID) == "" {
		return nil, errNoShift
	}
	var out *Order
	err := db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		session, err := s.till.AuthorizeSaleSession(ctx, req.SessionID, nil)
		if err != nil {
			return err
		}
		if session.RegisterID != strings.TrimSpace(req.RegisterID) {
			return errNoShift
		}
		branch, err := s.branchOf(ctx, req.RegisterID)
		if err != nil {
			return err
		}
		o, err := s.load(ctx, req.OrderID, true)
		if err != nil {
			return err
		}
		if o.warehouseID != "" && o.warehouseID != branch {
			return errOrderGone
		}
		if err := do(ctx, db.Querier(ctx, s.deps.DB), o); err != nil {
			return err
		}
		if out, err = s.load(ctx, o.ID, false); err != nil {
			return err
		}
		if err := s.tell(ctx, out, action); err != nil {
			return err
		}
		if err := s.publish(ctx, o.ID, o); err != nil {
			return err
		}
		return s.audit(ctx, "OnlineOrder", o.ID, action, map[string]any{"order_number": o.Number, "from": o.Status, "to": out.Status})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// AcceptRequest accepts an order at a till.
type AcceptRequest struct {
	TillRequest
	// Minutes until it is ready. An order for a later time is ready then when
	// no minutes are given.
	Minutes int `json:"minutes"`
}

// Accepted is an accepted order with the ticket the kitchen got.
type Accepted struct {
	Order  *Order         `json:"order"`
	Ticket map[string]any `json:"ticket"`
	Items  any            `json:"items"`
}

// Accept tells the guest when the order is ready and sends it to the kitchen,
// both or neither. A second till that accepts it is told so, and the kitchen
// gets one ticket.
func (s *Service) Accept(ctx context.Context, req AcceptRequest) (*Accepted, error) {
	if req.Minutes < 0 || req.Minutes > maxPrep {
		return nil, apperr.Validation(fmt.Sprintf("an order is ready in 0 to %d minutes", maxPrep))
	}
	out := &Accepted{}
	order, err := s.decide(ctx, req.TillRequest, "online_order_accepted", func(ctx context.Context, q db.DBTX, o *Order) error {
		switch {
		case o.Status != statusNew:
			return errOrderHandled
		case o.payReview || o.PayState == payChecking:
			return errPayReview
		case o.PayOnline && o.Held <= 0:
			// Nothing is cooked for an order its guest must pay first.
			return errNotPaidYet
		}
		now := s.deps.Now(ctx)
		readyAt := now.Add(time.Duration(req.Minutes) * time.Minute)
		if o.WantedAt != nil && req.Minutes == 0 {
			readyAt = *o.WantedAt
		}
		fired, err := s.fire(ctx, req, o, readyAt)
		if err != nil {
			return err
		}
		out.Ticket, _ = fired["ticket"].(map[string]any)
		out.Items = fired["items"]
		scope := tenant.FromContext(ctx)
		if _, err := q.Exec(ctx, `UPDATE online_orders SET status = 'accepted', ready_at = $4, accepted_at = $5, accepted_by_id = NULLIF($6, ''),
				register_id = $7, kitchen_ticket_id = NULLIF($8, ''), updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3`,
			scope.TenantID, scope.CompanyID, o.ID, readyAt, now, scope.UserID, strings.TrimSpace(req.RegisterID), conv.AsString(out.Ticket["id"])); err != nil {
			return fmt.Errorf("accept the online order: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out.Order = order
	return out, nil
}

// fire sends what was ordered to the kitchen, without the delivery fee.
func (s *Service) fire(ctx context.Context, req AcceptRequest, o *Order, readyAt time.Time) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	loc := companyday.Location(ctx, s.deps.CRUD, scope.CompanyID)
	notes := []string{"Ready by " + readyAt.In(loc).Format("15:04"), o.GuestName}
	if o.OrderType == possettings.OrderDelivery {
		// The ticket is the paper that travels with the food.
		notes = append(notes, o.Address, o.Phone)
	}
	if o.Note != "" {
		notes = append(notes, o.Note)
	}
	if o.Held > 0 {
		// Whoever hands the food over must not ask for the money again.
		notes = append(notes, "PAID ONLINE")
	}
	ticket := posservice.FireKitchenTicketRequest{
		RegisterID: req.RegisterID, SessionID: req.SessionID, OrderType: o.OrderType, TableLabel: "Online " + o.Number, Notes: strings.Join(notes, "\n"),
	}
	session, err := s.deps.CRUD.Get(ctx, "CashierSession", strings.TrimSpace(req.SessionID))
	if err != nil {
		return nil, err
	}
	ticket.FiredByName = conv.AsString(session["cashier_name"])
	for _, l := range o.Lines {
		if l.DeliveryFee {
			continue
		}
		item := posservice.FireKitchenTicketItemInput{
			ProductID: l.ProductID, VariantID: l.VariantID, ProductName: l.Name, Quantity: float64(l.Quantity), KitchenNotes: l.Note,
		}
		for _, m := range l.Modifiers {
			item.Modifiers = append(item.Modifiers, map[string]any{"id": m.ID, "name": m.Name, "price_delta": m.PriceDelta})
		}
		ticket.Items = append(ticket.Items, item)
	}
	return s.till.FireKitchenTicket(ctx, ticket)
}

// Ready tells the guest that the order can be collected or is on its way.
func (s *Service) Ready(ctx context.Context, req TillRequest) (*Order, error) {
	return s.decide(ctx, req, "online_order_ready", func(ctx context.Context, q db.DBTX, o *Order) error {
		if o.Status != statusAccepted {
			return errOrderHandled
		}
		scope := tenant.FromContext(ctx)
		if _, err := q.Exec(ctx, `UPDATE online_orders SET status = 'ready', updated_at = now() WHERE tenant_id = $1 AND company_id = $2 AND id = $3`,
			scope.TenantID, scope.CompanyID, o.ID); err != nil {
			return fmt.Errorf("mark the online order ready: %w", err)
		}
		return nil
	})
}

// DeclineRequest calls an order off, with the reason the guest is given.
type DeclineRequest struct {
	TillRequest
	Reason string `json:"reason"`
}

// Decline calls off an order no till sale took the money for: one the shop
// cannot make, or one nobody collected. What the kitchen has of it is cancelled
// with it, and what its guest paid online goes back to them.
func (s *Service) Decline(ctx context.Context, req DeclineRequest) (*Order, error) {
	reason := oneLine(req.Reason)
	if reason == "" || len([]rune(reason)) > maxReason {
		return nil, apperr.Validation(fmt.Sprintf("tell the guest why, in at most %d characters", maxReason))
	}
	order, err := s.decline(ctx, req, reason)
	if err != nil || order.RefundDue <= 0 {
		return order, err
	}
	return s.afterRefund(ctx, order.ID)
}

func (s *Service) decline(ctx context.Context, req DeclineRequest, reason string) (*Order, error) {
	return s.decide(ctx, req.TillRequest, "online_order_declined", func(ctx context.Context, q db.DBTX, o *Order) error {
		if !slices.Contains([]string{statusNew, statusAccepted, statusReady}, o.Status) {
			return errOrderHandled
		}
		if o.TicketID != "" {
			if err := s.cancelTicket(ctx, o.TicketID); err != nil {
				return err
			}
		}
		scope := tenant.FromContext(ctx)
		if _, err := q.Exec(ctx, `UPDATE online_orders SET status = 'declined', reason = $4, finished_at = now(), finished_by_id = NULLIF($5, ''),
				refund_due_amount = `+owedBackSQL+`, updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, o.ID, reason, scope.UserID); err != nil {
			return fmt.Errorf("decline the online order: %w", err)
		}
		return nil
	})
}

// cancelTicket takes the order's ticket off the kitchen's screen, unless it
// left the kitchen already.
func (s *Service) cancelTicket(ctx context.Context, ticketID string) error {
	ticket, err := s.deps.CRUD.Get(ctx, "POSKitchenTicket", ticketID)
	if err != nil {
		return err
	}
	if status := conv.AsString(ticket["status"]); status == "served" || status == "cancelled" {
		return nil
	}
	_, err = s.till.UpdateKitchenTicketStatus(ctx, posservice.KitchenTicketStatusRequest{TicketID: ticketID, Status: "cancelled"})
	return err
}

// OrderSold finishes the order with the sale that took its money, in the sale's
// transaction (plugincaps.OnlineOrderSalesPort).
func (s *Service) OrderSold(ctx context.Context, sale plugincaps.OnlineOrderSale) error {
	o, err := s.load(ctx, sale.OrderID, true)
	if err == nil {
		err = s.payable(ctx, o, sale)
	}
	if err == nil && o.saleID == sale.SaleID {
		return nil
	}
	var prepaid float64
	if err == nil {
		prepaid, err = o.prepaidFor(sale)
	}
	if err != nil {
		var refused *apperr.AppError
		// A sale that takes what the guest paid online cannot stand without
		// its order: nothing would be behind that tender.
		if !sale.Replay || sale.Prepaid > 0 || !errors.As(err, &refused) {
			return err
		}
		// The guest paid while the till was offline. The sale stands; what is
		// left of the order is for a person to look at.
		logging.InfraEvent(ctx, slog.LevelWarn, "pos.online_order.sale_not_linked",
			slog.String("order_id", sale.OrderID), slog.String("sale_id", sale.SaleID), logging.ErrorAttr(err))
		return s.audit(ctx, "OnlineOrder", sale.OrderID, "online_order_sale_not_linked", map[string]any{"sale_id": sale.SaleID, "why": err.Error()})
	}
	if prepaid > 0 {
		deposits, err := s.deposits.Resolve(ctx)
		if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			return errNoLedger
		}
		if err != nil {
			return err
		}
		if _, err := deposits.ReleaseDeposit(ctx, plugincaps.ReleaseDepositRequest{
			For: o.owner(), Outcome: plugincaps.DepositSold, Amount: prepaid, SaleID: sale.SaleID, IdempotencyKey: "online-order-sale:" + sale.SaleID,
		}); err != nil {
			return err
		}
	}
	// What the sale did not take of the guest's money goes back to them.
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE online_orders SET status = 'completed', sale_id = $4, customer_id = NULLIF($5, ''),
			register_id = COALESCE(NULLIF($6, ''), register_id), finished_at = now(), finished_by_id = NULLIF($7, ''),
			sale_paid_amount = $8, refund_due_amount = paid_amount - refunded_amount - $8, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`,
		scope.TenantID, scope.CompanyID, o.ID, sale.SaleID, sale.CustomerID, sale.RegisterID, scope.UserID, prepaid); err != nil {
		return fmt.Errorf("finish the online order: %w", err)
	}
	if err := s.publish(ctx, o.ID, o); err != nil {
		return err
	}
	return s.audit(ctx, "OnlineOrder", o.ID, "online_order_paid", map[string]any{"order_number": o.Number, "sale_id": sale.SaleID, "paid_online": prepaid})
}

// prepaidFor is what a sale takes of what the guest paid online: all that is
// held for the order, up to what the sale costs. A sale that takes another
// amount is refused, so the guest is not charged twice and no sale spends money
// that is not there.
func (o *Order) prepaidFor(sale plugincaps.OnlineOrderSale) (float64, error) {
	decimals := money.Decimals(o.Currency)
	want := money.Round(min(o.Held, max(sale.Total, 0)), decimals)
	switch got := money.ToMinor(sale.Prepaid, decimals); {
	case got == money.ToMinor(want, decimals):
		return want, nil
	case got < money.ToMinor(want, decimals):
		return 0, apperr.Validation(fmt.Sprintf("The guest paid %s for this order online. Take %s of it as “Paid online” and collect only what is left.",
			o.amount(o.Held), o.amount(want)))
	}
	return 0, apperr.Validation(fmt.Sprintf("Only %s of the guest's online payment is held for this order.", o.amount(want)))
}

// payable refuses a sale that would pay for the order a second time, before it
// was accepted, after it was called off, or in another branch.
func (s *Service) payable(ctx context.Context, o *Order, sale plugincaps.OnlineOrderSale) error {
	switch o.Status {
	case statusAccepted, statusReady:
		if o.payReview {
			return errPayReview
		}
	case statusNew:
		return errNotForSale
	case statusCompleted:
		if o.saleID == sale.SaleID {
			return nil
		}
		return errAlreadyPaid
	default:
		return errOrderIsOver
	}
	if o.warehouseID == "" {
		return nil
	}
	branch, err := s.branchOf(ctx, sale.RegisterID)
	if err != nil {
		return err
	}
	if branch != o.warehouseID {
		return errOtherBranch
	}
	return nil
}

// SaleVoided makes the order that the voided sale paid for wait for its payment
// again, in the void's transaction. What the sale took of the guest's online
// payment is held for the order again. The till can also call it off, which
// gives that money back.
func (s *Service) SaleVoided(ctx context.Context, saleID string) error {
	scope := tenant.FromContext(ctx)
	q := db.Querier(ctx, s.deps.DB)
	var id, number, status string
	var took float64
	err := q.QueryRow(ctx, `SELECT id, order_number, status, sale_paid_amount::float8 FROM online_orders
		WHERE tenant_id = $1 AND company_id = $2 AND sale_id = $3 FOR UPDATE`, scope.TenantID, scope.CompanyID, saleID).Scan(&id, &number, &status, &took)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find the online order of a voided sale: %w", err)
	}
	if took > 0 {
		deposits, err := pluginkit.ResolveToUndo[plugincaps.DepositHoldingPort](ctx, s.deps.Registry, plugincaps.CapDepositHolding)
		if err != nil {
			return err
		}
		owner := plugincaps.DepositOwner{Type: plugincaps.DepositForOnlineOrder, ID: id, Number: number}
		if _, err := deposits.ReturnSoldDeposit(ctx, owner, saleID); err != nil {
			return err
		}
	}
	if _, err := q.Exec(ctx, `UPDATE online_orders SET status = 'ready', sale_id = NULL, customer_id = NULL,
			finished_at = NULL, finished_by_id = NULL, sale_paid_amount = 0,
			refund_due_amount = CASE
				WHEN EXISTS (
					SELECT 1 FROM online_payment_refund_jobs j
					WHERE j.tenant_id = $1 AND j.company_id = $2
						AND j.purpose = $4 AND j.reference_id = $3
						AND j.status IN ('pending', 'running')
				) OR EXISTS (
					SELECT 1 FROM online_payment_refunds r
					WHERE r.tenant_id = $1 AND r.company_id = $2
						AND starts_with(r.refund_key, 'order:' || $3 || ':')
						AND r.status = 'asked'
				) THEN refund_due_amount
				ELSE 0
			END,
			refund_problem = CASE
				WHEN EXISTS (
					SELECT 1 FROM online_payment_refund_jobs j
					WHERE j.tenant_id = $1 AND j.company_id = $2
						AND j.purpose = $4 AND j.reference_id = $3
						AND j.status IN ('pending', 'running')
				) OR EXISTS (
					SELECT 1 FROM online_payment_refunds r
					WHERE r.tenant_id = $1 AND r.company_id = $2
						AND starts_with(r.refund_key, 'order:' || $3 || ':')
						AND r.status = 'asked'
				) THEN refund_problem
				ELSE ''
			END,
			updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, id, onlinepay.PurposeOrder); err != nil {
		return fmt.Errorf("reopen the online order of a voided sale: %w", err)
	}
	if err := s.publish(ctx, id, &Order{Status: status}); err != nil {
		return err
	}
	return s.audit(ctx, "OnlineOrder", id, "online_order_sale_voided", map[string]any{"sale_id": saleID, "paid_online": took})
}

var _ plugincaps.OnlineOrderSalesPort = (*Service)(nil)
