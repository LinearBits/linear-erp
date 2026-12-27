package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RefundExchangeCreditRequest pays out the exchange credit a return still
// holds. An exchange books the return first and the replacement sale second;
// when that sale never goes through (it was refused, the till reloaded, the
// customer changed their mind) the return keeps the value of the goods as
// exchange credit nobody spent, and this gives it back.
type RefundExchangeCreditRequest struct {
	ReturnID string `json:"return_id"`
	// RefundMethod: cash or store_credit.
	RefundMethod string `json:"refund_method"`
	// RegisterID/SessionID are the register session paying a cash refund out.
	RegisterID string `json:"register_id"`
	SessionID  string `json:"session_id"`
	// ApprovalToken (action process_return, resource the return's sale, amount
	// the credit) lets a caller without refund authority pay it out.
	ApprovalToken string `json:"approval_token"`
	// CashRefundApprovalToken (action cash_refund, resource the sale, amount
	// the non-cash part) lets it be paid in cash when the sale was not.
	CashRefundApprovalToken string `json:"cash_refund_approval_token"`
}

// RefundExchangeCreditResponse is what was paid out.
type RefundExchangeCreditResponse struct {
	Success       bool                  `json:"success"`
	ReturnID      string                `json:"return_id"`
	ReturnNumber  string                `json:"return_number"`
	NetRefund     float64               `json:"net_refund"`
	Refunds       []ProcessReturnRefund `json:"refunds"`
	JournalStatus string                `json:"journal_status,omitempty"`
}

// returnExchangeCreditLeft is the exchange credit of a return no exchange
// sale has claimed, from its stored refunds and claims.
func returnExchangeCreditLeft(raw map[string]any, decimals int) float64 {
	var held float64
	for _, t := range returnRefundTendersOf(raw) {
		if t.Method == exchangeCreditTender {
			held += t.Amount
		}
	}
	return money.Round(held-exchangeClaimsTotal(exchangeClaims(raw), decimals), decimals)
}

