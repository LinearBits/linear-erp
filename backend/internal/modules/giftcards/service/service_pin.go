package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PIN brute-force lockout: pinMaxFailures wrong PINs within pinFailureWindow
// lock the card's PIN checks for pinLockDuration.
const (
	pinMaxFailures   = 5
	pinFailureWindow = 15 * time.Minute
	pinLockDuration  = 15 * time.Minute
)

type pinOutcome int

const (
	pinOK pinOutcome = iota
	pinWrong
	pinNowLocked
	pinStillLocked
	pinMissing
)

// evaluatePIN applies one attempt to st and reports the outcome and whether
// st changed. A lock that has run out gives the card fresh attempts.
func evaluatePIN(st *types.PinState, pin string, now time.Time) (pinOutcome, bool) {
	changed := false
	if st.LockedUntil != nil {
		if now.Before(*st.LockedUntil) {
			return pinStillLocked, false
		}
		st.LockedUntil, st.FailedAttempts, st.FirstFailedAt = nil, 0, nil
		changed = true
	}
	if bcrypt.CompareHashAndPassword([]byte(st.Hash), []byte(pin)) == nil {
		if st.FailedAttempts != 0 || st.FirstFailedAt != nil {
			st.FailedAttempts, st.FirstFailedAt = 0, nil
			changed = true
		}
		return pinOK, changed
	}
	if st.FirstFailedAt == nil || now.Sub(*st.FirstFailedAt) > pinFailureWindow {
		first := now
		st.FirstFailedAt, st.FailedAttempts = &first, 0
	}
	st.FailedAttempts++
	if st.FailedAttempts >= pinMaxFailures {
		until := now.Add(pinLockDuration)
		st.LockedUntil = &until
		return pinNowLocked, true
	}
	return pinWrong, true
}

// VerifyCard resolves a card by code and checks its PIN. A correct PIN
// returns a redemption token bound to the card and the caller: checkout
// charges a card only with it. Attempts are counted under the PIN row lock and
// committed even when the PIN is wrong, so a caller must not wrap this in a
// transaction it rolls back.
func (s *DefaultService) VerifyCard(ctx context.Context, tenantID, code, pin string) (*types.VerifyResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.VerifyCard")
	defer span.End()
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, apperr.Validation("gift card code is required")
	}
	tenantID, err := resolveGiftCardTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	card, err := s.GetBalance(ctx, tenantID, code)
	if err != nil {
		return nil, err
	}
	pin = strings.TrimSpace(pin)
	if pin == "" {
		return nil, apperr.Validation("enter the gift card PIN").WithDetails(map[string]any{"reason": "gift_card_pin_required"})
	}
	userID := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if userID == "" {
		return nil, apperr.Forbidden("verifying a gift card requires a signed-in user")
	}
	now := s.now().UTC()
	outcome := pinOK
	var state types.PinState
	// Read committed: several wrong PINs at once take turns on the card and each
	// is counted, instead of failing to serialize uncounted.
	err = db.WithReadCommittedTx(ctx, s.txMgr, func(txCtx context.Context, _ db.Tx) error {
		outcome = pinOK
		locked, err := s.repo.LockByID(txCtx, tenantID, card.ID)
		if err != nil {
			return err
		}
		if locked == nil || locked.Code != card.Code {
			return apperr.NotFound("GiftCard", "")
		}
		card = locked
		if err := s.requireBaseCurrency(txCtx, tenantID, card); err != nil {
			return err
		}
		if !strings.EqualFold(strings.TrimSpace(card.Status), "ACTIVE") {
			return apperr.Validation("gift card is not active")
		}
		if expired, _ := s.expiryCheck(txCtx, tenantID, card, now); expired {
			return apperr.Validation("gift card is expired")
		}
		st, err := s.repo.LockPinState(txCtx, tenantID, card.ID)
		if err != nil {
			return err
		}
		if st == nil {
			outcome = pinMissing
			return nil
		}
		var changed bool
		outcome, changed = evaluatePIN(st, pin, now)
		state = *st
		if !changed {
			return nil
		}
		return s.repo.SavePinAttempts(txCtx, tenantID, card.ID, *st)
	})
	if err != nil {
		if apperr.IsClientStatus(err) {
			return nil, err
		}
		return nil, logGiftCardInfraError(ctx, "giftcards.pin_check_failed", "verify_card", "check_pin", err)
	}
	switch outcome {
	case pinWrong:
		s.auditPIN(ctx, "gift_card_pin_failed", card.ID, state)
		left := pinMaxFailures - state.FailedAttempts
		return nil, apperr.Validation(fmt.Sprintf(
			"invalid gift card PIN; %d more wrong PIN(s) will lock this card's PIN checks for %d minutes",
			left, int(pinLockDuration.Minutes()),
		)).WithDetails(map[string]any{"reason": "gift_card_pin_invalid", "attempts_left": left})
	case pinNowLocked:
		s.auditPIN(ctx, "gift_card_pin_failed", card.ID, state)
		s.auditPIN(ctx, "gift_card_pin_locked", card.ID, state)
		return nil, s.pinLockedError(ctx, tenantID, card, *state.LockedUntil, now)
	case pinStillLocked:
		logging.DomainEvent(ctx, "giftcards.pin_refused_locked",
			slog.String("gift_card_id", card.ID),
			slog.String("user_id", tenant.FromContext(ctx).UserID),
			slog.Time("locked_until", *state.LockedUntil),
		)
		return nil, s.pinLockedError(ctx, tenantID, card, *state.LockedUntil, now)
	case pinMissing:
		return nil, apperr.Validation("this gift card has no PIN; a manager must reset it before it can be used").
			WithDetails(map[string]any{"reason": "gift_card_pin_missing", "resource_id": card.ID})
	}
	token, err := approval.Issue(userID, tenantID, card.CompanyID, approval.Binding{
		Action: approval.ActionRedeemGiftCard, ResourceID: card.ID, RequesterUserID: userID,
	}, now)
	if err != nil {
		return nil, logGiftCardInfraError(ctx, "giftcards.redemption_token_failed", "verify_card", "issue_token", err)
	}
	return &types.VerifyResult{Card: card, RedemptionToken: token}, nil
}

