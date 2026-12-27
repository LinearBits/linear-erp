package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/stockpost"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RefusedStockPosting is an invoice's stock movement that finance deferred
// while inventory was unreachable (stockpost) and inventory then refused until
// the outbox gave up on it: the invoice stands, its stock did not move. The
// outbox keeps it in its dead-letter table; the company sees, retries or
// dismisses it here.
type RefusedStockPosting struct {
	ID            string    `json:"id"`
	InvoiceID     string    `json:"invoice_id"`
	InvoiceNumber string    `json:"invoice_number,omitempty"`
	Operation     string    `json:"operation"`
	Reason        string    `json:"reason"`
	FailedAt      time.Time `json:"failed_at"`
	// Lines are those whose units a retry can name (see RefusedStockLine).
	Lines []RefusedStockLine `json:"lines,omitempty"`
}

const refusedStockColumns = `id::text, COALESCE(entity_id, ''), COALESCE(payload_json->>'op', ''),
	COALESCE(payload_json->'document'->>'invoice_number', ''), COALESCE(failure_reason, ''), failed_at, payload_json`

const refusedStockScope = `event_type = $1 AND acknowledged_at IS NULL AND tenant_id = $2::uuid AND company_id = $3`

// ListRefusedStockPostings lists the company's open refused stock postings, newest first.
func (s *DefaultService) ListRefusedStockPostings(ctx context.Context, _ types.ListRefusedStockPostingsRequest) ([]RefusedStockPosting, error) {
	scope, err := refusedStockTenant(ctx)
	if err != nil {
		return nil, err
	}
	q := s.querier(ctx)
	if q == nil {
		return []RefusedStockPosting{}, nil
	}
	rows, err := q.Query(ctx, `SELECT `+refusedStockColumns+` FROM event_outbox_dead WHERE `+refusedStockScope+`
		ORDER BY failed_at DESC LIMIT 200`, string(stockpost.EventInvoiceStockRequested), scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RefusedStockPosting{}
	var documents []map[string]any
	for rows.Next() {
		posting, payload, err := scanRefusedStock(rows)
		if err != nil {
			return nil, err
		}
		document, _ := payload["document"].(map[string]any)
		out, documents = append(out, posting), append(documents, document)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if err := s.addTrackedLines(ctx, scope, out, documents); err != nil {
		return nil, err
	}
	return out, nil
}

// RetryRefusedStockPosting moves the invoice's stock now, in one transaction
// with closing the posting; a refusal leaves it open with the reason. Goods
// tracked by serial number or batch move as the units the request names.
func (s *DefaultService) RetryRefusedStockPosting(ctx context.Context, req types.RefusedStockPostingRequest) (*RefusedStockPosting, error) {
	return s.closeRefusedStock(ctx, req, true)
}

// DismissRefusedStockPosting closes the posting without moving stock, for
// stock already put right by hand.
func (s *DefaultService) DismissRefusedStockPosting(ctx context.Context, req types.RefusedStockPostingRequest) (*RefusedStockPosting, error) {
	return s.closeRefusedStock(ctx, req, false)
}

func (s *DefaultService) closeRefusedStock(ctx context.Context, req types.RefusedStockPostingRequest, apply bool) (*RefusedStockPosting, error) {
	scope, err := refusedStockTenant(ctx)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	if s.deps.TxMgr == nil {
		return nil, apperr.Internal("refused stock postings need a transaction manager", nil)
	}
	var closed RefusedStockPosting
	err = s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		tx := s.querier(txCtx)
		if tx == nil {
			return apperr.Internal("refused stock postings need the database", nil)
		}
		posting, payload, err := scanRefusedStock(tx.QueryRow(txCtx, `SELECT `+refusedStockColumns+`
			FROM event_outbox_dead WHERE id::text = $4 AND `+refusedStockScope+` FOR UPDATE`,
			string(stockpost.EventInvoiceStockRequested), scope.TenantID, scope.CompanyID, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("RefusedStockPosting", id)
		}
		if err != nil {
			return err
		}
		if apply {
			if err := s.nameRefusedUnits(txCtx, scope, posting, payload, req); err != nil {
				return err
			}
			ev := events.Event{
				Type: stockpost.EventInvoiceStockRequested, TenantID: scope.TenantID,
				CompanyID: scope.CompanyID, EntityID: posting.InvoiceID, Payload: payload,
			}
			if err := stockpost.ApplyInvoiceStock(txCtx, plugincaps.InvoiceStockPort(s), ev); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(txCtx, `UPDATE event_outbox_dead SET acknowledged_at = now() WHERE id::text = $1`, id); err != nil {
			return err
		}
		if !apply && s.deps.Audit != nil {
			s.deps.Audit.Write(txCtx, "Invoice", posting.InvoiceID, "dismiss_refused_stock", map[string]any{
				"operation": posting.Operation, "refused_because": posting.Reason, "failed_at": posting.FailedAt,
			})
		}
		closed = posting
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &closed, nil
}

func refusedStockTenant(ctx context.Context) (tenant.Scope, error) {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.CompanyID) == "" {
		return scope, apperr.Validation("a company is required")
	}
	return scope, nil
}

func (s *DefaultService) querier(ctx context.Context) db.DBTX {
	if tx := db.TxFromContext(ctx); tx != nil {
		return tx
	}
	if s.deps.DB == nil {
		return nil
	}
	return s.deps.DB
}

func scanRefusedStock(row pgx.Row) (RefusedStockPosting, map[string]any, error) {
	var posting RefusedStockPosting
	var raw []byte
	if err := row.Scan(&posting.ID, &posting.InvoiceID, &posting.Operation, &posting.InvoiceNumber,
		&posting.Reason, &posting.FailedAt, &raw); err != nil {
		return posting, nil, err
	}
	var payload map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &payload); err != nil {
			return posting, nil, err
		}
	}
	return posting, payload, nil
}
