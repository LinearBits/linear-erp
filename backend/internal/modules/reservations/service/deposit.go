package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	reservationstypes "github.com/LinearBits/linear-erp/internal/modules/reservations/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/bookingsettings"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// What became of a reservation's deposit. Empty: none is asked for.
const (
	depositDue      = "due"      // asked for, not paid
	depositHeld     = "held"     // paid, owed to the guest until the visit
	depositReturned = "returned" // paid back
	depositKept     = "kept"     // lost by the guest, booked as income
	depositUsed     = "used"     // the guest came: it is their store credit
	depositWaived   = "waived"   // let go of, with a reason
)

func depositStatus(row map[string]any) string {
	return strings.ToLower(strings.TrimSpace(conv.AsString(row["deposit_status"])))
}

// TakeDepositRequest records that a guest paid the deposit.
type TakeDepositRequest struct {
	ID             string `json:"id"`
	PaymentMethod  string `json:"payment_method"`
	RegisterID     string `json:"register_id"`
	SessionID      string `json:"session_id"`
	IdempotencyKey string `json:"idempotency_key"`
}

// SettleDepositRequest returns or keeps the deposit of a guest who is not coming.
type SettleDepositRequest struct {
	ID string `json:"id"`
	// Outcome is "return" or "keep".
	Outcome string `json:"outcome"`
	// Reason is needed when the outcome is not what the company's terms say.
	Reason         string `json:"reason"`
	PaymentMethod  string `json:"payment_method"`
	RegisterID     string `json:"register_id"`
	SessionID      string `json:"session_id"`
	IdempotencyKey string `json:"idempotency_key"`
}

// WaiveDepositRequest lets a guest book without the deposit.
type WaiveDepositRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// UndoDepositRequest takes back the last deposit action, recorded by mistake.
type UndoDepositRequest struct {
	ID             string `json:"id"`
	Reason         string `json:"reason"`
	RegisterID     string `json:"register_id"`
	SessionID      string `json:"session_id"`
	IdempotencyKey string `json:"idempotency_key"`
}

// DepositRequest names a reservation.
type DepositRequest struct {
	ID string `json:"id"`
}

// Deposit is where a reservation's deposit stands and what can be done next.
type Deposit struct {
	Status   string  `json:"status,omitempty"`
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
	// PaidWith is the method of the last deposit payment.
	PaidWith string `json:"paid_with,omitempty"`
	// Outcome is what the company's terms say about a held deposit of a guest
	// who is not coming ("return" or "keep"), and why.
	Outcome       string `json:"outcome,omitempty"`
	OutcomeReason string `json:"outcome_reason,omitempty"`
	Note          string `json:"note,omitempty"`
}

func (s *Service) deposits(ctx context.Context) (plugincaps.VisitDepositsPort, error) {
	port, err := pluginkit.ResolveCapability(ctx, s.deps.Registry, pluginkit.VisitDepositsCapability)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, apperr.Validation("Deposits are taken by the Sales app. Turn it on, or let the guest book without one.")
	}
	return port, err
}

// GetDeposit reports a reservation's deposit without changing anything.
func (s *Service) GetDeposit(ctx context.Context, req DepositRequest) (*Deposit, error) {
	id := strings.TrimSpace(req.ID)
	row, err := s.deps.CRUD.Get(ctx, reservationstypes.EntityReservation, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, apperr.NotFound(reservationstypes.EntityReservation, id)
	}
	currency, err := plugincaps.CompanyCurrency(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return nil, err
	}
	out := &Deposit{
		Status: depositStatus(row), Amount: conv.ToFloat64(row["deposit_amount"]), Currency: currency,
		Note: conv.AsString(row["deposit_note"]),
	}
	if paymentID := conv.AsString(row["deposit_payment_id"]); paymentID != "" {
		port, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.VisitDepositsCapability)
		if err != nil {
			return nil, err
		}
		if ok {
			if out.PaidWith, err = port.PaidWith(ctx, paymentID); err != nil && !apperr.IsNotFound(err) {
				return nil, err
			}
		}
	}
	if out.Status == depositHeld {
		if out.Outcome, out.OutcomeReason, err = s.depositOutcome(ctx, row); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// depositOutcome is what the company's terms say about a held deposit: a
// guest who came, or cancelled in time, gets it back. Empty while the guest is
// still expected.
func (s *Service) depositOutcome(ctx context.Context, row map[string]any) (outcome, why string, err error) {
	switch strings.ToLower(conv.AsString(row["status"])) {
	case "completed":
		return "return", "The guest came.", nil
	case "no_show":
		return "keep", "The guest did not come.", nil
	case "cancelled":
	default:
		return "", "", nil
	}
	settings, err := bookingsettings.Load(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return "", "", err
	}
	at, known := reservationTime(row["reservation_time"])
	cancelled, stamped := reservationTime(row["cancelled_at"])
	hours := settings.DepositReturnHours
	if !known || !stamped || !cancelled.After(at.Add(-time.Duration(hours)*time.Hour)) {
		return "return", fmt.Sprintf("Cancelled at least %d hours before.", hours), nil
	}
	return "keep", fmt.Sprintf("Cancelled less than %d hours before.", hours), nil
}

// depositAction runs one deposit step on the locked reservation. A repeat of
// the request that did the last step answers with the reservation as it is.
func (s *Service) depositAction(ctx context.Context, name, id, key string, fn func(context.Context, map[string]any, string) error) (map[string]any, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	if err := pluginkit.AuthorizationFromRegistry(s.deps.Registry).CheckPermission(ctx, "reservation", plugincaps.ActionEdit); err != nil {
		return nil, err
	}
	actionKey := name + ":" + key
	return persistReservationAction(ctx, s, name, id, func(ctx context.Context, data map[string]any) error {
		if conv.AsString(data["deposit_request_key"]) == actionKey {
			return nil
		}
		if conv.ToBool(data["archived"]) || conv.ToBool(data["voided"]) {
			return apperr.Validation("this reservation is archived; restore it first")
		}
		if err := fn(ctx, data, actionKey); err != nil {
			return err
		}
		data["deposit_request_key"] = actionKey
		return nil
	})
}

func depositMoveID(reservationID, actionKey string) string {
	if actionKey == "" {
		return uuid.NewString()
	}
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(reservationID+":"+actionKey)).String()
}

