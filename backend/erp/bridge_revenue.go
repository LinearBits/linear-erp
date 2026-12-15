package erp

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-bits/shared/erpcontract"
)

// PlatformRevenueSource is invoices.external_source of the documents booked
// from Linear Learn's Stripe charges and refunds.
const PlatformRevenueSource = erpcontract.PlatformRevenueSource

// Platform revenue kinds.
const (
	PlatformRevenueCharge = erpcontract.PlatformRevenueCharge
	PlatformRevenueRefund = erpcontract.PlatformRevenueRefund
)

// ErrPlatformRevenueUnavailable means there is nowhere to book platform
// revenue yet: the configured tenant or company does not exist, or its
// finance is off. Nothing was written; the posting can be retried once it is.
var ErrPlatformRevenueUnavailable = erpcontract.ErrPlatformRevenueUnavailable

// RefundExternalRef is invoices.external_ref of the credit note booked for a
// refund: refunds have their own namespace, so a refund recorded under the id
// of the charge it reverses never collides with the charge's invoice.
func RefundExternalRef(stripeObjectID string) string {
	return erpcontract.RefundExternalRef(stripeObjectID)
}

// ErrPlatformChargeNotPosted means a refund arrived before the charge it
// refunds was booked. Post the charge first.
var ErrPlatformChargeNotPosted = erpcontract.ErrPlatformChargeNotPosted

type (
	PlatformRevenueEvent   = erpcontract.PlatformRevenueEvent
	PlatformRevenuePosting = erpcontract.PlatformRevenuePosting
)

type platformCompany struct {
	tenantID, companyID, currency string
}

type financeRefundOps interface {
	VoidPaymentAccounting(ctx context.Context, req financetypes.VoidPaymentAccountingRequest) (*financetypes.AccountingResponse, error)
	ApplyCreditNote(ctx context.Context, req financetypes.ApplyCreditNoteRequest) (*financetypes.AllocationResponse, error)
}

type platformPoster struct {
	company   platformCompany
	txMgr     db.TxManager
	customers crud.Service
	invoices  crud.Service
	payments  crud.Service
	finance   financeRefundOps
}

