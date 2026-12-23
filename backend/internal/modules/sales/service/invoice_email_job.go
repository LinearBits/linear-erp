package service

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	salesrepo "github.com/LinearBits/linear-erp/internal/modules/sales/repository"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// InvoiceEmailQueue takes requests to email an issued invoice
// (plugincaps.CapInvoiceEmails).
type InvoiceEmailQueue struct{ emails *salesrepo.InvoiceEmails }

// NewInvoiceEmailQueue builds the queue over the database.
func NewInvoiceEmailQueue(pool db.Pool, txMgr db.TxManager) *InvoiceEmailQueue {
	return &InvoiceEmailQueue{emails: salesrepo.NewInvoiceEmails(pool, txMgr)}
}

// QueueInvoiceEmail implements [plugincaps.InvoiceEmailPort].
func (q *InvoiceEmailQueue) QueueInvoiceEmail(ctx context.Context, req plugincaps.InvoiceEmailRequest) error {
	if q.emails == nil {
		return nil
	}
	return q.emails.Queue(ctx, req.InvoiceID, req.NotifyUserID)
}

// QueuedInvoiceSender emails one company's queued invoices.
type QueuedInvoiceSender interface {
	SendQueuedInvoice(ctx context.Context, invoiceID string) error
	GiveUpCutOffInvoice(ctx context.Context, invoiceID string) error
}

// invoiceEmailsPerRun is how many emails one run looks at; the next one, a
// minute later, goes on from there.
const invoiceEmailsPerRun = 200

// A company that is closed or suspended keeps its emails waiting.
const dueInvoiceEmails = `
FROM invoice_emails e
JOIN tenants t ON t.id = e.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true)
JOIN companies c ON c.id = e.company_id AND c.tenant_id = e.tenant_id
  AND c.deleted_at IS NULL AND COALESCE(c.is_active, true)
WHERE ((e.state = 'queued' AND e.next_attempt_at <= now())
   OR (e.state = 'sending' AND e.updated_at <= now() - make_interval(secs => $1)))`

const (
	dueInvoiceEmailCompaniesSQL = `SELECT DISTINCT e.tenant_id::text, e.company_id` + dueInvoiceEmails
	dueInvoiceEmailsSQL         = `SELECT e.tenant_id::text, e.company_id, e.invoice_id, e.state = 'sending'` + dueInvoiceEmails + `
  AND e.tenant_id::text || '/' || e.company_id <> ALL($3::text[])
ORDER BY e.next_attempt_at, e.id
LIMIT $2`
)

// SendQueuedInvoices emails every company's queued invoices that are due, each
// in its own company's scope. enabled, when set, skips companies without sales.
// One that fails does not stop the others.
func SendQueuedInvoices(ctx context.Context, pool db.Pool, sender QueuedInvoiceSender, enabled func(ctx context.Context, tenantID, pluginID string) bool) error {
	type due struct {
		scope     tenant.Scope
		invoiceID string
		cutOff    bool
	}
	// Companies without sales are left out of the list: what they have waiting
	// would fill it and hold up everybody else's.
	off := []string{}
	if enabled != nil {
		rows, err := pool.Query(tenant.BypassContext(ctx), dueInvoiceEmailCompaniesSQL, invoiceEmailStale.Seconds())
		if err != nil {
			return fmt.Errorf("list companies with queued invoice emails: %w", err)
		}
		companies, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ TenantID, CompanyID string }])
		if err != nil {
			return fmt.Errorf("list companies with queued invoice emails: %w", err)
		}
		for _, c := range companies {
			if !pluginkit.CompanyHasApps(ctx, enabled, c.TenantID, c.CompanyID, "sales") {
				off = append(off, c.TenantID+"/"+c.CompanyID)
			}
		}
	}
	rows, err := pool.Query(tenant.BypassContext(ctx), dueInvoiceEmailsSQL, invoiceEmailStale.Seconds(), invoiceEmailsPerRun, off)
	if err != nil {
		return fmt.Errorf("list queued invoice emails: %w", err)
	}
	var list []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.scope.TenantID, &d.scope.CompanyID, &d.invoiceID, &d.cutOff); err != nil {
			rows.Close()
			return err
		}
		list = append(list, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, d := range list {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		send := sender.SendQueuedInvoice
		if d.cutOff {
			send = sender.GiveUpCutOffInvoice
		}
		if err := send(tenant.WithScope(ctx, d.scope), d.invoiceID); err != nil {
			logging.InfraEvent(ctx, slog.LevelError, "sales.invoice_email.failed", logging.ErrorAttr(err),
				slog.String("tenant_id", d.scope.TenantID), slog.String("company_id", d.scope.CompanyID), slog.String("invoice_id", d.invoiceID))
		}
	}
	return nil
}
