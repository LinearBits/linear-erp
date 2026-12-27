package service

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/taxreturn"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const taxReportEntity = "TaxReport"

// taxSettlementAccount holds what filed returns owe the tax authority, or are
// owed by it, until it is paid.
const taxSettlementAccount = "tax_settlement"

// SubmitTaxReport files a draft return: its figures are final, and one journal
// moves the tax it declares off the output- and input-tax accounts onto the
// account of tax due (Dr output tax / Cr input tax / the difference to tax
// due), dated the last day of the period, or today when that day is still to
// come or its fiscal period is closed.
func (s *DefaultService) SubmitTaxReport(ctx context.Context, req types.TaxReportRequest) (map[string]any, error) {
	ctx = s.ContextWithOp(ctx, "SubmitTaxReport")
	return s.changeTaxReport(ctx, req.ID, func(txCtx context.Context, resolved tenant.ResolvedScope, report map[string]any) (map[string]any, error) {
		if status := lowerStatus(report["status"]); status != "draft" {
			return nil, apperr.Conflict(fmt.Sprintf("only a draft tax report can become submitted (it is %s)", status))
		}
		id, period := crud.Stringify(report["id"]), taxReportPeriod(report)
		if err := s.refuseFiledOverlap(txCtx, resolved, report, period); err != nil {
			return nil, err
		}
		if err := s.refuseStaleAdjustment(txCtx, resolved, report); err != nil {
			return nil, err
		}
		decimals, err := s.ledgerDecimals(txCtx, resolved.TenantID, resolved.CompanyID)
		if err != nil {
			return nil, err
		}
		output, input := declaredTax(report, decimals)
		filing := conv.ToInt(report["times_filed"]) + 1
		patch := map[string]any{
			"status": "submitted", "submitted_at": time.Now().UTC(), "submitted_by_id": conv.NullIfEmpty(tenant.FromContext(txCtx).UserID),
			"times_filed":    filing,
			"output_tax_due": output, "input_tax_due": input, "amount_due": money.Round(output-input, decimals),
			"amount_paid": 0.0, "paid_at": nil, "reopen_reason": nil,
		}
		settlement, err := s.postTaxSettlement(txCtx, resolved, report, period, filing, output, input)
		if err != nil {
			return nil, err
		}
		for k, v := range settlement {
			patch[k] = v
		}
		if err := s.auditTaxReport(txCtx, resolved, id, "file", patch); err != nil {
			return nil, err
		}
		return patch, nil
	})
}

// ApproveTaxReport records that a filed return was accepted.
func (s *DefaultService) ApproveTaxReport(ctx context.Context, req types.TaxReportRequest) (map[string]any, error) {
	ctx = s.ContextWithOp(ctx, "ApproveTaxReport")
	return s.changeTaxReport(ctx, req.ID, func(txCtx context.Context, resolved tenant.ResolvedScope, report map[string]any) (map[string]any, error) {
		if status := lowerStatus(report["status"]); status != "submitted" {
			return nil, apperr.Conflict(fmt.Sprintf("only a submitted tax report can become approved (it is %s)", status))
		}
		patch := map[string]any{
			"status": "approved", "approved_at": time.Now().UTC(), "approved_by_id": conv.NullIfEmpty(tenant.FromContext(txCtx).UserID),
		}
		return patch, s.auditTaxReport(txCtx, resolved, crud.Stringify(report["id"]), "accept", patch)
	})
}

