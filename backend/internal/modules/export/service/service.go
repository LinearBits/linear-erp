package service

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/export/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/csvcell"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Service handles data export operations.
type Service struct {
	repo    plugincaps.CRUDPort
	authz   plugincaps.AuthorizationPort
	maxRows int64
	pool    db.Pool
}

var _ types.ExportService = (*Service)(nil)

func logExportError(ctx context.Context, event, step string, err error) error {
	level := slog.LevelError
	if logging.IsContextCanceled(err) {
		level = slog.LevelInfo
	}
	logging.InfraEvent(
		ctx, level, event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "export.service"),
		slog.String(logging.FieldFailureStep, step),
		slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
		slog.String("module", "export"),
		slog.String("operation", "export_data"),
	)
	return err
}

// NewService creates an export Service refusing exports of more than maxRows
// rows (EXPORT_MAX_ROWS); 0 is unlimited.
func NewService(deps pluginkit.ServiceDeps, maxRows int64) types.ExportService {
	return &Service{
		repo:    deps.CRUD,
		authz:   pluginkit.AuthorizationFromRegistry(deps.Registry),
		maxRows: maxRows,
		pool:    deps.DB,
	}
}

// scopeFilters pins the export to the caller's tenant and company and applies
// the caller's data scope (own records, customer portal), exactly as an entity
// list would. A filter on a field the export leaves out (a secret, or a field
// the caller's role may not read) is refused: the rows it selects would
// disclose the field.
func (s *Service) scopeFilters(ctx context.Context, entityName string, filters map[string]any) (map[string]any, error) {
	filters = cloneFilters(filters)
	key := entitypolicy.NormalizeRegistryKey(entityName)
	for field := range filters {
		if strings.HasPrefix(field, "__") {
			return nil, apperr.BadRequest("internal filter keys are not allowed")
		}
		lower := strings.ToLower(field)
		if strings.Contains(field, "->") || strings.Contains(field, "#>") ||
			lower == "metadata" || strings.HasPrefix(lower, "metadata.") ||
			lower == "raw_payload" || strings.HasPrefix(lower, "raw_payload.") {
			return nil, apperr.BadRequest("the export cannot be filtered by " + field)
		}
		if field == "include_deleted" || field == "only_deleted" {
			if !tenant.FromContext(ctx).IsSuperAdmin() &&
				s.authz.CheckPermission(ctx, key, plugincaps.ActionDelete) != nil {
				return nil, apperr.Forbidden("insufficient permissions to export deleted records")
			}
		}
	}
	if err := entitypolicy.ValidateFilterFields(entityName, filters); err != nil {
		return nil, err
	}
	// The probe carries the field names only. With the caller's own values a
	// filter naming their own record (user_id = me) would read as "my own row",
	// where pay is readable, and let a pay filter through with it.
	probe := make(map[string]any, len(filters))
	for field := range filters {
		probe[field] = true
	}
	readable := s.authz.StripReadRestrictedFields(ctx, key, probe)
	for field := range filters {
		if _, ok := readable[field]; !ok || entitypolicy.IsSecretField(field) {
			return nil, apperr.BadRequest("the export cannot be filtered by " + field)
		}
	}
	resolved, err := tenant.ResolveFromPayload(ctx, filters)
	if err != nil {
		return nil, err
	}
	if hasCustomFilter(filters) {
		cols, err := s.customColumns(scopedExportContext(ctx, resolved.TenantID, resolved.CompanyID), entityName)
		if err != nil {
			return nil, err
		}
		allowedCustom := make(map[string]bool, len(cols))
		for _, c := range cols {
			allowedCustom[c] = true
		}
		for field := range filters {
			if strings.HasPrefix(field, customfields.Prefix) && !allowedCustom[field] {
				return nil, apperr.BadRequest("the export cannot be filtered by " + field)
			}
		}
	}
	filters["tenant_id"] = resolved.TenantID
	filters["company_id"] = resolved.CompanyID
	filters = s.authz.ApplyDataScopeToFilters(ctx, key, filters)
	// PERF: every batch discards the total, so skip the repo's count(*) query
	// instead of paying for it on every page of a full-table export.
	filters["__skip_total"] = true
	return filters, nil
}

func hasCustomFilter(filters map[string]any) bool {
	for field := range filters {
		if strings.HasPrefix(field, customfields.Prefix) {
			return true
		}
	}
	return false
}