// RefundExchangeCredit pays the unspent exchange credit of a completed return
// back in cash (from the caller's open register session) or as store credit,
// in one transaction: it locks the return (an exchange sale claiming the same
// credit waits on that lock), checks the refund authority like the return
// itself, pays the money, moves the amount from the return's exchange-credit
// refund to the tender it was paid through, and posts the ledger entry that
// clears it. A return with no credit left is refused (409, reason
// no_exchange_credit), which also makes a repeated request harmless.
func (s *DefaultService) RefundExchangeCredit(ctx context.Context, req RefundExchangeCreditRequest) (*RefundExchangeCreditResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.RefundExchangeCredit")
	defer span.End()
	ctx = logging.WithOperation(ctx, "sales", "RefundExchangeCredit")
	returnID := strings.TrimSpace(req.ReturnID)
	if returnID == "" {
		return nil, apperr.Validation("return_id is required")
	}
	method := strings.ToLower(strings.TrimSpace(req.RefundMethod))
	switch tender.Classify(method) {
	case tender.Cash, tender.StoreCredit:
	default:
		return nil, apperr.Validation("exchange credit is refunded in cash or as store credit")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	tenantID, companyID := resolved.TenantID, resolved.CompanyID
	if strings.TrimSpace(companyID) == "" {
		return nil, apperr.Forbidden("returns require company scope")
	}
	registerID, sessionID := strings.TrimSpace(req.RegisterID), strings.TrimSpace(req.SessionID)

	repo := s.Repo()
	var out *RefundExchangeCreditResponse
	txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		// The sale is locked before the return, as ProcessReturn locks it: a
		// return of the same sale running now has refunds this payout's
		// cash check must count.
		saleRow, err := s.lockExchangeRefundSale(txCtx, repo, tenantID, companyID, returnID)
		if err != nil {
			return err
		}
		saleID := strings.TrimSpace(crud.Stringify(saleRow["id"]))
		rows, _, err := repo.ListForUpdate(txCtx, "Return", map[string]any{
			"id": returnID, "tenant_id": tenantID, "company_id": companyID,
		}, 1, 0)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return apperr.NotFound("Return", returnID)
		}
		ret := rows[0]
		if !strings.EqualFold(strings.TrimSpace(crud.Stringify(ret["status"])), plugincaps.ReturnStatusCompleted) ||
			ret["voided_at"] != nil || conv.ToBool(ret["voided"]) {
			return apperr.Conflict("this return is not completed; it holds no exchange credit")
		}
		d := saleRowDecimals(saleRow)
		raw := map[string]any{}
		for k, v := range asObject(ret["raw_payload"]) {
			raw[k] = v
		}
		left := returnExchangeCreditLeft(raw, d)
		if money.ToMinor(left, d) <= 0 {
			return apperr.Conflict("this return has no exchange credit left to refund").WithDetails(map[string]any{
				"reason": "no_exchange_credit",
			})
		}
		number := crud.Stringify(ret["return_number"])

		// Paying the credit out is a refund of that amount: the caller's own
		// refund authority, or a supervisor's approval of it on this sale.
		limits, limErr := s.auth.CheckPermissionWithLimits(txCtx, "return", plugincaps.ActionCreate)
		if limErr != nil && !apperr.IsForbidden(limErr) {
			return limErr
		}
		authority := ProcessReturnRequest{
			SaleID: saleID, ApprovalToken: req.ApprovalToken,
			CashRefundApprovalToken: req.CashRefundApprovalToken,
			RegisterID:              registerID, SessionID: sessionID,
		}
		approvedBy, err := s.checkReturnRefundAuthority(txCtx, authority, tenantID, companyID, d, left, 0, limErr == nil && limits.CanRefund, limits)
		if err != nil {
			return err
		}

		// The paying session is the caller's own open one, on its register.
		if sessionID != "" {
			session, err := s.posLookup.AuthorizeSaleSession(txCtx, sessionID, nil)
			if err != nil {
				return err
			}
			if session.RegisterID != "" {
				if registerID != "" && registerID != session.RegisterID {
					return apperr.Validation("the cashier session belongs to another register")
				}
				registerID = session.RegisterID
			}
		}
		// Exchange credit is money: the points share of the return went
		// back as points when it was taken, so none is paid out here.
		if err := checkRefundMethod(method, strings.TrimSpace(crud.Stringify(saleRow["customer_id"])) != ""); err != nil {
			return err
		}
		history, err := s.loadSaleRefundHistory(txCtx, repo, tenantID, companyID, saleRow)
		if err != nil {
			return err
		}
		tenders, err := allocateRefundTenders(saleRow, history.remaining, method, left)
		if err != nil {
			return err
		}
		for _, t := range tenders {
			if tender.Classify(t.Method) == tender.Cash && (registerID == "" || sessionID == "") {
				return apperr.Validation("a cash refund needs the open register session paying it out (register_id and session_id)")
			}
		}
		if err := s.checkCashRefundOfNonCash(txCtx, history, authority, tenantID, companyID, saleRow, tenders); err != nil {
			return err
		}

		// One payout per refund of this return's credit: a credit that an
		// exchange sale's void released can be refunded again later.
		earlier := len(conv.ExtractItems(raw["exchange_refunds"]))
		now := time.Now().UTC()
		refunds, err := s.payReturnRefund(txCtx, repo, returnPayout{
			history:  history,
			tenantID: tenantID, companyID: companyID, returnID: returnID, returnNumber: number,
			sale: saleRow, registerID: registerID, sessionID: sessionID, now: now,
			payoutKey: fmt.Sprintf("%s:exchange-refund:%d", returnID, earlier),
		}, tenders)
		if err != nil {
			return err
		}
		if err := s.shrinkExchangeCreditPayment(txCtx, repo, tenantID, companyID, saleID, returnID, left, d, now); err != nil {
			return err
		}

		// The return now reads what really happened to its money.
		raw["refunds"] = moveExchangeCreditRefund(returnRefundTendersOf(raw), tenders, left, d)
		raw["exchange_refunds"] = append(conv.ExtractItems(raw["exchange_refunds"]), map[string]any{
			"amount": left, "refunds": tenders, "at": now, "by": tenant.FromContext(txCtx).UserID, "approved_by": approvedBy,
			// The session and register that paid it, which need not be the return's own.
			"session_id": sessionID, "register_id": registerID,
		})
		update := map[string]any{"raw_payload": raw, "updated_at": now}
		if labelled := returnRefundTendersOf(raw); len(labelled) > 0 {
			update["payment_method_refunded"] = returnRefundMethodLabel(crud.Stringify(raw["refund_method"]), labelled)
		}
		if _, err := updateRecord(txCtx, repo, "Return", ret, update); err != nil {
			return err
		}

		journalStatus, err := s.postExchangeRefundJournal(txCtx, companyID, returnID, number, registerID, d, earlier, left, tenders)
		if err != nil {
			return err
		}
		s.WriteAudit(txCtx, "return_exchange_credit_refund", saleID, map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "return_id": returnID,
			"total": left, "approved_by": approvedBy, "at": now,
		})
		out = &RefundExchangeCreditResponse{
			Success: true, ReturnID: returnID, ReturnNumber: number,
			NetRefund: left, Refunds: refunds, JournalStatus: journalStatus,
		}
		return nil
	})
	if txErr != nil {
		if apperr.IsClientStatus(txErr) {
			return nil, txErr
		}
		logging.InfraEvent(ctx, slog.LevelError, "sales.return.exchange_refund_failed", logging.ErrorAttr(txErr), slog.String("return_id", returnID))
		return nil, apperr.Wrap("refund exchange credit", txErr)
	}
	return out, nil
}

