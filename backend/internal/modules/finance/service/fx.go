package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// documentFX is how a document's amounts convert to the company base
// currency. Rate is 1 unless Foreign.
type documentFX struct {
	Currency string
	Base     string
	Rate     float64
	RateDate time.Time
	Foreign  bool
}

// toBase converts a document amount to base currency, rounded to the base
// currency's minor units.
func (fx documentFX) toBase(amount float64) float64 {
	if !fx.Foreign {
		return amount
	}
	return fx.roundBase(amount * fx.Rate)
}

// roundBase rounds a base-currency amount to the base currency's minor units.
func (fx documentFX) roundBase(amount float64) float64 {
	return money.Round(amount, money.Decimals(fx.Base))
}

func (fx documentFX) note() string {
	if !fx.Foreign {
		return ""
	}
	return fmt.Sprintf("Converted from %s at %s %s per %s (rate of %s)",
		fx.Currency, strconvRate(fx.Rate), fx.Base, fx.Currency, fx.RateDate.Format("2006-01-02"))
}

func strconvRate(rate float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.10f", rate), "0"), ".")
}

func normalizeCurrencyCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// companyBaseCurrency is the company base currency: companies.currency, its
// only source.
func (s *DefaultService) companyBaseCurrency(ctx context.Context, tenantID, companyID string) (string, error) {
	return s.financeRepo.CompanyBaseCurrency(ctx, tenantID, companyID)
}

// documentFXFor resolves how a document in currency, dated date, converts to
// the company base currency. A document without a currency, or in the base
// currency, posts at face value. A foreign-currency document without a rate in
// force is refused.
func (s *DefaultService) documentFXFor(ctx context.Context, tenantID, companyID, currency string, date time.Time, label string) (documentFX, error) {
	cur := normalizeCurrencyCode(currency)
	fx := documentFX{Currency: cur, Rate: 1}
	base, err := s.companyBaseCurrency(ctx, tenantID, companyID)
	if err != nil {
		return fx, err
	}
	fx.Base = base
	if cur == "" || base == cur {
		return fx, nil
	}
	if date.IsZero() {
		date = time.Now()
	}
	rate, eff, found, err := s.rateInForce(ctx, tenantID, companyID, cur, base, date)
	if err != nil {
		return fx, err
	}
	if !found {
		return fx, apperr.Validation(fmt.Sprintf(
			"%s is in %s but the company base currency is %s, and there is no %s/%s exchange rate dated on or before %s; add one under Finance > Exchange Rates or correct the document currency",
			label, cur, base, cur, base, date.Format("2006-01-02")))
	}
	fx.Rate, fx.RateDate, fx.Foreign = rate, eff, true
	return fx, nil
}

// approvalAmount is a document's amount in the company base currency, which
// approval chains' amounts are kept in (as a purchase order's is): at the
// document's own exchange rate when it has one, else at today's. A document
// in the base currency, or naming none, counts at face value.
func (s *DefaultService) approvalAmount(ctx context.Context, tenantID, companyID, currency string, amount, rate float64, label string) (float64, error) {
	cur := normalizeCurrencyCode(currency)
	if cur == "" || amount == 0 {
		return amount, nil
	}
	base, err := s.companyBaseCurrency(ctx, tenantID, companyID)
	if err != nil {
		return 0, err
	}
	if base == "" || cur == base {
		return amount, nil
	}
	fx := documentFX{Currency: cur, Base: base, Rate: rate, Foreign: true}
	if !(rate > 0) || math.IsInf(rate, 0) {
		today := localAccountingDay(time.Now(), s.companyLocation(ctx, companyID))
		if fx, err = s.documentFXFor(ctx, tenantID, companyID, cur, today, label); err != nil {
			return 0, err
		}
	}
	return fx.toBase(amount), nil
}

// defaultFXRateMaxAgeDays is how old a rate may be when the company sets no
// limit of its own (companies.fx_rate_max_age_days).
const defaultFXRateMaxAgeDays = 31

// rateInForce is the latest from→to rate dated on or before date. A rate
// older than the company's limit (fx_rate_max_age_days) is refused: it no
// longer says what the currency is worth.
func (s *DefaultService) rateInForce(ctx context.Context, tenantID, companyID, from, to string, date time.Time) (float64, time.Time, bool, error) {
	rate, eff, found, err := s.financeRepo.LatestExchangeRate(ctx, tenantID, companyID, from, to, date)
	if err != nil || !found {
		return rate, eff, found, err
	}
	if !(rate > 0) || math.IsInf(rate, 0) || math.IsNaN(rate) {
		return 0, eff, false, apperr.Validation(fmt.Sprintf("the %s/%s exchange rate dated %s is invalid", from, to, eff.Format(time.DateOnly)))
	}
	maxAge := defaultFXRateMaxAgeDays
	if s.Repo() != nil {
		company, err := s.Repo().Get(ctx, "Company", companyID)
		if err != nil && !apperr.IsClientStatus(err) {
			return 0, eff, false, err
		}
		if err == nil && company != nil {
			if days := int(conv.ToFloat64(company["fx_rate_max_age_days"])); days > 0 {
				maxAge = days
			}
		}
	}
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	if age := int(day(date).Sub(day(eff)).Hours() / 24); age > maxAge {
		return 0, eff, false, apperr.Validation(fmt.Sprintf(
			"the latest %s/%s exchange rate is dated %s, %d days before %s; rates older than %d days are not used: add a current rate under Finance > Exchange Rates",
			from, to, eff.Format(time.DateOnly), age, date.Format(time.DateOnly), maxAge))
	}
	return rate, eff, true, nil
}

