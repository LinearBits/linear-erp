package hrsettings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Keys of what a leaver is paid (final settlements). None has a value until
// the company sets one: what the law gives differs by country, and the
// company's accountant decides it.
const (
	KeyLeavingMonthDays     = "leaving_month_days"
	KeyLeavingLeaveTaxable  = "leaving_leave_taxable"
	KeyServiceTiers         = "end_of_service_tiers"
	KeyServiceResignedTiers = "end_of_service_resigned_tiers"
	KeyServiceMinYears      = "end_of_service_min_years"
	KeyServiceMaxMonths     = "end_of_service_max_months"
	KeyServiceWholeYears    = "end_of_service_whole_years"
	KeyServiceTaxable       = "end_of_service_taxable"
)

// Units of an end-of-service tier.
const (
	ServiceUnitDays   = "days"
	ServiceUnitMonths = "months"
)

// Limits on the values.
const (
	MaxLeavingMonthDays = 31
	MaxServiceTiers     = 10
	MaxServiceYears     = 60
	MaxServiceMonths    = 240
)

// ServiceTier is what each year of service from FromYears on earns: Amount
// days or months of pay.
type ServiceTier struct {
	FromYears float64 `json:"from_years"`
	Amount    float64 `json:"amount"`
	Unit      string  `json:"unit"`
}

// ShareTier is the part of the award (percent) somebody who resigns after
// FromYears of service keeps.
type ShareTier struct {
	FromYears float64 `json:"from_years"`
	Percent   float64 `json:"percent"`
}

// Leaving are the settings of a final settlement.
type Leaving struct {
	// LeavingMonthDays is what a month's pay is divided by for the pay of a
	// day; 0 is not set, and then nothing counted in days can be paid.
	LeavingMonthDays    float64
	LeavingLeaveTaxable bool
	// ServiceTiers are the end-of-service award; none is no award.
	ServiceTiers []ServiceTier
	// ServiceResignedTiers are what is left of it for somebody who resigns; none
	// is all of it.
	ServiceResignedTiers []ShareTier
	// ServiceMinYears is the service it takes to earn an award at all, and
	// ServiceMaxMonths the most it can be, in months of pay (0: no limit).
	ServiceMinYears  float64
	ServiceMaxMonths float64
	// ServiceWholeYears counts completed years only; off, the last part of a
	// year counts by its days.
	ServiceWholeYears bool
	ServiceTaxable    bool
}

func leavingDefaults() Leaving {
	return Leaving{LeavingLeaveTaxable: true, ServiceTaxable: true}
}

func (s *Leaving) apply(key string, value any) {
	switch key {
	case KeyLeavingMonthDays:
		s.LeavingMonthDays, _ = floatValue(value)
	case KeyLeavingLeaveTaxable:
		s.LeavingLeaveTaxable = value.(bool)
	case KeyServiceTiers:
		s.ServiceTiers, _ = decodeList[ServiceTier](value)
	case KeyServiceResignedTiers:
		s.ServiceResignedTiers, _ = decodeList[ShareTier](value)
	case KeyServiceMinYears:
		s.ServiceMinYears, _ = floatValue(value)
	case KeyServiceMaxMonths:
		s.ServiceMaxMonths, _ = floatValue(value)
	case KeyServiceWholeYears:
		s.ServiceWholeYears = value.(bool)
	case KeyServiceTaxable:
		s.ServiceTaxable = value.(bool)
	}
}

func isLeavingKey(key string) bool {
	return slices.Contains([]string{
		KeyLeavingMonthDays, KeyLeavingLeaveTaxable, KeyServiceTiers, KeyServiceResignedTiers,
		KeyServiceMinYears, KeyServiceMaxMonths, KeyServiceWholeYears, KeyServiceTaxable,
	}, key)
}

func validateLeaving(key string, value any) error {
	switch key {
	case KeyLeavingMonthDays:
		if n, ok := floatValue(value); !ok || (n != 0 && (n < 1 || n > MaxLeavingMonthDays)) {
			return apperr.Validation(fmt.Sprintf("the days in a month of pay must be a number from 1 to %d, or 0 for not set", MaxLeavingMonthDays))
		}
	case KeyLeavingLeaveTaxable, KeyServiceWholeYears, KeyServiceTaxable:
		if _, ok := value.(bool); !ok {
			return apperr.Validation(key + " must be true or false")
		}
	case KeyServiceMinYears:
		return floatInRange("the years of service before an award", value, 0, MaxServiceYears)
	case KeyServiceMaxMonths:
		return floatInRange("the most an award can be (months of pay)", value, 0, MaxServiceMonths)
	case KeyServiceTiers:
		return validateServiceTiers(value)
	case KeyServiceResignedTiers:
		return validateShareTiers(value)
	}
	return nil
}

func validateServiceTiers(value any) error {
	tiers, ok := decodeList[ServiceTier](value)
	if !ok || len(tiers) > MaxServiceTiers {
		return apperr.Validation(fmt.Sprintf("the end-of-service steps are a list of up to %d", MaxServiceTiers))
	}
	for i, t := range tiers {
		if err := risingYears(t.FromYears, i, func(j int) float64 { return tiers[j].FromYears }); err != nil {
			return err
		}
		most := 366.0
		switch t.Unit {
		case ServiceUnitDays:
		case ServiceUnitMonths:
			most = 12
		default:
			return apperr.Validation("an end-of-service step pays days or months")
		}
		if !(t.Amount > 0) || t.Amount > most {
			return apperr.Validation(fmt.Sprintf("an end-of-service step pays more than 0 and at most %g %s for a year of service", most, t.Unit))
		}
	}
	return nil
}

func validateShareTiers(value any) error {
	tiers, ok := decodeList[ShareTier](value)
	if !ok || len(tiers) > MaxServiceTiers {
		return apperr.Validation(fmt.Sprintf("the steps for somebody who resigns are a list of up to %d", MaxServiceTiers))
	}
	for i, t := range tiers {
		if err := risingYears(t.FromYears, i, func(j int) float64 { return tiers[j].FromYears }); err != nil {
			return err
		}
		if t.Percent < 0 || t.Percent > 100 {
			return apperr.Validation("somebody who resigns keeps between 0 and 100% of the award")
		}
	}
	if len(tiers) > 0 && tiers[0].FromYears != 0 {
		return apperr.Validation("the first step for somebody who resigns starts at 0 years, so that every length of service has one")
	}
	return nil
}

func risingYears(from float64, i int, at func(int) float64) error {
	if from < 0 || from > MaxServiceYears {
		return apperr.Validation(fmt.Sprintf("years of service are a number from 0 to %d", MaxServiceYears))
	}
	if i > 0 && from <= at(i-1) {
		return apperr.Validation("each step starts at more years of service than the one before it")
	}
	return nil
}

// decodeList reads a stored or posted JSON list. ok is false for anything else,
// and for an entry with a field the type does not have.
func decodeList[T any](value any) ([]T, bool) {
	if value == nil {
		return nil, true
	}
	if list, isList := value.([]T); isList {
		return list, true
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	out := []T{}
	if dec.Decode(&out) != nil {
		return nil, false
	}
	return out, true
}
