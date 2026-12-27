package service

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

var errCompanyRead = errors.New("connection reset")

type unreadableCompany struct{ plugincaps.CRUDPort }

func (unreadableCompany) Get(context.Context, string, string) (map[string]any, error) {
	return nil, errCompanyRead
}

// A company that cannot be read is not reported on with the default rounding,
// aging limits or a January fiscal year.
func TestReportsStopWhenTheCompanyCannotBeRead(t *testing.T) {
	s := &DefaultReportService{repo: unreadableCompany{}}
	ctx := context.Background()
	if _, err := s.companyDecimals(ctx, "c1"); !errors.Is(err, errCompanyRead) {
		t.Errorf("decimals: err = %v", err)
	}
	if _, _, err := s.companyAging(ctx, "c1"); !errors.Is(err, errCompanyRead) {
		t.Errorf("aging: err = %v", err)
	}
	if _, err := s.companyFiscalYearStart(ctx, "c1"); !errors.Is(err, errCompanyRead) {
		t.Errorf("fiscal year: err = %v", err)
	}
}
