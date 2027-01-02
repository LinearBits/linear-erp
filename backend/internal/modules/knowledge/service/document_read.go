package service

import (
	"context"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/constants"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A member who does not manage articles (no document:edit) reads the
// knowledge base: the articles that are published and public, and the ones
// they wrote themselves. Drafts under review, private articles and their
// saved versions stay with the people who manage articles. The entities API
// serves the wrapped services below; writes and the module's own reads (the
// CRUD port) are untouched.

// noDocumentID is an id no record has: a filter on it matches nothing.
const noDocumentID = "00000000-0000-0000-0000-000000000000"

// readerRule is what a reader who does not manage articles may read of one
// entity: the filter a list runs through, and whether one stored row shows.
type readerRule struct {
	entity  string
	filter  map[string]any
	visible func(ctx context.Context, row map[string]any) bool
}

var documentReaderRule = readerRule{
	entity: "Document",
	filter: map[string]any{"status": "published", "is_public": true},
	visible: func(ctx context.Context, row map[string]any) bool {
		if strings.EqualFold(strings.TrimSpace(conv.AsString(row["status"])), "published") &&
			conv.ToBool(row["is_public"]) {
			return true
		}
		caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
		if caller == "" {
			return false
		}
		for _, field := range []string{"created_by_id", "created_by"} {
			if strings.TrimSpace(conv.AsString(row[field])) == caller {
				return true
			}
		}
		return false
	},
}

// A saved version holds an earlier text of an article, private or not: it is
// read in the editor's history, by the people who manage articles.
var documentVersionReaderRule = readerRule{
	entity:  "DocumentVersion",
	filter:  map[string]any{"id": noDocumentID},
	visible: func(context.Context, map[string]any) bool { return false },
}

// NewDocumentReadService is the Document service the entities API serves.
func NewDocumentReadService(deps pluginkit.ServiceDeps) crud.Service {
	return newReaderService(NewDocumentService(deps), pluginkit.AuthorizationFromRegistry(deps.Registry), documentReaderRule)
}

// NewDocumentVersionReadService is the DocumentVersion service the entities API serves.
func NewDocumentVersionReadService(deps pluginkit.ServiceDeps) crud.Service {
	return newReaderService(NewDocumentVersionService(deps), pluginkit.AuthorizationFromRegistry(deps.Registry), documentVersionReaderRule)
}

func newReaderService(svc crud.Service, authz plugincaps.AuthorizationPort, rule readerRule) *readerService {
	return &readerService{Service: svc, authz: authz, rule: rule}
}

type readerService struct {
	crud.Service
	authz plugincaps.AuthorizationPort
	rule  readerRule
}

// Config keeps the wrapped service's entity config visible to the registry
// and the entities API (archivable/voidable checks).
func (r *readerService) Config() crud.EntityConfig {
	if c, ok := r.Service.(interface{ Config() crud.EntityConfig }); ok {
		return c.Config()
	}
	return crud.EntityConfig{}
}

// managesArticles reports whether the caller edits articles and so reads them all.
func (r *readerService) managesArticles(ctx context.Context) bool {
	return managesArticles(ctx, r.authz)
}

func managesArticles(ctx context.Context, authz plugincaps.AuthorizationPort) bool {
	if authz == nil {
		return false
	}
	return authz.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "document", plugincaps.ActionEdit) == nil
}

// narrow adds the reader's filter to filters. A filter that asks for other
// values of the same field (drafts, private articles) matches nothing.
func (r *readerService) narrow(filters map[string]any) map[string]any {
	out := maps.Clone(filters)
	if out == nil {
		out = map[string]any{}
	}
	for field, want := range r.rule.filter {
		if asked, ok := out[field]; ok && !sameFilterValue(asked, want) {
			out["id"] = noDocumentID
			continue
		}
		out[field] = want
	}
	return out
}

func sameFilterValue(asked, want any) bool {
	switch w := want.(type) {
	case bool:
		switch asked.(type) {
		case bool, string:
			return conv.ToBool(asked) == w
		}
	case string:
		if s, ok := asked.(string); ok {
			return strings.EqualFold(strings.TrimSpace(s), w)
		}
	}
	return false
}

