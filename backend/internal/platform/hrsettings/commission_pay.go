package hrsettings

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Keys of how approved sales commission is paid.
const (
	KeyCommissionWithPayroll = "commission_with_payroll"
	KeyCommissionPayName     = "commission_pay_name"
	KeyCommissionTaxable     = "commission_taxable"
)

// MaxCommissionPayName is the longest name of the payslip line.
const MaxCommissionPayName = 120

// CommissionPay says who pays approved commission. Off, it is paid on its own
// from the Commissions page; on, payroll runs pay it, and nothing else does.
type CommissionPay struct {
	CommissionWithPayroll bool
	// CommissionPayName is the line on the payslip, and CommissionTaxable
	// whether income tax counts it.
	CommissionPayName string
	CommissionTaxable bool
}

func commissionPayDefaults() CommissionPay {
	return CommissionPay{CommissionPayName: "Sales commission", CommissionTaxable: true}
}

func (s *CommissionPay) apply(key string, value any) {
	switch key {
	case KeyCommissionWithPayroll:
		s.CommissionWithPayroll = value.(bool)
	case KeyCommissionPayName:
		s.CommissionPayName = strings.TrimSpace(value.(string))
	case KeyCommissionTaxable:
		s.CommissionTaxable = value.(bool)
	}
}

func isCommissionPayKey(key string) bool {
	return slices.Contains([]string{KeyCommissionWithPayroll, KeyCommissionPayName, KeyCommissionTaxable}, key)
}

func validateCommissionPay(key string, value any) error {
	if key == KeyCommissionPayName {
		name, ok := value.(string)
		if name = strings.TrimSpace(name); !ok || name == "" || utf8.RuneCountInString(name) > MaxCommissionPayName {
			return apperr.Validation(fmt.Sprintf("the payslip line of commission needs a name of up to %d characters", MaxCommissionPayName))
		}
		return nil
	}
	if _, ok := value.(bool); !ok {
		return apperr.Validation(key + " must be true or false")
	}
	return nil
}