// returnRefundTendersOf reads a return's stored refunds (the tenders it paid
// back through), as rows read from the database or as just written.
func returnRefundTendersOf(raw map[string]any) []returnRefundTender {
	if typed, ok := raw["refunds"].([]returnRefundTender); ok {
		return append([]returnRefundTender(nil), typed...)
	}
	var out []returnRefundTender
	for _, r := range conv.ExtractItems(raw["refunds"]) {
		if m, ok := r.(map[string]any); ok {
			out = append(out, returnRefundTender{Method: crud.Stringify(m["method"]), Amount: conv.ToFloat64(m["amount"])})
		}
	}
	return out
}

// moveExchangeCreditRefund takes amount off the return's exchange-credit
// refund and adds it to the tenders it was paid through instead.
func moveExchangeCreditRefund(stored, paid []returnRefundTender, amount float64, decimals int) []returnRefundTender {
	out := make([]returnRefundTender, 0, len(stored)+len(paid))
	add := func(t returnRefundTender) {
		for i := range out {
			if out[i].Method == t.Method {
				out[i].Amount = money.Round(out[i].Amount+t.Amount, decimals)
				return
			}
		}
		out = append(out, t)
	}
	remaining := amount
	for _, t := range stored {
		if t.Method != exchangeCreditTender || money.ToMinor(remaining, decimals) <= 0 {
			add(t)
			continue
		}
		take := min(t.Amount, remaining)
		remaining = money.Round(remaining-take, decimals)
		if kept := money.Round(t.Amount-take, decimals); money.ToMinor(kept, decimals) > 0 {
			add(returnRefundTender{Method: exchangeCreditTender, Amount: kept})
		}
	}
	for _, t := range paid {
		add(t)
	}
	return out
}

// shrinkExchangeCreditPayment takes the refunded amount off the return's
// exchange-credit refund payment (the row that said "credit applied to the
// exchange sale"), so the return's refund payments still add up to what it
// refunded; a payment left with nothing is cancelled.
func (s *DefaultService) shrinkExchangeCreditPayment(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, saleID, returnID string,
	amount float64,
	decimals int,
	now time.Time,
) error {
	rows, err := listAllRows(ctx, repo, "Payment", map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "reference_type": "sale", "reference_id": saleID,
		"payment_type": paymentTypeReturnRefund, "payment_method": exchangeCreditTender, "__skip_total": true,
		// A Payment list leaves raw_payload (which names the return) out unless asked.
		"__fields": []string{"id", "status", "amount", "raw_payload", "void_reason"},
	})
	if err != nil {
		return err
	}
	remaining := amount
	for _, row := range rows {
		if money.ToMinor(remaining, decimals) <= 0 {
			break
		}
		if crud.Stringify(asObject(row["raw_payload"])["return_id"]) != returnID {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(crud.Stringify(row["status"]))) {
		case "cancelled", "failed":
			continue
		}
		held := conv.ToFloat64(row["amount"])
		take := min(held, remaining)
		remaining = money.Round(remaining-take, decimals)
		update := map[string]any{"updated_at": now}
		if kept := money.Round(held-take, decimals); money.ToMinor(kept, decimals) > 0 {
			update["amount"] = kept
		} else {
			update["status"] = "cancelled"
			update["void_reason"] = crud.Stringify(row["void_reason"]) + " (not exchanged: refunded instead)"
		}
		if _, err := updateRecord(rulehooks.Settled(ctx), repo, "Payment", row, update); err != nil {
			return err
		}
	}
	return nil
}

