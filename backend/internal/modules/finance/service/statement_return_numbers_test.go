package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type returnNumbersSales struct {
	plugincaps.SalesReportingPort
	tenant string
	asked  []string
}

func (s *returnNumbersSales) ReturnNumbers(_ context.Context, tenantID string, ids []string) (map[string]string, error) {
	s.tenant, s.asked = tenantID, ids
	return map[string]string{"r1": "RET-1"}, nil
}

// A statement numbers its return credits from the sales module; without it
// they are listed unnumbered rather than failing the statement.
func TestStatementReturnNumbers(t *testing.T) {
	ctx := context.Background()
	reg := pluginkit.NewServiceRegistry()
	svc := &DefaultService{deps: pluginkit.ServiceDeps{Registry: reg}}
	if got, err := svc.statementReturnNumbers(ctx, "t1", []string{"r1"}); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("without sales = %v, %v; want no numbers", got, err)
	}
	sales := &returnNumbersSales{}
	reg.Register(plugincaps.CapSalesReporting, plugincaps.SalesReportingPort(sales))
	got, err := svc.statementReturnNumbers(ctx, "t1", []string{"r1", "r2"})
	if err != nil || !reflect.DeepEqual(got, map[string]string{"r1": "RET-1"}) {
		t.Fatalf("numbers = %v, %v", got, err)
	}
	if sales.tenant != "t1" || !reflect.DeepEqual(sales.asked, []string{"r1", "r2"}) {
		t.Fatalf("sales asked %s %v", sales.tenant, sales.asked)
	}
	sales.asked = nil
	if got, err := svc.statementReturnNumbers(ctx, "t1", nil); err != nil || len(got) != 0 || sales.asked != nil {
		t.Fatalf("no returns = %v, %v (asked %v)", got, err, sales.asked)
	}
}
