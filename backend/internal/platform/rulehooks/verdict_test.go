package rulehooks

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var discountRule = Rule{Key: "record.salesorder.create", Title: "Large discounts"}

func caller(role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: role})
}

func TestWhatAnAnswerMeans(t *testing.T) {
	const none, refused, broken = 0, http.StatusUnprocessableEntity, http.StatusServiceUnavailable
	for name, tc := range map[string]struct {
		output map[string]any
		status int
		reads  string
	}{
		"no row matched":              {map[string]any{}, none, ""},
		"allowed":                     {map[string]any{"allowed": true}, none, ""},
		"an answer that is empty":     {map[string]any{"allowed": nil, "require_role": nil, "message": nil}, none, ""},
		"a message alone":             {map[string]any{"message": "Well done"}, none, ""},
		"refused":                     {map[string]any{"allowed": false}, refused, `Your company's rule "Large discounts" does not allow this.`},
		"refused in its own words":    {map[string]any{"allowed": "no", "message": " Ask Dana first. "}, refused, "Ask Dana first."},
		"neither yes nor no":          {map[string]any{"allowed": "perhaps"}, broken, "could not check this"},
		"a number for yes":            {map[string]any{"allowed": 1.0}, broken, "could not check this"},
		"a role the caller has":       {map[string]any{"require_role": "Cashier"}, none, ""},
		"one of two roles":            {map[string]any{"require_role": "store_manager, cashier"}, none, ""},
		"a role the caller has not":   {map[string]any{"require_role": "Store manager"}, refused, `asks for the role store manager here.`},
		"several roles":               {map[string]any{"require_role": []any{"store_manager", "accountant", "owner"}}, refused, "store manager, accountant or owner"},
		"a role, in its own words":    {map[string]any{"require_role": "accountant", "message": "The books are closed."}, refused, "The books are closed."},
		"a role that is no name":      {map[string]any{"require_role": 5.0}, broken, "could not check this"},
		"a role that is a yes":        {map[string]any{"require_role": true}, broken, "could not check this"},
		"a list with a number in it":  {map[string]any{"require_role": []any{"accountant", 5.0}}, broken, "could not check this"},
		"refused and a role it holds": {map[string]any{"allowed": false, "require_role": "cashier"}, refused, "does not allow this"},
	} {
		_, err := Weigh(caller("cashier"), discountRule, tc.output)
		if tc.status == none {
			if err != nil {
				t.Errorf("%s: refused with %v", name, err)
			}
			continue
		}
		if got := apperr.HTTPStatus(err); got != tc.status || !strings.Contains(apperr.ClientMessage(err), tc.reads) {
			t.Errorf("%s: %d %q, want %d with %q", name, got, apperr.ClientMessage(err), tc.status, tc.reads)
			continue
		}
		var app *apperr.AppError
		if !errors.As(err, &app) || !reflect.DeepEqual(app.Details, map[string]any{RefusedBy: discountRule.Key, "rule_title": discountRule.Title}) {
			t.Errorf("%s: the error does not say which rule it was: %+v", name, app)
		}
	}
}

// A calculation on an empty field gives nothing. Filling nothing in would
// empty what the person entered.
func TestAnAnswerFillsInOnlyWhatItCouldWorkOut(t *testing.T) {
	verdict, err := Weigh(caller("cashier"), discountRule, map[string]any{"set": map[string]any{
		"priority": "high", "discount": nil, "note": "", "custom_fields": map[string]any{"area": nil, "stops": 0.0}, "address": map[string]any{"city": nil},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"priority": "high", "note": "", "custom_fields": map[string]any{"stops": 0.0}}
	if !reflect.DeepEqual(verdict.Set, want) {
		t.Fatalf("fills in %v, want %v", verdict.Set, want)
	}
}

// Someone at a till works under the till's own role; the person who signed in
// there keeps theirs. A visitor of a public page is nobody, which is not the
// same as the server itself.
func TestWhoHoldsARoleARuleAsksFor(t *testing.T) {
	scope := func(change func(*tenant.Scope)) context.Context {
		s := tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"}
		change(&s)
		return tenant.WithScope(context.Background(), s)
	}
	atTill := func(person string) context.Context {
		return scope(func(s *tenant.Scope) {
			s.Role, s.TillRegisterID = "pos_cashier", "r1"
			*s = s.Behind([]tenant.RoleGrant{{Role: person}})
		})
	}
	for name, tc := range map[string]struct {
		ctx   context.Context
		holds bool
	}{
		"a cashier":                       {scope(func(*tenant.Scope) {}), false},
		"a store manager":                 {scope(func(s *tenant.Scope) { s.Role = "Store_Manager" }), true},
		"a second role":                   {scope(func(s *tenant.Scope) { s.Held = tenant.Held(nil, []tenant.RoleGrant{{Role: "store_manager"}}) }), true},
		"a role based on it":              {scope(func(s *tenant.Scope) { s.Role, s.BaseRoleType = "Night shift", "store_manager" }), true},
		"a workspace administrator":       {scope(func(s *tenant.Scope) { s.Role = "tenant_admin" }), true},
		"a store manager at a till":       {atTill("store_manager"), true},
		"an administrator at a till":      {atTill("tenant_admin"), true},
		"a cashier at a till":             {atTill("cashier"), false},
		"an API key":                      {scope(func(s *tenant.Scope) { s.UserID, s.Role = "apikey:k1", "api_key" }), false},
		"a job of the server":             {scope(func(s *tenant.Scope) { s.UserID, s.Role = "", "" }), true},
		"a visitor of a public page":      {WithVia(scope(func(s *tenant.Scope) { s.UserID, s.Role = "", "" }), ViaOnline), false},
		"a customer who signed in online": {scope(func(s *tenant.Scope) { s.Role = "customer" }), false},
	} {
		_, err := Weigh(tc.ctx, discountRule, map[string]any{"require_role": "store manager"})
		if (err == nil) != tc.holds {
			t.Errorf("%s: %v, want it to pass: %v", name, err, tc.holds)
		}
	}
}

// The person reads which rule to correct; what went wrong inside it is for the
// log.
func TestARuleThatCannotRunSaysSo(t *testing.T) {
	cause := errors.New("engine: opcode compare")
	err := failed(discountRule, cause)
	if apperr.HTTPStatus(err) != http.StatusServiceUnavailable || !errors.Is(err, cause) {
		t.Fatalf("%v (%d) should be unavailable and keep its cause", err, apperr.HTTPStatus(err))
	}
	if said := apperr.ClientMessage(err); !strings.Contains(said, `"Large discounts"`) || strings.Contains(said, "opcode") {
		t.Errorf("the person reads %q", said)
	}
}

func TestTheRolesOfAnAnswerAsPeopleWriteThem(t *testing.T) {
	if got := RolesOf(map[string]any{"require_role": "Store_Manager, accountant , store manager"}); !reflect.DeepEqual(got, []string{"store manager", "accountant"}) {
		t.Errorf("roles %v", got)
	}
}
