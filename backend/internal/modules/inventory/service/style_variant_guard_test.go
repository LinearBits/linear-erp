package service

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// openTx stands for the stock transaction the guard runs in.
type openTx struct{ pgx.Tx }

type styleFacts struct {
	plugincaps.CatalogStockFactsPort
	name  string
	found bool
	err   error
	asked []string
}

func (f *styleFacts) StyleWithVariants(_ context.Context, _ string, productIDs []string) (string, bool, error) {
	f.asked = productIDs
	return f.name, f.found, f.err
}

func TestRequireVariantForStylesAsksCatalog(t *testing.T) {
	ctx := db.ContextWithTx(context.Background(), openTx{})
	line := []stockMutationCommand{{ProductID: "shirt", MovementType: "sale", Delta: -1}}
	facts := &styleFacts{name: "Shirt", found: true}
	source := func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) { return facts, true, nil }

	if err := requireVariantForStyles(ctx, source, "t", line); !apperr.IsBadRequest(err) {
		t.Fatalf("a style without its variant: err %v, want a validation error", err)
	}
	if len(facts.asked) != 1 || facts.asked[0] != "shirt" {
		t.Fatalf("catalog asked about %v", facts.asked)
	}
	facts.found = false
	if err := requireVariantForStyles(ctx, source, "t", line); err != nil {
		t.Fatalf("a plain product: %v", err)
	}
	facts.err = errors.New("catalog down")
	if err := requireVariantForStyles(ctx, source, "t", line); !errors.Is(err, facts.err) {
		t.Fatalf("catalog failure: err %v", err)
	}
}

// Without catalog no product has variants: stock moves are not refused.
func TestRequireVariantForStylesWithoutCatalog(t *testing.T) {
	ctx := db.ContextWithTx(context.Background(), openTx{})
	line := []stockMutationCommand{{ProductID: "shirt", MovementType: "sale", Delta: -1}}
	unavailable := func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) { return nil, false, nil }
	for name, source := range map[string]StockFactsSource{"unavailable": unavailable, "unset": nil} {
		if err := requireVariantForStyles(ctx, source, "t", line); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

type labelFacts struct {
	plugincaps.CatalogStockFactsPort
	labels map[string]plugincaps.ProductLabel
}

func (f labelFacts) ProductLabels(context.Context, string, []string) (map[string]plugincaps.ProductLabel, error) {
	return f.labels, nil
}

// The COGS report names its products through catalog; a product catalog does
// not have, or no catalog at all, leaves the labels empty.
func TestLabelCOGSRows(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	svc := &DefaultService{deps: pluginkit.ServiceDeps{Registry: reg}}
	ctx := context.Background()

	rows := []types.COGSReportRow{{ProductID: "p-1", COGS: 5}, {ProductID: "p-gone", COGS: 2}}
	if err := svc.labelCOGSRows(ctx, "t", rows); err != nil {
		t.Fatalf("without catalog: %v", err)
	}
	if rows[0].ProductName != "" || rows[0].SKU != "" || rows[0].Category != "" {
		t.Fatalf("without catalog the row is labelled: %+v", rows[0])
	}

	reg.Register(plugincaps.CapCatalogStockFacts, labelFacts{labels: map[string]plugincaps.ProductLabel{
		"p-1": {Name: "Soap", SKU: "SOAP", Category: "Bath"},
	}})
	if err := svc.labelCOGSRows(ctx, "t", rows); err != nil {
		t.Fatal(err)
	}
	if rows[0].ProductName != "Soap" || rows[0].SKU != "SOAP" || rows[0].Category != "Bath" || rows[0].COGS != 5 {
		t.Fatalf("labelled row = %+v", rows[0])
	}
	if rows[1].ProductName != "" || rows[1].COGS != 2 {
		t.Fatalf("a product catalog does not have = %+v", rows[1])
	}
}
