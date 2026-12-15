package app

import (
	"testing"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/suites"
	"github.com/LinearBits/linear-erp/internal/suites/profile"
)

// Every function the /functions router gives its own rate limit or the AI
// timeout budget is a registered function: an entry for a removed or renamed
// function silently stops applying.
func TestFunctionRoutePolicies_NameRegisteredFunctions(t *testing.T) {
	funcRegistry := bootFunctionRegistryForTest(t)
	for fn := range defaultExpensiveFunctionLimits() {
		if fn == "processSaleTransaction" && !profile.HasSuite(suites.SuiteCommerce) {
			continue
		}
		if !funcRegistry.Has(fn) {
			t.Errorf("rate limit for %q, which is not a registered function", fn)
		}
	}
	if profile.HasSuite(suites.SuiteAutomation) {
		for _, fn := range platformhttp.AIFunctionNames() {
			if !funcRegistry.Has(fn) {
				t.Errorf("AI timeout budget for %q, which is not a registered function", fn)
			}
		}
	}
}
