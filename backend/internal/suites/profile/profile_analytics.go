//go:build !erp_custom || erp_analytics

package profile

import (
	"github.com/LinearBits/linear-erp/internal/suites"
	_ "github.com/LinearBits/linear-erp/internal/suites/analytics"
)

func init() { registerSuite(suites.SuiteAnalytics) }
