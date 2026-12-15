//go:build !erp_custom || erp_finance

package profile

import (
	"github.com/LinearBits/linear-erp/internal/suites"
	_ "github.com/LinearBits/linear-erp/internal/suites/finance"
)

func init() { registerSuite(suites.SuiteFinance) }
