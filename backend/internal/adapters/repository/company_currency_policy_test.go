package repository

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestEntityRowPolicy_CompanyCurrency(t *testing.T) {
	hook := &entityRowPolicy{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "tenant_admin"})
	cases := []struct {
		name    string
		create  bool
		data    map[string]any
		want    any
		wantErr bool
	}{
		{name: "create without currency", create: true, data: map[string]any{"name": "Acme"}, wantErr: true},
		{name: "create with blank currency", create: true, data: map[string]any{"currency": " "}, wantErr: true},
		{name: "create with nil currency", create: true, data: map[string]any{"currency": nil}, wantErr: true},
		{name: "create lowercase is normalized", create: true, data: map[string]any{"currency": "egp"}, want: "EGP"},
		{name: "create invalid code", create: true, data: map[string]any{"currency": "DOLLARS"}, wantErr: true},
		{name: "create unknown code", create: true, data: map[string]any{"currency": "ZZZ"}, wantErr: true},
		{name: "update without currency leaves it", data: map[string]any{"name": "Renamed"}},
		{name: "update cannot clear currency", data: map[string]any{"currency": ""}, wantErr: true},
		{name: "update cannot null currency", data: map[string]any{"currency": nil}, wantErr: true},
		{name: "update changes currency", data: map[string]any{"currency": "sar"}, want: "SAR"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, entity := range []string{"Company", "companies"} {
				data := map[string]any{}
				for k, v := range tc.data {
					data[k] = v
				}
				var err error
				if tc.create {
					err = hook.BeforeCreate(ctx, entity, data)
				} else {
					err = hook.BeforeUpdate(ctx, entity, "c1", data)
				}
				if tc.wantErr {
					if err == nil || !apperr.IsClientStatus(err) {
						t.Fatalf("%s: expected a validation error, got %v", entity, err)
					}
					continue
				}
				if err != nil {
					t.Fatalf("%s: unexpected error %v", entity, err)
				}
				if got, ok := data["currency"]; tc.want == nil && ok || tc.want != nil && got != tc.want {
					t.Fatalf("%s: currency = %v (present %v), want %v", entity, got, ok, tc.want)
				}
			}
		})
	}
}
