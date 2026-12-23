package app

import (
	"context"
	"errors"
	"slices"
	"strings"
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
	return &plugincaps.AgingReportResponse{Data: map[string]any{
		"buckets": map[string]float64{"current": 1250.5}, "bucket_order": []string{"current"}, "total_outstanding": 1250.5,
	}}, nil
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

type failingFirstSender struct {
	tried []string
	last  platformemail.Message
}

func (s *failingFirstSender) Available() bool { return true }

func (s *failingFirstSender) Send(context.Context, string, string, string) error {
	return errors.New("the report is sent as a structured message")
}

func (s *failingFirstSender) SendMessage(_ context.Context, m platformemail.Message) (string, error) {
	s.tried = append(s.tried, m.To...)
	s.last = m
	if len(s.tried) == 1 {
		return "", errors.New("mailbox unavailable")
	}
	return "id", nil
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
	if !strings.Contains(sender.last.Text, "Total owed: 1,250.50") || strings.Contains(sender.last.HTML, "bucket_order") {
		t.Fatalf("the report is not readable:\n%s", sender.last.Text)
	}
	if len(sender.last.Attachments) != 1 || !strings.Contains(string(sender.last.Attachments[0].Content), "1250.50") {
		t.Fatalf("attachments: %+v", sender.last.Attachments)
	}
}

type partialReports struct {
	plugincaps.ReportsGenerationPort
}

func (partialReports) GenerateTransactionReport(context.Context, plugincaps.TransactionReportRequest) (*plugincaps.TransactionReportResponse, error) {
	return &plugincaps.TransactionReportResponse{
		Transactions: []map[string]any{{"transaction_date": "2026-12-01", "debit": 10.0, "credit": 0.0}, {"transaction_date": "2026-12-01", "debit": 0.0, "credit": 7.0}},
		Incomplete:   true,
	}, nil
}

func (partialReports) GenerateInventoryValuation(context.Context, plugincaps.InventoryValuationRequest) (*plugincaps.InventoryValuationResponse, error) {
	return &plugincaps.InventoryValuationResponse{TotalValue: 5, Data: map[string]any{
		"rows": []map[string]any{{"product_name": "Tea", "quantity": 3.0, "cost_unknown": true}}, "unknown_cost_rows": 1, "incomplete": true,
	}}, nil
}

// A report that stopped at its row limit, or holds stock nobody has a cost for,
// says so in the email, and gives no total of rows it did not read.
func TestScheduledReportSaysWhatItLeavesOut(t *testing.T) {
	for report, want := range map[string]string{"transaction_report": "", "inventory_valuation": "1 row has no cost"} {
		sender := &failingFirstSender{tried: []string{"before"}}
		runner := &scheduledReportRunner{
			reports: partialReports{}, emailSvc: platformemail.NewService(sender),
			pluginEnabled: func(context.Context, string, string) bool { return true }, companies: companyZone("UTC"),
		}
		if err := runner.Run(context.Background(), jobs.ScheduledReportsConfig{
			ReportType: report, TenantID: "t1", CompanyID: "c1", Recipients: []string{"owner@example.test"},
		}); err != nil {
			t.Fatal(err)
		}
		if text := sender.last.Text; !strings.Contains(text, "The report stopped early") || !strings.Contains(text, want) {
			t.Errorf("%s does not say what it leaves out:\n%s", report, text)
		}
		if report == "transaction_report" && strings.Contains(sender.last.Text, "Total") {
			t.Errorf("%s gives a total of part of the rows:\n%s", report, sender.last.Text)
		}
	}
}