func (s *DefaultService) pinLockedError(ctx context.Context, tenantID string, card *types.GiftCard, until, now time.Time) error {
	loc := s.companyLocation(ctx, tenantID, card.CompanyID)
	retry := int(until.Sub(now).Seconds())
	if retry < 1 {
		retry = 1
	}
	return apperr.RateLimited(fmt.Sprintf(
		"too many wrong PINs: this gift card's PIN checks are locked until %s; a manager can reset the PIN",
		until.In(loc).Format("2006-01-02 15:04 MST"),
	)).WithDetails(map[string]any{
		"reason":              "gift_card_pin_locked",
		"locked_until":        until.UTC().Format(time.RFC3339),
		"retry_after_seconds": retry,
	})
}

func (s *DefaultService) auditPIN(ctx context.Context, action, cardID string, st types.PinState) {
	userID := tenant.FromContext(ctx).UserID
	attrs := []slog.Attr{
		slog.String("gift_card_id", cardID),
		slog.String("user_id", userID),
		slog.Int("failed_attempts", st.FailedAttempts),
	}
	payload := map[string]any{"user_id": userID, "failed_attempts": st.FailedAttempts}
	if st.LockedUntil != nil {
		attrs = append(attrs, slog.Time("locked_until", *st.LockedUntil))
		payload["locked_until"] = st.LockedUntil.UTC().Format(time.RFC3339)
	}
	logging.DomainEvent(ctx, "giftcards."+strings.TrimPrefix(action, "gift_card_"), attrs...)
	s.WriteAudit(ctx, action, cardID, payload)
}

