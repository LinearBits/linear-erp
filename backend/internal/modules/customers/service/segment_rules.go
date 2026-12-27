package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// SegmentRule is one thing a segment asks of its members.
//
//	spent, orders    at_least | at_most    value, in the last days (0: ever)
//	last_purchase    within | before       days
//	last_purchase    never
//	group, city, tag in | not_in           a list
//	custom_fields.x  is | is_not | contains | at_least | at_most   value
//	custom_fields.x  empty | filled
type SegmentRule struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value any    `json:"value,omitempty"`
	Days  int    `json:"days,omitempty"`
}

const (
	matchAll = "all"
	matchAny = "any"

	maxSegmentRules  = 20
	maxSegmentValues = 100
	maxSegmentDays   = 3650
	maxSegmentText   = 200
)

// segmentColumns are the customer's fields behind a rule. A role that may not
// see one cannot ask about it, since the answer would give it away.
var segmentColumns = map[string][]string{
	"group":    {"customer_group_id"},
	"city":     {"shipping_city", "billing_city"},
	"tag":      {"tags"},
	"birthday": {"date_of_birth"},
}

// customFieldOps are the list filters the rules on own fields stand for.
var customFieldOps = map[string]string{
	"is": "$eq", "is_not": "$ne", "contains": "$contains", "at_least": "$gte", "at_most": "$lte",
}

func ruleError(i int, message string) error {
	return apperr.Validation(message).WithDetails(map[string]any{"field": fmt.Sprintf("rules.%d", i), "rule": i})
}

// readsPurchases says whether a rule asks what the customer bought.
func (r SegmentRule) readsPurchases() bool {
	return r.Field == "spent" || r.Field == "orders" || r.Field == "last_purchase"
}

// normal is the rule as it is stored, or why it cannot be.
func (r SegmentRule) normal(i int, own customfields.Fields) (SegmentRule, error) {
	r.Field, r.Op = strings.TrimSpace(r.Field), strings.TrimSpace(r.Op)
	oneOf := func(ops ...string) error {
		if !slices.Contains(ops, r.Op) {
			return ruleError(i, fmt.Sprintf("%q cannot be asked of %s", r.Op, r.Field))
		}
		return nil
	}
	switch {
	case r.Field == "spent" || r.Field == "orders":
		value, ok := conv.AsFloat64(r.Value)
		if !ok || value < 0 || value > 1e12 || (r.Field == "orders" && value != math.Trunc(value)) {
			return r, ruleError(i, "enter a number of 0 or more")
		}
		if r.Days < 0 || r.Days > maxSegmentDays {
			return r, ruleError(i, fmt.Sprintf("choose between 1 and %d days, or 0 for ever", maxSegmentDays))
		}
		r.Value = value
		return r, oneOf("at_least", "at_most")
	case r.Field == "last_purchase":
		r.Value = nil
		if r.Op == "never" {
			r.Days = 0
			return r, nil
		}
		if r.Days < 1 || r.Days > maxSegmentDays {
			return r, ruleError(i, fmt.Sprintf("choose between 1 and %d days", maxSegmentDays))
		}
		return r, oneOf("within", "before")
	case r.Field == "birthday":
		if err := oneOf("this_month", "within", "in_month", "filled", "empty"); err != nil {
			return r, err
		}
		switch r.Op {
		case "this_month", "filled", "empty":
			r.Days = 0
			r.Value = nil
		case "within":
			r.Value = nil
			if r.Days < 1 || r.Days > 365 {
				return r, ruleError(i, "choose between 1 and 365 days")
			}
		case "in_month":
			r.Days = 0
			values, err := ruleList(i, r.Value)
			if err != nil {
				return r, err
			}
			months := make([]string, 0, len(values))
			for _, rawMonth := range values {
				m, err := strconv.Atoi(strings.TrimSpace(rawMonth))
				if err != nil || m < 1 || m > 12 {
					return r, ruleError(i, "choose months from 1 to 12")
				}
				canonical := strconv.Itoa(m)
				if !slices.Contains(months, canonical) {
					months = append(months, canonical)
				}
			}
			r.Value = months
		}
		return r, nil
	case segmentColumns[r.Field] != nil:
		r.Days = 0
		values, err := ruleList(i, r.Value)
		r.Value = values
		if err != nil {
			return r, err
		}
		return r, oneOf("in", "not_in")
	}
	if _, ok := customfields.KeyOf(r.Field); !ok {
		return r, ruleError(i, fmt.Sprintf("a segment cannot ask about %q", r.Field))
	}
	r.Days = 0
	if r.Op == "empty" || r.Op == "filled" {
		r.Value = nil
	} else if customFieldOps[r.Op] == "" {
		return r, oneOf()
	}
	_, err := r.ownFilter(i, own)
	return r, err
}

