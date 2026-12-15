package auth

import (
	"context"
	"testing"

	sessionsvc "github.com/LinearBits/linear-erp/internal/modules/auth/session"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
)

func TestDefaultLoginRedirect(t *testing.T) {
	cases := []struct {
		name     string
		identity *sessionsvc.Identity
		wantURL  string
		wantSurf string
	}{
		{
			name: "customer", identity: &sessionsvc.Identity{Role: "customer"},
			wantURL: "/sales/customers/portal", wantSurf: "tenant",
		},
		{
			name: "custom customer", identity: &sessionsvc.Identity{Role: "portal-member", BaseRoleType: "customer"},
			wantURL: "/sales/customers/portal", wantSurf: "tenant",
		},
		{
			name:     "platform_admin",
			identity: &sessionsvc.Identity{Role: "platform_admin"},
			wantURL:  "/support/platformadminpanel",
			wantSurf: "platform",
		},
		{
			name:     "setup_admin without a workspace lands on shop setup",
			identity: &sessionsvc.Identity{Role: "setup_admin"},
			wantURL:  "/tenantonboarding",
			wantSurf: "tenant",
		},
		{
			name:     "setup_admin inside a workspace",
			identity: &sessionsvc.Identity{Role: "setup_admin", TenantID: "t-1"},
			wantURL:  "/companies",
			wantSurf: "tenant",
		},
		{
			name:     "tenant_admin",
			identity: &sessionsvc.Identity{Role: "tenant_admin", TenantID: "t-1", CompanyID: "co-1"},
			wantURL:  "/companies",
			wantSurf: "tenant",
		},
		{
			name:     "platform_admin without a workspace",
			identity: &sessionsvc.Identity{Role: "platform_admin", TenantID: ""},
			wantURL:  "/support/platformadminpanel",
			wantSurf: "platform",
		},
		{
			name:     "cashier",
			identity: &sessionsvc.Identity{Role: "cashier"},
			wantURL:  "/pos",
			wantSurf: "pos",
		},
		{
			name:     "pos_cashier",
			identity: &sessionsvc.Identity{Role: "pos_cashier"},
			wantURL:  "/pos",
			wantSurf: "pos",
		},
		{
			name:     "pos_user",
			identity: &sessionsvc.Identity{Role: "pos_user"},
			wantURL:  "/pos",
			wantSurf: "pos",
		},
		{
			name:     "manager no company",
			identity: &sessionsvc.Identity{Role: "manager"},
			wantURL:  "/companies",
			wantSurf: "tenant",
		},
		{
			name:     "empty role",
			identity: &sessionsvc.Identity{Role: ""},
			wantURL:  "/companies",
			wantSurf: "tenant",
		},
		{
			name:     "manager with resolved company",
			identity: &sessionsvc.Identity{Role: "manager", CompanyID: "co-1"},
			wantURL:  "/companies",
			wantSurf: "tenant",
		},
		{
			name: "manager sole accessible company",
			identity: &sessionsvc.Identity{
				Role: "manager",
				Companies: []claims.CompanyClaim{
					{ID: "co-only"},
				},
			},
			wantURL:  "/companies",
			wantSurf: "tenant",
		},
		{
			name: "manager multi company without resolved id lands on companies hub",
			identity: &sessionsvc.Identity{
				Role: "manager",
				Companies: []claims.CompanyClaim{
					{ID: "co-a"},
					{ID: "co-b"},
				},
			},
			wantURL:  "/companies",
			wantSurf: "tenant",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := (&sessionsvc.Service{}).ResolveLoginRedirect(context.Background(), tc.identity, nil, "")
			if got.URL != tc.wantURL || got.Surface != tc.wantSurf {
				t.Fatalf("got %+v, want url=%q surface=%q", got, tc.wantURL, tc.wantSurf)
			}
		})
	}
}
