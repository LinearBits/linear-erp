package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Forecast model statuses. Only draft is a generic write; trainForecastModel
// sets trained and publishForecast sets published.
const (
	StatusDraft     = "draft"
	StatusTrained   = "trained"
	StatusPublished = "published"
)

var forecastModelStatusRule = entityplugin.StatusRule{
	Allowed: []string{StatusDraft, StatusTrained, StatusPublished},
	Default: StatusDraft,
	Message: "invalid status",
}

var forecastModelNameFields = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
}

type intRange struct {
	field        string
	lo, hi, dflt int64
}

// Three years of weeks: a yearly season on a weekly model needs two of them to
// start from and a third to be checked against.
const maxHistoryPeriods = 156

var forecastModelIntFields = []intRange{
	{field: "history_periods", lo: 3, hi: maxHistoryPeriods, dflt: 12},
	{field: "horizon_periods", lo: 1, hi: 12, dflt: 3},
	{field: "smoothing_window", lo: 2, hi: 12, dflt: 3},
	{field: "coverage_percent", lo: 50, hi: 99, dflt: int64(DefaultCoverage)},
}

// A season is a year by default: 12 months or 52 weeks.
var seasonLengthRange = intRange{field: "season_length", lo: 2, hi: 52, dflt: 12}

const weeksPerYear = 52

type shareField struct {
	field string
	dflt  float64
}

// Smoothing settings are shares: greater than 0 and at most 1.
var forecastModelShareFields = []shareField{
	{field: "smoothing_alpha", dflt: 0.3},
	{field: "smoothing_beta", dflt: 0.1},
	{field: "smoothing_gamma", dflt: 0.1},
}

// NormalizeForecastModelCreate validates a new forecast model and fills the
// defaults of its forecasting settings.
func NormalizeForecastModelCreate(_ context.Context, data map[string]any) error {
	return normalizeForecastModel(data, false)
}

// NormalizeForecastModelUpdate validates the fields present in a model patch.
func NormalizeForecastModelUpdate(_ context.Context, data map[string]any) error {
	return normalizeForecastModel(data, true)
}

func normalizeForecastModel(data map[string]any, isUpdate bool) error {
	// Training computes these; a client value is never stored.
	for _, computed := range []string{"accuracy", "trained_at", "selected_model_type", "fit_summary"} {
		delete(data, computed)
	}

	if err := entityplugin.RequireTrimmedStrings(data, forecastModelNameFields, isUpdate); err != nil {
		return err
	}
	if _, ok := data["product_id"]; ok || !isUpdate {
		productID := strings.TrimSpace(conv.AsString(data["product_id"]))
		if productID == "" {
			return apperr.Validation("product_id is required")
		}
		data["product_id"] = productID
	}
	entityplugin.NormalizeNullableString(data, "warehouse_id")
	if val, ok := data["description"]; ok {
		data["description"] = strings.TrimSpace(conv.AsString(val))
	}
	if err := normalizeChoice(data, "model_type", ModelExponentialSmoothing, isUpdate, Methods...); err != nil {
		return err
	}
	if err := normalizeChoice(data, "period", PeriodMonth, isUpdate, PeriodWeek, PeriodMonth); err != nil {
		return err
	}
	for _, r := range forecastModelIntFields {
		if err := normalizeIntRange(data, r, isUpdate); err != nil {
			return err
		}
	}
	season := seasonLengthRange
	if data["period"] == PeriodWeek {
		season.dflt = weeksPerYear
	}
	if err := normalizeIntRange(data, season, isUpdate); err != nil {
		return err
	}
	for _, f := range forecastModelShareFields {
		if err := normalizeShare(data, f, isUpdate); err != nil {
			return err
		}
	}
	if err := entityplugin.NormalizeStatusRule(data, forecastModelStatusRule, isUpdate); err != nil {
		return err
	}
	if !isUpdate && !strings.EqualFold(conv.AsString(data["status"]), StatusDraft) {
		return apperr.Validation("a forecast model must be created as a draft")
	}
	return nil
}

func normalizeChoice(data map[string]any, field, dflt string, isUpdate bool, allowed ...string) error {
	raw, present := data[field]
	if !present || raw == nil {
		if isUpdate && !present {
			return nil
		}
		if !isUpdate {
			data[field] = dflt
			return nil
		}
	}
	v := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	for _, a := range allowed {
		if v == a {
			data[field] = v
			return nil
		}
	}
	return apperr.Validation(fmt.Sprintf("%s must be one of %s", field, strings.Join(allowed, ", ")))
}

func normalizeIntRange(data map[string]any, r intRange, isUpdate bool) error {
	raw, present := data[r.field]
	if !present || raw == nil {
		if isUpdate && !present {
			return nil
		}
		if !isUpdate {
			data[r.field] = r.dflt
			return nil
		}
	}
	v, ok := conv.AsWholeInt64(raw)
	if !ok || v < r.lo || v > r.hi {
		return apperr.Validation(fmt.Sprintf("%s must be a whole number from %d to %d", r.field, r.lo, r.hi))
	}
	data[r.field] = v
	return nil
}

func normalizeShare(data map[string]any, f shareField, isUpdate bool) error {
	raw, present := data[f.field]
	if !present || raw == nil {
		if isUpdate && !present {
			return nil
		}
		if !isUpdate {
			data[f.field] = f.dflt
			return nil
		}
	}
	v, ok := conv.AsFloat64(raw)
	if !ok || v <= 0 || v > 1 {
		return apperr.Validation(f.field + " must be greater than 0 and at most 1")
	}
	data[f.field] = v
	return nil
}
