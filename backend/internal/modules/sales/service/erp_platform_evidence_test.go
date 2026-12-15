package service

import "testing"

func TestErpPromotionsConcurrent_SingleUseClaim(t *testing.T) {
	TestProcessSaleTransaction_PromotionMaxUseEnforcedConcurrently(t)
}

func TestErpLoyaltyPoints_ProgramRate(t *testing.T) {
	TestCalculateLoyaltyPoints_QuotesTheLoyaltyModule(t)
}