// ReopenTaxReport takes a filed return back to a draft so it can be generated
// and filed again: its settlement journal is reversed. A return with payments
// on it is refused until they are taken back, and so is one a later filed
// return follows, whose figures count on what this one declared.
func (s *DefaultService) ReopenTaxReport(ctx context.Context, req types.ReopenTaxReportRequest) (map[string]any, error) {
	ctx = s.ContextWithOp(ctx, "ReopenTaxReport")
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, apperr.Validation("Say why the return is reopened.")
	}
	return s.changeTaxReport(ctx, req.ID, func(txCtx context.Context, resolved tenant.ResolvedScope, report map[string]any) (map[string]any, error) {
		status := lowerStatus(report["status"])
		if status != "submitted" && status != "approved" {
			return nil, apperr.Conflict(fmt.Sprintf("only a filed tax report can be reopened (it is %s)", status))
		}
		if conv.ToFloat64(report["amount_paid"]) > 0 {
			return nil, apperr.Conflict("This return has payments on it. Take them back first, then reopen it.")
		}
		id, period := crud.Stringify(report["id"]), taxReportPeriod(report)
		filed, err := s.filedTaxReports(txCtx, resolved, crud.Stringify(report["report_type"]))
		if err != nil {
			return nil, err
		}
		for _, other := range filed {
			if crud.Stringify(other["id"]) != id && taxReportPeriod(other).Start.After(period.End) {
				return nil, apperr.Conflict(fmt.Sprintf("Return %s was filed after this one and counts on its figures. Reopen that one first.", crud.Stringify(other["report_code"])))
			}
		}
		if journalID := crud.Stringify(report["settlement_journal_id"]); journalID != "" {
			if _, err := s.reverseTaxJournal(txCtx, resolved, journalID, taxreturn.SettlementReference, id,
				crud.Stringify(report["report_code"]), taxreturn.Day(conv.ToTime(report["settlement_date"])), reason); err != nil {
				return nil, err
			}
		}
		patch := map[string]any{
			"status": "draft", "submitted_at": nil, "submitted_by_id": nil, "approved_at": nil, "approved_by_id": nil,
			"settlement_journal_id": nil, "settlement_account_id": nil, "settlement_date": nil, "reopen_reason": reason,
		}
		return patch, s.auditTaxReport(txCtx, resolved, id, "reopen", patch)
	})
}

// changeTaxReport applies change to a return of the caller's company, locked,
// in one posting transaction, and answers with the return after it.
func (s *DefaultService) changeTaxReport(
	ctx context.Context, id string,
	change func(ctx context.Context, resolved tenant.ResolvedScope, report map[string]any) (map[string]any, error),
) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out map[string]any
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		report, err := s.lockTaxReport(txCtx, resolved, id)
		if err != nil {
			return err
		}
		patch, err := change(txCtx, resolved, report)
		if err != nil {
			return err
		}
		if out, err = s.Repo().Update(txCtx, taxReportEntity, id, patch); err != nil {
			return err
		}
		return crud.PublishStatusChange(txCtx, taxReportEntity, id, report, out)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *DefaultService) lockTaxReport(ctx context.Context, resolved tenant.ResolvedScope, id string) (map[string]any, error) {
	rows, _, err := s.Repo().ListForUpdate(ctx, taxReportEntity, map[string]any{
		"id": id, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "deleted_at": nil, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock tax report: %w", err)
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound(taxReportEntity, id)
	}
	return rows[0], nil
}

func taxReportPeriod(report map[string]any) taxreturn.Period {
	return taxreturn.Period{
		Start: taxreturn.Day(conv.ToTime(report["period_start"])),
		End:   taxreturn.Day(conv.ToTime(report["period_end"])),
	}
}

// declaredTax is the output and input tax a return declares. A draft
// generated before returns kept them declares its period's own tax.
func declaredTax(report map[string]any, decimals int) (output, input float64) {
	outputField, inputField := "output_tax_due", "input_tax_due"
	if report[outputField] == nil || report[inputField] == nil {
		outputField, inputField = "tax_collected", "tax_paid"
	}
	return money.Round(conv.ToFloat64(report[outputField]), decimals), money.Round(conv.ToFloat64(report[inputField]), decimals)
}

// filedTaxReports lists the company's returns of a tax that were settled.
func (s *DefaultService) filedTaxReports(ctx context.Context, resolved tenant.ResolvedScope, reportType string) ([]map[string]any, error) {
	reports, err := s.taxReports(ctx, resolved)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(reports, func(row map[string]any) bool {
		return conv.ToTime(row["submitted_at"]).IsZero() || !taxreturn.SameTax(crud.Stringify(row["report_type"]), reportType)
	}), nil
}

func (s *DefaultService) taxReports(ctx context.Context, resolved tenant.ResolvedScope) ([]map[string]any, error) {
	var out []map[string]any
	pageSize := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.Repo().List(ctx, taxReportEntity, map[string]any{
			"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "deleted_at": nil, "__skip_total": true,
		}, pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("list tax reports: %w", err)
		}
		out = append(out, rows...)
		if int32(len(rows)) < pageSize {
			return out, nil
		}
	}
}

