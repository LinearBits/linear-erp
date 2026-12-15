//go:build !erp_custom || erp_commerce

package profile

import (
	"github.com/LinearBits/linear-erp/internal/suites"
	_ "github.com/LinearBits/linear-erp/internal/suites/commerce"
)

func init() { registerSuite(suites.SuiteCommerce) }
