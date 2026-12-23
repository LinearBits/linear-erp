package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// parseReportDate parses a report bound. dateOnly is true for YYYY-MM-DD,
// which denotes a whole calendar day in the company's timezone.
func parseReportDate(v string) (t time.Time, dateOnly bool, err error) {
	v = strings.TrimSpace(v)
	if t, err = time.Parse(time.DateOnly, v); err == nil {
		return t, true, nil
	}
	t, err = time.Parse(time.RFC3339, v)
	return t, false, err
}

// companyLocation returns the company's configured timezone, UTC when unset or
// unreadable.
func (s *DefaultReportService) companyLocation(ctx context.Context, companyID string) *time.Location {
	if s.repo == nil || strings.TrimSpace(companyID) == "" {
		return time.UTC
	}
	company, err := s.repo.Get(ctx, "Company", companyID)
	if err != nil || company == nil {
		return time.UTC
	}
	return validitywindow.Location(crud.Stringify(company["timezone"]))
}

// dayStart is the first instant covered by a from-bound.
func dayStart(v string, loc *time.Location) (time.Time, bool) {
	t, dateOnly, err := parseReportDate(v)
	if err != nil {
		return time.Time{}, false
	}
	if dateOnly {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc), true
	}
	return t, true
}

// dayEnd is the last instant covered by a to-bound: the whole day for a
// date-only bound (inclusive, to Postgres microsecond precision), the instant
// itself otherwise.
func dayEnd(v string, loc *time.Location) (time.Time, bool) {
	t, dateOnly, err := parseReportDate(v)
	if err != nil {
		return time.Time{}, false
	}
	if dateOnly {
		return time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc).Add(-time.Microsecond), true
	}
	return t, true
}

// timestampRange is a filter over a timestamptz column covering the report
// window in the company's timezone, or nil when no bound is set.
func (s *DefaultReportService) timestampRange(ctx context.Context, companyID, dateFrom, dateTo string) map[string]any {
	if dateFrom == "" && dateTo == "" {
		return nil
	}
	loc := s.companyLocation(ctx, companyID)
	rng := map[string]any{}
	if from, ok := dayStart(dateFrom, loc); ok {
		rng["$gte"] = from.UTC().Format(time.RFC3339Nano)
	}
	if to, ok := dayEnd(dateTo, loc); ok {
		rng["$lte"] = to.UTC().Format(time.RFC3339Nano)
	}
	if len(rng) == 0 {
		return nil
	}
	return rng
}

// documentDateRange is a filter over a document-date column (invoice_date)
// padded by a day on each side: date pickers store a calendar date at
// midnight UTC, which can lie just outside the company-timezone window.
// Rows are then kept with inReportWindow.
func (s *DefaultReportService) documentDateRange(ctx context.Context, companyID, dateFrom, dateTo string) map[string]any {
	loc := s.companyLocation(ctx, companyID)
	rng := map[string]any{}
	if from, ok := dayStart(dateFrom, loc); ok {
		rng["$gte"] = from.Add(-24 * time.Hour).UTC().Format(time.RFC3339Nano)
	}
	if to, ok := dayEnd(dateTo, loc); ok {
		rng["$lte"] = to.Add(24 * time.Hour).UTC().Format(time.RFC3339Nano)
	}
	if len(rng) == 0 {
		return nil
	}
	return rng
}

// inReportWindow reports whether a document dated t is in the report window:
// by calendar date (documentDay) for date-only bounds, by instant otherwise.
func inReportWindow(t time.Time, dateFrom, dateTo string, loc *time.Location) bool {
	if from, dateOnly, err := parseReportDate(dateFrom); err == nil {
		if (dateOnly && companyday.OfDocument(t, loc).Before(from)) || (!dateOnly && t.Before(from)) {
			return false
		}
	}
	if to, dateOnly, err := parseReportDate(dateTo); err == nil {
		if (dateOnly && companyday.OfDocument(t, loc).After(to)) || (!dateOnly && t.After(to)) {
			return false
		}
	}
	return true
}

// rowTime reads a timestamp or date column value.
func rowTime(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		return t, !t.IsZero()
	case *time.Time:
		if t == nil || t.IsZero() {
			return time.Time{}, false
		}
		return *t, true
	}
	s := strings.TrimSpace(crud.Stringify(v))
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999-07:00", time.DateOnly} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