func (s *Service) listBatch(ctx context.Context, entityName string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if svc := crud.Get(entityName); svc != nil {
		return svc.List(ctx, filters, limit, offset)
	}
	return s.repo.List(ctx, entityName, filters, limit, offset)
}

func (s *Service) countRows(ctx context.Context, entityName string, filters map[string]any) (int64, error) {
	if svc := crud.Get(entityName); svc != nil {
		return svc.Count(ctx, filters)
	}
	return s.repo.Count(ctx, entityName, filters)
}

// Count is how many rows the export of entityName with filters would write
// (in the caller's scope) and the row limit.
func (s *Service) Count(ctx context.Context, entityName string, filters map[string]any) (int64, int64, error) {
	scoped, err := s.scopeFilters(ctx, entityName, filters)
	if err != nil {
		return 0, 0, err
	}
	delete(scoped, "__skip_total")
	n, err := s.countRows(ctx, entityName, scoped)
	if err != nil {
		return 0, 0, logging.LogInfraErrorAndReturn(ctx, "export.count_failed", "export.service", "count", err)
	}
	return n, s.maxRows, nil
}

func cloneFilters(filters map[string]any) map[string]any {
	out := make(map[string]any, len(filters))
	for k, v := range filters {
		out[k] = v
	}
	return out
}

// stripReadRestricted removes fields the caller's role may not read
// (field_permissions and pay fields, as an entity list does), filters nested
// custom_fields maps, redacts EntityRevisions snapshots via entityaccess, and
// drops stored secrets.
func (s *Service) stripReadRestricted(ctx context.Context, entityName string, items []map[string]any, readableCustom []string) []map[string]any {
	authz := s.authz
	key := entitypolicy.NormalizeRegistryKey(entityName)
	if key == "entityrevisions" || key == "entityrevision" {
		access := entityaccess.New(s.repo, nil, authz, entityaccess.NewResolver(crud.DefaultRegistry(), s.repo, nil, nil, nil, nil))
		items = access.ReadableRows(ctx, entityName, items)
	}
	customSet := make(map[string]bool, len(readableCustom))
	for _, name := range readableCustom {
		customSet[strings.TrimPrefix(name, customfields.Prefix)] = true
	}
	for i, item := range items {
		item = authz.StripReadRestrictedFields(ctx, key, item)
		entitypolicy.StripSecretFields(item)
		if rawCustom, ok := item[customfields.Column].(map[string]any); ok {
			filtered := make(map[string]any, len(rawCustom))
			for ck, cv := range rawCustom {
				if customSet[ck] {
					filtered[ck] = cv
				}
			}
			item[customfields.Column] = filtered
		}
		items[i] = item
	}
	return items
}

// customColumns names a CSV column for each of the company's own fields of
// entityName the caller may read, those no longer in use included: an export is
// how a company takes its data with it.
func (s *Service) customColumns(ctx context.Context, entityName string) ([]string, error) {
	if _, takes := customfields.RecordName(entityName); !takes || s.pool == nil {
		return nil, nil
	}
	fields, err := customfields.Load(ctx, postgres.Querier(ctx, s.pool), entityName)
	if err != nil || len(fields) == 0 {
		return nil, err
	}
	probe := make(map[string]any, len(fields))
	for _, f := range fields {
		probe[f.Name()] = true
	}
	readable := s.authz.StripReadRestrictedFields(ctx, entitypolicy.NormalizeRegistryKey(entityName), probe)
	columns := make([]string, 0, len(readable))
	for name := range readable {
		columns = append(columns, name)
	}
	return columns, nil
}

// spreadCustomFields gives each own field of a row a column of its own in place
// of the one JSON column that stores them.
func spreadCustomFields(items []map[string]any, columns []string) {
	for _, item := range items {
		values, _ := item[customfields.Column].(map[string]any)
		delete(item, customfields.Column)
		for _, name := range columns {
			item[name] = values[strings.TrimPrefix(name, customfields.Prefix)]
		}
	}
}

