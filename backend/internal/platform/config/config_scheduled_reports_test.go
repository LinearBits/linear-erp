package config

import "testing"

func TestValidateReportingJobConfig_ReportType(t *testing.T) {
	base := Config{}
	base.ScheduledReportsEnabled = true
	base.ScheduledReportsTenantID = "t1"
	base.ScheduledReportsRecipients = "ops@example.com"

	for _, reportType := range []string{"profit_loss", "ar_aging", "transaction_report"} {
		c := base
		c.ScheduledReportsReportType = reportType
		if err := validateReportingJobConfig(&c); err != nil {
			t.Fatalf("%s: %v", reportType, err)
		}
	}
	for _, reportType := range []string{"", "profit_loss_statement", "sales"} {
		c := base
		c.ScheduledReportsReportType = reportType
		if err := validateReportingJobConfig(&c); err == nil {
			t.Fatalf("%q must be refused", reportType)
		}
	}
}