// refuseFiledOverlap refuses to file a return over days another filed return
// covers: both would declare the same tax and clear it twice. A withholding
// return declares everything held back up to its last day, so none is filed
// for a period before one that already was.
func (s *DefaultService) refuseFiledOverlap(ctx context.Context, resolved tenant.ResolvedScope, report map[string]any, period taxreturn.Period) error {
	id, reportType := crud.Stringify(report["id"]), crud.Stringify(report["report_type"])
	filed, err := s.filedTaxReports(ctx, resolved, reportType)
	if err != nil {
		return err
	}
	for _, other := range filed {
		switch covered := taxReportPeriod(other); {
		case crud.Stringify(other["id"]) == id:
		case covered.Overlaps(period):
			return apperr.Conflict(fmt.Sprintf("Return %s already covers part of this period. Tax can be on one filed return only.", crud.Stringify(other["report_code"])))
		case reportType == taxreturn.Withholding && covered.Start.After(period.End):
			return apperr.Conflict(fmt.Sprintf("Return %s is for a later period and already declares what was deducted before it.", crud.Stringify(other["report_code"])))
		}
	}
	return nil
}

// refuseStaleAdjustment refuses to file a draft that declares tax of an earlier
// period when that period's return was reopened or filed again after the draft
// was worked out, or the return of a later period was filed: that return may
// declare the same tax itself now. A withholding return always counts on what
// the earlier ones declared.
func (s *DefaultService) refuseStaleAdjustment(ctx context.Context, resolved tenant.ResolvedScope, report map[string]any) error {
	reportType := crud.Stringify(report["report_type"])
	if reportType != taxreturn.Withholding &&
		conv.ToFloat64(report["adjustment_output_tax"]) == 0 && conv.ToFloat64(report["adjustment_input_tax"]) == 0 {
		return nil
	}
	reports, err := s.taxReports(ctx, resolved)
	if err != nil {
		return err
	}
	workedOut := conv.ToTime(report["updated_at"])
	for _, other := range reports {
		if crud.Stringify(other["id"]) == crud.Stringify(report["id"]) || conv.ToInt(other["times_filed"]) == 0 ||
			!taxreturn.SameTax(crud.Stringify(other["report_type"]), reportType) {
			continue
		}
		changed := conv.ToTime(other["submitted_at"])
		if changed.IsZero() {
			changed = conv.ToTime(other["updated_at"])
		}
		if changed.After(workedOut) {
			return apperr.Conflict(fmt.Sprintf("Return %s was reopened or filed after this one was generated, and may declare the same late tax. Generate this return again, then file it.", crud.Stringify(other["report_code"])))
		}
	}
	return nil
}