// ExportCSV writes entity data as CSV to w.
func (s *Service) ExportCSV(
	ctx context.Context,
	entityName string,
	filters map[string]any,
	columns []string,
	w io.Writer,
) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.ExportCSV")
	defer span.End()
	ctx = logging.WithOperation(ctx, "export", "ExportCSV")
	filters, err := s.scopeFilters(ctx, entityName, filters)
	if err != nil {
		return logExportError(ctx, "export.scope_resolution_failed", "resolve_scope", err)
	}
	filters["__full_row"] = true
	scopedCtx := scopedExportContext(ctx, conv.AsString(filters["tenant_id"]), conv.AsString(filters["company_id"]))
	customColumns, err := s.customColumns(scopedCtx, entityName)
	if err != nil {
		return logExportError(ctx, "export.custom_fields_failed", "read_custom_fields", err)
	}
	explicitCols := len(columns) > 0

	writer := csv.NewWriter(w)

	headerWritten := false
	var offset int64
	var totalRows int64

	res := pagination.Resolve(1, int(pagination.MaxPageSize))

	for {
		if s.maxRows > 0 && totalRows >= s.maxRows {
			break
		}
		select {
		case <-ctx.Done():
			return logExportError(ctx, "export.context_done", "check_context", ctx.Err())
		default:
		}
		if offset > math.MaxInt32 {
			break
		}
		items, _, err := s.listBatch(ctx, entityName, filters, res.Size, int32(offset))
		if err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "export.list_failed", "export.service", "read_batch", err)
		}

		if len(items) == 0 {
			break
		}

		batchSize := len(items)
		items, totalRows = trimExportBatch(items, totalRows, s.maxRows)
		if len(items) == 0 {
			break
		}
		items = s.stripReadRestricted(ctx, entityName, items, customColumns)
		spreadCustomFields(items, customColumns)

		if !headerWritten {
			// Every row of an entity carries its list columns (null or not),
			// so the first row names them all.
			allowedCols := extractColumns(items[0])
			if len(columns) == 0 {
				columns = allowedCols
			} else {
				allowedSet := make(map[string]bool)
				for _, c := range allowedCols {
					allowedSet[c] = true
				}
				filtered := make([]string, 0, len(columns))
				for _, c := range columns {
					if allowedSet[c] {
						filtered = append(filtered, c)
					}
				}
				if explicitCols && len(filtered) == 0 {
					return logExportError(ctx, "export.csv.no_columns", "filter_columns", apperr.BadRequest("no exportable columns requested"))
				}
				columns = filtered
			}
			header := make([]string, len(columns))
			for i, col := range columns {
				header[i] = csvcell.Safe(col)
			}
			// Excel reads a CSV as UTF-8 only when it starts with a byte order
			// mark; without one Arabic text opens as mojibake.
			if _, err := io.WriteString(w, csvcell.BOM); err != nil {
				return logging.LogInfraErrorAndReturn(ctx, "export.csv.write_header_failed", "export.service", "write_csv", err)
			}
			if err := writer.Write(header); err != nil {
				return logging.LogInfraErrorAndReturn(
					ctx,
					"export.csv.write_header_failed",
					"export.service",
					"write_csv",
					err,
				)
			}
			headerWritten = true
		}

		for _, item := range items {
			row := make([]string, len(columns))
			for i, col := range columns {
				value, err := csvCellValue(item[col])
				if err != nil {
					return logExportError(ctx, "export.csv.encode_failed", "encode_csv", err)
				}
				row[i] = csvcell.Safe(value)
			}
			if err := writer.Write(row); err != nil {
				return logging.LogInfraErrorAndReturn(
					ctx,
					"export.csv.write_row_failed",
					"export.service",
					"write_csv",
					err,
				)
			}
		}

		writer.Flush()
		if err := writer.Error(); err != nil {
			return logExportError(ctx, "export.csv.flush_failed", "flush_csv", err)
		}
		flushStreamWriter(w)

		if len(items) < batchSize {
			return types.ErrTooManyRows
		}
		if batchSize < int(res.Size) {
			break
		}
		offset += int64(res.Size)
		if s.maxRows > 0 && totalRows >= s.maxRows {
			more, err := s.hasRowAt(ctx, entityName, filters, offset)
			if err != nil {
				return logging.LogInfraErrorAndReturn(ctx, "export.list_failed", "export.service", "read_batch", err)
			}
			if more {
				return types.ErrTooManyRows
			}
			break
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return logExportError(ctx, "export.csv.flush_failed", "flush_csv", err)
	}

	return nil
}