func ruleList(i int, raw any) ([]string, error) {
	items, ok := raw.([]any)
	if text, is := raw.([]string); is {
		items, ok = make([]any, len(text)), true
		for n := range text {
			items[n] = text[n]
		}
	}
	out := []string{}
	for _, item := range items {
		text, is := item.(string)
		text = strings.Join(strings.Fields(text), " ")
		if !is || utf8.RuneCountInString(text) > maxSegmentText {
			return out, ruleError(i, "one of the choices is not valid")
		}
		if text != "" && !slices.Contains(out, text) {
			out = append(out, text)
		}
	}
	if !ok || len(out) == 0 || len(out) > maxSegmentValues {
		return out, ruleError(i, fmt.Sprintf("choose between 1 and %d", maxSegmentValues))
	}
	return out, nil
}

// ownFilter is the list filter a rule on an own field stands for.
func (r SegmentRule) ownFilter(i int, own customfields.Fields) (customfields.Filter, error) {
	var ask any
	if op := customFieldOps[r.Op]; op != "" {
		if r.Value == nil || r.Value == "" {
			return customfields.Filter{}, ruleError(i, "enter a value")
		}
		ask = map[string]any{op: r.Value}
	}
	filter, err := own.Filter(r.Field, ask)
	if err != nil {
		return filter, ruleError(i, apperr.ClientMessage(err))
	}
	return filter, nil
}