func (r *readerService) keep(ctx context.Context, rows []map[string]any) ([]map[string]any, bool) {
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if row != nil && r.rule.visible(ctx, row) {
			out = append(out, row)
		}
	}
	return out, len(out) != len(rows)
}

func (r *readerService) Get(ctx context.Context, id string) (map[string]any, error) {
	row, err := r.Service.Get(ctx, id)
	if err != nil || row == nil || r.managesArticles(ctx) || r.rule.visible(ctx, row) {
		return row, err
	}
	// The same answer as an id that does not exist: a hidden article is not
	// confirmed to be there.
	return nil, apperr.NotFound(r.rule.entity, id)
}

func (r *readerService) List(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if !r.managesArticles(ctx) {
		filters = r.narrow(filters)
	}
	return r.Service.List(ctx, filters, limit, offset)
}

func (r *readerService) ListData(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	if !r.managesArticles(ctx) {
		filters = r.narrow(filters)
	}
	return r.Service.ListData(ctx, filters, limit, offset)
}

func (r *readerService) Count(ctx context.Context, filters map[string]any) (int64, error) {
	if !r.managesArticles(ctx) {
		filters = r.narrow(filters)
	}
	return r.Service.Count(ctx, filters)
}

func (r *readerService) ListWithCursor(ctx context.Context, filters map[string]any, limit int32, cursor string) ([]map[string]any, int64, int64, error) {
	if !r.managesArticles(ctx) {
		filters = r.narrow(filters)
	}
	return r.Service.ListWithCursor(ctx, filters, limit, cursor)
}

func (r *readerService) QueryPage(ctx context.Context, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	if !r.managesArticles(ctx) {
		params.Filters = r.narrow(params.Filters)
	}
	return r.Service.QueryPage(ctx, params)
}

func (r *readerService) CountAdvanced(ctx context.Context, params plugincaps.QueryPageParams) (int64, error) {
	if !r.managesArticles(ctx) {
		params.Filters = r.narrow(params.Filters)
	}
	return r.Service.CountAdvanced(ctx, params)
}

// Search takes no filter: the rows a reader may not read are dropped.
func (r *readerService) Search(ctx context.Context, query string, limit int) ([]map[string]any, error) {
	rows, err := r.Service.Search(ctx, query, limit)
	if err != nil || r.managesArticles(ctx) {
		return rows, err
	}
	kept, _ := r.keep(ctx, rows)
	return kept, nil
}

// documentSearchScanCap bounds how many matches one search page walks to count
// visible articles before falling back to an unfiltered tail.
const documentSearchScanCap = 10 * constants.MaxSearchLimit

func (r *readerService) SearchPage(ctx context.Context, query string, limit, offset int) ([]map[string]any, int64, error) {
	if r.managesArticles(ctx) {
		return r.Service.SearchPage(ctx, query, limit, offset)
	}
	if limit <= 0 {
		limit = constants.DefaultSearchLimit
	}
	limit = min(limit, constants.MaxSearchLimit)
	offset = max(offset, 0)

	var visible []map[string]any
	scanned, unscanned := 0, int64(0)
	for scanned < documentSearchScanCap {
		rows, total, err := r.Service.SearchPage(ctx, query, constants.MaxSearchLimit, scanned)
		if err != nil {
			return nil, 0, err
		}
		kept, _ := r.keep(ctx, rows)
		visible = append(visible, kept...)
		scanned += len(rows)
		if len(rows) < constants.MaxSearchLimit {
			unscanned = 0
			break
		}
		unscanned = max(total-int64(scanned), 0)
	}
	total := int64(len(visible)) + unscanned
	out := pagination.Slice(visible, offset, limit)
	rawOffset := scanned + max(offset-len(visible), 0)
	for unscanned > 0 && len(out) < limit {
		rows, _, err := r.Service.SearchPage(ctx, query, limit, rawOffset)
		if err != nil {
			return nil, 0, err
		}
		if len(rows) == 0 {
			break
		}
		kept, _ := r.keep(ctx, rows)
		need := limit - len(out)
		if len(kept) > need {
			kept = kept[:need]
		}
		out = append(out, kept...)
		rawOffset += len(rows)
		if len(rows) < limit {
			break
		}
	}
	if out == nil {
		out = []map[string]any{}
	}
	return out, total, nil
}

var _ crud.Service = (*readerService)(nil)
