package domain

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// FiscalPeriodManager checks whether a posting date falls in an open period.
type FiscalPeriodManager struct {
	repo plugincaps.CRUDPort
}

func NewFiscalPeriodManager(repo plugincaps.CRUDPort) *FiscalPeriodManager {
	return &FiscalPeriodManager{repo: repo}
}

// ValidatePostingPeriod checks whether a given date falls within an open fiscal period.
func (m *FiscalPeriodManager) ValidatePostingPeriod(
	ctx context.Context,
	payload map[string]any,
) (map[string]any, error) {
	resolved, err := tenant.ResolveFromPayload(ctx, payload)
	if err != nil {
		return nil, err
	}
	postingDate := crud.Stringify(payload["posting_date"])
	if postingDate == "" {
		postingDate = time.Now().Format(time.RFC3339)
	}

	// Scan every period: a single 100-row page silently missed older or newer
	// periods once a company accumulated them, and an unseen closed period
	// then read as "no period defined" and allowed the posting.
	periodFilters := pagination.SkipTotal(map[string]any{
		"tenant_id":  resolved.TenantID,
		"company_id": resolved.CompanyID,
	})
	periods, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, listErr := m.repo.List(ctx, "FiscalPeriod", periodFilters, limit, offset)
		return page, listErr
	})
	if err != nil {
		return nil, fmt.Errorf("list fiscal periods: %w", err)
	}

	postDay, err := postingCalendarDate(postingDate, m.companyLocation(ctx, resolved.CompanyID))
	if err != nil {
		return nil, err
	}

	// Compare calendar dates, not instants: period bounds are DATE columns and
	// may come back as midnight RFC3339 timestamps, which made any posting
	// after 00:00 on a period's last day fall outside it.
	//
	// "closed" is a soft close: only a finance admin may still post into it
	// (override_allowed). "locked" is final: nobody posts into it, and it acts
	// as a lock date for uncovered dates on or before its end.
	var openMatch, closedMatch map[string]any
	latestClosedEnd, latestLockedEnd := "", ""
	for _, p := range periods {
		status := strings.ToLower(strings.TrimSpace(crud.Stringify(p["status"])))
		isLocked := status == "locked"
		isClosed := status == "closed" || isLocked
		start := periodBoundDate(p["start_date"])
		end := periodBoundDate(p["end_date"])
		if isClosed && end != "" && end > latestClosedEnd {
			latestClosedEnd = end
		}
		if isLocked && end != "" && end > latestLockedEnd {
			latestLockedEnd = end
		}
		if start == "" || end == "" || postDay < start || postDay > end {
			continue
		}
		// Overlapping periods (an open year and a closed month): any closed or
		// locked period covering the date blocks it, whatever the row order.
		if isLocked {
			return blockedPostingResult(p, "posting date falls in a locked fiscal period", false), nil
		}
		if isClosed {
			if closedMatch == nil {
				closedMatch = p
			}
			continue
		}
		if openMatch == nil {
			openMatch = p
		}
	}
	if closedMatch != nil {
		return blockedPostingResult(closedMatch, "posting date falls in a closed fiscal period", true), nil
	}
	if openMatch != nil {
		return map[string]any{
			"allowed":       true,
			"period_id":     crud.Stringify(openMatch["id"]),
			"period_name":   crud.Stringify(openMatch["name"]),
			"period_status": crud.Stringify(openMatch["status"]),
		}, nil
	}
	// A date in a gap between, or before, closed periods would otherwise slip
	// past period control; dates after every closed period (a year not set up
	// yet) stay postable.
	if latestClosedEnd != "" && postDay <= latestClosedEnd {
		return map[string]any{
			"allowed":          false,
			"override_allowed": latestLockedEnd == "" || postDay > latestLockedEnd,
			"reason":           "posting date is not covered by an open fiscal period",
		}, nil
	}

	return map[string]any{
		"allowed": true,
		"reason":  "no fiscal period defined for this date",
	}, nil
}

func blockedPostingResult(p map[string]any, reason string, overrideAllowed bool) map[string]any {
	return map[string]any{
		"allowed":          false,
		"override_allowed": overrideAllowed,
		"reason":           reason,
		"period_id":        crud.Stringify(p["id"]),
		"period_name":      crud.Stringify(p["name"]),
		"period_status":    crud.Stringify(p["status"]),
	}
}

// companyLocation returns the company's configured timezone, UTC when unset or
// unreadable.
func (m *FiscalPeriodManager) companyLocation(ctx context.Context, companyID string) *time.Location {
	if m.repo == nil || strings.TrimSpace(companyID) == "" {
		return time.UTC
	}
	company, err := m.repo.Get(ctx, "Company", companyID)
	if err != nil || company == nil {
		return time.UTC
	}
	name := strings.TrimSpace(crud.Stringify(company["timezone"]))
	if name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// postingCalendarDate returns the YYYY-MM-DD calendar date of a posting in the
// company timezone. Date-only input is already a calendar date.
func postingCalendarDate(raw string, loc *time.Location) (string, error) {
	raw = strings.TrimSpace(raw)
	if d, err := time.Parse("2006-01-02", raw); err == nil {
		return d.Format("2006-01-02"), nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return "", apperr.Validation("invalid posting_date format")
	}
	if loc == nil {
		loc = time.UTC
	}
	return t.In(loc).Format("2006-01-02"), nil
}

// periodBoundDate normalises a fiscal period bound (DATE column as string,
// RFC3339 midnight or time.Time) to YYYY-MM-DD.
func periodBoundDate(v any) string {
	switch t := v.(type) {
	case time.Time:
		if t.IsZero() {
			return ""
		}
		return t.UTC().Format("2006-01-02")
	case *time.Time:
		if t == nil || t.IsZero() {
			return ""
		}
		return t.UTC().Format("2006-01-02")
	}
	s := strings.TrimSpace(crud.Stringify(v))
	if len(s) < 10 {
		return ""
	}
	if _, err := time.Parse("2006-01-02", s[:10]); err != nil {
		return ""
	}
	return s[:10]
}