func (s *Service) visitDeposit(ctx context.Context, row map[string]any, actionKey, method, registerID, sessionID, notes string) plugincaps.VisitDeposit {
	resID := conv.AsString(row["id"])
	return plugincaps.VisitDeposit{
		MoveID: depositMoveID(resID, actionKey), CustomerID: conv.AsString(row["customer_id"]), Amount: conv.ToFloat64(row["deposit_amount"]),
		SourceType: "reservation", SourceID: resID, SourceNumber: s.visitLabel(ctx, row),
		PaymentMethod: method, RegisterID: registerID, SessionID: sessionID, Notes: strings.TrimSpace(notes),
	}
}

// visitLabel names the visit on payments and journals, without the guest's
// name: those papers outlive it.
func (s *Service) visitLabel(ctx context.Context, row map[string]any) string {
	label := fmt.Sprintf("table for %d", max(conv.ToInt(row["party_size"]), 1))
	if at, ok := reservationTime(row["reservation_time"]); ok {
		label += at.In(companyday.Location(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)).Format(", 2 Jan 2006 15:04")
	}
	return label
}

// TakeDeposit records the deposit a guest paid. From then on the reservation
// can be confirmed.
func (s *Service) TakeDeposit(ctx context.Context, req TakeDepositRequest) (map[string]any, error) {
	return s.depositAction(ctx, "takeReservationDeposit", req.ID, req.IdempotencyKey, func(ctx context.Context, data map[string]any, actionKey string) error {
		if status := depositStatus(data); status != depositDue {
			return apperr.Conflict(notDue(status)).WithDetails(map[string]any{"reason": "deposit_not_due"})
		}
		if !reservationHoldsTable(conv.AsString(data["status"])) {
			return apperr.Validation("this reservation is over; there is nothing to pay a deposit for")
		}
		if strings.TrimSpace(conv.AsString(data["customer_id"])) == "" {
			return apperr.Validation("Choose the customer on the reservation first: the deposit is owed to them until the visit.").
				WithDetails(map[string]any{"field": "customer_id", "reason": "required"})
		}
		port, err := s.deposits(ctx)
		if err != nil {
			return err
		}
		paymentID, err := port.TakeVisitDeposit(ctx, s.visitDeposit(ctx, data, actionKey, req.PaymentMethod, req.RegisterID, req.SessionID, ""))
		if err != nil {
			return err
		}
		data["deposit_status"], data["deposit_payment_id"], data["deposit_note"] = depositHeld, paymentID, nil
		return nil
	})
}

func notDue(status string) string {
	switch status {
	case depositHeld:
		return "The deposit was already taken."
	case "":
		return "No deposit is asked for this reservation."
	}
	return "The deposit was already settled."
}

