//go:build !erp_custom || erp_automation

package profile

import (
	"github.com/LinearBits/linear-erp/internal/suites"
	_ "github.com/LinearBits/linear-erp/internal/suites/automation"
)

func init() { registerSuite(suites.SuiteAutomation) }
