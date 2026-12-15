package plugincaps_test

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The base currency is companies.currency only: a settings.currency key or a
// Currency row is never consulted.
func TestCompanyCurrency_ReadsTheCompanyColumn(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP",
		"settings": map[string]any{"currency": "USD"}})
	mock.Seed("Currency", map[string]any{"id": "usd", "tenant_id": "t1", "company_id": "c1", "code": "USD"})
	port := crud.NewCRUDPort(mock)
	ctx := context.Background()

	cases := []struct {
		name, companyID, want string
		check                 func(error) bool
	}{
		{name: "company currency", companyID: "c1", want: "EGP"},
		{name: "missing company", companyID: "nope", check: apperr.IsNotFound},
		{name: "no company id", companyID: "", check: apperr.IsBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, get := range []func() (string, error){
				func() (string, error) { return plugincaps.CompanyCurrency(ctx, port, c.companyID) },
				func() (string, error) {
					return plugincaps.NewCRUDFinanceLookup(port).GetBaseCurrency(ctx, c.companyID)
				},
			} {
				got, err := get()
				if c.check != nil {
					if !c.check(err) {
						t.Fatalf("err = %v", err)
					}
					continue
				}
				if err != nil || got != c.want {
					t.Fatalf("got %q, %v; want %q", got, err, c.want)
				}
			}
		})
	}
}
