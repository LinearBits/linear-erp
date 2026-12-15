package service

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// payloadColumns hold a whole record as one document, fields the role may not
// read included. No widget groups, filters, sorts or dates by one.
var payloadColumns = map[string]bool{"raw_payload": true, "metadata": true}

// widgetColumns is what a widget query may do with a column its config names.
type widgetColumns struct {
	// types are the columns of the entity's table. Nil when they could not be
	// read (err says why); nothing is then grouped or added up in SQL.
	types    map[string]repository.EntityColumn
	err      error
	readable func(name string) bool
}

func (s *DefaultConfigService) widgetColumns(ctx context.Context, entity string) widgetColumns {
	lookup := s.columnTypes
	if lookup == nil {
		lookup = s.repo.EntityColumns
	}
	types, err := lookup(ctx, entity)
	if err != nil {
		types = nil
	}
	return widgetColumns{types: types, err: err, readable: func(name string) bool {
		_, ok := s.auth.StripReadRestrictedFields(ctx, entity, map[string]any{name: 0})[name]
		return ok
	}}
}

// named reports a column name a widget may use at all: a plain identifier
// that is not a payload or a secret, and that the caller's role may read.
func (c widgetColumns) named(name string) bool {
	return safeFilterKey(name) && !payloadColumns[strings.ToLower(name)] && !entitypolicy.IsSecretField(name) && c.readable(name)
}

// scalar reports a real column of one plain value per row that the caller
// may read: the only kind a widget groups by.
func (c widgetColumns) scalar(name string) bool {
	column, ok := c.types[name]
	return ok && column.Scalar() && c.named(name)
}

// number reports a readable column that can be added up.
func (c widgetColumns) number(name string) bool {
	column, ok := c.types[name]
	return ok && column.Number() && c.named(name)
}

// refuse refuses a widget that filters, sorts or dates its rows by a field
// the caller's role may not read, or by a column that is not one plain value.
// The rows come back with a hidden field stripped and a sum of it is refused,
// but a filter or a sort still answers questions about it (which products
// cost more than 50; the order of salaries), so it gets the same field-level
// read rule.
func (c widgetColumns) refuse(config map[string]any) error {
	var names []string
	if extra, ok := config["filters"].(map[string]any); ok {
		for k := range extra {
			if safeFilterKey(k) {
				names = append(names, k)
			}
		}
	}
	for _, key := range []string{"dateField", "date_field"} {
		if name, _ := config[key].(string); safeFilterKey(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		if !c.readable(name) {
			return apperr.Forbidden("field " + name + " is not readable")
		}
		if column, known := c.types[name]; !c.named(name) || (known && !column.Scalar()) {
			return apperr.Validation("field " + name + " cannot filter or date a widget")
		}
	}
	if sort, _ := config["sort"].(string); strings.TrimSpace(sort) != "" {
		if name := strings.TrimLeft(strings.TrimSpace(sort), "+-"); !c.readable(name) {
			return apperr.Forbidden("field " + name + " is not readable")
		}
	}
	return nil
}

// dateField is the column a widget's period is applied to and its series is
// cut into days by: the configured one, or created_at when the config names
// none or names a field the entity does not have (sale_date on an invoice).
func (c widgetColumns) dateField(config map[string]any) (string, error) {
	name, _ := config["dateField"].(string)
	if strings.TrimSpace(name) == "" {
		name, _ = config["date_field"].(string)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "created_at"
	}
	if !safeFilterKey(name) {
		return "", apperr.Validation("config.dateField is not a field name")
	}
	if c.types == nil {
		return name, nil
	}
	if column, ok := c.types[name]; ok {
		if !column.Day() {
			return "", apperr.Validation("config.dateField: " + name + " is not a date")
		}
		return name, nil
	}
	if column, ok := c.types["created_at"]; ok && column.Day() {
		return "created_at", nil
	}
	return "", apperr.Validation("config.dateField: this entity has no date field named " + name)
}

// applyWidgetPeriodFilter narrows filters to the widget's period; "today"
// starts at midnight in the company's timezone, as on the revenue widgets.
// The period never replaces a filter that is already there: a row scope kept
// on the same field would otherwise be dropped.
func (s *DefaultConfigService) applyWidgetPeriodFilter(ctx context.Context, companyID string, filters, config map[string]any, cols widgetColumns) error {
	period, _ := config["period"].(string)
	if period == "" {
		return nil
	}
	dateField, err := cols.dateField(config)
	if err != nil {
		return err
	}
	if _, taken := filters[dateField]; taken {
		return apperr.Validation("config.dateField: " + dateField + " is already filtered, so the period cannot be applied to it")
	}
	loc := validitywindow.Location(companyTimezone(ctx, s.crudPort, companyID))
	start, end, _, _ := getPeriodRange(period, loc)
	filters[dateField] = map[string]any{"$gte": start, "$lt": end}
	return nil
}
