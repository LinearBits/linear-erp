package service

import "testing"

func TestValidateScheduledReportFormat(t *testing.T) {
	if err := ValidateScheduledReportFormat("html"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateScheduledReportFormat("pdf"); err == nil {
		t.Fatal("expected unsupported format error")
	}
}