// SettleDeposit returns or keeps the deposit of a guest who is not coming, or
// returns one that is still held after the visit.
func (s *Service) SettleDeposit(ctx context.Context, req SettleDepositRequest) (map[string]any, error) {
	outcome, reason := strings.ToLower(strings.TrimSpace(req.Outcome)), strings.TrimSpace(req.Reason)
	if outcome != "return" && outcome != "keep" {
		return nil, apperr.Validation("choose whether to return or keep the deposit")
	}
	return s.depositAction(ctx, "settleReservationDeposit", req.ID, req.IdempotencyKey, func(ctx context.Context, data map[string]any, actionKey string) error {
		if status := depositStatus(data); status != depositHeld {
			return apperr.Conflict("No deposit is held for this reservation.").WithDetails(map[string]any{"reason": "deposit_not_held"})
		}
		advised, why, err := s.depositOutcome(ctx, data)
		if err != nil {
			return err
		}
		if advised == "" {
			return apperr.Validation("The guest is still expected. Cancel the reservation or mark it no-show first.").
				WithDetails(map[string]any{"reason": "still_expected"})
		}
		if outcome != advised && reason == "" {
			return apperr.Validation(fmt.Sprintf("Your terms say to %s this deposit (%s) Say why you do otherwise.", advised, why)).
				WithDetails(map[string]any{"field": "reason", "reason": "required"})
		}
		port, err := s.deposits(ctx)
		if err != nil {
			return err
		}
		if reason != "" {
			data["deposit_note"] = reason
		}
		if outcome == "keep" {
			move := s.visitDeposit(ctx, data, actionKey, "", "", "", reason)
			if err := port.KeepVisitDeposit(ctx, move); err != nil {
				return err
			}
			data["deposit_status"], data["deposit_move_id"] = depositKept, move.MoveID
			return nil
		}
		paymentID, err := port.ReturnVisitDeposit(ctx, s.visitDeposit(ctx, data, actionKey, req.PaymentMethod, req.RegisterID, req.SessionID, reason))
		if err != nil {
			return err
		}
		data["deposit_status"], data["deposit_payment_id"] = depositReturned, paymentID
		return nil
	})
}

// WaiveDeposit lets the guest book without the deposit the rule asks for.
func (s *Service) WaiveDeposit(ctx context.Context, req WaiveDepositRequest) (map[string]any, error) {
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, apperr.Validation("say why no deposit is taken").WithDetails(map[string]any{"field": "reason", "reason": "required"})
	}
	return persistReservationAction(ctx, s, "waiveReservationDeposit", req.ID, func(_ context.Context, data map[string]any) error {
		switch depositStatus(data) {
		case depositDue:
		case depositWaived:
			return nil
		default:
			return apperr.Conflict(notDue(depositStatus(data))).WithDetails(map[string]any{"reason": "deposit_not_due"})
		}
		data["deposit_status"], data["deposit_note"] = depositWaived, reason
		return nil
	})
}

// UndoDeposit takes back the last deposit action. Money goes back the way it
// came, with the same payment method; a kept deposit is owed to the guest
// again; a waived one is asked for again.
func (s *Service) UndoDeposit(ctx context.Context, req UndoDepositRequest) (map[string]any, error) {
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, apperr.Validation("say what was recorded by mistake").WithDetails(map[string]any{"field": "reason", "reason": "required"})
	}
	return s.depositAction(ctx, "undoReservationDeposit", req.ID, req.IdempotencyKey, func(ctx context.Context, data map[string]any, actionKey string) error {
		status := depositStatus(data)
		if status == depositWaived {
			data["deposit_status"], data["deposit_note"] = depositDue, nil
			return nil
		}
		if status != depositHeld && status != depositReturned && status != depositKept {
			return apperr.Conflict("There is no deposit action to undo.").WithDetails(map[string]any{"reason": "nothing_to_undo"})
		}
		port, err := s.deposits(ctx)
		if err != nil {
			return err
		}
		if status == depositKept {
			move := s.visitDeposit(ctx, data, actionKey, "", "", "", reason)
			move.MoveID = conv.AsString(data["deposit_move_id"])
			if err := port.UndoKeepVisitDeposit(ctx, move); err != nil {
				return err
			}
			data["deposit_status"], data["deposit_move_id"], data["deposit_note"] = depositHeld, nil, nil
			return nil
		}
		method, err := port.PaidWith(ctx, conv.AsString(data["deposit_payment_id"]))
		if err != nil {
			return err
		}
		move := s.visitDeposit(ctx, data, actionKey, method, req.RegisterID, req.SessionID, reason)
		next, run := depositHeld, port.TakeVisitDeposit
		if status == depositHeld {
			next, run = depositDue, port.ReturnVisitDeposit
		}
		paymentID, err := run(ctx, move)
		if err != nil {
			return err
		}
		data["deposit_status"], data["deposit_payment_id"], data["deposit_note"] = next, paymentID, nil
		return nil
	})
}

// useDeposit gives a guest who came their deposit as store credit, which pays
// the bill at the till.
func (s *Service) useDeposit(ctx context.Context, row map[string]any) error {
	port, err := s.deposits(ctx)
	if err != nil {
		return err
	}
	move := s.visitDeposit(ctx, row, "", "", "", "", "")
	move.MoveID = conv.AsString(row["deposit_payment_id"])
	return port.CreditVisitDeposit(ctx, move)
}
