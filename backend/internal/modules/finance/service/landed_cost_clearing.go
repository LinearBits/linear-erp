package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// landedLedgerLines debits what a bill charges for freight or duty to landed
// cost clearing. A supplier credit note's lines are turned round by the
// caller. What it credits of a cost that is already in stock has nothing left
// to clear, so that part is a price difference, as a credit on the goods is.
func (s *DefaultService) landedLedgerLines(ctx context.Context, tenantID, companyID string, kind invoicekind.Kind, raw map[string]any, invoice *types.Invoice, landed float64, decimals int) ([]types.TransactionLedger, error) {
	clearing, err := s.postingAccount(ctx, tenantID, companyID, landedCostClearingAccount)
	if err != nil {
		return nil, err
	}
	var late float64
	if billID := crud.Stringify(raw["credited_invoice_id"]); kind == invoicekind.PurchaseCredit && billID != "" {
		uncleared, err := s.landedCostNotInStock(ctx, tenantID, companyID, billID, clearing)
		if err != nil {
			return nil, err
		}
		late = money.Round(math.Max(0, landed-math.Max(0, uncleared)), decimals)
	}
	line := func(account, accountType string, amount float64, note string) types.TransactionLedger {
		return types.TransactionLedger{
			BaseModel: types.BaseModel{TenantID: tenantID, CompanyID: companyID},
			AccountID: account, AccountType: accountType, TransactionType: "debit",
			Debit: amount, Amount: amount, SupplierID: invoice.SupplierID, Notes: note + " purchase invoice " + invoice.InvoiceNumber,
		}
	}
	var out []types.TransactionLedger
	if left := money.Round(landed-late, decimals); left > 0 {
		out = append(out, line(clearing, landedCostClearingAccount, left, "Landed costs billed by"))
	}
	if late > 0 {
		variance, err := s.postingAccount(ctx, tenantID, companyID, plugincaps.PurchasePriceVarianceAccount)
		if err != nil {
			return nil, err
		}
		out = append(out, line(variance, plugincaps.PurchasePriceVarianceAccount, late, "Landed costs already in stock,"))
	}
	return out, nil
}

// landedCostNotInStock is what a bill still charges for landed costs beyond
// what was added to stock under its number. Without a landed cost under its
// number nothing says the cost is in stock, so all of it is still to clear.
func (s *DefaultService) landedCostNotInStock(ctx context.Context, tenantID, companyID, billID, clearing string) (float64, error) {
	bill, err := s.fetchJournalSourceEntity(ctx, "Invoice", tenantID, companyID, billID)
	if err != nil {
		return 0, err
	}
	// The number is typed by hand on the landed cost.
	var numbers []string
	for _, field := range []string{"invoice_number", "supplier_invoice_ref"} {
		if number := strings.TrimSpace(conv.AsString(bill[field])); number != "" {
			numbers = append(numbers, number, strings.ToUpper(number), strings.ToLower(number))
		}
	}
	if len(numbers) == 0 {
		return math.Inf(1), nil
	}
	allocated, err := s.Repo().Sum(ctx, "LandedCost", "total_cost", map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "status": "allocated", "bill_reference": map[string]any{"$in": numbers},
	})
	if err != nil {
		return 0, fmt.Errorf("read the landed costs of a bill: %w", err)
	}
	if allocated <= 0 {
		return math.Inf(1), nil
	}
	billed, err := s.financeRepo.BilledOnAccount(ctx, tenantID, companyID, clearing, billID)
	if err != nil {
		return 0, fmt.Errorf("read what a bill put on landed cost clearing: %w", err)
	}
	return billed - allocated, nil
}