// postExchangeRefundJournal clears the refunded exchange credit in the ledger:
// the return credited it to the account an exchange sale would have debited
// (undeposited funds), so the payout debits that account and credits the
// tender paid through (cash drawer, customer credit). Posted or queued like
// the return's own journal.
func (s *DefaultService) postExchangeRefundJournal(
	ctx context.Context,
	companyID, returnID, number, registerID string,
	decimals, sequence int,
	amount float64,
	tenders []returnRefundTender,
) (string, error) {
	desc := "Exchange credit of return " + number + " refunded"
	lines := []plugincaps.JournalLine{{AccountID: saleTenderAccount(exchangeCreditTender), Debit: money.Round(amount, decimals), Description: desc}}
	for _, t := range tenders {
		if paid := money.Round(t.Amount, decimals); paid > 0 {
			lines = append(lines, plugincaps.JournalLine{AccountID: saleTenderAccount(t.Method), Credit: paid, Description: desc})
		}
	}
	sourceID := fmt.Sprintf("%s:exchange-refund:%d", returnID, sequence)
	req := plugincaps.JournalEntryRequest{
		CompanyID:       companyID,
		Date:            companyFiscalDate(ctx, s.deps.CRUD, companyID),
		Description:     desc,
		Lines:           lines,
		DedupeKey:       "return-exchange-refund:" + sourceID,
		ReferenceType:   "return",
		ReferenceID:     returnID,
		ReferenceNumber: number,
		JournalType:     "return",
		CostSource:      plugincaps.CostSource{RegisterID: registerID},
	}
	out, err := s.submitJournal(ctx, types.JournalSourceReturn, sourceID, number, req, false)
	if err != nil {
		return "", err
	}
	if !out.Posted {
		return "queued", nil
	}
	return "posted", nil
}

// SaleExchangeCreditRequest names the sale whose returns are checked.
type SaleExchangeCreditRequest struct {
	SaleID string `json:"sale_id"`
}

// SaleExchangeCredit is one return of the sale still holding exchange credit.
type SaleExchangeCredit struct {
	ReturnID     string  `json:"return_id"`
	ReturnNumber string  `json:"return_number"`
	Amount       float64 `json:"amount"`
}

// SaleExchangeCreditResponse lists the exchange credit the sale's returns
// still hold: value a customer gave goods back for and received nothing.
type SaleExchangeCreditResponse struct {
	Credits []SaleExchangeCredit `json:"credits"`
	Total   float64              `json:"total"`
	// HasCustomer: the credit can also be given as store credit.
	HasCustomer bool `json:"has_customer"`
}

// GetSaleExchangeCredit reports the unspent exchange credit of a sale's
// completed returns, so the till can offer to refund it (RefundExchangeCredit)
// after an exchange whose replacement sale never went through.
func (s *DefaultService) GetSaleExchangeCredit(ctx context.Context, req SaleExchangeCreditRequest) (*SaleExchangeCreditResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetSaleExchangeCredit")
	defer span.End()
	repo := s.Repo()
	saleRow, err := s.receiptSale(ctx, repo, req.SaleID)
	if err != nil {
		return nil, err
	}
	d := saleRowDecimals(saleRow)
	rows, err := listAllRows(ctx, repo, "Return", map[string]any{
		"sale_id": saleRow["id"], "tenant_id": saleRow["tenant_id"], "company_id": saleRow["company_id"],
		"__full_row": true, "__skip_total": true,
	})
	if err != nil {
		return nil, err
	}
	out := &SaleExchangeCreditResponse{
		Credits:     []SaleExchangeCredit{},
		HasCustomer: strings.TrimSpace(crud.Stringify(saleRow["customer_id"])) != "",
	}
	for _, ret := range rows {
		if !strings.EqualFold(strings.TrimSpace(crud.Stringify(ret["status"])), plugincaps.ReturnStatusCompleted) ||
			ret["voided_at"] != nil || conv.ToBool(ret["voided"]) {
			continue
		}
		left := returnExchangeCreditLeft(asObject(ret["raw_payload"]), d)
		if money.ToMinor(left, d) <= 0 {
			continue
		}
		out.Credits = append(out.Credits, SaleExchangeCredit{
			ReturnID: crud.Stringify(ret["id"]), ReturnNumber: crud.Stringify(ret["return_number"]), Amount: left,
		})
		out.Total = money.Round(out.Total+left, d)
	}
	return out, nil
}
