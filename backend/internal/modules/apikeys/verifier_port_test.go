package apikeys

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/apikeys/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type verifyRepo struct {
	mockAPIKeyRepository
	key *types.APIKey
}

func (r *verifyRepo) Verify(context.Context, string) (*types.APIKey, error) { return r.key, nil }

// creatorAuth grants the creator exactly the permissions in held, while the
// creator holds any role in the company at all (active == true).
type creatorAuth struct {
	testAuthPort
	active  bool
	held    map[string]bool
	request plugincaps.AuthorizeRequest
}

func (a *creatorAuth) ContextForUser(ctx context.Context, req plugincaps.AuthorizeRequest) (context.Context, error) {
	a.request = req
	if !a.active {
		return nil, apperr.Forbidden("user has no active role in this tenant/company")
	}
	return tenant.WithScope(ctx, tenant.Scope{UserID: req.UserID, TenantID: req.TenantID, CompanyID: req.CompanyID, Role: "creator"}), nil
}

func (a *creatorAuth) CheckPermission(ctx context.Context, resource, action string) error {
	if tenant.FromContext(ctx).Role != "creator" || !a.held[resource+":"+action] {
		return apperr.Forbidden("no")
	}
	return nil
}

func TestVerifierBoundsScopesByCreatorsCurrentPermissions(t *testing.T) {
	key := &types.APIKey{
		ID: "k1", CompanyID: "c1", TenantID: "t1", CreatedBy: "u1",
		Scopes: []string{types.ScopeReadSales, types.ScopeWriteSales, types.ScopeReadFinance},
	}
	cases := []struct {
		name    string
		auth    *creatorAuth
		want    []string
		wantErr bool
	}{
		{name: "creator still holds everything", auth: &creatorAuth{active: true, held: map[string]bool{"sale:view": true, "sale:edit": true, "account:view": true}},
			want: []string{types.ScopeReadSales, types.ScopeWriteSales, types.ScopeReadFinance}},
		{name: "demoted creator narrows the key", auth: &creatorAuth{active: true, held: map[string]bool{"sale:view": true}},
			want: []string{types.ScopeReadSales}},
		{name: "creator holding none of the scopes disables the key", auth: &creatorAuth{active: true, held: map[string]bool{}}, wantErr: true},
		{name: "creator removed from the company disables the key", auth: &creatorAuth{}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := NewVerifierAdapter(&verifyRepo{key: key}).WithAuthorization(tc.auth)
			companyID, tenantID, keyID, scopes, err := v.Verify(context.Background(), "lb_x")
			if tc.wantErr {
				if err == nil {
					t.Fatalf("want refusal, got scopes %v", scopes)
				}
				return
			}
			if err != nil {
				t.Fatalf("Verify: %v", err)
			}
			if companyID != "c1" || tenantID != "t1" || keyID != "k1" {
				t.Fatalf("scope = %s/%s/%s", companyID, tenantID, keyID)
			}
			if tc.auth.request.UserID != "u1" || tc.auth.request.CompanyID != "c1" || tc.auth.request.TenantID != "t1" {
				t.Fatalf("creator evaluated as %+v", tc.auth.request)
			}
			if len(scopes) != len(tc.want) {
				t.Fatalf("scopes = %v, want %v", scopes, tc.want)
			}
			for i := range scopes {
				if scopes[i] != tc.want[i] {
					t.Fatalf("scopes = %v, want %v", scopes, tc.want)
				}
			}
		})
	}
}

func TestVerifierFailsClosedWithoutAuthorization(t *testing.T) {
	creatorAuthorization.Store(nil)
	key := &types.APIKey{ID: "k1", CompanyID: "c1", TenantID: "t1", CreatedBy: "u1", Scopes: []string{types.ScopeReadSales}}
	if _, _, _, _, err := NewVerifierAdapter(&verifyRepo{key: key}).Verify(context.Background(), "lb_x"); err == nil {
		t.Fatal("a key must not verify when its creator cannot be evaluated")
	}
}
