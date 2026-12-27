package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// The posting symbols finance posts output tax (invoices, POS sales) and
// input tax (bills) to: the tax accounts are whatever the company's posting
// profile maps them to.
const (
	postingOutputTax = "sales_tax_payable"
	postingInputTax  = "input_tax"
)

// Source document kinds (see FinanceLedgerSourceRow) per tax report line.
var (
	salesTaxSources    = map[string]bool{"sales": true, "sale": true, "invoice": true}
	returnTaxSources   = map[string]bool{"credit_note": true, "return": true}
	depositTaxSource   = "deposit"
	purchaseTaxSources = map[string]bool{"purchase": true, "purchase_credit_note": true, "expense": true, "goods_receipt": true}
)

// GetTaxSummary computes the tax position for the given date range in one
// server pass:
//  1. Read the posting profile's output- and input-tax accounts.
//  2. Sum the posted ledger lines on those accounts per source document: the
//     headline is their total and each breakdown line a subset, so the lines
//     always add up to the headline. Entries that settle or pay an earlier
//     return are not tax of the window.
//  3. Split each issued invoice's net amount (after discounts, before tax)
//     into taxable and exempt sales or purchases, and count the invoices. An
//     expense whose receipt shows tax adds its cost to the taxable purchases,
//     and a deposit whose tax was booked ahead of its invoice counts as a
//     taxable sale until that invoice takes its place.
func (s *DefaultReportService) GetTaxSummary(ctx context.Context, req types.ReportRequest) (*types.TaxSummaryResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetTaxSummary")
	defer span.End()
	ctx = logging.WithOperation(ctx, "reports", "GetTaxSummary")
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}

	// --- 1. The tax accounts are the posting profile's ---
	scopeFilters, resolved, err := s.buildScopeFilters(ctx, req)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.tax.scope_failed", fmt.Errorf("resolve scope: %w", err))
	}
	profile, err := s.financeLookup.PostingAccounts(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.tax.posting_accounts_failed", fmt.Errorf("posting accounts: %w", err))
	}
	outputTaxAccount, inputTaxAccount := profile[postingOutputTax], profile[postingInputTax]

	// --- 2. Aggregate ledger entries for the period ---
	agg, err := s.aggregateLedgers(ctx, req)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.tax.ledger_failed", fmt.Errorf("aggregate ledgers: %w", err))
	}

	var totalRevenue float64
	for _, a := range agg {
		if strings.EqualFold(a.AccountType, "revenue") {
			totalRevenue += a.Credit - a.Debit
		}
	}

	sources, err := s.taxLedgerSources(ctx, resolved, req.DateFrom, req.DateTo, outputTaxAccount, inputTaxAccount)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.tax.ledger_sources_failed", err)
	}
	var outputTaxCollected, inputTaxPaid float64
	var invoiceTaxCollected, creditNoteTax, depositTax, otherOutputTax, invoiceTaxPaid, otherInputTax, taxedExpenses, taxedDeposits float64
	for _, src := range sources {
		switch {
		case outputTaxAccount != "" && src.AccountID == outputTaxAccount:
			// Tax payable accrues on the credit side (debit reduces it)
			amount := src.Credit - src.Debit
			outputTaxCollected += amount
			switch {
			case salesTaxSources[src.Source]:
				invoiceTaxCollected += amount
			case returnTaxSources[src.Source]:
				creditNoteTax -= amount
			case src.Source == depositTaxSource:
				depositTax += amount
				taxedDeposits -= src.Cost
			default:
				otherOutputTax += amount
			}
		case inputTaxAccount != "" && src.AccountID == inputTaxAccount:
			// Input tax is an asset: debit increases it
			amount := src.Debit - src.Credit
			inputTaxPaid += amount
			if purchaseTaxSources[src.Source] {
				invoiceTaxPaid += amount
			} else {
				otherInputTax += amount
			}
			taxedExpenses += src.Cost
		}
	}

	// --- 3. Aggregate invoices for the period ---
	// Invoices belong to the period of their invoice date (created_at when it
	// is missing), in the company's timezone, and only once issued.

	// Expenses with tax on their receipt are purchases too; one without tax
	// was never on a return.
	taxablePurchases := taxedExpenses
	taxableSales := taxedDeposits
	var exemptSales, exemptPurchases float64
	var salesInvoiceCount, purchaseInvoiceCount, creditNoteCount int

	// Each invoice's bases are rounded in its own currency (3 decimals for
	// KWD, none for JPY), the sums in the company's base currency.
	baseDecimals, err := s.companyDecimals(ctx, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	// addBase takes one invoice's taxed and untaxed bases onto (sign 1) or
	// off (sign -1) the sales or purchases of the window.
	addBase := func(inv map[string]any, sign float64, count bool) {
		decimals := baseDecimals
		if currency := strings.TrimSpace(crud.Stringify(inv["currency"])); currency != "" {
			decimals = money.Decimals(currency)
		}
		taxable, exempt := invoiceTaxBase(inv, decimals)
		rate := invoiceBaseRate(inv) * sign
		taxable, exempt = taxable*rate, exempt*rate

		switch invoicekind.Classify(crud.Stringify(inv["invoice_type"])) {
		case invoicekind.Sales:
			taxableSales += taxable
			exemptSales += exempt
			if count {
				salesInvoiceCount++
			}
		case invoicekind.Purchase:
			taxablePurchases += taxable
			exemptPurchases += exempt
			if count {
				purchaseInvoiceCount++
			}
		case invoicekind.SalesCredit:
			// A credit note takes its lines off the sales it credits, as its
			// tax comes off the output tax.
			taxableSales -= taxable
			exemptSales -= exempt
			if count {
				creditNoteCount++
			}
		case invoicekind.PurchaseCredit:
			taxablePurchases -= taxable
			exemptPurchases -= exempt
		}
	}
	var voidedInWindow []map[string]any
	if err := s.eachInvoiceForPeriod(ctx, scopeFilters, resolved.CompanyID, req, func(inv map[string]any) {
		switch {
		case invoiceIssued(inv):
			addBase(inv, 1, true)
		case invoiceVoided(inv):
			voidedInWindow = append(voidedInWindow, inv)
		}
	}); err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.tax.invoices_failed", fmt.Errorf("list invoices: %w", err))
	}
	// An invoice voided in a later period than its own (its period was
	// closed, so the reversal was dated when it was made) still stands in the
	// ledger of its period, tax and revenue, and comes off the ledger of the
	// period of the reversal. Its bases follow the ledger: left out of both,
	// the earlier return showed output tax on no sales.
	if err := s.crossPeriodVoidBases(ctx, scopeFilters, resolved.CompanyID, req, voidedInWindow, addBase); err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.tax.voided_invoices_failed", fmt.Errorf("voided invoices: %w", err))
	}

	// Till returns raise no credit note: their lines come off the sales the
	// same way (their tax is already off the output tax, source "return").
	returnedTaxable, returnedExempt, err := s.returnTaxBase(ctx, scopeFilters, resolved.CompanyID, req, baseDecimals)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "reports.tax.returns_failed", fmt.Errorf("list returns: %w", err))
	}
	taxableSales -= returnedTaxable
	exemptSales -= returnedExempt

	taxableSales, exemptSales = money.Round(taxableSales, baseDecimals), money.Round(exemptSales, baseDecimals)
	taxablePurchases, exemptPurchases = money.Round(taxablePurchases, baseDecimals), money.Round(exemptPurchases, baseDecimals)

	// The ledger holds whole minor units; summing them as floats leaves
	// binary noise (194.04000000000002) a reader or an export would see.
	for _, v := range []*float64{&outputTaxCollected, &inputTaxPaid, &invoiceTaxCollected, &creditNoteTax,
		&depositTax, &otherOutputTax, &invoiceTaxPaid, &otherInputTax, &totalRevenue} {
		*v = money.Round(*v, money.MaxDecimals)
	}
	netTaxLiability := money.Round(outputTaxCollected-inputTaxPaid, money.MaxDecimals)
	effectiveTaxRate := "0.00"
	if totalRevenue > 0 {
		effectiveTaxRate = fmt.Sprintf("%.2f", (outputTaxCollected/totalRevenue)*100)
	}

	resp := &types.TaxSummaryResponse{
		OutputTaxCollected:   outputTaxCollected,
		InputTaxPaid:         inputTaxPaid,
		NetTaxLiability:      netTaxLiability,
		TotalRevenue:         totalRevenue,
		EffectiveTaxRate:     effectiveTaxRate,
		InvoiceTaxCollected:  invoiceTaxCollected,
		InvoiceTaxPaid:       invoiceTaxPaid,
		CreditNoteTax:        creditNoteTax,
		DepositTax:           depositTax,
		OtherOutputTax:       otherOutputTax,
		OtherInputTax:        otherInputTax,
		TaxableSales:         taxableSales,
		TaxablePurchases:     taxablePurchases,
		ExemptSales:          exemptSales,
		ExemptPurchases:      exemptPurchases,
		SalesInvoiceCount:    salesInvoiceCount,
		PurchaseInvoiceCount: purchaseInvoiceCount,
		CreditNoteCount:      creditNoteCount,
		DateFrom:             req.DateFrom,
		DateTo:               req.DateTo,
	}

	return resp, nil
}