// normalRules checks the rules and returns them as they are stored.
func normalRules(rules []SegmentRule, own customfields.Fields) ([]SegmentRule, error) {
	if len(rules) > maxSegmentRules {
		return nil, apperr.Validation(fmt.Sprintf("a segment has at most %d rules", maxSegmentRules)).WithDetails(map[string]any{"field": "rules"})
	}
	out := make([]SegmentRule, len(rules))
	for i, rule := range rules {
		var err error
		if out[i], err = rule.normal(i, own); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// audienceOf turns rules into the question the repository asks. bought gives
// what everybody bought in the last days, 0 for ever.
func audienceOf(
	ctx context.Context, rules []SegmentRule, match string, own customfields.Fields, today string,
	bought func(ctx context.Context, days int) ([]repository.Bought, error),
) (repository.Audience, error) {
	a := repository.Audience{Bought: map[int][]repository.Bought{}}
	bind := func(v any) string {
		a.Args = append(a.Args, v)
		return fmt.Sprintf("$%d", len(a.Args))
	}
	spans := []int{0}
	conditions := make([]string, len(rules))
	for i, r := range rules {
		condition, err := r.condition(i, own, today, bind)
		if err != nil {
			return a, err
		}
		conditions[i] = "(" + condition + ")"
		if r.readsPurchases() && r.Field != "last_purchase" {
			spans = append(spans, r.Days)
		}
	}
	joint := " AND "
	if match == matchAny {
		joint = " OR "
	}
	a.Where = strings.Join(conditions, joint)
	for _, days := range spans {
		if _, read := a.Bought[days]; read {
			continue
		}
		rows, err := bought(ctx, days)
		if err != nil {
			return a, err
		}
		a.Bought[days] = rows
	}
	return a, nil
}

var purchaseBound = map[string]string{"at_least": ">=", "at_most": "<="}

func (r SegmentRule) condition(i int, own customfields.Fields, today string, bind func(any) string) (string, error) {
	switch r.Field {
	case "spent", "orders":
		return fmt.Sprintf("COALESCE(b%d.%s, 0) %s %s::float8", r.Days, r.Field, purchaseBound[r.Op], bind(r.Value)), nil
	case "last_purchase":
		if r.Op == "never" {
			return "b0.last_on IS NULL", nil
		}
		since := fmt.Sprintf("%s::date - %s::int", bind(today), bind(r.Days))
		if r.Op == "within" {
			return "COALESCE(b0.last_on > " + since + ", false)", nil
		}
		return "COALESCE(b0.last_on <= " + since + ", false)", nil
	case "birthday":
		switch r.Op {
		case "filled":
			return "c.date_of_birth IS NOT NULL", nil
		case "empty":
			return "c.date_of_birth IS NULL", nil
		case "this_month":
			return "EXTRACT(MONTH FROM c.date_of_birth)::int = EXTRACT(MONTH FROM " + bind(today) + "::date)::int", nil
		case "in_month":
			values, err := ruleList(i, r.Value)
			if err != nil {
				return "", err
			}
			months := make([]int, 0, len(values))
			for _, rawMonth := range values {
				m, err := strconv.Atoi(strings.TrimSpace(rawMonth))
				if err != nil || m < 1 || m > 12 {
					return "", ruleError(i, "choose months from 1 to 12")
				}
				months = append(months, m)
			}
			return "EXTRACT(MONTH FROM c.date_of_birth)::int = ANY(" + bind(months) + "::int[])", nil
		case "within":
			mmdd, err := upcomingMonthDays(today, r.Days)
			if err != nil {
				return "", ruleError(i, err.Error())
			}
			return "to_char(c.date_of_birth, 'MM-DD') = ANY(" + bind(mmdd) + "::text[])", nil
		}
	case "group", "city", "tag":
		values, err := ruleList(i, r.Value)
		if err != nil {
			return "", err
		}
		is := ""
		if r.Field == "group" {
			is = "COALESCE(c.customer_group_id, '') = ANY(" + bind(values) + "::text[])"
		} else {
			for n := range values {
				values[n] = strings.ToLower(values[n])
			}
			list := bind(values) + "::text[]"
			is = "lower(btrim(COALESCE(c.shipping_city, ''))) = ANY(" + list + ") OR lower(btrim(COALESCE(c.billing_city, ''))) = ANY(" + list + ")"
			if r.Field == "tag" {
				is = `EXISTS (SELECT 1 FROM jsonb_array_elements_text(CASE WHEN jsonb_typeof(c.tags) = 'array' THEN c.tags ELSE '[]'::jsonb END) AS tag(name)
					WHERE lower(btrim(tag.name)) = ANY(` + list + "))"
			}
		}
		if r.Op == "not_in" {
			return "NOT (" + is + ")", nil
		}
		return is, nil
	}
	filter, err := r.ownFilter(i, own)
	if err != nil {
		return "", err
	}
	condition, err := filter.SQL(bind)
	if err != nil {
		return "", err
	}
	if r.Op == "filled" {
		return "NOT " + condition, nil
	}
	return condition, nil
}

func upcomingMonthDays(today string, days int) ([]string, error) {
	if days < 1 || days > 365 {
		return nil, fmt.Errorf("choose between 1 and 365 days")
	}
	base, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return nil, fmt.Errorf("invalid date %q: %w", today, err)
	}
	out := make([]string, 0, days+1)
	for offset := 0; offset < days; offset++ {
		d := base.AddDate(0, 0, offset)
		token := d.Format("01-02")
		if !slices.Contains(out, token) {
			out = append(out, token)
		}
		// Include leap-day birthdays when checking through late Feb/early Mar in non-leap years.
		if token == "02-28" && !slices.Contains(out, "02-29") {
			out = append(out, "02-29")
		}
	}
	return out, nil
}

func decodeRules(raw []byte) ([]SegmentRule, error) {
	var rules []SegmentRule
	if err := json.Unmarshal(raw, &rules); err != nil {
		return nil, fmt.Errorf("read the rules of a segment: %w", err)
	}
	return rules, nil
}
