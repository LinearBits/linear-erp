package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// buildInvoiceJournalLines is an issued invoice's journal. What its lines spend
// on fixed assets is recorded in assets.
func (s *DefaultService) buildInvoiceJournalLines(
	ctx context.Context,
	tenantID, companyID string,
	kind invoicekind.Kind,
	raw map[string]any,
	invoice *types.Invoice,
	fx documentFX,
	total, taxAmount float64,
	assets *[]codedAmount,
) ([]types.TransactionLedger, error) {
	net := total - taxAmount
	invoiceNumber := invoice.InvoiceNumber
	switch kind {
	case invoicekind.Sales, invoicekind.SalesCredit:
		arAccount, err := s.postingAccount(ctx, tenantID, companyID, "accounts_receivable")
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "finance.accounting.resolve_ar_account_failed", "finance.service.ProcessInvoiceAccounting", "resolve_account", err)
		}
		revenueAccount, err := s.postingAccount(ctx, tenantID, companyID, "sales_revenue")
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "finance.accounting.resolve_revenue_account_failed", "finance.service.ProcessInvoiceAccounting", "resolve_account", err)
		}
		var taxAccount string
		if taxAmount > 0 {
			taxAccount, err = s.postingAccount(ctx, tenantID, companyID, "sales_tax_payable")
			if err != nil {
				return nil, logging.LogInfraErrorAndReturn(ctx, "finance.accounting.resolve_tax_account_failed", "finance.service.ProcessInvoiceAccounting", "resolve_account", err)
			}
		}
		entries := buildSalesInvoiceLedgerEntries(
			tenantID, companyID, total, taxAmount, invoiceNumber, invoice.CustomerID,
			arAccount, revenueAccount, taxAccount,
		)
		if kind == invoicekind.Sales && invoiceDefersRevenue(raw) {
			// Revenue spread over the service period is owed service until
			// each month is recognised (revenueScheduleAfterSave, the
			// revenue recognition job).
			deferred, err := s.postingAccount(ctx, tenantID, companyID, deferredRevenueSymbol)
			if err != nil {
				return nil, err
			}
			entries[1].AccountID, entries[1].AccountType = deferred, deferredRevenueSymbol
			entries[1].Notes = "Deferred revenue for invoice " + invoiceNumber
		}
		if kind == invoicekind.SalesCredit {
			// A credit note reverses revenue and tax and reduces the receivable.
			returns, err := s.postingAccount(ctx, tenantID, companyID, "sales_returns")
			if err != nil {
				return nil, err
			}
			entries[1].AccountID, entries[1].AccountType = returns, "sales_returns"
			for i := range entries {
				entries[i].Debit, entries[i].Credit = entries[i].Credit, entries[i].Debit
				entries[i].Notes = strings.Replace(entries[i].Notes, "invoice", "credit note", 1)
			}
		}
		return entries, nil
	}

	apAccount, err := s.postingAccount(ctx, tenantID, companyID, "accounts_payable")
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "finance.accounting.resolve_ap_account_failed", "finance.service.ProcessInvoiceAccounting", "resolve_account", err)
	}
	inputTaxAccount := ""
	if taxAmount > 0 {
		if inputTaxAccount, err = s.postingAccount(ctx, tenantID, companyID, "input_tax"); err != nil {
			return nil, err
		}
	}

	if kind == invoicekind.PurchaseCredit {
		returned, ok, err := s.returnedGoodsValue(ctx, tenantID, companyID, raw)
		if err != nil {
			return nil, err
		}
		if ok {
			return s.returnedGoodsCreditLines(ctx, tenantID, companyID, invoice, total, taxAmount, returned, apAccount, inputTaxAccount)
		}
	}

	stockless, err := s.stocklessBillProducts(ctx, raw["items"])
	if err != nil {
		return nil, err
	}
	if kind == invoicekind.Purchase {
		acc, accrued, err := s.loadReceiptAccrual(ctx, tenantID, companyID, raw)
		if err != nil {
			return nil, err
		}
		if accrued {
			prior, err := s.priorBilledLines(ctx, tenantID, companyID, raw)
			if err != nil {
				return nil, err
			}
			billLines, err := billLinesFromItems(raw["items"], fx, stockless)
			if err != nil {
				return nil, err
			}
			return s.receivedGoodsBillLines(ctx, tenantID, companyID, invoice, acc, prior,
				billLines, net, taxAmount, apAccount, inputTaxAccount, assets)
		}
		if grID := crud.Stringify(raw["goods_receipt_id"]); grID != "" {
			return nil, apperr.Validation(fmt.Sprintf("goods receipt %s of purchase invoice %s is not posted; post the receipt before its bill", grID, invoiceNumber))
		}
		hasProductLines, lineErr := billHasProductLines(raw["items"], stockless)
		if lineErr != nil {
			return nil, lineErr
		}
		if poID := crud.Stringify(raw["purchase_order_id"]); poID != "" && hasProductLines {
			return nil, apperr.Validation(fmt.Sprintf("nothing has been received on purchase order %s yet; receive the goods before posting purchase invoice %s", poID, invoiceNumber))
		}
		if hasProductLines {
			return nil, apperr.Validation(fmt.Sprintf("purchase invoice %s bills products that have not been received; receive the goods before posting the bill", invoiceNumber))
		}
	}

	// A bill for goods or services that were never received into stock:
	// Dr where its lines are booked (+ input tax) / Cr AP; a supplier credit
	// note reverses it.
	decimals, err := plugincaps.CompanyDecimals(ctx, s.Repo(), companyID)
	if err != nil {
		return nil, err
	}
	spent, landed, err := s.spentBillLines(ctx, tenantID, companyID, kind, raw["items"], fx, stockless, net, decimals)
	if err != nil {
		return nil, err
	}
	entries, err := s.codedLedgerLines(ctx, tenantID, companyID, invoice.SupplierID, "Expense for purchase invoice "+invoiceNumber,
		spent, money.Round(net-landed, decimals), decimals, assets)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "finance.accounting.resolve_expense_account_failed", "finance.service.ProcessInvoiceAccounting", "resolve_account", err)
	}
	entries = append(entries, types.TransactionLedger{
		BaseModel: types.BaseModel{TenantID: tenantID, CompanyID: companyID},
		AccountID: apAccount, AccountType: "accounts_payable", TransactionType: "credit",
		Credit: total, Amount: total, SupplierID: invoice.SupplierID,
		Notes: "Payable for purchase invoice " + invoiceNumber,
	})
	if landed > 0 {
		clearing, err := s.postingAccount(ctx, tenantID, companyID, landedCostClearingAccount)
		if err != nil {
			return nil, err
		}
		entries = append(entries, types.TransactionLedger{
			BaseModel: types.BaseModel{TenantID: tenantID, CompanyID: companyID},
			AccountID: clearing, AccountType: landedCostClearingAccount, TransactionType: "debit",
			Debit: landed, Amount: landed, SupplierID: invoice.SupplierID,
			Notes: "Landed costs billed by purchase invoice " + invoiceNumber,
		})
	}
	if taxAmount > 0 {
		entries = append(entries, types.TransactionLedger{
			BaseModel: types.BaseModel{TenantID: tenantID, CompanyID: companyID},
			AccountID: inputTaxAccount, AccountType: "input_tax", Debit: taxAmount, Amount: taxAmount, SupplierID: invoice.SupplierID,
			Notes: "Input tax for purchase invoice " + invoiceNumber,
		})
	}
	if kind == invoicekind.PurchaseCredit {
		for i := range entries {
			entries[i].Debit, entries[i].Credit = entries[i].Credit, entries[i].Debit
			entries[i].Notes = strings.Replace(entries[i].Notes, "purchase invoice", "supplier credit note", 1)
		}
	}
	return entries, nil
}

