package service

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const returnNumberSeries = "return"

// ProcessReturn records a POS return and all of its effects in one
// transaction: it locks the sale, validates the lines against what is still
// returnable (sold minus earlier returns, under the sale lock), the return
// window and the refund authority, creates the completed Return, restocks
// resellable lines at their sale cost, pays the refund back through the
// original tenders (or the chosen one), updates the sale's return
// bookkeeping, posts the ledger reversal and enqueues return.completed (which
// reverses loyalty points and commissions). Replays of the same
// idempotency_key return the first result.
func (s *DefaultService) ProcessReturn(ctx context.Context, req ProcessReturnRequest) (*ProcessReturnResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ProcessReturn")
	defer span.End()
	ctx = logging.WithOperation(ctx, "sales", "ProcessReturn")
	req.normalize()
	if req.SaleID == "" {
		return nil, apperr.Validation("sale_id is required")
	}
	if req.IdempotencyKey == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	if len(req.Items) == 0 {
		return nil, apperr.Validation("at least one item is required")
	}
	// Settings → POS "Returns": the till hides returns when it is off, and a
	// crafted request is refused the same way.
	if !features.CompanyFlagEnabled(ctx, returnsFeatureFlag) {
		return nil, apperr.Validation("This shop does not take returns at the till.").
			WithDetails(map[string]any{"reason": "returns_off"})
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	tenantID, companyID := resolved.TenantID, resolved.CompanyID
	if strings.TrimSpace(companyID) == "" {
		return nil, apperr.Forbidden("returns require company scope")
	}
	returnsPort, err := pluginkit.ResolveCapability(ctx, s.deps.Registry, pluginkit.ReturnsProcessCapability)
	if err != nil {
		return nil, err
	}

	repo := s.Repo()
	idemKey := "process-return:" + req.IdempotencyKey
	requestHash, err := processReturnRequestHash(req)
	if err != nil {
		return nil, apperr.Validation("return request contains invalid numeric values")
	}
	var out *ProcessReturnResponse
	txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		// The return policy (and any other published rule the return
		// evaluates) is stored on the return it decided, like a sale's.
		txCtx, decisions := logicinvoke.WithDecisions(txCtx)
		if replay, err := s.replayProcessedReturn(txCtx, repo, tenantID, companyID, idemKey, req.SaleID, requestHash); err != nil || replay != nil {
			out = replay
			return err
		}

		locked, _, err := repo.ListForUpdate(txCtx, "Sale", map[string]any{
			"id": req.SaleID, "tenant_id": tenantID, "company_id": companyID,
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return apperr.NotFound("Sale", req.SaleID)
		}
		// A concurrent request with the same key held the sale lock and may
		// have committed while this one waited: replay it rather than validate
		// against the stock it already returned.
		if replay, err := s.replayProcessedReturn(txCtx, repo, tenantID, companyID, idemKey, req.SaleID, requestHash); err != nil || replay != nil {
			out = replay
			return err
		}
		saleRow := locked[0]
		if err := refuseCreditedSaleReturn(txCtx, repo, tenantID, companyID, req.SaleID); err != nil {
			return err
		}

		// The paying session is the caller's own open session (or any open
		// one for a POS admin), on its own register: a client-sent id must
		// not put the refund on another till's drawer or totals. An offline
		// return its terminal queued while the session was open still books
		// on it after a manager force-closed the session: a late return.
		var session plugincaps.SaleSession
		if req.SessionID != "" {
			session, err = s.posLookup.AuthorizeSaleSession(txCtx, req.SessionID, req.QueuedAt)
			if err != nil {
				return err
			}
			if session.RegisterID != "" {
				if req.RegisterID != "" && req.RegisterID != session.RegisterID {
					return apperr.Validation("the cashier session belongs to another register")
				}
				req.RegisterID = session.RegisterID
			}
		} else {
			// A register is named through its open session. Without one the
			// return is a back-office return on no till: a register the
			// client sends is not recorded on it.
			req.RegisterID = ""
		}
		windowAsOf := returnWindowAsOf(session, time.Now().UTC())
		madeAt := conv.ToTime(windowAsOf)
		if req.AskedAt != nil && !req.AskedAt.After(time.Now()) {
			windowAsOf = req.AskedAt
		}

		validation, err := returnsPort.ValidateReturn(txCtx, plugincaps.ValidateReturnRequest{
			TenantID:             tenantID,
			CompanyID:            companyID,
			SaleID:               req.SaleID,
			Reason:               req.Reason,
			ReturnWindowDays:     req.ReturnWindowDays,
			ApprovalToken:        req.WindowOverrideToken,
			RestockingFeePercent: req.RestockingFeePercent,
			RestockingFeeGiven:   req.RestockingFeeGiven,
			Items:                processReturnValidationItems(req.Items),
			SkipRefundAuthority:  true,
			AsOf:                 windowAsOf,
		})
		if err != nil {
			return err
		}
		if !validation.Valid {
			refusal := returnRefusalError(validation)
			switch validation.ReasonCode {
			case plugincaps.ReturnRefusalPolicy, plugincaps.ReturnRefusalWindowExpired:
				return logicinvoke.Refused(txCtx, posReturnPolicyLogicKey, refusal)
			}
			return refusal
		}
		refund, valid := conv.AsFloat64(validation.NetRefund)
		if !valid || refund < 0 {
			return apperr.Validation("return has an invalid refund total")
		}
		saleTotal, valid := conv.AsFloat64(saleRow["total"])
		if !valid || saleTotal < 0 {
			return apperr.Validation("sale has an invalid total")
		}

		// A Return list leaves items out unless asked: the bookkeeping and the
		// batch check below read each prior return's lines.
		priorReturns, err := listAllRows(txCtx, repo, "Return", map[string]any{
			"sale_id": req.SaleID, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
			"__fields": []string{"id", "status", "total", "items", "voided_at", "voided", "approved_by"},
		})
		if err != nil {
			return err
		}
		completedReturns := priorReturns[:0]
		for _, ret := range priorReturns {
			if strings.EqualFold(strings.TrimSpace(crud.Stringify(ret["status"])), plugincaps.ReturnStatusCompleted) && ret["voided_at"] == nil && !conv.ToBool(ret["voided"]) {
				completedReturns = append(completedReturns, ret)
			}
		}
		priorReturns = completedReturns
		refundedBefore, unapprovedBefore := 0.0, 0.0
		for _, ret := range priorReturns {
			amount, valid := conv.AsFloat64(ret["total"])
			if !valid || amount < 0 {
				return apperr.Validation("a prior return has an invalid refund total")
			}
			refundedBefore += amount
			if strings.TrimSpace(crud.Stringify(ret["approved_by"])) == "" {
				unapprovedBefore += amount
			}
		}
		combined := refundedBefore + refund
		d := saleRowDecimals(saleRow)
		comparison, valid := money.CompareRounded(combined, saleTotal, d)
		if !valid {
			return apperr.Validation("returns on this sale exceed the supported range")
		}
		if comparison > 0 {
			return apperr.Validation(fmt.Sprintf(
				"returns on this sale would refund %.*f, more than the sale total %.*f",
				d, combined, d, saleTotal,
			))
		}
		limits, limErr := s.auth.CheckPermissionWithLimits(txCtx, "return", plugincaps.ActionCreate)
		if limErr != nil && !apperr.IsForbidden(limErr) {
			// Not "may not refund": the authorization check itself failed.
			return limErr
		}
		callerMayRefund := limErr == nil && limits.CanRefund
		approvedBy, err := s.checkReturnRefundAuthority(txCtx, req, tenantID, companyID, d, refund, unapprovedBefore, callerMayRefund, limits)
		if err != nil {
			return err
		}

		history, tenders, err := s.allocateReturnRefund(txCtx, repo, tenantID, companyID, saleRow, req, validation.NetRefund)
		if err != nil {
			return err
		}
		for _, t := range tenders {
			if tender.Classify(t.Method) == tender.Cash && (req.RegisterID == "" || req.SessionID == "") {
				return apperr.Validation("a cash refund needs the open register session paying it out (register_id and session_id)")
			}
		}
		if err := s.checkCashRefundOfNonCash(txCtx, history, req, tenantID, companyID, saleRow, tenders); err != nil {
			return err
		}

		returnID := uuid.New().String()
		number, err := s.allocateReturnNumber(txCtx, tenantID, companyID)
		if err != nil {
			return err
		}
		warehouseID, err := s.returnWarehouse(txCtx, saleRow, req.RegisterID)
		if err != nil {
			return err
		}
		saleMovements, err := listSaleStockMovements(txCtx, repo, tenantID, companyID, req.SaleID)
		if err != nil {
			return err
		}
		lineWarehouses := saleLineWarehouses(saleRow, saleMovements)
		now := time.Now().UTC()
		if err := s.refuseGiftCardReturnLines(txCtx, validation.Items); err != nil {
			return err
		}
		items, restock := buildReturnLines(req.Items, validation.Items, saleRow, priorReturns, lineWarehouses, warehouseID)
		restock, err = s.trackedReturnLines(txCtx, restock)
		if err != nil {
			return err
		}
		restock, err = s.returnRestockCosts(txCtx, repo, tenantID, companyID, req.SaleID, restock)
		if err != nil {
			return err
		}
		// What the goods and the money do follows from the return, which the
		// company's rules judge.
		txCtx = audit.OnlyCommitted(txCtx)
		settled := rulehooks.Settled(txCtx)
		if err := s.returnSerialsAndBatches(settled, repo, tenantID, companyID, saleRow, priorReturns, req.Items, validation.Items, lineWarehouses, warehouseID, now); err != nil {
			return err
		}

		cashierID, cashierName := returnCashier(txCtx, repo, companyID, req.SessionID)
		returnRow := map[string]any{
			"id":             returnID,
			"tenant_id":      tenantID,
			"company_id":     companyID,
			"sale_id":        req.SaleID,
			"customer_id":    nilIfEmpty(crud.Stringify(saleRow["customer_id"])),
			"customer_name":  nilIfEmpty(crud.Stringify(saleRow["customer_name"])),
			"invoice_number": nilIfEmpty(crud.Stringify(saleRow["invoice_number"])),
			"return_number":  number,
			"status":         plugincaps.ReturnStatusCompleted,
			// The return's subtotal is the goods' value before the restocking
			// fee: total = subtotal + tax - restocking_fee (returns_refund_contract_chk).
			"subtotal":                validation.TotalRefund,
			"tax":                     validation.TaxRefund,
			"restocking_fee":          validation.TotalRestockingFee,
			"total":                   validation.NetRefund,
			"payment_method_refunded": returnRefundMethodLabel(req.RefundMethod, tenders),
			"items":                   items,
			"cashier_id":              nilIfEmpty(cashierID),
			"cashier_name":            nilIfEmpty(cashierName),
			"register_id":             nilIfEmpty(req.RegisterID),
			"session_id":              nilIfEmpty(req.SessionID),
			"approved_by":             nilIfEmpty(approvedBy),
			"notes":                   nilIfEmpty(strings.TrimSpace(req.Notes)),
			"returned_at":             now,
			// The instant, like the sale's sale_date: readers take the
			// company's day from it, and the database refuses a return dated
			// before its sale (a day stamp at UTC midnight is before any
			// sale of that day).
			"return_date": now,
			"created_at":  now,
			"updated_at":  now,
			"raw_payload": map[string]any{
				"idempotency_key":        req.IdempotencyKey,
				"correlation_id":         req.CorrelationID,
				"reason":                 req.Reason,
				"refund_method":          req.RefundMethod,
				"refunds":                tenders,
				"currency":               saleCurrency(saleRow),
				"warehouse_id":           warehouseID,
				"restocking_fee_percent": validation.RestockingFeePercent,
				"window_overridden_by":   validation.WindowOverriddenBy,
				"return_window_days":     validation.ReturnWindowDays,
			},
		}
		if decided := decisions.List(); len(decided) > 0 {
			returnRow["raw_payload"].(map[string]any)[logicinvoke.DecisionsField] = decided
		}
		if windowAsOf != nil && req.AskedAt == nil {
			returnRow["raw_payload"].(map[string]any)["queued_at"] = *windowAsOf
		}
		if session.Late {
			returnRow["raw_payload"].(map[string]any)["late_return"] = true
		}
		saleUpdate, err := saleReturnBookkeeping(saleRow, append(priorReturns, returnRow))
		if err != nil {
			return err
		}
		created, err := repo.Create(txCtx, "Return", returnRow)
		if err != nil {
			return err
		}
		if created == nil {
			created = returnRow
		}
		if err := s.announceReturn(txCtx, repo, created, session.QueuedAt != nil || refundedOutside(req.CardRefundConfirmed, tenders)); err != nil {
			return err
		}

		if err := s.unbillReturnedItems(settled, saleRow, req.SaleID, returnID, req.Items); err != nil {
			return err
		}
		if err := s.restockReturnLines(settled, tenantID, companyID, returnID, number, warehouseID, restock, madeAt); err != nil {
			return err
		}
		refunds, err := s.payReturnRefund(settled, repo, returnPayout{
			history:  history,
			tenantID: tenantID, companyID: companyID, returnID: returnID, returnNumber: number,
			sale: saleRow, registerID: req.RegisterID, sessionID: req.SessionID, now: now,
			cardRefunded: req.CardRefundConfirmed, cardRefundRef: req.CardRefundReference,
			lateQueuedAt: lateQueuedAt(session, req.QueuedAt),
		}, tenders)
		if err != nil {
			return err
		}
		// The paying session reports the return on its X/Z report. A late
		// return leaves the closed session's counted totals alone and shows
		// in its late-returns report.
		if session.Late {
			logging.DomainEvent(txCtx, "sales.session.late_return",
				slog.String("return_id", returnID),
				slog.String("session_id", req.SessionID),
				slog.Float64("total", validation.NetRefund),
			)
		} else if req.SessionID != "" {
			if err := s.posLookup.AddSessionRefund(settled, tenantID, companyID, req.SessionID, validation.NetRefund); err != nil {
				return err
			}
		}

		saleUpdate["updated_at"] = now
		if _, err := updateRecord(settled, repo, "Sale", saleRow, saleUpdate); err != nil {
			return err
		}
		if err := s.persistReturnTaxEntries(settled, repo, tenantID, companyID, created, priorReturns, validation.TaxRefund); err != nil {
			return err
		}
		journalStatus, err := s.postReturnJournal(settled, companyID, returnID, number, req.SaleID, cmp.Or(crud.Stringify(saleRow["register_id"]), req.RegisterID), saleRowDecimals(saleRow), validation.TaxRefund, returnedServiceCharge(saleRow, validation.Items), tenders, restock, req.QueuedAt == nil)
		if err != nil {
			return err
		}

		out = &ProcessReturnResponse{
			Success:              true,
			ReturnID:             returnID,
			ReturnNumber:         number,
			Return:               created,
			NetRefund:            validation.NetRefund,
			TaxRefund:            validation.TaxRefund,
			RestockingFee:        validation.TotalRestockingFee,
			RestockingFeePercent: validation.RestockingFeePercent,
			Refunds:              refunds,
			Sale: map[string]any{
				"id":            req.SaleID,
				"status":        saleUpdate["status"],
				"return_status": saleUpdate["return_status"],
				"refund_amount": bookkeepingRefund(saleUpdate),
			},
			JournalStatus: journalStatus,
			LateReturn:    session.Late,
		}
		if _, err := repo.Create(txCtx, "IdempotencyRecord", map[string]any{
			"id":               uuid.New().String(),
			"tenant_id":        tenantID,
			"company_id":       companyID,
			"key":              idemKey,
			"sale_id":          req.SaleID,
			"response_payload": map[string]any{"return_id": returnID, "refunds": refunds, "journal_status": journalStatus, "request_hash": requestHash},
		}); err != nil {
			return err
		}

		s.WriteAudit(txCtx, "return", req.SaleID, map[string]any{
			"tenant_id":   tenantID,
			"company_id":  companyID,
			"return_id":   returnID,
			"total":       validation.NetRefund,
			"approved_by": approvedBy,
			"at":          now,
		})
		return nil
	})
	if txErr != nil {
		if pgerr.IsUniqueConflict(txErr) {
			// A concurrent replay of the same key committed first.
			if replay, replayErr := s.replayProcessedReturn(ctx, repo, tenantID, companyID, idemKey, req.SaleID, requestHash); replayErr != nil {
				txErr = replayErr
			} else if replay != nil {
				return replay, nil
			}
		}
		if apperr.IsClientStatus(txErr) {
			return nil, txErr
		}
		logging.InfraEvent(ctx, slog.LevelError, "sales.return.failed", logging.ErrorAttr(txErr), slog.String("sale_id", req.SaleID))
		return nil, apperr.Wrap("process return", txErr)
	}
	return out, nil
}

