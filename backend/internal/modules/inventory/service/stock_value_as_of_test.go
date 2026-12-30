package service

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type limitedAuth struct {
	permissiveInventoryAuthPort
	refused, scope string
}

func (a limitedAuth) CheckPermission(_ context.Context, resource, _ string) error {
	if resource == a.refused {
		return errors.New("refused")
	}
	return nil
}

func (a limitedAuth) DataScopeType(context.Context, string) string { return a.scope }

func TestStockValueCostPresence(t *testing.T) {
	costs := averageCosts{product: map[string]float64{"product": 16}, variant: map[string]float64{"free": 0}}
	if cost, known := costs.unitCostWithPresence("product", "free"); !known || cost != 0 {
		t.Fatalf("free variant = %v, %v", cost, known)
	}
	if cost, known := costs.unitCostWithPresence("product", "unset"); !known || cost != 16 {
		t.Fatalf("inherited cost = %v, %v", cost, known)
	}
	if _, known := costs.unitCostWithPresence("missing", ""); known {
		t.Fatal("missing product cost was reported as known")
	}
}

func TestStockValueKeepsTheLedgerToThoseWhoMaySeeIt(t *testing.T) {
	s := &DefaultService{auth: limitedAuth{refused: "journalentry"}}
	accounts, err := s.stockValueAccounts(context.Background(), tenant.ResolvedScope{}, "2026-12-31", map[string]float64{"inventory": 5}, 2)
	if err != nil || accounts != nil {
		t.Fatalf("accounts = %v, %v; want none", accounts, err)
	}
	for _, scope := range []string{"own", "locations"} {
		s.auth = limitedAuth{scope: scope}
		if _, err := s.GetStockValueAsOf(context.Background(), types.GetStockValueAsOfRequest{AsOf: "2026-12-31"}); apperr.HTTPStatus(err) != 403 {
			t.Fatalf("a role with the %q data scope = %v, want forbidden", scope, err)
		}
	}
}
