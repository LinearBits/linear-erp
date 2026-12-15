package workflow

import (
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
)

// embeddedLogicBundle is the platform default of a logic key as shipped in the
// binary: its default graph and its default table.
func embeddedLogicBundle(logicKey string) *workflowbundle.Bundle {
	bundle := &workflowbundle.Bundle{Key: logicKey, Source: logicSourcePlatform}
	if entry := LogicCatalogEntryByKey(logicKey); entry != nil {
		bundle.Representation = entry.Representation
	}
	if graph, ok := platformDefaultGraph(logicKey); ok {
		bundle.Graph = *graph
	}
	if jdm, ok := logicdefaults.PlatformDefaultTableJDM(logicKey); ok {
		bundle.Tables = []decisiontable.DecisionTable{{
			ID: decisiontable.PlatformDefaultTableID, LogicKey: logicKey, Name: "Platform default", Content: jdm,
		}}
	}
	return bundle
}

func TestRunLogicGoldenFixtures_PricingResolve(t *testing.T) {
	s := newUnitService()
	if err := s.runLogicGoldenFixtures(t.Context(), "pricing.resolve", embeddedLogicBundle("pricing.resolve")); err != nil {
		t.Fatal(err)
	}
}

func TestRunLogicGoldenFixtures_PromotionsAndLoyalty(t *testing.T) {
	s := newUnitService()
	for _, key := range []string{
		"promotions.stack_policy",
		"loyalty.calculate",
		"sales.credit_check",
		"loyalty.validate_redemption",
		"sales.credit_check",
		"promotions.apply",
		"pos.checkout.validate",
		"pos.return.policy",
		"approval.route",
		"pos.session.open",
		"pos.session.close",
		"pos.overring.policy",
		"sales.discount_approval",
	} {
		if err := s.runLogicGoldenFixtures(t.Context(), key, embeddedLogicBundle(key)); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
	}
}

func TestRunLogicGoldenFixtures_AllCatalogKeys(t *testing.T) {
	s := newUnitService()
	for _, entry := range LogicCatalog() {
		fixtures, err := goldenFixturesFor(entry.Key)
		if err != nil {
			t.Fatalf("%s load fixtures: %v", entry.Key, err)
		}
		if len(fixtures) == 0 {
			t.Fatalf("%s: expected golden fixtures", entry.Key)
		}
		if err := s.runLogicGoldenFixtures(t.Context(), entry.Key, embeddedLogicBundle(entry.Key)); err != nil {
			t.Fatalf("%s: %v", entry.Key, err)
		}
	}
}

func TestRunLogicGoldenFixtures_EvaluatesTheBundleTableNotThePlatformDefault(t *testing.T) {
	s := newUnitService()
	const key = "sales.credit_check"
	// A company table that rejects everything cannot reproduce the platform cases.
	rejectAll := strings.ReplaceAll(string(logicdefaults.SalesCreditCheckJDM), `"outApproved": "true"`, `"outApproved": "false"`)
	if rejectAll == string(logicdefaults.SalesCreditCheckJDM) {
		t.Fatal("test did not alter the table")
	}
	bundle := embeddedLogicBundle(key)
	bundle.Tables[0].ID = "company-table"
	bundle.Tables[0].Content = []byte(rejectAll)

	if err := s.runLogicGoldenFixtures(t.Context(), key, bundle); err == nil {
		t.Fatal("the fixtures must run against the bundle's own table and notice the change")
	}
}

func TestAssertGoldenExpected(t *testing.T) {
	tests := []struct {
		name     string
		expected map[string]any
		output   map[string]any
		wantErr  bool
	}{
		{name: "amounts match within half a minor unit", expected: map[string]any{"final_price": 9.75}, output: map[string]any{"final_price": 9.7501}},
		{name: "amounts differ", expected: map[string]any{"final_price": 9.75}, output: map[string]any{"final_price": 9.5}, wantErr: true},
		{name: "lower bound met", expected: map[string]any{"final_price_min": 5.0}, output: map[string]any{"final_price": 7.0}},
		{name: "lower bound missed", expected: map[string]any{"final_price_min": 5.0}, output: map[string]any{"final_price": 4.0}, wantErr: true},
		{name: "quoted engine strings equal plain ones", expected: map[string]any{"tier": "gold"}, output: map[string]any{"tier": `"gold"`}},
		{name: "a missing boolean is not false", expected: map[string]any{"allowed": false}, output: map[string]any{}, wantErr: true},
		{name: "a missing field fails", expected: map[string]any{"commission_amount": 10.0}, output: map[string]any{"tier": "a"}, wantErr: true},
		{name: "boolean mismatch", expected: map[string]any{"approved": true}, output: map[string]any{"approved": false}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := assertGoldenExpected("case", tt.expected, tt.output)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tt.wantErr)
			}
		})
	}
}