// PostPlatformRevenue books a Linear Learn charge or refund in the company
// that keeps the platform's books, through the finance module's own entity
// services so every document numbers, prices and journals as one entered in
// the ERP does:
//
//   - a charge: the customer (found by email, else created and linked to the
//     member's account in the tenant), an issued sales invoice for the amount
//     and a completed card receipt paying it;
//   - a refund: the charge's live receipt is voided, a credit note for the
//     refund credits the invoice, and what the customer keeps paid is
//     received again, so the invoice stays settled and the books show the
//     revenue and the card money net of the refund.
//
// Each Stripe id is booked once (invoices.external_ref): a repeat returns the
// first booking with Replayed set. The whole posting is one transaction.
func (r *Runtime) PostPlatformRevenue(ctx context.Context, ev PlatformRevenueEvent) (*PlatformRevenuePosting, error) {
	if r == nil || r.app == nil || r.app.ModuleServices() == nil || r.app.DBPool() == nil {
		return nil, ErrPlatformRevenueUnavailable
	}
	ev.StripeObjectID = strings.TrimSpace(ev.StripeObjectID)
	ev.ChargeObjectID = strings.TrimSpace(ev.ChargeObjectID)
	ev.Currency = strings.ToUpper(strings.TrimSpace(ev.Currency))
	ev.CustomerEmail = normalizeEmail(ev.CustomerEmail)
	switch {
	case ev.StripeObjectID == "":
		return nil, errors.New("platform revenue: stripe object id is required")
	case ev.Kind != PlatformRevenueCharge && ev.Kind != PlatformRevenueRefund:
		return nil, fmt.Errorf("platform revenue: unknown kind %q", ev.Kind)
	case ev.Kind == PlatformRevenueRefund && ev.ChargeObjectID == "":
		return nil, errors.New("platform revenue: a refund names its charge")
	case ev.AmountMinor <= 0:
		return nil, errors.New("platform revenue: amount must be positive")
	case len(ev.Currency) != 3:
		return nil, fmt.Errorf("platform revenue: invalid currency %q", ev.Currency)
	}
	if ev.OccurredAt.IsZero() {
		ev.OccurredAt = time.Now().UTC()
	}
	poster, err := r.platformPoster(ctx, ev.TenantCode, ev.CompanyCode)
	if err != nil {
		return nil, err
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: poster.company.tenantID, CompanyID: poster.company.companyID})
	var out *PlatformRevenuePosting
	err = poster.txMgr.WithSerializableTx(scoped, func(txCtx context.Context, _ db.Tx) error {
		q := db.TxFromContext(txCtx)
		if q == nil {
			return errors.New("platform revenue: no transaction")
		}
		lockKey := ev.StripeObjectID
		if ev.Kind == PlatformRevenueRefund {
			lockKey = ev.ChargeObjectID
		}
		if _, err := q.Exec(txCtx, `SELECT pg_advisory_xact_lock(hashtextextended('platform-revenue:' || $1, 0))`, lockKey); err != nil {
			return err
		}
		var err error
		if ev.Kind == PlatformRevenueCharge {
			out, err = poster.postCharge(txCtx, q, r, ev)
		} else {
			out, err = poster.postRefund(txCtx, q, ev)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PlatformRevenueReady reports whether the platform company exists with its
// finance on, so platform revenue can be booked.
func (r *Runtime) PlatformRevenueReady(ctx context.Context, tenantCode, companyCode string) error {
	_, err := r.platformPoster(ctx, tenantCode, companyCode)
	return err
}

func (r *Runtime) platformPoster(ctx context.Context, tenantCode, companyCode string) (*platformPoster, error) {
	services := r.app.ModuleServices()
	if services == nil || services.CRUDRegistry == nil || services.Deps.TxMgr == nil {
		return nil, ErrPlatformRevenueUnavailable
	}
	company, err := r.resolvePlatformCompany(ctx, tenantCode, companyCode)
	if err != nil {
		return nil, err
	}
	if !r.pluginOn(ctx, company.tenantID, "finance") {
		return nil, fmt.Errorf("%w: finance is off in tenant %s", ErrPlatformRevenueUnavailable, strings.TrimSpace(tenantCode))
	}
	p := &platformPoster{
		company:   company,
		txMgr:     services.Deps.TxMgr,
		customers: services.CRUDRegistry.Get("Customer"),
		invoices:  services.CRUDRegistry.Get("Invoice"),
		payments:  services.CRUDRegistry.Get("Payment"),
	}
	if raw, ok := services.GetExtension(pluginkit.ModuleServiceFinance); ok {
		p.finance, _ = raw.(financeRefundOps)
	}
	if p.customers == nil || p.invoices == nil || p.payments == nil || p.finance == nil {
		return nil, fmt.Errorf("%w: this build has no finance or customers module", ErrPlatformRevenueUnavailable)
	}
	return p, nil
}

func (r *Runtime) resolvePlatformCompany(ctx context.Context, tenantCode, companyCode string) (platformCompany, error) {
	tenantCode, companyCode = strings.TrimSpace(tenantCode), strings.TrimSpace(companyCode)
	if tenantCode == "" || companyCode == "" {
		return platformCompany{}, fmt.Errorf("%w: no tenant or company code configured", ErrPlatformRevenueUnavailable)
	}
	rows, err := r.app.DBPool().Query(tenant.BypassContext(ctx), `
		SELECT t.id::text, c.id, c.currency
		  FROM tenants t
		  JOIN companies c ON c.tenant_id = t.id
		 WHERE upper(t.code) = upper($1)
		   AND t.deleted_at IS NULL AND t.is_active
		   AND upper(c.code) = upper($2)
		   AND c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false)
		 LIMIT 2`, tenantCode, companyCode)
	if err != nil {
		return platformCompany{}, fmt.Errorf("erp resolve platform company: %w", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (platformCompany, error) {
		var c platformCompany
		err := row.Scan(&c.tenantID, &c.companyID, &c.currency)
		return c, err
	})
	if err != nil {
		return platformCompany{}, fmt.Errorf("erp resolve platform company: %w", err)
	}
	switch len(found) {
	case 0:
		return platformCompany{}, fmt.Errorf("%w: no company %s in tenant %s", ErrPlatformRevenueUnavailable, companyCode, tenantCode)
	case 1:
		return found[0], nil
	}
	return platformCompany{}, fmt.Errorf("%w: more than one company %s in tenant %s", ErrPlatformRevenueUnavailable, companyCode, tenantCode)
}

func (p *platformPoster) postCharge(ctx context.Context, q pgx.Tx, r *Runtime, ev PlatformRevenueEvent) (*PlatformRevenuePosting, error) {
	out := &PlatformRevenuePosting{TenantID: p.company.tenantID, CompanyID: p.company.companyID}
	if id, number, found, err := p.externalInvoice(ctx, q, ev.StripeObjectID); err != nil || found {
		if err != nil {
			return nil, err
		}
		out.InvoiceID, out.InvoiceNumber, out.Replayed = id, number, true
		out.PaymentID, err = p.firstLivePayment(ctx, q, id)
		return out, err
	}
	customerID, customerName, err := p.customerFor(ctx, q, r, ev)
	if err != nil {
		return nil, err
	}
	amount := minorToAmount(ev.AmountMinor, ev.Currency)
	description := strings.TrimSpace(ev.Description)
	if description == "" {
		description = "Linear Learn purchase"
	}
	invoice, err := p.invoices.Create(ctx, map[string]any{
		"invoice_type":    "sales",
		"status":          "sent",
		"customer_id":     customerID,
		"customer_name":   customerName,
		"customer_email":  ev.CustomerEmail,
		"invoice_date":    ev.OccurredAt,
		"issued_at":       ev.OccurredAt,
		"due_at":          ev.OccurredAt,
		"currency":        ev.Currency,
		"reference":       ev.StripeObjectID,
		"payment_method":  "card",
		"notes":           "Linear Learn · Stripe " + ev.StripeObjectID,
		"external_source": PlatformRevenueSource,
		"external_ref":    ev.StripeObjectID,
		"items": []map[string]any{{
			"description":  description,
			"product_name": description,
			"quantity":     1,
			"unit_price":   amount,
		}},
	})
	if err != nil {
		return nil, fmt.Errorf("book invoice for %s: %w", ev.StripeObjectID, err)
	}
	out.InvoiceID, out.InvoiceNumber = crud.Stringify(invoice["id"]), crud.Stringify(invoice["invoice_number"])
	if !sameMinor(conv.ToFloat64(invoice["total"]), ev.AmountMinor, ev.Currency) {
		return nil, fmt.Errorf("book invoice for %s: the company's pricing makes its total %v, not the %v charged (set the company's prices to include tax)",
			ev.StripeObjectID, invoice["total"], amount)
	}
	payment, err := p.receive(ctx, out.InvoiceID, customerID, amount, ev.Currency, ev.OccurredAt, ev.StripeObjectID)
	if err != nil {
		return nil, fmt.Errorf("book payment for %s: %w", ev.StripeObjectID, err)
	}
	out.PaymentID = payment
	return out, nil
}

func (p *platformPoster) postRefund(ctx context.Context, q pgx.Tx, ev PlatformRevenueEvent) (*PlatformRevenuePosting, error) {
	out := &PlatformRevenuePosting{TenantID: p.company.tenantID, CompanyID: p.company.companyID}
	refundRef := RefundExternalRef(ev.StripeObjectID)
	if id, number, found, err := p.externalInvoice(ctx, q, refundRef); err != nil || found {
		if err != nil {
			return nil, err
		}
		out.InvoiceID, out.InvoiceNumber, out.Replayed = id, number, true
		return out, nil
	}
	invoiceID, _, found, err := p.externalInvoice(ctx, q, ev.ChargeObjectID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("%w: refund %s gives back %s", ErrPlatformChargeNotPosted, ev.StripeObjectID, ev.ChargeObjectID)
	}
	var customerID, customerName, currency string
	var total, credited float64
	if err := q.QueryRow(ctx, `
		SELECT COALESCE(i.customer_id, ''), COALESCE(i.customer_name, ''), COALESCE(i.currency, ''), COALESCE(i.total, 0),
		       COALESCE((SELECT sum(cn.total) FROM invoices cn
		                  WHERE cn.tenant_id = i.tenant_id AND cn.company_id = i.company_id
		                    AND cn.credited_invoice_id = i.id AND cn.invoice_type = 'credit_note'
		                    AND cn.deleted_at IS NULL AND cn.status NOT IN ('draft', 'cancelled', 'voided')), 0)
		  FROM invoices i
		 WHERE i.tenant_id = $1::uuid AND i.company_id = $2 AND i.id = $3`,
		p.company.tenantID, p.company.companyID, invoiceID).Scan(&customerID, &customerName, &currency, &total, &credited); err != nil {
		return nil, fmt.Errorf("load invoice of %s: %w", ev.ChargeObjectID, err)
	}
	if !strings.EqualFold(currency, ev.Currency) {
		return nil, fmt.Errorf("refund %s is in %s but its charge was booked in %s", ev.StripeObjectID, ev.Currency, currency)
	}
	refund := minorToAmount(ev.AmountMinor, ev.Currency)
	decimals := money.Decimals(ev.Currency)
	if money.Round(credited+refund, decimals) > money.Round(total, decimals) {
		return nil, fmt.Errorf("refund %s of %v is more than the %v left on its charge", ev.StripeObjectID, refund, money.Round(total-credited, decimals))
	}
	live, paid, err := p.livePayments(ctx, q, invoiceID)
	if err != nil {
		return nil, err
	}
	for _, id := range live {
		if _, err := p.finance.VoidPaymentAccounting(ctx, financetypes.VoidPaymentAccountingRequest{
			PaymentID: id, TenantID: p.company.tenantID, CompanyID: p.company.companyID,
			Reason: "Stripe refund " + ev.StripeObjectID,
		}); err != nil {
			return nil, fmt.Errorf("void receipt %s for refund %s: %w", id, ev.StripeObjectID, err)
		}
	}
	description := strings.TrimSpace(ev.Description)
	if description == "" {
		description = "Linear Learn refund"
	}
	note, err := p.invoices.Create(ctx, map[string]any{
		"invoice_type":        "credit_note",
		"status":              "sent",
		"credited_invoice_id": invoiceID,
		"customer_id":         customerID,
		"customer_name":       customerName,
		"customer_email":      ev.CustomerEmail,
		"invoice_date":        ev.OccurredAt,
		"issued_at":           ev.OccurredAt,
		"currency":            ev.Currency,
		"reference":           ev.StripeObjectID,
		"notes":               "Linear Learn · Stripe refund " + ev.StripeObjectID + " of " + ev.ChargeObjectID,
		"external_source":     PlatformRevenueSource,
		"external_ref":        refundRef,
		"items": []map[string]any{{
			"description":  description,
			"product_name": description,
			"quantity":     1,
			"unit_price":   refund,
		}},
	})
	if err != nil {
		return nil, fmt.Errorf("book credit note for %s: %w", ev.StripeObjectID, err)
	}
	out.InvoiceID, out.InvoiceNumber = crud.Stringify(note["id"]), crud.Stringify(note["invoice_number"])
	if !sameMinor(conv.ToFloat64(note["total"]), ev.AmountMinor, ev.Currency) {
		return nil, fmt.Errorf("book credit note for %s: the company's pricing makes its total %v, not the %v refunded (set the company's prices to include tax)",
			ev.StripeObjectID, note["total"], refund)
	}
	if err := p.applyCredit(ctx, q, out.InvoiceID, invoiceID, refund, ev.StripeObjectID); err != nil {
		return nil, err
	}
	if kept := money.Round(paid-refund, decimals); kept > 0 {
		if _, err := p.receive(ctx, invoiceID, customerID, kept, ev.Currency, ev.OccurredAt, ev.ChargeObjectID); err != nil {
			return nil, fmt.Errorf("receive %s net of refund %s: %w", ev.ChargeObjectID, ev.StripeObjectID, err)
		}
	}
	return out, nil
}

// applyCredit applies the credit note to the invoice it credits unless
// finance's own settlement already did.
func (p *platformPoster) applyCredit(ctx context.Context, q pgx.Tx, noteID, invoiceID string, amount float64, refundID string) error {
	var applied float64
	if err := q.QueryRow(ctx, `
		SELECT COALESCE(total, 0) - COALESCE(balance_due, 0) FROM invoices
		 WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3`,
		p.company.tenantID, p.company.companyID, noteID).Scan(&applied); err != nil {
		return fmt.Errorf("load credit note %s: %w", noteID, err)
	}
	open := amount - applied
	if open <= 0.000001 {
		return nil
	}
	if _, err := p.finance.ApplyCreditNote(ctx, financetypes.ApplyCreditNoteRequest{
		CreditNoteID: noteID, InvoiceID: invoiceID, Amount: open, IdempotencyKey: "platform-refund:" + refundID,
	}); err != nil {
		return fmt.Errorf("apply credit note for %s: %w", refundID, err)
	}
	return nil
}

func (p *platformPoster) receive(ctx context.Context, invoiceID, customerID string, amount float64, currency string, paidAt time.Time, stripeID string) (string, error) {
	payment, err := p.payments.Create(ctx, map[string]any{
		"payment_type":     "receipt",
		"reference_type":   "invoice",
		"reference_id":     invoiceID,
		"customer_id":      customerID,
		"amount":           amount,
		"currency":         currency,
		"status":           "completed",
		"payment_method":   "card",
		"paid_at":          paidAt,
		"reference_number": stripeID,
		"raw_payload":      map[string]any{"source": PlatformRevenueSource, "stripe_object_id": stripeID},
	})
	if err != nil {
		return "", err
	}
	return crud.Stringify(payment["id"]), nil
}

// externalInvoice finds the document booked for a Stripe id, deleted ones
// included: one an operator removed stays removed.
func (p *platformPoster) externalInvoice(ctx context.Context, q pgx.Tx, stripeID string) (string, string, bool, error) {
	var id, number string
	err := q.QueryRow(ctx, `
		SELECT id, COALESCE(invoice_number, '') FROM invoices
		 WHERE tenant_id = $1::uuid AND company_id = $2 AND external_source = $3 AND external_ref = $4`,
		p.company.tenantID, p.company.companyID, PlatformRevenueSource, stripeID).Scan(&id, &number)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("find booking of %s: %w", stripeID, err)
	}
	return id, number, true, nil
}

func (p *platformPoster) livePayments(ctx context.Context, q pgx.Tx, invoiceID string) ([]string, float64, error) {
	rows, err := q.Query(ctx, `
		SELECT id, amount FROM payments
		 WHERE tenant_id = $1::uuid AND company_id = $2
		   AND reference_type = 'invoice' AND reference_id = $3
		   AND deleted_at IS NULL AND voided_at IS NULL AND NOT COALESCE(voided, false)
		   AND status = 'completed' AND direction = 'in'
		 ORDER BY created_at, id`, p.company.tenantID, p.company.companyID, invoiceID)
	if err != nil {
		return nil, 0, fmt.Errorf("list receipts of %s: %w", invoiceID, err)
	}
	defer rows.Close()
	var ids []string
	var paid float64
	for rows.Next() {
		var id string
		var amount float64
		if err := rows.Scan(&id, &amount); err != nil {
			return nil, 0, err
		}
		ids = append(ids, id)
		paid += amount
	}
	return ids, paid, rows.Err()
}

func (p *platformPoster) firstLivePayment(ctx context.Context, q pgx.Tx, invoiceID string) (string, error) {
	ids, _, err := p.livePayments(ctx, q, invoiceID)
	if err != nil || len(ids) == 0 {
		return "", err
	}
	return ids[len(ids)-1], nil
}

// customerFor finds the company's customer with the email, or creates one
// linked to the member's account in the tenant when it has one that no other
// customer holds.
func (p *platformPoster) customerFor(ctx context.Context, q pgx.Tx, r *Runtime, ev PlatformRevenueEvent) (string, string, error) {
	if ev.CustomerEmail != "" {
		var id, name string
		err := q.QueryRow(ctx, `
			SELECT id, full_name FROM customers
			 WHERE tenant_id = $1::uuid AND company_id = $2 AND lower(email) = $3 AND deleted_at IS NULL
			 ORDER BY created_at, id
			 LIMIT 1`, p.company.tenantID, p.company.companyID, ev.CustomerEmail).Scan(&id, &name)
		if err == nil {
			return id, name, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", "", fmt.Errorf("find customer: %w", err)
		}
	}
	name := strings.TrimSpace(ev.CustomerName)
	if name == "" {
		name = ev.CustomerEmail
	}
	if name == "" {
		name = "Linear Learn customer"
	}
	data := map[string]any{
		"full_name": name,
		"notes":     "Linear Learn member",
		"tags":      []string{"web"},
	}
	if ev.CustomerEmail != "" {
		data["email"] = ev.CustomerEmail
	}
	if userID, err := p.linkableMemberUser(ctx, q, ev.ProfileID); err != nil {
		return "", "", err
	} else if userID != "" {
		data["user_id"] = userID
	}
	created, err := p.customers.Create(ctx, data)
	if err != nil {
		return "", "", fmt.Errorf("create customer: %w", err)
	}
	return crud.Stringify(created["id"]), name, nil
}

func (p *platformPoster) linkableMemberUser(ctx context.Context, q pgx.Tx, profileID string) (string, error) {
	if _, err := uuid.Parse(strings.TrimSpace(profileID)); err != nil {
		return "", nil
	}
	var userID string
	err := q.QueryRow(ctx, `
		SELECT u.id FROM users u
		 WHERE u.tenant_id = $1::uuid AND u.pad_profile_id = $2::uuid AND u.deleted_at IS NULL
		   AND NOT EXISTS (SELECT 1 FROM customers c WHERE c.user_id = u.id AND c.deleted_at IS NULL)
		 ORDER BY u.created_at, u.id
		 LIMIT 1`, p.company.tenantID, strings.TrimSpace(profileID)).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find member account: %w", err)
	}
	return userID, nil
}

func minorToAmount(minor int64, currency string) float64 {
	return decimal.New(minor, -int32(money.Decimals(currency))).InexactFloat64()
}

func sameMinor(amount float64, minor int64, currency string) bool {
	scaled := amount * math.Pow10(money.Decimals(currency))
	return math.Abs(scaled-float64(minor)) < 0.5
}
