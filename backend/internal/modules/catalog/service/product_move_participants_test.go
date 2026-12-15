package service

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type moveParticipant []string

func (m moveParticipant) ProductCompanyMoveSQL() []string { return m }

// The forecasting module's rows join the move statement when it is
// available; without it the product moves with the catalog's rows only.
func TestProductMoveParticipants(t *testing.T) {
	ctx := context.Background()
	reg := pluginkit.NewServiceRegistry()
	svc := &DefaultService{deps: pluginkit.ServiceDeps{Registry: reg}}
	if got, err := svc.productMoveParticipants(ctx); err != nil || got != nil {
		t.Fatalf("without forecasting = %v, %v; want none", got, err)
	}
	stmt := "UPDATE forecast_models SET company_id = $2 WHERE product_id = $1 RETURNING 1"
	reg.Register(plugincaps.CapForecastProductMove, plugincaps.ForecastProductMovePort(moveParticipant{stmt}))
	got, err := svc.productMoveParticipants(ctx)
	if err != nil || !reflect.DeepEqual(got, []string{stmt}) {
		t.Fatalf("participants = %v, %v", got, err)
	}
	sql := productCompanyMoveSQL(got)
	if !strings.Contains(sql, "m1 AS (\n\t\t\t"+stmt) || !strings.Contains(sql, "UPDATE products SET company_id = $2") ||
		!strings.HasSuffix(strings.TrimSpace(sql), "SELECT (SELECT count(*) FROM p)") {
		t.Fatalf("move statement:\n%s", sql)
	}
	if plain := productCompanyMoveSQL(nil); strings.Contains(plain, "m1 AS") {
		t.Fatalf("a move without participants carries one:\n%s", plain)
	}
}