// ResetPIN gives a card a new PIN. The caller must be a manager, or bring a
// manager's single-use approval token for this card (a cashier at the till).
// The new PIN is stored only as a hash, clears any lockout and is returned once.
func (s *DefaultService) ResetPIN(ctx context.Context, tenantID string, req types.ResetPINRequest) (*types.ResetPINResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ResetPIN")
	defer span.End()
	tenantID, err := resolveGiftCardTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	if companyID == "" {
		return nil, apperr.Forbidden("gift card operations require company scope")
	}
	ref := strings.TrimSpace(req.CardID)
	if ref == "" {
		return nil, apperr.Validation("gift card id is required")
	}
	card, err := s.findCard(ctx, tenantID, companyID, ref)
	if err != nil {
		return nil, err
	}
	details := map[string]any{"approval_action": approval.ActionResetGiftCardPIN, "resource_id": card.ID}
	manager := s.isManager(ctx)
	token := strings.TrimSpace(req.ApprovalToken)
	if !manager && token == "" {
		return nil, apperr.Forbidden("resetting a gift card PIN requires a manager's approval").WithDetails(withReason(details, "approval_required"))
	}
	pin, err := generatePIN()
	if err != nil {
		return nil, fmt.Errorf("generate gift card pin: %w", err)
	}
	pinHash, err := hashPIN(pin)
	if err != nil {
		return nil, fmt.Errorf("hash gift card pin: %w", err)
	}
	userID := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	approvedBy := userID
	err = s.withTx(ctx, func(txCtx context.Context) error {
		if !manager {
			claims, err := approval.Consume(txCtx, token, tenantID, companyID, approval.Binding{
				Action:     approval.ActionResetGiftCardPIN,
				ResourceID: card.ID,
			}, s.now())
			if errors.Is(err, approval.ErrNonceClaim) {
				return err
			}
			if err != nil {
				return apperr.Forbidden(approval.RefusalMessage(err)).WithDetails(withReason(details, "approval_refused"))
			}
			limits, err := plugincaps.RoleLimitsForUser(txCtx, s.authz, plugincaps.AuthorizeRequest{
				UserID: claims.AuthorityUserID(), TenantID: tenantID, CompanyID: companyID,
				Action: plugincaps.ActionEdit, Resource: "giftcard",
			})
			if err != nil || !limits.CanApproveOrders {
				return apperr.Forbidden("the approving user is not a manager").WithDetails(withReason(details, "approval_refused"))
			}
			approvedBy = claims.ApproverUserID
		}
		locked, err := s.repo.LockByID(txCtx, tenantID, card.ID)
		if err != nil {
			return err
		}
		if locked == nil {
			return apperr.NotFound("GiftCard", "")
		}
		if strings.EqualFold(strings.TrimSpace(locked.Status), "CANCELLED") {
			return apperr.Validation("a cancelled gift card's PIN cannot be reset")
		}
		card = locked
		return s.repo.SetPinHash(txCtx, tenantID, card.ID, pinHash)
	})
	if err != nil {
		var appErr *apperr.AppError
		if errors.As(err, &appErr) {
			return nil, err
		}
		return nil, logGiftCardInfraError(ctx, "giftcards.pin_reset_failed", "reset_pin", "store_pin", err,
			slog.String("gift_card_id", card.ID))
	}
	logging.DomainEvent(ctx, "giftcards.pin_reset",
		slog.String("gift_card_id", card.ID),
		slog.String("user_id", userID),
		slog.String("approved_by", approvedBy),
	)
	s.WriteAudit(ctx, "gift_card_pin_reset", card.ID, map[string]any{
		"user_id":     userID,
		"approved_by": approvedBy,
	})
	return &types.ResetPINResult{Card: card, PIN: pin, ApprovedBy: approvedBy}, nil
}

// findCard resolves a card of the company by id, else by card number.
func (s *DefaultService) findCard(ctx context.Context, tenantID, companyID, ref string) (*types.GiftCard, error) {
	card, err := s.repo.GetByID(ctx, tenantID, ref)
	if err != nil {
		return nil, logGiftCardInfraError(ctx, "giftcards.lookup_failed", "find_card", "lookup_id", err)
	}
	if card == nil || card.CompanyID != companyID {
		if card, err = s.repo.GetByCode(ctx, tenantID, companyID, ref); err != nil {
			return nil, logGiftCardInfraError(ctx, "giftcards.lookup_failed", "find_card", "lookup_code", err)
		}
	}
	if card == nil {
		return nil, apperr.NotFound("GiftCard", "")
	}
	return card, nil
}

func withReason(details map[string]any, reason string) map[string]any {
	out := make(map[string]any, len(details)+1)
	for k, v := range details {
		out[k] = v
	}
	out["reason"] = reason
	return out
}
