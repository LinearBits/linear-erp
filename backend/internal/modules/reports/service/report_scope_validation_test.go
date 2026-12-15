package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestReportScope_ValidatesCalendarWindow(t *testing.T) {
	repo := newMockRepo()
	repo.seed("Company", map[string]any{"id": "company-test", "timezone": "Pacific/Kiritimati"})
	svc := &DefaultReportService{repo: repo}
	ctx := testutil.AdminContext(t)
	for _, tc := range []struct {
		name, from, to string
		wantErr        bool
	}{
		{"invalid start", "2026-02-30", "2026-03-01", true},
		{"invalid end", "2026-03-01", "tomorrow", true},
		{"reversed days", "2026-03-02", "2026-03-01", true},
		{"same whole day", "2026-03-01", "2026-03-01", false},
		{"instant falls in following company day", "2026-03-01T12:00:00Z", "2026-03-01", true},
		{"instant within company day", "2026-03-01T08:00:00Z", "2026-03-01", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := svc.buildScopeFilters(ctx, types.ReportRequest{DateFrom: tc.from, DateTo: tc.to})
			if (err != nil) != tc.wantErr {
				t.Fatalf("date window error = %v, wantErr = %v", err, tc.wantErr)
			}
			if err != nil && (apperr.HTTPStatus(err) < 400 || apperr.HTTPStatus(err) >= 500) {
				t.Fatalf("invalid date window must be a client validation error: %v", err)
			}
		})
	}
}
