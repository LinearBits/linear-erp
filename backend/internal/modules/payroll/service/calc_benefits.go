package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// benefitCharge is one benefit enrolment's monthly contributions and the
// dates it covers (to is zero while the enrolment is open).
type benefitCharge struct {
	employee, employer float64
	preTax             bool
	from, to           time.Time
}

// benefitAmounts are an employee's benefit contributions for a pay period.
type benefitAmounts struct {
	preTax, postTax, employer float64
}

// payrollBenefits loads, per employee, the benefit enrolments covering any
// day of the period: active ones, and terminated ones whose end date falls
// in or after the period start. A company without the benefits module has
// none.
func payrollBenefits(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	tenantID, companyID string,
	period payrollPeriod,
) (map[string][]benefitCharge, error) {
	scoped := func(f map[string]any) map[string]any {
		f["company_id"] = companyID
		if tenantID != "" {
			f["tenant_id"] = tenantID
		}
		f["__skip_total"] = true
		return f
	}
	batch := int32(pagination.InternalScanBatch)
	list := func(entity string, filter map[string]any) ([]map[string]any, error) {
		var out []map[string]any
		for offset := int32(0); ; offset += batch {
			page, _, err := crudPort.List(ctx, entity, scoped(filter), batch, offset)
			if err != nil {
				return nil, err
			}
			out = append(out, page...)
			if len(page) < int(batch) {
				return out, nil
			}
		}
	}

	// Archived ones too: an enrolment may be archived once it is terminated,
	// and the days it still covered in this period are owed all the same.
	enrolments, err := list("BenefitEnrollment", map[string]any{
		"enrollment_date":  map[string]any{"$lte": period.end.Format("2006-01-02")},
		"include_archived": true,
	})
	if err != nil {
		return nil, fmt.Errorf("list benefit enrollments: %w", err)
	}
	if len(enrolments) == 0 {
		return nil, nil
	}
	plans, err := list("BenefitPlan", map[string]any{"include_archived": true})
	if err != nil {
		return nil, fmt.Errorf("list benefit plans: %w", err)
	}
	preTax := make(map[string]bool, len(plans))
	for _, p := range plans {
		preTax[mapString(p, "id")] = mapBool(p, "pre_tax")
	}

	out := map[string][]benefitCharge{}
	for _, e := range enrolments {
		from, ok := mapDate(e, "enrollment_date")
		if !ok || from.After(period.end) || mapString(e, "company_id") != companyID {
			continue
		}
		var to time.Time
		switch strings.ToLower(strings.TrimSpace(mapString(e, "status"))) {
		case "active":
		case "terminated":
			end, ok := mapDate(e, "end_date")
			if !ok || end.Before(period.start) {
				continue
			}
			to = end
		default:
			continue
		}
		emp := mapString(e, "employee_id")
		out[emp] = append(out[emp], benefitCharge{
			employee: conv.ToFloat64(e["employee_cost"]),
			employer: conv.ToFloat64(e["employer_cost"]),
			preTax:   preTax[mapString(e, "benefit_plan_id")],
			from:     from,
			to:       to,
		})
	}
	return out, nil
}

// benefitsFor prorates an employee's monthly contributions to the days of
// the period they were both employed and covered, in minor units of the
// payroll currency (decimals).
func benefitsFor(emp map[string]any, charges []benefitCharge, period payrollPeriod, decimals int) benefitAmounts {
	var b benefitAmounts
	total := period.days()
	if total <= 0 {
		return b
	}
	months := period.months()
	empFrom, empTo := period.employedWindow(emp)
	for _, c := range charges {
		from, to := empFrom, empTo
		if c.from.After(from) {
			from = c.from
		}
		if !c.to.IsZero() && c.to.Before(to) {
			to = c.to
		}
		days := inclusiveDays(from, to)
		if days <= 0 {
			continue
		}
		scale := months * float64(days) / float64(total)
		employee := money.Round(c.employee*scale, decimals)
		if c.preTax {
			b.preTax += employee
		} else {
			b.postTax += employee
		}
		b.employer += money.Round(c.employer*scale, decimals)
	}
	b.preTax = money.Round(b.preTax, decimals)
	b.postTax = money.Round(b.postTax, decimals)
	b.employer = money.Round(b.employer, decimals)
	return b
}
