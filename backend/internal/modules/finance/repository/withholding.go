package repository

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
)

// WithholdingReportLimit is the most payments a withholding report reads.
const WithholdingReportLimit = 5000

// WithholdingRepository reads the tax deducted at source on payments.
type WithholdingRepository interface {
	// WithholdingPayments lists the tax deducted on the payments of one side
	// posted in a period, as the ledger holds it, and the voids of such
	// payments in the period. It reads one row past WithholdingReportLimit.
	WithholdingPayments(ctx context.Context, tenantID, companyID, side, dateFrom, dateTo string) ([]types.WithholdingReportRow, error)
}

func (r *PostgresRepository) WithholdingPayments(ctx context.Context, tenantID, companyID, side, dateFrom, dateTo string) ([]types.WithholdingReportRow, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	currency, err := r.CompanyBaseCurrency(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	decimals := money.Decimals(currency)
	direction := paymentflow.In
	if side == types.WithholdingSupplier {
		direction = paymentflow.Out
	}
	window, args, err := ledgerWindowFilter([]any{tenantID, companyID, direction}, dateFrom, dateTo)
	if err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT p.id, COALESCE(p.payment_number, ''), to_char(`+ledgerPostingDate+`, 'YYYY-MM-DD'),
			COALESCE(CASE WHEN $3 = 'out' THEN p.supplier_id ELSE p.customer_id END, ''),
			COALESCE(CASE WHEN $3 = 'out' THEN p.supplier_name ELSE p.customer_name END, ''),
			COALESCE(CASE WHEN $3 = 'out' THEN NULLIF(i.supplier_invoice_ref, '') END, i.invoice_number, ''),
			COALESCE(w.code, ''), COALESCE(w.name, ''), COALESCE(p.withholding_rate, 0)::float8,
			COALESCE(p.withholding_certificate_number, ''), COALESCE(to_char(p.withholding_certificate_date, 'YYYY-MM-DD'), ''),
			p.status = 'voided', j.dedupe_key = 'payment_void:' || p.id,
			p.amount::float8, p.withholding_amount::float8, COALESCE(p.withholding_base, 0)::float8,
			COALESCE(NULLIF(p.exchange_rate, 0), 1)::float8
		FROM payments p
		JOIN journals j ON j.tenant_id = p.tenant_id AND j.company_id = p.company_id AND j.deleted_at IS NULL
			AND j.dedupe_key IN ('payment:' || p.id, 'payment_void:' || p.id) AND lower(j.status) IN ('posted', 'reversed')
		LEFT JOIN withholding_types w ON w.tenant_id = p.tenant_id AND w.id = p.withholding_type_id
		LEFT JOIN invoices i ON i.tenant_id = p.tenant_id AND i.company_id = p.company_id
			AND i.id = p.reference_id AND lower(p.reference_type) = 'invoice'
		WHERE p.tenant_id = $1::uuid AND p.company_id = $2 AND p.direction = $3
			AND p.withholding_amount > 0 AND p.deleted_at IS NULL`+window+`
		ORDER BY `+ledgerPostingDate+`, p.payment_number, j.id
		LIMIT `+strconv.Itoa(WithholdingReportLimit+1), args...)
	if err != nil {
		return nil, fmt.Errorf("list withholding payments: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.WithholdingReportRow, error) {
		var out types.WithholdingReportRow
		var amount, withheld, base, rate float64
		if err := row.Scan(&out.PaymentID, &out.PaymentNumber, &out.Date, &out.PartyID, &out.PartyName, &out.DocumentNumber,
			&out.TypeCode, &out.TypeName, &out.Rate, &out.CertificateNumber, &out.CertificateDate, &out.Voided, &out.Reversal,
			&amount, &withheld, &base, &rate); err != nil {
			return out, err
		}
		// Converted as the payment's journal was: the settled amount less the cash.
		cash := money.Round(amount-withheld, money.MaxDecimals)
		out.Withheld = money.Round(money.Round(amount*rate, decimals)-money.Round(cash*rate, decimals), decimals)
		out.Base = money.Round(base*rate, decimals)
		if out.Reversal {
			out.Withheld, out.Base = -out.Withheld, -out.Base
		}
		return out, nil
	})
}
