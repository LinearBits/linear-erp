package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A report that outruns its time is stopped and says how to ask for less,
// not left holding a connection or answered with a server error.
func TestRunReport_StopsAReportThatTakesTooLong(t *testing.T) {
	svc, port := reportService(t, nil)
	port.stuck = true
	svc.timeLimit = 30 * time.Millisecond
	spec := types.ReportSpec{Dataset: "sales", Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "total"}}}
	// The caller sets no deadline of its own: only the report's limit can stop it.
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u1"})

	started := time.Now()
	_, err := svc.RunReport(ctx, spec)
	if apperr.HTTPStatus(err) != http.StatusUnprocessableEntity || !strings.Contains(err.Error(), "took too long") {
		t.Fatalf("err = %v, want a 422 saying the report took too long", err)
	}
	if waited := time.Since(started); waited > 5*time.Second {
		t.Fatalf("waited %v for a report that should have been stopped", waited)
	}

	// A caller that ran out of its own time is not told to narrow the report.
	svc.timeLimit = time.Minute
	hurried, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	_, err = svc.RunReport(hurried, spec)
	if !errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "took too long") {
		t.Fatalf("err = %v, want the caller's own deadline", err)
	}
}