// spentBillLines are the lines of a bill or supplier credit note without
// received goods that are booked where each one says, and how much of net is
// landed cost: freight or duty already allocated into stock clears the
// landed-cost account instead. A credit on goods kept in stock corrects their
// price, so it goes where their bill's price difference went.
func (s *DefaultService) spentBillLines(ctx context.Context, tenantID, companyID string, kind invoicekind.Kind, items any, fx documentFX, stockless map[string]bool, net float64, decimals int) ([]billLine, float64, error) {
	lines, err := billLinesFromItems(items, fx, stockless)
	if err != nil {
		return nil, 0, err
	}
	if kind == invoicekind.PurchaseCredit {
		for i := range lines {
			if strings.HasPrefix(lines[i].Key, billLineWithoutProduct) {
				continue
			}
			if lines[i].AccountID, err = s.postingAccount(ctx, tenantID, companyID, plugincaps.PurchasePriceVarianceAccount); err != nil {
				return nil, 0, err
			}
		}
	}
	return expensedLines(lines, false), landedShare(lines, net, decimals), nil
}

func buildSalesInvoiceLedgerEntries(
	tenantID, companyID string,
	total, taxAmount float64,
	invoiceNumber, customerID, arAccount, revenueAccount, taxAccount string,
) []types.TransactionLedger {
	revenueAmount := total - taxAmount
	if revenueAmount < 0 {
		revenueAmount = total
		taxAmount = 0
	}
	entries := []types.TransactionLedger{
		{
			BaseModel:       types.BaseModel{TenantID: tenantID, CompanyID: companyID},
			AccountID:       arAccount,
			AccountType:     "accounts_receivable",
			TransactionType: "debit",
			Debit:           total,
			Credit:          0,
			Amount:          total,
			CustomerID:      customerID,
			Notes:           "Receivable for invoice " + invoiceNumber,
		},
		{
			BaseModel:       types.BaseModel{TenantID: tenantID, CompanyID: companyID},
			AccountID:       revenueAccount,
			AccountType:     "revenue",
			TransactionType: "credit",
			Debit:           0,
			Credit:          revenueAmount,
			Amount:          revenueAmount,
			Notes:           "Revenue for invoice " + invoiceNumber,
		},
	}
	if taxAmount > 0 && taxAccount != "" {
		entries = append(entries, types.TransactionLedger{
			BaseModel:       types.BaseModel{TenantID: tenantID, CompanyID: companyID},
			AccountID:       taxAccount,
			AccountType:     "tax_payable",
			TransactionType: "credit",
			Debit:           0,
			Credit:          taxAmount,
			Amount:          taxAmount,
			Notes:           "Tax for invoice " + invoiceNumber,
		})
	}
	return entries
}
