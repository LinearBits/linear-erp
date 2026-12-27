import { useMemo } from 'react';
import { BookOpenIcon } from 'lucide-react';
import { EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { useModuleTitle } from '@erp/components/registryContext';
import { countOf, formatCount } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments, type SegmentOption } from '@erp/components/Segments';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import {
  catalogStats,
  filterRules,
  groupByModule,
  sortByTitle,
  templatesByKey,
  type LogicRule,
  type SourceFilter,
} from '../lib/logicCatalog';
import {
  fetchLogicCatalog,
  fetchLogicTemplates,
  LOGIC_CATALOG_KEY,
  LOGIC_TEMPLATES_KEY,
} from '../lib/logicStudio';
import { RuleCard, RuleSheet } from '../components/RuleParts';

const RULE_GRID_MIN = '17rem';
const SOURCES: readonly SourceFilter[] = ['company', 'tenant', 'platform'];

/**
 * `/erp/workflow/logic`: the business rules the ERP runs (pricing, promotion
 * stacking, till checks…), whose version is live for this company, and the
 * starter templates for each (`GET /logic/catalog`, `GET /logic/templates`).
 * Read-only.
 */
export default function LogicCatalogPage() {
  const can = useErpCan();
  const mayEdit = can('workflowlogic:edit');
  const [source, setSource] = useQueryParam<SourceFilter>('source', '', { allowed: SOURCES });
  const [query, setQuery] = useQueryText('q');
  const [openKey, setOpenKey] = useQueryParam('rule', '');
  const [grouped, setGrouped] = useScreenPref<boolean>('group-by-module', true);
  const moduleTitle = useModuleTitle();
  const catalog = useErpResource(LOGIC_CATALOG_KEY, fetchLogicCatalog);
  const templates = useErpResource(LOGIC_TEMPLATES_KEY, fetchLogicTemplates);
  const rules = useMemo(() => catalog.data ?? [], [catalog.data]);
  const stats = useMemo(() => catalogStats(rules), [rules]);
  const moduleCount = useMemo(() => new Set(rules.map((r) => r.module)).size, [rules]);
  const byKey = useMemo(() => templatesByKey(templates.data ?? []), [templates.data]);
  const matching = useMemo(() => filterRules(rules, source, query), [rules, source, query]);
  const groups = useMemo(() => (grouped ? groupByModule(matching) : []), [grouped, matching]);
  const flat = useMemo(() => (grouped ? [] : sortByTitle(matching)), [grouped, matching]);
  const openRule = rules.find((r) => r.key === openKey) ?? null;

  const showAll = () => {
    setQuery('');
    setSource('');
  };

  const sourceOptions: readonly SegmentOption<SourceFilter>[] = [
    { value: '', label: 'All', count: stats.total },
    { value: 'company', label: 'Company', count: stats.company, tone: 'accent' },
    { value: 'tenant', label: 'Workspace', count: stats.tenant, tone: 'good' },
    { value: 'platform', label: 'LinearBits', count: stats.platform, tone: 'neutral' },
  ];

  const ruleCards = (list: readonly LogicRule[]) =>
    list.map((rule) => (
      <RuleCard
        key={rule.key}
        rule={rule}
        templateCount={byKey.get(rule.key)?.length ?? 0}
        onOpen={() => setOpenKey(rule.key)}
      />
    ));

  return (
    <ErpPage
      size="default"
      icon={BookOpenIcon}
      eyebrow="Workflows"
      title="Business rules"
      description="The decision rules pricing, promotions and the till follow, whose version runs for this company, and the starter templates for each."
      actions={
        <RefreshButton
          loading={catalog.loading || templates.loading}
          onClick={() => {
            catalog.reload();
            templates.reload();
          }}
          updatedAt={[catalog.updatedAt, templates.updatedAt]}
        />
      }
    >
      <ErpStack>
        {catalog.data ? (
          <KpiRow label="Rule summary" busy={catalog.loading || templates.loading}>
            <StatTile
              label="Rules"
              value={formatCount(stats.total)}
              hint={countOf(moduleCount, 'module')}
            />
            <StatTile
              label="Company versions"
              value={formatCount(stats.company)}
              hint="Changed for this company"
              tone={stats.company > 0 ? 'good' : 'neutral'}
            />
            <StatTile
              label="Not published"
              value={formatCount(stats.unpublished)}
              hint="Drafts or pending changes"
              tone={stats.unpublished > 0 ? 'warn' : 'neutral'}
            />
            {templates.data || templates.error ? (
              <StatTile
                label="Starter templates"
                value={templates.error ? '—' : formatCount(templates.data?.length ?? 0)}
                hint="Platform, workspace and saved"
              />
            ) : (
              <StatTileSkeleton />
            )}
          </KpiRow>
        ) : (
          !catalog.error && <KpiStripSkeleton count={4} />
        )}

        <ErpToolbar
          label="Find rules"
          sticky
          print="params"
          start={
            <>
              <SearchField
                label="Search rules"
                printLabel="Search"
                placeholder="Search rules…"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                className="w-full sm:w-64"
                slashFocus
              />
              <Segments<SourceFilter>
                label="Live version"
                options={sourceOptions}
                value={source}
                onChange={setSource}
              />
            </>
          }
          end={
            <>
              <ErpSwitch
                label="Group by module"
                checked={grouped}
                onChange={setGrouped}
                data-print="hide"
              />
              {mayEdit && (
                <span data-print="hide">
                  <NewButton
                    noun="custom table"
                    to={`${erpModulePath('workflow', 'logic-studio')}?new=custom`}
                  />
                </span>
              )}
            </>
          }
        />

        {catalog.error && catalog.data && (
          <RefreshFailed
            quiet
            what="the latest rule catalog"
            error={catalog.error}
            onRetry={catalog.reload}
          />
        )}
        {catalog.error && !catalog.data ? (
          <LoadFailed
            title="Could not load the rule catalog"
            error={catalog.error}
            onRetry={catalog.reload}
          />
        ) : !catalog.data ? (
          <ErpGrid min={RULE_GRID_MIN} role="status" label="Loading rules">
            {Array.from({ length: 6 }, (_, i) => (
              <Skeleton key={i} className="h-28" />
            ))}
          </ErpGrid>
        ) : rules.length === 0 ? (
          <EmptyState
            className="py-10"
            icon={<BookOpenIcon />}
            title="No business rules"
            hint="This workspace runs no configurable rules yet."
          />
        ) : matching.length === 0 ? (
          <NoMatches
            query={query}
            {...(query.trim() ? {} : { title: 'No rule has this live version' })}
            hint="Try another search or live version."
            onClear={showAll}
          />
        ) : grouped ? (
          groups.map((group) => (
            <ErpSection
              key={group.module}
              id={`logic-${group.module}`}
              title={group.module === 'custom' ? 'Custom tables' : moduleTitle(group.module)}
              count={group.rules.length}
              padded
            >
              <ErpGrid
                as="ul"
                min={RULE_GRID_MIN}
                label={`${group.module === 'custom' ? 'Custom tables' : moduleTitle(group.module)} rules`}
              >
                {ruleCards(group.rules)}
              </ErpGrid>
            </ErpSection>
          ))
        ) : (
          <ErpGrid as="ul" min={RULE_GRID_MIN} label="Business rules">
            {ruleCards(flat)}
          </ErpGrid>
        )}
      </ErpStack>
      <RuleSheet
        rule={openRule}
        templates={openRule ? (byKey.get(openRule.key) ?? []) : []}
        onClose={() => setOpenKey('')}
      />
    </ErpPage>
  );
}
