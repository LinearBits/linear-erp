package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// GetWithholdingReport lists the tax deducted at source in a period, payment
// by payment, with what each certificate says.
func (s *DefaultService) GetWithholdingReport(ctx context.Context, req types.WithholdingReportRequest) (*types.WithholdingReport, error) {
	if req.Side != types.WithholdingSupplier && req.Side != types.WithholdingCustomer {
		return nil, apperr.Validation("side must be supplier or customer")
	}
	from, fromErr := time.Parse(time.DateOnly, strings.TrimSpace(req.DateFrom))
	to, toErr := time.Parse(time.DateOnly, strings.TrimSpace(req.DateTo))
	if fromErr != nil || toErr != nil || to.Before(from) {
		return nil, apperr.Validation("date_from and date_to must be YYYY-MM-DD dates, the first not after the second")
	}
	resolved, err := tenant.ResolveScope(ctx, "", req.CompanyID)
	if err != nil {
		return nil, err
	}
	decimals, err := s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	rows, err := s.financeRepo.WithholdingPayments(ctx, resolved.TenantID, resolved.CompanyID, req.Side, from.Format(time.DateOnly), to.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	if len(rows) > repository.WithholdingReportLimit {
		return nil, apperr.Validation(fmt.Sprintf("There are more than %d payments in this period. Choose a shorter one.", repository.WithholdingReportLimit))
	}
	taxIDs, err := s.partyTaxIDs(ctx, resolved, req.Side, rows)
	if err != nil {
		return nil, err
	}
	out := &types.WithholdingReport{Side: req.Side, DateFrom: from.Format(time.DateOnly), DateTo: to.Format(time.DateOnly), Rows: rows}
	if out.Rows == nil {
		out.Rows = []types.WithholdingReportRow{}
	}
	for i := range out.Rows {
		row := &out.Rows[i]
		row.PartyTaxID = taxIDs[row.PartyID]
		out.Base += row.Base
		out.Withheld += row.Withheld
		if req.Side == types.WithholdingCustomer && !row.Voided && row.CertificateNumber == "" {
			out.MissingCertificates++
		}
	}
	out.Base, out.Withheld = money.Round(out.Base, decimals), money.Round(out.Withheld, decimals)
	return out, nil
}

// partyTaxIDs reads the tax numbers of the suppliers or customers of a report.
func (s *DefaultService) partyTaxIDs(ctx context.Context, resolved tenant.ResolvedScope, side string, rows []types.WithholdingReportRow) (map[string]string, error) {
	entity := "Vendor"
	if side == types.WithholdingCustomer {
		entity = "Customer"
	}
	seen := map[string]bool{}
	var ids []any
	for _, row := range rows {
		if row.PartyID != "" && !seen[row.PartyID] {
			seen[row.PartyID] = true
			ids = append(ids, row.PartyID)
		}
	}
	out := make(map[string]string, len(ids))
	const chunk = 500
	for start := 0; start < len(ids); start += chunk {
		part := ids[start:min(start+chunk, len(ids))]
		parties, _, err := s.Repo().List(ctx, entity, map[string]any{
			"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "id": map[string]any{"$in": part}, "__skip_total": true,
		}, int32(len(part)), 0)
		if err != nil {
			return nil, fmt.Errorf("read tax numbers: %w", err)
		}
		for _, party := range parties {
			out[crud.Stringify(party["id"])] = strings.TrimSpace(crud.Stringify(party["tax_id"]))
		}
	}
	return out, nil
}

// RecordWithholdingCertificate keeps the number and date of the certificate a
// customer sent for the tax it deducted, which the company needs to claim it.
func (s *DefaultService) RecordWithholdingCertificate(ctx context.Context, req types.WithholdingCertificateRequest) (map[string]any, error) {
	ctx = s.ContextWithOp(ctx, "RecordWithholdingCertificate")
	id, number, day := strings.TrimSpace(req.PaymentID), strings.TrimSpace(req.CertificateNumber), strings.TrimSpace(req.CertificateDate)
	switch {
	case id == "":
		return nil, apperr.Validation("payment_id is required")
	case len(number) > 100:
		return nil, apperr.Validation("The certificate number is at most 100 characters.")
	case number == "" && day != "":
		return nil, apperr.Validation("Enter the certificate number.")
	}
	if day != "" {
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			return nil, apperr.Validation("certificate_date must be a YYYY-MM-DD date")
		}
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out map[string]any
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		payment, err := s.lockPaymentRow(txCtx, resolved.TenantID, resolved.CompanyID, id)
		if err != nil {
			return err
		}
		if payment == nil {
			return apperr.NotFound("Payment", id)
		}
		switch {
		case lowerStatus(payment["payment_type"]) != "receipt":
			return apperr.Conflict(withholdingNumberedMessage)
		case conv.ToFloat64(payment["withholding_amount"]) <= 0:
			return apperr.Conflict("No tax was deducted from this payment.")
		case lowerStatus(payment["status"]) == "voided":
			return apperr.Conflict("This payment is voided.")
		}
		patch := map[string]any{"withholding_certificate_number": conv.NullIfEmpty(number), "withholding_certificate_date": conv.NullIfEmpty(day)}
		if out, err = s.payments.Repo().Update(txCtx, "Payment", id, patch); err != nil {
			return fmt.Errorf("record withholding certificate: %w", err)
		}
		if err := crud.PublishUpdated(txCtx, "Payment", id, payment, out); err != nil {
			return err
		}
		logging.LogAuditTrail(txCtx, "finance.withholding_certificate.recorded", "Payment", id, "withholding_certificate", slog.String("company_id", resolved.CompanyID))
		return s.recordAudit(txCtx, resolved.TenantID, resolved.CompanyID, "Payment", id, "withholding_certificate", map[string]any{
			"certificate_number": number, "certificate_date": day,
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