// ExportJSON writes entity data as a JSON array to w.
func (s *Service) ExportJSON(ctx context.Context, entityName string, filters map[string]any, w io.Writer) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.ExportJSON")
	defer span.End()
	ctx = logging.WithOperation(ctx, "export", "ExportJSON")
	filters, err := s.scopeFilters(ctx, entityName, filters)
	if err != nil {
		return logExportError(ctx, "export.scope_resolution_failed", "resolve_scope", err)
	}
	filters["__full_row"] = true
	scopedCtx := scopedExportContext(ctx, conv.AsString(filters["tenant_id"]), conv.AsString(filters["company_id"]))
	customColumns, err := s.customColumns(scopedCtx, entityName)
	if err != nil {
		return logExportError(ctx, "export.custom_fields_failed", "read_custom_fields", err)
	}

	if _, err := w.Write([]byte("[")); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "export.json.write_failed", "export.service", "write_json", err)
	}

	enc := json.NewEncoder(w)
	var offset int64
	first := true
	var totalRows int64

	res := pagination.Resolve(1, int(pagination.MaxPageSize))

	for {
		if s.maxRows > 0 && totalRows >= s.maxRows {
			break
		}
		select {
		case <-ctx.Done():
			return logExportError(ctx, "export.context_done", "check_context", ctx.Err())
		default:
		}
		if offset > math.MaxInt32 {
			break
		}
		items, _, err := s.listBatch(ctx, entityName, filters, res.Size, int32(offset))
		if err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "export.list_failed", "export.service", "read_batch", err)
		}

		if len(items) == 0 {
			break
		}

		batchSize := len(items)
		items, totalRows = trimExportBatch(items, totalRows, s.maxRows)
		if len(items) == 0 {
			break
		}
		items = s.stripReadRestricted(ctx, entityName, items, customColumns)

		for _, item := range items {
			if !first {
				if _, err := w.Write([]byte(",")); err != nil {
					return logging.LogInfraErrorAndReturn(
						ctx,
						"export.json.write_failed",
						"export.service",
						"write_json",
						err,
					)
				}
			}
			first = false
			if err := enc.Encode(item); err != nil {
				return logging.LogInfraErrorAndReturn(
					ctx,
					"export.json.encode_failed",
					"export.service",
					"write_json",
					err,
				)
			}
		}

		flushStreamWriter(w)

		if len(items) < batchSize {
			return types.ErrTooManyRows
		}
		if batchSize < int(res.Size) {
			break
		}
		offset += int64(res.Size)
		if s.maxRows > 0 && totalRows >= s.maxRows {
			more, err := s.hasRowAt(ctx, entityName, filters, offset)
			if err != nil {
				return logging.LogInfraErrorAndReturn(ctx, "export.list_failed", "export.service", "read_batch", err)
			}
			if more {
				return types.ErrTooManyRows
			}
			break
		}
	}

	if _, err := w.Write([]byte("]")); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "export.json.write_failed", "export.service", "write_json", err)
	}

	return nil
}

// hasRowAt reports whether the export has a row at offset (past the limit).
func (s *Service) hasRowAt(ctx context.Context, entityName string, filters map[string]any, offset int64) (bool, error) {
	if offset > math.MaxInt32 {
		return true, nil
	}
	items, _, err := s.listBatch(ctx, entityName, filters, 1, int32(offset))
	return len(items) > 0, err
}

func trimExportBatch(items []map[string]any, totalRows int64, maxRows int64) ([]map[string]any, int64) {
	if maxRows <= 0 {
		return items, totalRows + int64(len(items))
	}
	remaining := maxRows - totalRows
	if remaining <= 0 {
		return nil, totalRows
	}
	if int64(len(items)) > remaining {
		items = items[:remaining]
	}
	return items, totalRows + int64(len(items))
}

// extractColumns builds a sorted column list from a sample row.
func extractColumns(sample map[string]any) []string {
	cols := make([]string, 0, len(sample))
	for k := range sample {
		cols = append(cols, k)
	}
	sort.Strings(cols)
	return cols
}

func scopedExportContext(ctx context.Context, tenantID, companyID string) context.Context {
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = tenantID, companyID
	return tenant.WithScope(ctx, scope)
}

func csvCellValue(value any) (string, error) {
	switch value := value.(type) {
	case nil:
		return "", nil
	case string:
		return value, nil
	case time.Time:
		return value.Format(time.RFC3339Nano), nil
	case bool, float64, float32, int, int64, int32, int16, int8, uint, uint64, uint32, uint16, uint8, json.Number:
		return fmt.Sprint(value), nil
	default:
		encoded, err := json.Marshal(value)
		return string(encoded), err
	}
}
