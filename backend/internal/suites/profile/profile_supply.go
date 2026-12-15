//go:build !erp_custom || erp_supply

package profile

import (
	"github.com/LinearBits/linear-erp/internal/suites"
	_ "github.com/LinearBits/linear-erp/internal/suites/supply"
)

func init() { registerSuite(suites.SuiteSupply) }
