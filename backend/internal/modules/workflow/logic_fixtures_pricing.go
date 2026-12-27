package workflow

import (
	"context"
	"fmt"
	"math"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

func (s *Service) goldenFixtureEnv(ctx context.Context, logicKey string, input map[string]any) (nodes.Env, error) {
	if logicKey != "pricing.resolve" {
		return s.EnvForContext(ctx), nil
	}
	env, ok := s.exec.Env().(nodes.Env)
	if !ok {
		return nodes.Env{}, fmt.Errorf("pricing fixture requires a workflow environment")
	}
	productID := nodes.CoerceString(input["product_id"])
	basePrice := nodes.CoerceFloat64(input["base_price"])
	if productID == "" || basePrice <= 0 || math.IsNaN(basePrice) || math.IsInf(basePrice, 0) {
		return nodes.Env{}, fmt.Errorf("pricing fixture requires product_id and a positive finite base_price")
	}
	// Golden catalog snapshots must not depend on tenant secrets or plugin parameters.
	env.Secrets = nil
	env.Parameters = nil
	env.Pricing = fixturePricingCatalog{
		productID: productID,
		variantID: nodes.CoerceString(input["variant_id"]),
		basePrice: basePrice,
	}
	return env, nil
}

type fixturePricingCatalog struct {
	productID string
	variantID string
	basePrice float64
}

func (p fixturePricingCatalog) requireProduct(productID string) error {
	if productID != p.productID {
		return fmt.Errorf("product %q is not declared in the pricing fixture", productID)
	}
	return nil
}

func (p fixturePricingCatalog) GetProductBase(_ context.Context, productID string) (float64, map[string]any, float64, error) {
	if err := p.requireProduct(productID); err != nil {
		return 0, nil, 0, err
	}
	return p.basePrice, map[string]any{"id": productID, "price": p.basePrice}, 0, nil
}

func (p fixturePricingCatalog) ResolveVariantCatalogPrice(_ context.Context, product map[string]any, variantID string) (float64, error) {
	if err := p.requireProduct(nodes.CoerceString(product["id"])); err != nil {
		return 0, err
	}
	if variantID != "" && variantID != p.variantID {
		return 0, fmt.Errorf("variant %q is not declared in the pricing fixture", variantID)
	}
	return p.basePrice, nil
}

func (p fixturePricingCatalog) ApplyPriceList(_ context.Context, productID, _, _ string, basePrice float64) (float64, string, bool, error) {
	if err := p.requireProduct(productID); err != nil {
		return 0, "", false, err
	}
	return basePrice, "base_price", false, nil
}

func (p fixturePricingCatalog) ApplyPriceListWithContext(ctx context.Context, pricingCtx map[string]any, basePrice float64) (float64, string, bool, error) {
	return p.ApplyPriceList(ctx, nodes.CoerceString(pricingCtx["product_id"]), "", "", basePrice)
}

func (p fixturePricingCatalog) ApplyQuantityBreak(_ context.Context, productID string, _, currentPrice float64) (float64, bool, error) {
	if err := p.requireProduct(productID); err != nil {
		return 0, false, err
	}
	return currentPrice, false, nil
}

func (fixturePricingCatalog) ApplyCustomerDiscount(_ context.Context, _ map[string]any, currentPrice float64) (float64, string, bool, error) {
	return currentPrice, "", false, nil
}