// The furthest an offline return's queued time moves its return window back;
// a queued time older than this counts as this long ago. A terminal syncs its
// queue on an open session within hours of coming back online
// (maxQueuedReturnAge). A force-closed session's terminal may come back much
// later, but its queue was rung before the close
// (maxLateQueuedReturnAge).
const (
	maxQueuedReturnAge     = 72 * time.Hour
	maxLateQueuedReturnAge = 30 * 24 * time.Hour
)

// returnWindowAsOf is when an offline return was made, for its return window:
// the queued time the session it was rung on accepted (POS
// AuthorizeSaleSession: within the session's open hours, or before a
// force-closed session's close, and not after the request arrived), and never
// further back than maxQueuedReturnAge (maxLateQueuedReturnAge for a late
// return). Without a session, one whose opening time is unknown, or a queued
// time the session did not accept, the window runs to now: a client's
// queued_at never reaches back before the session opened.
func returnWindowAsOf(session plugincaps.SaleSession, now time.Time) *time.Time {
	queuedAt := session.QueuedAt
	if queuedAt == nil || session.ID == "" || queuedAt.After(now) {
		return nil
	}
	if session.OpenedAt.IsZero() || queuedAt.Before(session.OpenedAt) {
		return nil
	}
	maxAge := maxQueuedReturnAge
	if session.Late {
		maxAge = maxLateQueuedReturnAge
	}
	at := queuedAt.UTC()
	if floor := now.Add(-maxAge).UTC(); at.Before(floor) {
		at = floor
	}
	return &at
}

// lateQueuedAt is the queued time a late return's drawer refund carries, so
// the force-closed session takes it.
func lateQueuedAt(session plugincaps.SaleSession, queuedAt *time.Time) *time.Time {
	if !session.Late {
		return nil
	}
	return queuedAt
}
