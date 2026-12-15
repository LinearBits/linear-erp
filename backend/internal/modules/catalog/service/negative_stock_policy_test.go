package service

import (
	"context"
	"testing"
)

func TestGuardNegativeStock_AllowsDefaultOn(t *testing.T) {
	svc := &DefaultService{}
	err := svc.guardNegativeStock(context.Background(), map[string]any{"allow_negative_stock": true})
	if err != nil {
		t.Fatalf("negative stock is the default: %v", err)
	}
}
