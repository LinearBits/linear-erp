// Package localepack holds the country localization packs a new company
// starts from: the chart of accounts and the account each posting symbol
// books to (finance), the default tax zone and its rules (tax), and the
// payroll income-tax brackets (payroll), each decided from the company's
// stored country and currency (LoadCompany). egypt.json is generated from the
// @linearbits/locale-egypt add-on (addons/locale-egypt) by
// scripts/generators/build-erp-packs.mjs; do not edit it by hand.
package localepack

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/countrydefaults"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Account is one account of a pack's chart.
type Account struct {
	Code    string `json:"code"`
	NameEn  string `json:"nameEn"`
	NameAr  string `json:"nameAr"`
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	System  bool   `json:"system"`
	// Parent is the parent account's code; empty for a top-level account.
	Parent string `json:"parent"`
}

// Name is the account name a company's chart shows: Arabic, then English,
// as the Egyptian companies' books name their accounts.
func (a Account) Name() string {
	if strings.TrimSpace(a.NameAr) == "" {
		return a.NameEn
	}
	return a.NameAr + " - " + a.NameEn
}

// PostingAccount is the chart account a posting symbol books to.
type PostingAccount struct {
	Symbol string `json:"symbol"`
	Code   string `json:"code"`
}

// TaxRule is a tax charged on every taxable line in its zone.
type TaxRule struct {
	Code string  `json:"code"`
	Name string  `json:"name"`
	Rate float64 `json:"rate"`
}

// TaxZone is a tax zone and the rules it charges.
type TaxZone struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CountryCode string    `json:"countryCode"`
	IsDefault   bool      `json:"isDefault"`
	Rules       []TaxRule `json:"rules"`
}

// PayrollBracket is a band of the payroll income tax, in the pack's currency
// of annual taxable income; UpTo is nil for the open-ended top band.
type PayrollBracket struct {
	Name string   `json:"name"`
	From float64  `json:"from"`
	UpTo *float64 `json:"upTo"`
	Rate float64  `json:"rate"`
}

// Locale is a country's pack. Callers must not modify it.
type Locale struct {
	Package         string           `json:"package"`
	Version         string           `json:"version"`
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	Country         string           `json:"country"`
	Currency        string           `json:"currency"`
	Accounts        []Account        `json:"accounts"`
	PostingAccounts []PostingAccount `json:"postingAccounts"`
	TaxZones        []TaxZone        `json:"taxZones"`
	PayrollBrackets []PayrollBracket `json:"payrollBrackets"`
}

// DefaultTaxZone is the zone a company's documents use unless another applies.
func (l *Locale) DefaultTaxZone() (TaxZone, bool) {
	for _, z := range l.TaxZones {
		if z.IsDefault {
			return z, true
		}
	}
	return TaxZone{}, false
}

//go:embed egypt.json
var egyptJSON []byte

var egypt = mustParse(egyptJSON)

func mustParse(raw []byte) *Locale {
	var l Locale
	if err := json.Unmarshal(raw, &l); err != nil {
		panic(fmt.Sprintf("localepack: %v", err))
	}
	return &l
}

// Egypt is the Egypt pack.
func Egypt() *Locale { return egypt }

// ForCompany returns the pack of a company's country: Egypt for a company
// whose country is Egypt (an ISO code, English name or alias
// countrydefaults knows), or that names no country and keeps its books in
// EGP. Other companies have no pack.
func ForCompany(country, currency string) (*Locale, bool) {
	if strings.TrimSpace(country) != "" {
		d, ok := countrydefaults.Lookup(country)
		if ok && d.ISO2 == egypt.Country {
			return egypt, true
		}
		return nil, false
	}
	if strings.EqualFold(strings.TrimSpace(currency), egypt.Currency) {
		return egypt, true
	}
	return nil, false
}

// StandardSalesTax is the sales tax a company charges unless its owner names
// another rate: its country's standard rate (countrydefaults) or, for a
// company that has a pack only by the currency of its books (an EGP company
// naming no country), the rate of the pack's default zone. ok is false when
// neither names one.
func StandardSalesTax(country, currency string) (rate float64, name string, ok bool) {
	if d, known := countrydefaults.Lookup(country); known {
		return d.TaxRate, d.TaxName, true
	}
	if l, hasPack := ForCompany(country, currency); hasPack {
		if z, hasZone := l.DefaultTaxZone(); hasZone && len(z.Rules) > 0 {
			return z.Rules[0].Rate, z.Rules[0].Name, true
		}
	}
	return 0, "", false
}

// Company is a company's country and currency as its row stores them, which
// decide its pack and what the pack gives it.
type Company struct {
	Country  string
	Currency string
}

// RowReader reads a stored row by entity and id, as the CRUD port does.
type RowReader interface {
	Get(ctx context.Context, entity, id string) (map[string]any, error)
}

// LoadCompany reads a company's country and currency from its row. The
// finance, tax and payroll company.provisioned subscribers all decide by it,
// never by the event's payload, so they agree on a company, and an event
// enqueued before the payload carried the country and currency, or delivered
// after the company was edited, resolves from the company as it is. A company
// whose row is gone has neither, so no pack.
func LoadCompany(ctx context.Context, rows RowReader, companyID string) (Company, error) {
	row, err := rows.Get(ctx, "Company", companyID)
	if err != nil && !apperr.IsNotFound(err) {
		return Company{}, fmt.Errorf("read company: %w", err)
	}
	text := func(v any) string {
		s, _ := v.(string)
		return strings.TrimSpace(s)
	}
	return Company{Country: text(row["country"]), Currency: text(row["currency"])}, nil
}

// Locale is the company's pack (ForCompany).
func (c Company) Locale() (*Locale, bool) { return ForCompany(c.Country, c.Currency) }

// PayrollBrackets is the income-tax table the company's pack gives it: the
// pack's brackets when the company keeps its books, and so pays its staff, in
// the pack's currency, else none. The bands are amounts of that currency
// (annual EGP for Egypt), so an Egyptian company paying in USD would see a
// $3,000 month fall in the 0% band. The chart of accounts and the VAT zone
// hold no amounts, so an Egyptian company keeping USD books still takes them.
func (c Company) PayrollBrackets() []PayrollBracket {
	l, ok := c.Locale()
	if !ok || !strings.EqualFold(strings.TrimSpace(c.Currency), l.Currency) {
		return nil
	}
	return l.PayrollBrackets
}

// StandardSalesTax is the company's standard sales tax (StandardSalesTax).
func (c Company) StandardSalesTax() (rate float64, name string, ok bool) {
	return StandardSalesTax(c.Country, c.Currency)
}
