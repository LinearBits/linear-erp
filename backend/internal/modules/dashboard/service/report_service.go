package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	reportDefaultLimit   = 100
	reportMaxLimit       = 500
	reportMaxColumns     = 8
	reportMaxGroups      = 3
	reportMaxMeasures    = 6
	reportMaxFilters     = 12
	reportDayLayout      = "2006-01-02"
	reportValuesLimit    = 25
	reportMaxValuesLimit = 100
	reportLabelChunk     = 500
	// reportMaxValueRunes and reportMaxInValues bound what one filter carries.
	reportMaxValueRunes = 200
	reportMaxInValues   = 50
)

var reportBuckets = []string{"day", "week", "month", "quarter", "year"}

// ReportService runs ad hoc reports over the report datasets.
//
// A report reads one entity through the generic repository as the signed-in
// user. It needs that user's view permission on the entity, uses only fields
// the user's role may read, and is narrowed by the user's row scope, exactly
// as that entity's own list is. The spec names fields; it never carries SQL.
type ReportService struct {
	crud plugincaps.CRUDPort
	auth plugincaps.AuthorizationPort
	// timeLimit is how long one report may run; reportTimeLimit when zero.
	timeLimit time.Duration
}

var _ types.ReportService = (*ReportService)(nil)

func NewReportService(deps pluginkit.ServiceDeps) *ReportService {
	return &ReportService{crud: deps.CRUD, auth: pluginkit.AuthorizationFromRegistry(deps.Registry)}
}

// mayRead reports why the caller may not read entity's records, or nil.
// Sales need the sale grant itself, as everywhere on the dashboard: the till
// grant that also opens the sale list must not open the company's takings.
func (s *ReportService) mayRead(ctx context.Context, entity string) error {
	if strings.EqualFold(entity, "Sale") {
		return requireSalesView(ctx, s.auth)
	}
	return plugincaps.CheckEntityPermission(ctx, s.auth, entity, plugincaps.ActionView)
}

// ownRecordsOnly refuses a dataset to a role limited to its own records when
// nothing narrows the dataset's rows to that role's own: a report would hand
// it the whole company's figures.
func (s *ReportService) ownRecordsOnly(ctx context.Context, d reportDataset, companyID string) error {
	resource := d.entity
	if strings.EqualFold(d.entity, "Sale") {
		resource = plugincaps.SaleFigures
	}
	if !plugincaps.SeesPartOfCompany(ctx, s.auth, resource) {
		return nil
	}
	scope := rowScope(ctx, s.auth, resource, companyID)
	if len(scope) > 0 {
		return nil
	}
	return apperr.Forbidden(fmt.Sprintf("reports on %s are not available to roles limited to part of the company's records", strings.ToLower(d.title)))
}

// readable is the dataset's fields the caller's role may read.
func (s *ReportService) readable(ctx context.Context, d reportDataset) map[string]bool {
	probe := make(map[string]any, len(d.fields))
	for _, f := range d.fields {
		probe[f.name] = 0
	}
	out := make(map[string]bool, len(d.fields))
	for name := range s.auth.StripReadRestrictedFields(ctx, d.entity, probe) {
		out[name] = true
	}
	return out
}

func (s *ReportService) ListReportDatasets(ctx context.Context, req types.ListReportDatasetsRequest) (types.ListReportDatasetsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.ReportService.ListReportDatasets")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.ListReportDatasetsResponse{}, err
	}
	out := types.ListReportDatasetsResponse{Datasets: []types.ReportDataset{}}
	// Asking what there is must not log a refusal for each dataset the
	// caller has no access to.
	probe := plugincaps.WithSilentPermissionCheck(ctx)
	for _, d := range reportDatasets {
		if s.mayRead(probe, d.entity) != nil || s.ownRecordsOnly(ctx, d, resolved.CompanyID) != nil {
			continue
		}
		readable := s.readable(ctx, d)
		dataset := types.ReportDataset{Key: d.key, Title: d.title, Description: d.description}
		if readable[d.dateField] {
			dataset.DateField = d.dateField
		}
		for _, f := range d.fields {
			if readable[f.name] {
				dataset.Fields = append(dataset.Fields, types.ReportDatasetField{
					Name: f.name, Title: f.title, Kind: f.kind, Help: f.help, Measure: f.measure,
				})
			}
		}
		if len(dataset.Fields) > 0 {
			out.Datasets = append(out.Datasets, dataset)
		}
	}
	return out, nil
}

