package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// QuotationExpirer expires the scoped company's sent quotations whose
// valid-until day has passed.
type QuotationExpirer interface {
	ExpireQuotations(ctx context.Context, ids []string) (int, error)
}

// QuotationExpiryJob moves sent quotations past their valid-until day to
// expired, so the quotation list stops offering them to accept and workflows
// can follow up on quotation.expired. It finds candidates in one cross-tenant
// query and expires each company's in its own tenant scope.
type QuotationExpiryJob struct {
	candidates    func(ctx context.Context, after quotationExpiryCandidate) ([]quotationExpiryCandidate, error)
	expirer       QuotationExpirer
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	now           func() time.Time
}

type quotationExpiryCandidate struct {
	TenantID, CompanyID, ID, Timezone string
	ValidUntil                        time.Time
}

const quotationExpiryPageSize = 2000

// Candidates are sent quotations whose valid-until instant is behind us by
// any timezone's reckoning; the job decides each by its company's calendar.
const quotationExpiryCandidatesSQL = `
SELECT q.tenant_id::text, q.company_id::text, q.id::text, COALESCE(c.timezone, ''), q.valid_until
FROM quotations q
JOIN companies c ON c.id = q.company_id AND c.tenant_id = q.tenant_id
WHERE q.status = 'sent' AND q.deleted_at IS NULL AND q.valid_until IS NOT NULL
  AND q.valid_until < now()
  AND ($1::text = '' OR (q.tenant_id::text, q.company_id::text, q.id::text) > ($1, $2, $3))
ORDER BY 1, 2, 3
LIMIT $4`

// NewQuotationExpiryJob builds the job. pluginEnabled, when set, skips
// tenants without the sales plugin.
func NewQuotationExpiryJob(pool db.Pool, expirer QuotationExpirer, pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool) *QuotationExpiryJob {
	return &QuotationExpiryJob{
		expirer:       expirer,
		pluginEnabled: pluginEnabled,
		now:           time.Now,
		candidates: func(ctx context.Context, after quotationExpiryCandidate) ([]quotationExpiryCandidate, error) {
			if pool == nil {
				return nil, nil
			}
			rows, err := pool.Query(tenant.BypassContext(ctx), quotationExpiryCandidatesSQL,
				after.TenantID, after.CompanyID, after.ID, quotationExpiryPageSize)
			if err != nil {
				return nil, fmt.Errorf("list quotations to expire: %w", err)
			}
			defer rows.Close()
			var out []quotationExpiryCandidate
			for rows.Next() {
				var c quotationExpiryCandidate
				if err := rows.Scan(&c.TenantID, &c.CompanyID, &c.ID, &c.Timezone, &c.ValidUntil); err != nil {
					return nil, err
				}
				out = append(out, c)
			}
			return out, rows.Err()
		},
	}
}

// quotationPastValidity reports whether the quotation's valid-until day is
// before today in the company's timezone. A date picked as a calendar day is
// stored as that day's UTC midnight and is read as that day.
func quotationPastValidity(validUntil time.Time, timezone string, now time.Time) bool {
	loc, err := time.LoadLocation(strings.TrimSpace(timezone))
	if err != nil || strings.TrimSpace(timezone) == "" {
		loc = time.UTC
	}
	u := validUntil.UTC()
	day := u
	if u.Hour() != 0 || u.Minute() != 0 || u.Second() != 0 || u.Nanosecond() != 0 {
		local := validUntil.In(loc)
		day = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	}
	today := now.In(loc)
	return day.Before(time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC))
}

// RunOnce expires every company's lapsed quotations and returns how many.
func (j *QuotationExpiryJob) RunOnce(ctx context.Context) (int, error) {
	if j == nil || j.expirer == nil {
		return 0, nil
	}
	now := j.now()
	enabled := map[string]bool{}
	var after quotationExpiryCandidate
	expired := 0
	for {
		candidates, err := j.candidates(ctx, after)
		if err != nil {
			return expired, err
		}
		expired += j.expirePage(ctx, candidates, now, enabled)
		if len(candidates) < quotationExpiryPageSize {
			return expired, nil
		}
		after = candidates[len(candidates)-1]
	}
}

func (j *QuotationExpiryJob) expirePage(ctx context.Context, candidates []quotationExpiryCandidate, now time.Time, enabled map[string]bool) int {
	byScope := map[[2]string][]string{}
	var order [][2]string
	for _, c := range candidates {
		if !quotationPastValidity(c.ValidUntil, c.Timezone, now) {
			continue
		}
		key := [2]string{c.TenantID, c.CompanyID}
		if _, seen := byScope[key]; !seen {
			order = append(order, key)
		}
		byScope[key] = append(byScope[key], c.ID)
	}
	expired := 0
	for _, sc := range order {
		if j.pluginEnabled != nil {
			on, known := enabled[sc[0]]
			if !known {
				on = j.pluginEnabled(ctx, sc[0], "sales")
				enabled[sc[0]] = on
			}
			if !on {
				continue
			}
		}
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: sc[0], CompanyID: sc[1]})
		n, err := j.expirer.ExpireQuotations(scoped, byScope[sc])
		expired += n
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "sales.quotation_expiry.scope_failed",
				logging.ErrorAttr(err), slog.String("tenant_id", sc[0]), slog.String("company_id", sc[1]))
		}
	}
	return expired
}

// ExpireQuotations rechecks each listed quotation under its row lock before
// marking it expired and publishing quotation.expired.
func (s *DefaultService) ExpireQuotations(ctx context.Context, ids []string) (int, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return 0, err
	}
	company, err := s.Repo().Get(ctx, "Company", resolved.CompanyID)
	if err != nil && !apperr.IsNotFound(err) {
		return 0, fmt.Errorf("load quotation company: %w", err)
	}
	timezone := conv.AsString(company["timezone"])
	now := s.deps.Now(ctx)
	expired := 0
	var firstErr error
	for _, id := range ids {
		moved := false
		err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
			port := s.Repo()
			locked, _, err := port.ListForUpdate(txCtx, entityQuotation, map[string]any{
				"id": id, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
			}, 1, 0)
			if err != nil || len(locked) == 0 {
				return err
			}
			row := locked[0]
			if strings.ToLower(conv.AsString(row["status"])) != "sent" {
				return nil
			}
			validUntil := conv.ToTime(row["valid_until"])
			if validUntil.IsZero() || !quotationPastValidity(validUntil, timezone, now) {
				return nil
			}
			updated, err := port.Update(txCtx, entityQuotation, id, map[string]any{"status": "expired", "updated_at": now.UTC()})
			if err != nil {
				return err
			}
			if err := crud.PublishStatusChange(txCtx, entityQuotation, id, row, updated); err != nil {
				return err
			}
			moved = true
			return nil
		})
		if err == nil && moved {
			expired++
		}
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("expire quotation %s: %w", id, err)
		}
	}
	return expired, firstErr
}