// postTaxSettlement posts the journal of a filed return and answers with the
// settlement fields of the return: none when it declares no tax at all.
func (s *DefaultService) postTaxSettlement(
	ctx context.Context, resolved tenant.ResolvedScope, report map[string]any, period taxreturn.Period, filing int, output, input float64,
) (map[string]any, error) {
	if output == 0 && input == 0 {
		return nil, nil
	}
	settlement, err := s.postingAccount(ctx, resolved.TenantID, resolved.CompanyID, taxSettlementAccount)
	if err != nil {
		return nil, err
	}
	outputSymbol, outputNote := "sales_tax_payable", "Tax collected on return "
	symbols := []string{outputSymbol, "input_tax"}
	if crud.Stringify(report["report_type"]) == taxreturn.Withholding {
		outputSymbol, outputNote = withholdingPayableAccount, "Tax deducted from suppliers on return "
		symbols = []string{outputSymbol}
	}
	taxAccounts, err := s.PostingAccounts(ctx, resolved.TenantID, resolved.CompanyID, symbols)
	if err != nil {
		return nil, err
	}
	for _, account := range taxAccounts {
		if account == settlement {
			return nil, apperr.Validation("Tax due on filed returns needs an account of its own, not one the tax is collected on (Settings, Finance, Default accounts).")
		}
	}
	date, err := s.reversalPostingDate(ctx, resolved.TenantID, resolved.CompanyID, period.End)
	if err != nil {
		return nil, err
	}
	if today := localAccountingDay(time.Now(), s.companyLocation(ctx, resolved.CompanyID)); date.After(today) {
		date = today
	}
	code := crud.Stringify(report["report_code"])
	lines := make([]plugincaps.JournalLine, 0, 3)
	for _, l := range []struct {
		account string
		debit   float64
		note    string
	}{
		{outputSymbol, output, outputNote + code},
		{"input_tax", -input, "Tax paid on return " + code},
		{settlement, input - output, "Tax due on return " + code},
	} {
		switch amount := money.Round(l.debit, money.MaxDecimals); {
		case amount > 0:
			lines = append(lines, plugincaps.JournalLine{AccountID: l.account, Debit: amount, Description: l.note})
		case amount < 0:
			lines = append(lines, plugincaps.JournalLine{AccountID: l.account, Credit: -amount, Description: l.note})
		}
	}
	id := crud.Stringify(report["id"])
	journalID, err := s.postTaxJournal(ctx, plugincaps.JournalEntryRequest{
		CompanyID: resolved.CompanyID, Date: date, Lines: lines,
		Description:   "Tax return " + code + " filed",
		DedupeKey:     fmt.Sprintf("tax-return-settle:%s:%d", id, filing),
		ReferenceType: taxreturn.SettlementReference, ReferenceID: id, ReferenceNumber: code,
		JournalType: taxreturn.SettlementReference,
	})
	if err != nil {
		return nil, err
	}
	payload, _ := conv.JSONObject(report["raw_payload"])
	payload = maps.Clone(payload)
	if payload == nil {
		payload = map[string]any{}
	}
	payload[taxreturn.OutputAccountKey], payload[taxreturn.InputAccountKey] = taxAccounts[outputSymbol], taxAccounts["input_tax"]
	return map[string]any{
		"settlement_journal_id": journalID, "settlement_account_id": settlement, "settlement_date": date.Format(time.DateOnly),
		"raw_payload": payload,
	}, nil
}

func (s *DefaultService) postTaxJournal(ctx context.Context, req plugincaps.JournalEntryRequest) (string, error) {
	poster, err := pluginkit.ResolveCapability(ctx, s.deps.Registry, pluginkit.FinancePostCapability)
	if err != nil {
		return "", apperr.ServiceUnavailable("finance posting is unavailable")
	}
	posted, err := poster.PostJournalEntry(ctx, req)
	if err != nil {
		return "", fmt.Errorf("post tax journal: %w", err)
	}
	if !posted.Posted || posted.EntryID == "" {
		return "", apperr.Validation("the tax journal was not posted: " + strings.Join(posted.ValidationErrors, "; "))
	}
	return posted.EntryID, nil
}

// reverseTaxJournal posts the mirror of a settlement or payment journal, on
// its own day while that day's fiscal period is open, otherwise today.
func (s *DefaultService) reverseTaxJournal(
	ctx context.Context, resolved tenant.ResolvedScope, journalID, referenceType, referenceID, number string, original time.Time, reason string,
) (string, error) {
	lines, err := s.reversalLinesForJournal(ctx, resolved.TenantID, resolved.CompanyID, journalID)
	if err != nil {
		return "", err
	}
	if len(lines) == 0 {
		return "", apperr.Validation("the journal has no ledger lines to reverse")
	}
	date, err := s.reversalPostingDate(ctx, resolved.TenantID, resolved.CompanyID, original)
	if err != nil {
		return "", err
	}
	reversal, err := s.postReversal(ctx, resolved.TenantID, resolved.CompanyID, lines, reversalPosting{
		created: time.Now(), date: date, referenceType: referenceType, referenceID: referenceID, number: number,
		key:         documentJournalKey(referenceType+"_reversal", journalID),
		description: "Reversal of journal " + s.journalNumberOrID(ctx, journalID), reason: reason,
	})
	if err != nil {
		return "", err
	}
	return reversal.ID, nil
}

// auditTaxReport records a filing step in the audit log, in its transaction.
func (s *DefaultService) auditTaxReport(ctx context.Context, resolved tenant.ResolvedScope, id, action string, fields map[string]any) error {
	logging.LogAuditTrail(ctx, "finance.tax_report."+action, taxReportEntity, id, action, slog.String("company_id", resolved.CompanyID))
	return s.recordAudit(ctx, resolved.TenantID, resolved.CompanyID, taxReportEntity, id, action, fields)
}
