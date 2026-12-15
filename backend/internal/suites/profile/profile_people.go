//go:build !erp_custom || erp_people

package profile

import (
	"github.com/LinearBits/linear-erp/internal/suites"
	_ "github.com/LinearBits/linear-erp/internal/suites/people"
)

func init() { registerSuite(suites.SuitePeople) }
