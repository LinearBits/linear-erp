package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

type saleStage struct {
	name string
	run  func(context.Context, plugincaps.CRUDPort, saleParams) error
}

// runSaleStages runs the checkout pipeline in order inside the sale
// transaction; the first failure aborts the sale.
func (s *DefaultService) runSaleStages(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	p saleParams,
	saleResult **types.Sale,
) error {
	stages := []saleStage{
		{"create_sale", func(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) error {
			result, err := s.createSaleRecordTyped(ctx, repo, p)
			*saleResult = result
			return err
		}},
		{"process_items", s.processSaleItems},
		{"claim_promotions", s.claimAppliedPromotions},
		{"create_payment", s.createSalePayment},
		{"create_invoice", s.createSaleInvoice},
		{"customer_tender_effects", s.applyCustomerTenderEffects},
		{"customer_charge", s.createCustomerCharge},
		{"session_totals", s.updateSessionTotals},
		{"create_receipt", s.createSaleReceipt},
	}
	for i, stage := range stages {
		stageCtx, span := observability.StartServiceSpan(ctx, "service.DefaultService.sale_stage."+stage.name)
		err := stage.run(stageCtx, repo, p)
		span.End()
		if err == nil {
			if i == 0 {
				// The company's rules have judged the sale. Its payment, invoice
				// and receipt only follow from it.
				ctx = rulehooks.Settled(ctx)
			}
			continue
		}
		if st := apperr.HTTPStatus(err); st >= 400 && st < 500 {
			return logging.LogDomainErrorAndReturn(ctx, "sales.stage."+stage.name+".rejected", "sales.service", "run_stages", err)
		}
		return logging.LogInfraErrorAndReturn(ctx, "sales.stage."+stage.name+".failed", "sales.service", "run_stages", err)
	}
	return nil
}
