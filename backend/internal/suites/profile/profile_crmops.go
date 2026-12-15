//go:build !erp_custom || erp_crmops

package profile

import (
	"github.com/LinearBits/linear-erp/internal/suites"
	_ "github.com/LinearBits/linear-erp/internal/suites/crmops"
)

func init() { registerSuite(suites.SuiteCRMOps) }
