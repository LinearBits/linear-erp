package workflow

import (
	"context"
	"fmt"
	"sort"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ListLogicCatalog returns the enriched logic catalog with tenant-override status
// and published flags, reading company workflows and tables in bulk. A read
// that fails is an error: answered with what could be read, a database
// failure would list published rules as drafts and customised rules as
// untouched platform defaults.
func (s *Service) ListLogicCatalog(ctx context.Context) ([]workflowcatalog.Entry, error) {
	catalog := LogicCatalog()

	allKeys := make([]string, len(catalog))
	for i, entry := range catalog {
		allKeys[i] = entry.Key
	}
	wfByKey, err := s.repo.BulkGetLogicWorkflows(ctx, allKeys)
	if err != nil {
		return nil, fmt.Errorf("read the company's rules: %w", err)
	}
	scope := tenant.FromContext(ctx)
	// The rules the company has draft rows for. A table-only rule has no
	// workflow row, so its tables alone say the company customised it; they
	// are read for every key at once.
	drafted := make(map[string]bool, len(wfByKey))
	for logicKey := range wfByKey {
		drafted[logicKey] = true
	}
	var companyTables []decisiontable.DecisionTable
	if scope.CompanyID != "" {
		tables, err := s.repo.ListAllDecisionTablesWithContent(ctx, scope.TenantID, scope.CompanyID)
		if err != nil {
			return nil, fmt.Errorf("read the company's decision tables: %w", err)
		}
		companyTables = tables
		for _, table := range tables {
			drafted[table.LogicKey] = true
		}
	}

	states, err := s.companyRuleStates(ctx, drafted)
	if err != nil {
		return nil, err
	}

	unpagedCtx := pagination.Unpaged(ctx)
	var tenantHasKey map[string]struct{}
	if scope.TenantID != "" {
		tenantTemplates, err := s.repo.ListTenantLogicTemplates(unpagedCtx, scope.TenantID)
		if err != nil {
			return nil, fmt.Errorf("read the workspace defaults: %w", err)
		}
		tenantHasKey = make(map[string]struct{}, len(tenantTemplates))
		for _, rec := range tenantTemplates {
			if rec.VariantKey == "" {
				tenantHasKey[rec.LogicKey] = struct{}{}
			}
		}
	}
	platformTemplates, err := s.repo.ListPlatformLogicTemplates(unpagedCtx)
	if err != nil {
		return nil, fmt.Errorf("read the platform defaults: %w", err)
	}
	platformHasKey := make(map[string]struct{}, len(platformTemplates))
	for _, rec := range platformTemplates {
		if rec.VariantKey == "" {
			platformHasKey[rec.LogicKey] = struct{}{}
		}
	}

	out := make([]workflowcatalog.Entry, len(catalog))
	for i, entry := range catalog {
		out[i] = entry
		if state, overridden := states[entry.Key]; overridden {
			out[i].Source = wftypes.LogicSourceCompany
			out[i].Published = state.Published
			out[i].Status = state.Status
			out[i].HasUnpublishedChanges = state.HasUnpublishedChanges
			out[i].Tags = catalogEntryTags(entry.Key, wfByKey[entry.Key])
			continue
		}
		if _, ok := tenantHasKey[entry.Key]; ok {
			out[i].Source = logicSourceTenant
			out[i].Status = "published"
			out[i].Published = true
			out[i].Tags = catalogEntryTags(entry.Key, nil)
			continue
		}
		// A platform default is published when its row exists: the module
		// writes the rows at boot (EnsurePlatformLogicTemplates), and a rule
		// whose row is missing does not run, so it must not read as published.
		out[i].Source = logicSourcePlatform
		if _, ok := platformHasKey[entry.Key]; ok {
			out[i].Status = "published"
			out[i].Published = true
		} else {
			out[i].Status = "draft"
		}
		out[i].Tags = catalogEntryTags(entry.Key, nil)
	}

	// Append company-defined standalone custom decision tables (custom.<slug>).
	if scope.CompanyID != "" {
		tableByKey := make(map[string]decisiontable.DecisionTable)
		customKeys := make(map[string]struct{})
		for _, table := range companyTables {
			if workflowcatalog.IsCustomLogicKey(table.LogicKey) {
				if _, exists := tableByKey[table.LogicKey]; !exists {
					tableByKey[table.LogicKey] = table
				}
				customKeys[table.LogicKey] = struct{}{}
			}
		}
		for logicKey := range states {
			if workflowcatalog.IsCustomLogicKey(logicKey) {
				customKeys[logicKey] = struct{}{}
			}
		}
		if len(customKeys) > 0 {
			sortedKeys := make([]string, 0, len(customKeys))
			for k := range customKeys {
				sortedKeys = append(sortedKeys, k)
			}
			sort.Strings(sortedKeys)
			for _, logicKey := range sortedKeys {
				tbl := tableByKey[logicKey]
				if len(tbl.Content) == 0 && states[logicKey].Published {
					if src, sErr := s.logic.ResolveSource(ctx, logicKey, true); sErr == nil && src != nil && len(src.Tables) > 0 {
						tbl.Name = src.Tables[0].Name
						tbl.Content = src.Tables[0].Content
					}
				}
				entry := workflowcatalog.CustomEntryForKey(logicKey, tbl.Name, tbl.Description)
				if entry == nil {
					continue
				}
				state := states[logicKey]
				entry.Source = wftypes.LogicSourceCompany
				entry.Published = state.Published
				entry.Status = state.Status
				entry.HasUnpublishedChanges = state.HasUnpublishedChanges
				entry.Tags = []string{}
				if len(tbl.Content) > 0 {
					entry.InputSchema, entry.OutputSchema = workflowcatalog.ExtractJDMSchemas(tbl.Content)
				}
				out = append(out, *entry)
			}
		}
	}
	return out, nil
}

// companyRuleStates returns the publication state of every rule the company
// overrides, keyed by logic key: the rules it has draft rows for (drafted) and
// the rules it has a live revision for (a company that deleted its draft rows
// after a publish still runs its revision). The states come from the
// comparison of draft and live revision that the editor bundle reports, not
// from status flags on the draft rows.
func (s *Service) companyRuleStates(ctx context.Context, drafted map[string]bool) (map[string]logicsvc.RuleState, error) {
	if tenant.FromContext(ctx).CompanyID == "" {
		return nil, nil
	}
	keys := make([]string, 0, len(drafted))
	for logicKey := range drafted {
		keys = append(keys, logicKey)
	}
	states, err := s.logic.CompanyRuleStates(ctx, keys)
	if err != nil {
		logging.LogInfraFailure(ctx, "workflow.logic.catalog.rule_states_failed", "workflow.Service.ListLogicCatalog", "company_rule_states", err)
		return nil, fmt.Errorf("read the state of the company's rules: %w", err)
	}
	return states, nil
}