// scoped narrows filters to the rows of entity the caller may see: the
// tenant and company, and the caller's row scope ("own records" roles).
func (s *ReportService) scoped(ctx context.Context, entity, companyID string, filters map[string]any) map[string]any {
	filters = enforceScopeFilters(ctx, entity, filters)
	filters = s.auth.ApplyDataScopeToFilters(ctx, entity, filters)
	if strings.EqualFold(entity, "Sale") {
		filters = withRowScope(filters, saleRowScope(ctx, s.auth, companyID))
	}
	return filters
}

func (s *ReportService) reader() (plugincaps.ReportReader, error) {
	reader, ok := s.crud.(plugincaps.ReportReader)
	if !ok {
		return nil, apperr.BadRequest("reports are not available on this data store")
	}
	return reader, nil
}

func (s *ReportService) RunReport(ctx context.Context, req types.ReportSpec) (types.ReportResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.ReportService.RunReport")
	defer span.End()
	// A report over years of records with nothing to narrow it reads them
	// all: it is stopped, and says how to ask for less, before it holds a
	// connection for minutes.
	limit := s.timeLimit
	if limit <= 0 {
		limit = reportTimeLimit
	}
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	result, err := s.runReport(limited, req)
	// Only the report's own limit is its fault: a caller that ran out of time
	// or went away gets its own error back.
	if err != nil && ctx.Err() == nil && errors.Is(limited.Err(), context.DeadlineExceeded) {
		return types.ReportResult{}, apperr.Validation("the report took too long to run: narrow it with a period or a filter")
	}
	return result, err
}

// reportTimeLimit is how long one report may run, its totals and currency
// check included.
const reportTimeLimit = 20 * time.Second

func (s *ReportService) runReport(ctx context.Context, req types.ReportSpec) (types.ReportResult, error) {
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.ReportResult{}, err
	}
	reader, err := s.reader()
	if err != nil {
		return types.ReportResult{}, err
	}
	loc := validitywindow.Location(companyTimezone(ctx, s.crud, resolved.CompanyID))
	plan, err := s.plan(ctx, req, loc, resolved.CompanyID)
	if err != nil {
		return types.ReportResult{}, err
	}
	d := plan.dataset
	plan.query.Filters = s.scoped(ctx, d.entity, resolved.CompanyID, plan.query.Filters)

	// One row more than asked for tells whether the list was cut.
	query := plan.query
	query.Limit = int32(plan.spec.Limit) + 1 //nolint:gosec // capped at reportMaxLimit
	rows, err := reader.QueryReport(ctx, d.entity, query)
	if err != nil {
		return types.ReportResult{}, err
	}
	result := types.ReportResult{
		Dataset: d.key, Title: d.title, Columns: plan.columns, Notes: plan.notes,
		TimeZone: loc.String(), Spec: plan.spec,
	}
	if len(rows) > plan.spec.Limit {
		rows, result.Truncated = rows[:plan.spec.Limit], true
	}
	if rows == nil {
		rows = []map[string]any{}
	}

	summary := len(plan.query.Aggregations) > 0
	// Amounts in several currencies have no total: a report that keeps them
	// apart by currency gets none.
	byCurrency := d.currencyField != "" && slices.ContainsFunc(plan.spec.Columns, func(c types.ReportSpecColumn) bool { return c.Field == d.currencyField })
	if summary && len(plan.query.Columns) > 0 && !byCurrency {
		totals, err := reader.QueryReport(ctx, d.entity, plugincaps.ReportQuery{
			Aggregations: plan.query.Aggregations, Filters: plan.query.Filters, Days: plan.query.Days,
			TimeZone: plan.query.TimeZone, Limit: 1,
		})
		if err != nil {
			return types.ReportResult{}, err
		}
		if len(totals) == 1 {
			result.Totals = totals[0]
		}
	}
	codes, err := s.currencies(ctx, reader, plan)
	if err != nil {
		return types.ReportResult{}, err
	}
	switch {
	case len(codes) == 1:
		result.Currency = codes[0]
	case len(codes) > 1 && addsMoney(plan):
		result.MixedCurrencies = true
		result.Notes = append(result.Notes, fmt.Sprintf("These records are in more than one currency (%s). The amounts are added as recorded, without conversion: add the currency as a column to keep them apart.", strings.Join(codes, ", ")))
	case len(codes) > 1:
		result.MixedCurrencies = true
		result.Notes = append(result.Notes, fmt.Sprintf("These records are in more than one currency (%s), each amount in its record's own: add the currency as a column to see which.", strings.Join(codes, ", ")))
	}
	if note := kindNote(plan); note != "" {
		result.Notes = append(result.Notes, note)
	}
	for _, col := range plan.spec.Columns {
		if f, _ := d.field(col.Field); f.refEntity != "" {
			s.label(ctx, f, resolved.CompanyID, rows)
		}
	}
	// The database ordered a reference column by the ids behind the names.
	if len(plan.spec.Sort) > 0 {
		first := plan.spec.Sort[0]
		if f, _ := d.field(first.By); f.refEntity != "" {
			if result.Truncated {
				result.Notes = append(result.Notes, fmt.Sprintf("The list was cut before it could be put in order of %s by name: the rows shown are not the first by name.", strings.ToLower(f.title)))
			} else {
				sort.SliceStable(rows, func(i, j int) bool {
					a, b := strings.ToLower(crud.Stringify(rows[i][f.name])), strings.ToLower(crud.Stringify(rows[j][f.name]))
					if first.Desc {
						return a > b
					}
					return a < b
				})
			}
		}
	}
	result.Rows = rows
	return result, nil
}

