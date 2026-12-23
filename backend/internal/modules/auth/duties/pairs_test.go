package duties

import (
	"context"
	"strings"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestStartingPairsNameRealPermissionsOnce(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range startingPairs {
		read, err := newPair(p.Second, p.First)
		if err != nil || read.key() != p.key() {
			t.Errorf("%s reads as %s: %v", p.key(), read.key(), err)
		}
		if seen[p.key()] || p.Mode != ModeWarn || !p.Starting || p.Reason == "" {
			t.Errorf("%+v is listed twice or not ready to use", p)
		}
		seen[p.key()] = true
		for _, permission := range []string{p.First, p.Second} {
			resource, _, _ := strings.Cut(permission, ":")
			if !platformauth.KnownResource(resource) {
				t.Errorf("no role can hold %s", permission)
			}
		}
	}
}

func TestStoredPairsStandOverTheStartingOnes(t *testing.T) {
	off := startingPairs[0]
	off.Mode, off.Reason = ModeOff, ""
	own := Pair{First: "coupon:create", Second: "order:create", Mode: ModeWarn, Reason: "Free stock"}
	got := withStored([]Pair{off, own})
	if len(got) != len(startingPairs)+1 || got[0].Mode != ModeOff || got[0].Reason != startingPairs[0].Reason || got[len(got)-1].Starting {
		t.Fatalf("%+v", got)
	}
	if startingPairs[0].Mode != ModeWarn {
		t.Fatal("one company's list changed the list every company starts with")
	}
}

func TestHeldByFollowsWhatTheRolesAllow(t *testing.T) {
	pairs := []Pair{{First: "payment:create", Second: "vendor:create", Mode: ModeWarn}}
	for name, tc := range map[string]struct {
		allowed Allowed
		held    bool
	}{
		"both":                  {Allowed{"vendor": {"create": true}, "payment": {"create": true}}, true},
		"one":                   {Allowed{"vendor": {"create": true}, "payment": {"view": true}}, false},
		"through everything":    {Allowed{"*": {"create": true}}, true},
		"a row taken back":      {Allowed{"*": {"create": true}, "payment": {"view": true}}, false},
		"through admin of both": {Allowed{"vendor": {"admin": true}, "payment": {"*": true}}, true},
	} {
		if got := len(heldBy(pairs, tc.allowed)) == 1; got != tc.held {
			t.Errorf("%s: held is %v", name, got)
		}
	}
	pairs[0].Mode = ModeOff
	if len(heldBy(pairs, Allowed{"*": {"create": true}})) != 0 {
		t.Error("a pair that is switched off still warns")
	}
}

// Two roles count together, each held to its own rows.
func TestAllowedByAddsRolesTogether(t *testing.T) {
	cashier, stock := tenant.RoleGrant{Role: "cashier"}, tenant.RoleGrant{Role: "inventory_manager"}
	alone, both := allowedBy(context.Background(), []tenant.RoleGrant{cashier}), allowedBy(context.Background(), []tenant.RoleGrant{cashier, stock})
	if alone.may("purchaseorder:create") || !both.may("purchaseorder:create") {
		t.Fatalf("alone %v, together %v", alone["purchaseorder"], both["purchaseorder"])
	}
	if everything([]tenant.RoleGrant{cashier, stock}) || !everything([]tenant.RoleGrant{cashier, {Role: "company_admin"}}) {
		t.Fatal("who holds everything is wrong")
	}
	if everything([]tenant.RoleGrant{{Role: "company_admin", RoleID: "custom"}}) {
		t.Fatal("a custom role on top of an administrator's is read from its own list")
	}
}
