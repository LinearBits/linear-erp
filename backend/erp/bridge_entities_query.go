package erp

import (
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const maxScopedEntityScanRows = 5000

// queryScopedERPRecords pushes company_id and ScopeFilters into SQL before
// LIMIT/OFFSET via QueryEntityPage(IncludeTotal: true). When post-query scope
// filtering drops any row (for example, ABAC or revision policies not fully
// expressible in SQL), it falls back to a bounded scan so pages are not short
// and Total reflects the matching records accurately.
func queryScopedERPRecords(
	s *erpEntitySession,
	entity string,
	companyScoped bool,
	params plugincaps.QueryPageParams,
) ([]map[string]any, int64, error) {
	page, err := s.repo.QueryEntityPage(s.scoped, entity, params)
	if err != nil {
		return nil, 0, err
	}
	limit := int(params.Limit)
	offset := int(params.Offset)
	out := make([]map[string]any, 0, len(page.Items))
	dropped := false
	for _, row := range page.Items {
		if companyScoped && conv.AsString(row["company_id"]) != s.companyID {
			dropped = true
			continue
		}
		if !s.access.InScope(s.scoped, entity, row) {
			dropped = true
			continue
		}
		out = append(out, stripMCPSecrets(s.access.Readable(s.scoped, entity, row)))
	}
	shortByScope := page.Total != nil && len(page.Items) < limit && int64(offset+len(page.Items)) < *page.Total
	if !dropped && !shortByScope {
		if page.Total != nil {
			return out, *page.Total, nil
		}
		return out, int64(len(out)), nil
	}
	return scanScopedERPRecords(s, entity, companyScoped, params, limit, offset)
}

func scanScopedERPRecords(
	s *erpEntitySession,
	entity string,
	companyScoped bool,
	params plugincaps.QueryPageParams,
	limit, offset int,
) ([]map[string]any, int64, error) {
	batchSize := int32(max(limit*2, 100))
	scanParams := params
	scanParams.IncludeTotal = false
	scanParams.Limit = batchSize
	out := make([]map[string]any, 0, limit)
	var matched int64
	for scanOffset := 0; scanOffset < maxScopedEntityScanRows; scanOffset += int(batchSize) {
		scanParams.Offset = int32(scanOffset)
		rows, err := s.repo.QueryEntityData(s.scoped, entity, scanParams)
		if err != nil {
			return nil, 0, err
		}
		for _, row := range rows {
			if companyScoped && conv.AsString(row["company_id"]) != s.companyID {
				continue
			}
			if !s.access.InScope(s.scoped, entity, row) {
				continue
			}
			if matched >= int64(offset) && len(out) < limit {
				out = append(out, stripMCPSecrets(s.access.Readable(s.scoped, entity, row)))
			}
			matched++
		}
		if len(rows) < int(batchSize) {
			break
		}
	}
	return out, matched, nil
}