// addsMoney reports a summary that sums or averages an amount.
func addsMoney(plan reportPlan) bool {
	for _, m := range plan.spec.Measures {
		if f, _ := plan.dataset.field(m.Field); m.Agg != "count" && f.kind == reportMoney {
			return true
		}
	}
	return false
}

// kindNote warns when a summary adds up amounts of records that are different
// kinds of thing (money in and money out), neither filtered to one kind nor
// kept apart by a column.
func kindNote(plan reportPlan) string {
	d := plan.dataset
	if d.kindField == "" || !addsMoney(plan) || plan.filtered[d.kindField] {
		return ""
	}
	if slices.ContainsFunc(plan.spec.Columns, func(c types.ReportSpecColumn) bool { return c.Field == d.kindField }) {
		return ""
	}
	return d.kindNote
}

// showsMoney reports a report with an amount in it: summed or averaged in a
// summary, or shown as a column of a list.
func showsMoney(plan reportPlan) bool {
	if addsMoney(plan) {
		return true
	}
	for _, c := range plan.spec.Columns {
		if f, _ := plan.dataset.field(c.Field); f.kind == reportMoney {
			return true
		}
	}
	return false
}

// currencies lists the currencies the report's records are in (up to six),
// for a dataset that records a currency per record and a report that shows
// amounts without keeping the currencies apart. Nil when there is nothing to
// tell: no amounts, no currency field, or a role that may not read it.
func (s *ReportService) currencies(ctx context.Context, reader plugincaps.ReportReader, plan reportPlan) ([]string, error) {
	d := plan.dataset
	apart := slices.ContainsFunc(plan.spec.Columns, func(c types.ReportSpecColumn) bool { return c.Field == d.currencyField })
	if d.currencyField == "" || apart || !showsMoney(plan) {
		return nil, nil
	}
	if _, readable := s.auth.StripReadRestrictedFields(ctx, d.entity, map[string]any{d.currencyField: 0})[d.currencyField]; !readable {
		return nil, nil
	}
	rows, err := reader.QueryReport(ctx, d.entity, plugincaps.ReportQuery{
		Columns:      []plugincaps.ReportColumn{{Field: d.currencyField}},
		Aggregations: []plugincaps.AggregationOption{{Type: "count", Alias: "count"}},
		Filters:      plan.query.Filters,
		Days:         plan.query.Days,
		TimeZone:     plan.query.TimeZone,
		Limit:        6,
	})
	if err != nil {
		return nil, err
	}
	var codes []string
	for _, row := range rows {
		if code := strings.ToUpper(strings.TrimSpace(crud.Stringify(row[d.currencyField]))); code != "" {
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	return codes, nil
}

// label puts the name of the record each id points to in the id's place, and
// keeps the id beside it under "<field>__id". An id whose record the caller
// may not read stays as it is.
func (s *ReportService) label(ctx context.Context, f reportField, companyID string, rows []map[string]any) {
	probe := plugincaps.WithSilentPermissionCheck(ctx)
	if s.mayRead(probe, f.refEntity) != nil {
		return
	}
	if _, readable := s.auth.StripReadRestrictedFields(ctx, f.refEntity, map[string]any{f.refLabel: 0})[f.refLabel]; !readable {
		return
	}
	var ids []any
	seen := map[string]bool{}
	for _, row := range rows {
		if id := strings.TrimSpace(crud.Stringify(row[f.name])); id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	names := make(map[string]string, len(ids))
	for chunk := range slices.Chunk(ids, reportLabelChunk) {
		filters := s.scoped(ctx, f.refEntity, companyID, map[string]any{
			"id":       map[string]any{"$in": chunk},
			"__fields": []string{"id", f.refLabel},
		})
		// A name is still a name after its record is archived.
		found, err := s.crud.QueryEntityData(ctx, f.refEntity, plugincaps.QueryPageParams{
			Filters: filters, IncludeArchived: true, Limit: int32(len(chunk)), //nolint:gosec // at most reportLabelChunk
		})
		if err != nil {
			return
		}
		for _, record := range found {
			names[crud.Stringify(record["id"])] = crud.Stringify(record[f.refLabel])
		}
	}
	for _, row := range rows {
		id := strings.TrimSpace(crud.Stringify(row[f.name]))
		if name := names[id]; name != "" {
			row[f.name+"__id"] = id
			row[f.name] = name
		}
	}
}

func (s *ReportService) ListReportFieldValues(ctx context.Context, req types.ReportFieldValuesRequest) (types.ReportFieldValuesResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.ReportService.ListReportFieldValues")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.ReportFieldValuesResponse{}, err
	}
	reader, err := s.reader()
	if err != nil {
		return types.ReportFieldValuesResponse{}, err
	}
	d, ok := reportDatasetByKey(strings.TrimSpace(req.Dataset))
	if !ok {
		return types.ReportFieldValuesResponse{}, apperr.Validation(fmt.Sprintf("unknown report dataset %q", req.Dataset))
	}
	if err := s.mayRead(ctx, d.entity); err != nil {
		return types.ReportFieldValuesResponse{}, err
	}
	if err := s.ownRecordsOnly(ctx, d, resolved.CompanyID); err != nil {
		return types.ReportFieldValuesResponse{}, err
	}
	f, known := d.field(strings.TrimSpace(req.Field))
	switch {
	case !known:
		return types.ReportFieldValuesResponse{}, apperr.Validation(fmt.Sprintf("%s has no field %q", d.title, req.Field))
	case !s.readable(ctx, d)[f.name]:
		return types.ReportFieldValuesResponse{}, apperr.Forbidden(fmt.Sprintf("field %s is not readable", f.name))
	case f.kind != reportText && f.kind != reportBoolean:
		return types.ReportFieldValuesResponse{}, apperr.Validation(fmt.Sprintf("%s is a %s: its values are not a list to choose from", f.title, f.kind))
	case f.unique:
		// Nearly every record has its own: listing them would group the whole table.
		return types.ReportFieldValuesResponse{}, apperr.Validation(fmt.Sprintf("%s differs on nearly every record: its values are not a list to choose from", f.title))
	}
	limit := req.Limit
	if limit <= 0 {
		limit = reportValuesLimit
	}
	limit = min(limit, reportMaxValuesLimit)
	rows, err := reader.QueryReport(ctx, d.entity, plugincaps.ReportQuery{
		Columns:      []plugincaps.ReportColumn{{Field: f.name}},
		Aggregations: []plugincaps.AggregationOption{{Type: "count", Alias: "count"}},
		Filters:      s.scoped(ctx, d.entity, resolved.CompanyID, map[string]any{}),
		Sort:         []plugincaps.ReportSort{{Key: "count", Desc: true}},
		Limit:        int32(limit) + 1, //nolint:gosec // capped at reportMaxValuesLimit
	})
	if err != nil {
		return types.ReportFieldValuesResponse{}, err
	}
	out := types.ReportFieldValuesResponse{Values: []types.ReportFieldValue{}}
	if len(rows) > limit {
		rows, out.Truncated = rows[:limit], true
	}
	if f.refEntity != "" {
		s.label(ctx, f, resolved.CompanyID, rows)
	}
	for _, row := range rows {
		value := types.ReportFieldValue{Value: row[f.name]}
		if id, labelled := row[f.name+"__id"]; labelled {
			value.Label, value.Value = crud.Stringify(row[f.name]), id
		}
		if count, isNumber := row["count"].(float64); isNumber {
			value.Count = int64(count)
		}
		out.Values = append(out.Values, value)
	}
	return out, nil
}