// BaseCurrencyRate implements plugincaps.BaseCurrencyRater for other modules
// (purchasing and receiving value foreign-currency receipts with it).
func (s *DefaultService) BaseCurrencyRate(ctx context.Context, req plugincaps.BaseCurrencyRateRequest) (plugincaps.BaseCurrencyRate, error) {
	tenant.BackfillScope(ctx, &req.TenantID, &req.CompanyID)
	fx, err := s.documentFXFor(ctx, req.TenantID, req.CompanyID, req.Currency, req.Date, req.Label)
	if err != nil {
		return plugincaps.BaseCurrencyRate{Rate: 1}, err
	}
	return plugincaps.BaseCurrencyRate{Rate: fx.Rate, Base: fx.Base, Foreign: fx.Foreign}, nil
}

var _ plugincaps.BaseCurrencyRater = (*DefaultService)(nil)

// paymentInvoiceRate is the rate the invoice a payment settles was booked at
// (recorded on the invoice by its posting), which is the rate its
// receivable/payable is relieved at. The payment must be in the invoice's
// currency. A foreign invoice that was not journaled is relieved at the
// payment's rate: no exchange difference.
func paymentInvoiceRate(fx documentFX, inv map[string]any) (float64, error) {
	effective := func(code string) string {
		if code == "" {
			return fx.Base
		}
		return code
	}
	invCur := effective(normalizeCurrencyCode(crud.Stringify(inv["currency"])))
	payCur := effective(fx.Currency)
	// Without a base currency nothing is converted and labels are not trusted.
	if fx.Base != "" && invCur != "" && payCur != "" && invCur != payCur {
		return 0, apperr.Validation(fmt.Sprintf("payment currency %s does not match the invoice currency %s", payCur, invCur))
	}
	if invCur == "" || invCur == fx.Base {
		return 1, nil
	}
	if raw := inv["exchange_rate"]; raw != nil {
		rate, valid := conv.AsFloat64(raw)
		if !valid || rate < 0 {
			return 0, apperr.Validation("invoice has an invalid stored exchange rate")
		}
		if rate > 0 {
			return rate, nil
		}
	}
	return fx.Rate, nil
}

// ExchangeRate is the rate converting one unit of from into to on date, read
// from the dated exchange-rate table (the one rate source of the ledger): a
// rate entered for the pair in either direction, else the cross rate through
// the company base currency. Missing rates are refused, never assumed 1:1.
func (s *DefaultService) ExchangeRate(ctx context.Context, from, to string, date time.Time) (float64, error) {
	from, to = normalizeCurrencyCode(from), normalizeCurrencyCode(to)
	if from == "" || to == "" {
		return 0, apperr.Validation("from and to currency codes are required")
	}
	if from == to {
		return 1, nil
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return 0, err
	}
	if date.IsZero() {
		date = time.Now()
	}
	pairRate := func(a, b string) (float64, bool, error) {
		if a == b {
			return 1, true, nil
		}
		rate, _, found, err := s.rateInForce(ctx, resolved.TenantID, resolved.CompanyID, a, b, date)
		if err != nil {
			return 0, false, err
		}
		return rate, found, nil
	}
	// A direct rate that is too old (or invalid) is not the end: current
	// rates of both currencies against the base still give the cross rate.
	// Its refusal is what the caller reads when the cross rate is missing too.
	rate, ok, directErr := pairRate(from, to)
	if directErr == nil && ok {
		return rate, nil
	}
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return 0, err
	}
	if from != base && to != base {
		fromBase, okFrom, err := pairRate(from, base)
		if err != nil && directErr == nil {
			return 0, err
		}
		toBase, okTo, err2 := pairRate(to, base)
		if err2 != nil && directErr == nil {
			return 0, err2
		}
		if err == nil && err2 == nil && okFrom && okTo {
			return fromBase / toBase, nil
		}
	}
	if directErr != nil {
		return 0, directErr
	}
	return 0, apperr.Validation(fmt.Sprintf(
		"there is no %s/%s exchange rate dated on or before %s; add one under Finance > Exchange Rates",
		from, to, date.Format("2006-01-02")))
}

// ConvertCurrency converts amount from one currency to another at today's
// rate, rounded to the target currency's minor units.
func (s *DefaultService) ConvertCurrency(ctx context.Context, amount float64, from, to string) (float64, float64, error) {
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0, 0, apperr.Validation("amount must be a finite number")
	}
	rate, err := s.ExchangeRate(ctx, from, to, time.Now())
	if err != nil {
		return 0, 0, err
	}
	return money.Round(amount*rate, money.Decimals(to)), rate, nil
}
