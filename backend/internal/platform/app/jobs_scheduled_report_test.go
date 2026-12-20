package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type agingAsOfRecorder struct {
	plugincaps.ReportsGenerationPort
	asOf time.Time
}

func (r *agingAsOfRecorder) GenerateAgingReport(_ context.Context, req plugincaps.AgingReportRequest) (*plugincaps.AgingReportResponse, error) {
	r.asOf = req.AsOfDate
	return &plugincaps.AgingReportResponse{}, nil
}

type companyZone string

func (z companyZone) Get(context.Context, string, string) (map[string]any, error) {
	return map[string]any{"timezone": string(z)}, nil
}

func TestScheduledReportUsesCompanyDay(t *testing.T) {
	const zone = "Pacific/Kiritimati"
	reports := &agingAsOfRecorder{}
	runner := &scheduledReportRunner{
		reports:       reports,
		pluginEnabled: func(context.Context, string, string) bool { return true },
		companies:     companyZone(zone),
	}
	before := companyday.Date(time.Now(), companyday.LocationNamed(zone))
	if err := runner.Run(context.Background(), jobs.ScheduledReportsConfig{
		ReportType: "ar_aging", TenantID: "t1", CompanyID: "c1",
	}); err != nil {
		t.Fatal(err)
	}
	after := companyday.Date(time.Now(), companyday.LocationNamed(zone))
	if !reports.asOf.Equal(before) && !reports.asOf.Equal(after) {
		t.Fatalf("as-of = %s, want the company's day %s", reports.asOf.Format(time.DateOnly), after.Format(time.DateOnly))
	}
}

type failingFirstSender struct{ tried []string }

func (s *failingFirstSender) Available() bool { return true }

func (s *failingFirstSender) Send(_ context.Context, to, _, _ string) error {
	s.tried = append(s.tried, to)
	if len(s.tried) == 1 {
		return errors.New("mailbox unavailable")
	}
	return nil
}

func TestScheduledReportReachesRecipientsAfterAFailedOne(t *testing.T) {
	sender := &failingFirstSender{}
	runner := &scheduledReportRunner{
		reports:       &agingAsOfRecorder{},
		emailSvc:      platformemail.NewService(sender),
		pluginEnabled: func(context.Context, string, string) bool { return true },
		companies:     companyZone("UTC"),
	}
	err := runner.Run(context.Background(), jobs.ScheduledReportsConfig{
		ReportType: "ar_aging", TenantID: "t1", CompanyID: "c1",
		Recipients: []string{"gone@example.test", "owner@example.test"},
	})
	if err == nil {
		t.Fatal("a failed send must fail the run")
	}
	if want := []string{"gone@example.test", "owner@example.test"}; !slices.Equal(sender.tried, want) {
		t.Fatalf("sent to %v, want %v", sender.tried, want)
	}
}
