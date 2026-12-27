// Package companyday answers "what day is it" for a company. Business dates
// (an end-of-day snapshot, a termination date, a document's issue date, an
// overdue cut-off) follow the company's calendar, not UTC or the server's.
package companyday

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// CompanyReader reads a Company row (plugincaps.CRUDPort satisfies it).
type CompanyReader interface {
	Get(ctx context.Context, entity string, id string) (map[string]any, error)
}

// LocationNamed loads an IANA timezone name, UTC when empty or unknown.
func LocationNamed(name string) *time.Location {
	name = strings.TrimSpace(name)
	if name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// Location is the company's timezone, UTC when it has none or it cannot be read.
func Location(ctx context.Context, reader CompanyReader, companyID string) *time.Location {
	if reader == nil || strings.TrimSpace(companyID) == "" {
		return time.UTC
	}
	company, err := reader.Get(ctx, "Company", companyID)
	if err != nil {
		slog.WarnContext(ctx, "company time zone unreadable; the day is taken in UTC", "company_id", companyID, "error", err)
	}
	if err != nil || company == nil {
		return time.UTC
	}
	return LocationNamed(conv.AsString(company["timezone"]))
}

// Date is t's calendar date in loc, as the UTC midnight a DATE column reads
// and writes.
func Date(t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// OfDocument is the calendar date of a document's date. Date pickers store a
// calendar date as midnight UTC, which is taken as that date as it is.
func OfDocument(t time.Time, loc *time.Location) time.Time {
	if u := t.UTC(); u.Hour() == 0 && u.Minute() == 0 && u.Second() == 0 && u.Nanosecond() == 0 {
		return u
	}
	return Date(t, loc)
}

// Today is now's calendar date for the company (see Date).
func Today(ctx context.Context, reader CompanyReader, companyID string, now time.Time) time.Time {
	return Date(now, Location(ctx, reader, companyID))
}

// TodayString is Today as YYYY-MM-DD.
func TodayString(ctx context.Context, reader CompanyReader, companyID string, now time.Time) string {
	return Today(ctx, reader, companyID, now).Format(time.DateOnly)
}

// Over reports whether a calendar day (a DATE column: a time, or text that
// starts YYYY-MM-DD) is before today. No day, or one that cannot be read, is
// never over.
func Over(day any, today time.Time) bool {
	d := Date(conv.ToTime(day), time.UTC)
	return !conv.ToTime(day).IsZero() && d.Before(Date(today, time.UTC))
}

// End is the instant a calendar day ends for a company in loc.
func End(day time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := day.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, loc)
}
