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
