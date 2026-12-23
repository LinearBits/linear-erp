package app

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openAPICommerceCreateFixtures(t *testing.T, ctx context.Context, pool *pgxpool.Pool, tenantID, companyID, userID string, refs map[string]string) map[string]map[string]any {
	t.Helper()
	now := time.Now().UTC()
	year := strconv.Itoa(now.Year())
	accountID, budgetID, zoneID, rfqID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	vendorID, productID := refs["vendor"], refs["product"]
	modifierGroupID := uuid.NewString()

	seed := func(name, query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed commerce contract %s: %v", name, err)
		}
	}
	seed("modifier group", `INSERT INTO pos_modifier_groups (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Contract modifiers')`, modifierGroupID, tenantID, companyID)
	seed("budget account", `INSERT INTO chart_of_accounts (id, tenant_id, company_id, account_code, account_name, account_type, currency)
		VALUES ($1, $2, $3, '6810', 'Contract Budget Expense', 'expense', 'USD')`, accountID, tenantID, companyID)
	seed("budget", `INSERT INTO budgets (id, tenant_id, company_id, name, fiscal_year)
		VALUES ($1, $2, $3, 'Contract Budget', $4)`, budgetID, tenantID, companyID, year)
	seed("tax zone", `INSERT INTO tax_zones (id, tenant_id, company_id, name, country_code)
		VALUES ($1, $2, $3, 'Contract Tax Zone', 'US')`, zoneID, tenantID, companyID)
	seed("RFQ for quotation", `INSERT INTO rfqs (id, tenant_id, company_id, rfq_number, title, status, currency, items, supplier_ids)
		VALUES ($1, $2, $3, 'CONTRACT-RFQ', 'Contract Quote Request', 'sent', 'USD',
			jsonb_build_array(jsonb_build_object('product_id', $4::text, 'quantity', 2)), jsonb_build_array($5::text))`,
		rfqID, tenantID, companyID, productID, vendorID)

	return map[string]map[string]any{
		"posmodifiergroup":  {"name": "Contract toppings", "selection_mode": "multiple", "min_select": 0},
		"posmodifieroption": {"name": "Extra cheese", "group_id": modifierGroupID, "price_delta": 1.25},
		"customerenquiry":   {"title": "Contract enquiry", "person_name": "Contract Enquirer"},
		"withholdingtype":   {"name": "Contract withholding", "code": "OAPI-WHT", "applies_to": "supplier", "rate": 5},
		"recurringinvoice": {
			"name": "Contract monthly service", "customer_id": refs["customer"], "frequency": "monthly", "next_date": now.AddDate(0, 0, 7).Format(time.DateOnly),
			"items": []map[string]any{{"description": "Contract service", "quantity": 1, "unit_price": 20}},
		},
		"account": {
			"account_code": "6811", "account_name": "Contract Office Expense", "account_type": "expense", "currency": "USD",
		},
		"budgetline": {
			"name": "Contract Annual Expenses", "account_id": accountID, "budget_id": budgetID,
			"currency": "USD", "amount": 500, "period_start": year + "-01-01", "period_end": year + "-12-31",
		},
		"journalentry": {
			"journal_date": now.Format(time.DateOnly), "description": "Contract journal draft",
		},
		"payment": {
			"payment_type": "receipt", "customer_id": refs["customer"], "payment_method": "cash",
			"amount": 12.50, "currency": "USD", "status": "pending",
		},
		"giftcard": {
			"currency": "USD",
		},
		"cashtransactionreason": {
			"label": "Contract Drawer Float", "reason_type": "cash_in",
		},
		"promotion": {
			"name": "Contract Promotion", "promotion_type": "percentage", "discount_value": 10,
		},
		"coupon": {
			"code": "CONTRACT10", "discount_type": "percentage", "discount_value": 10,
		},
		"receipttemplate": {
			"name": "Contract Receipt Template",
		},
		"taxrule": {
			"name": "Contract Sales Tax", "tax_zone_id": zoneID, "rate": 7.25,
		},
		"package": {
			"name": "Contract Carton", "units_per_package": 12,
		},
		"rfq": {
			"title": "Contract Request for Quotation", "currency": "USD", "supplier_ids": []string{vendorID},
			"items": []map[string]any{{"product_id": productID, "quantity": 2}},
		},
		"vendorquotation": {
			"rfq_id": rfqID, "supplier_id": vendorID, "quote_number": "CONTRACT-QUOTE",
			"items": []map[string]any{{"product_id": productID, "unit_price": 5.25}},
		},
		"vendorcontract": {
			"name": "Contract Vendor Agreement", "vendor_id": vendorID, "currency": "USD",
		},
	}
}
