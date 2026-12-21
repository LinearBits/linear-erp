package service

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// companyLocation returns the company's configured timezone, UTC when unset or
// unknown, so day/month windows and buckets follow the company's calendar.
func companyLocation(ctx context.Context, repo plugincaps.CRUDPort, companyID string) *time.Location {
	if repo == nil {
		return time.UTC
	}
	return companyday.Location(ctx, companyCachingCRUD{repo}, companyID)
}

// companyFiscalDate is today's calendar date in the company timezone, stored
// at noon UTC so the date does not shift when another zone reads it.
func companyFiscalDate(ctx context.Context, repo plugincaps.CRUDPort, companyID string) time.Time {
	return companyFiscalDateAt(ctx, repo, companyID, time.Now())
}

// companyFiscalDateAt is the company's calendar day of the instant at, as the
// journal date every sales posting carries (sale, void, return, settlement,
// deposit): a 01:00 Cairo sale is booked on its Cairo day, not the UTC one.
func companyFiscalDateAt(ctx context.Context, repo plugincaps.CRUDPort, companyID string, at time.Time) time.Time {
	local := at.In(companyLocation(ctx, repo, companyID))
	return time.Date(local.Year(), local.Month(), local.Day(), 12, 0, 0, 0, time.UTC)
}
