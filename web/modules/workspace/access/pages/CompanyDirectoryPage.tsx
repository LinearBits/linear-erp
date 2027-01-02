import { useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import { Building2Icon, LayoutGridIcon, Table2Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  EmptyStatePresentational,
  INPUT_CLS,
  Skeleton,
} from '@linearbits/sdk/ui';
import { ERP_PATHS } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { collectPages } from '@erp/kit/collectPages';
import { useReviewResource } from '@erp/components/useReviewResource';
import { formatCount, showingOf } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpSession } from '@erp/hooks/useErpSession';
import { useErpWorkspaces } from '@erp/hooks/useErpWorkspaces';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpEmpty, ErpGrid, ErpStack, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { countMembers } from '../lib/workspace';
import {
  companyField as str,
  companyId,
  companyPlace,
  distinctField,
  filterCompanies,
  isActiveCompany,
  type CompanyStatusFilter,
} from '../lib/companies';
import { CompanyCard, companyTableColumns, type CompanyMarks } from './CompanyCards';
import { CompanyDetail } from './CompanyDetail';

const FIELDS = [
  'id',
  'name',
  'legal_name',
  'code',
  'city',
  'state',
  'country',
  'currency',
  'timezone',
  'is_active',
  'email',
  'phone',
  'website',
  'address',
  'postal_code',
  'registration_number',
  'tax_id',
  'fiscal_year_start',
  'prices_include_tax',
  'created_at',
] as const;

const FILTERS: readonly { readonly value: CompanyStatusFilter; readonly label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'active', label: 'Active' },
  { value: 'inactive', label: 'Inactive' },
];
const FILTER_VALUES = FILTERS.map((f) => f.value);

const VIEWS = ['cards', 'table'] as const;
type DirectoryView = (typeof VIEWS)[number];
const VIEW_OPTIONS = [
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
  { value: 'table', label: 'Table', icon: Table2Icon },
] as const;

export async function loadCompanies(signal: AbortSignal) {
  const result = await collectPages((page, size) =>
    listEntities('Company', { page, size, sort: 'name', fields: FIELDS, signal }),
  );
  const unique = new Map(result.items.map((company) => [companyId(company), company]));
  return {
    items: [...unique.values()],
    total: result.total,
    truncated: result.truncated || unique.size !== result.items.length,
  };
}

/**
 * `/erp/access/directory` (linear-erp Companies landing and company detail):
 * every company in the workspace, its profile, and a way to switch to it. The
 * search, status and open company live in the URL (`?q=`, `?status=`,
 * `?company=`); `j`/`k` and Enter open a company as a card or a row.
 */
export default function CompanyDirectoryPage() {
  const can = useErpCan();
  const navigate = useNavigate();
  const session = useErpSession();
  const bootstrap = useErpBootstrap();
  const workspaces = useErpWorkspaces();
  const [search, setSearch] = useQueryText('q');
  const [selectedId, setSelectedId] = useQueryParam('company', '');
  const [currency, setCurrency] = useQueryParam('currency', '');
  const [timezone, setTimezone] = useQueryParam('timezone', '');
  const [access, setAccess] = useQueryParam<string>('access', '', { allowed: ['', 'openable'] });
  const [filter, setFilter] = useQueryParam<CompanyStatusFilter>('status', 'all', {
    allowed: FILTER_VALUES,
  });
  const [view, setView] = useViewMode<DirectoryView>(VIEWS, 'cards');
  const companies = useReviewResource('entity:Company:directory', loadCompanies);
  const canCount = can('users:view');
  const members = useErpResource(canCount ? 'access:workspace-members' : null, (signal) =>
    countMembers('', signal),
  );

  const tenantId = session.status === 'ready' ? session.selection.tenantId : '';
  const currentId = session.status === 'ready' ? session.selection.companyId : undefined;
  const openable = useMemo(
    () => new Map((bootstrap.data?.companies ?? []).map((c) => [c.id, c])),
    [bootstrap.data],
  );
  const all = useMemo(() => companies.data?.items ?? [], [companies.data]);
  const visible = useMemo(
    () =>
      filterCompanies(all, search, filter).filter(
        (company) =>
          (!currency || str(company, 'currency') === currency) &&
          (!timezone || str(company, 'timezone') === timezone) &&
          (!access || openable.has(companyId(company))),
      ),
    [all, search, filter, currency, timezone, access, openable],
  );
  const activeCount = useMemo(() => all.filter(isActiveCompany).length, [all]);
  const currencies = useMemo(() => distinctField(all, 'currency'), [all]);
  const zones = useMemo(() => distinctField(all, 'timezone'), [all]);
  const selected = selectedId ? all.find((c) => c.id === selectedId) : undefined;
  const marksOf = (company: ErpRecord): CompanyMarks => {
    const id = companyId(company);
    return { isCurrent: id === currentId, isDefault: openable.get(id)?.isDefault === true };
  };

  const select = (id: string | null) => setSelectedId(id);
  const keyOf = (company: ErpRecord, index: number) => companyId(company) || String(index);
  const cursor = useListCursor(visible, keyOf, {
    onOpen: (company) => select(companyId(company)),
  });
  const clear = () => {
    setSearch('');
    setFilter(null, { resets: ['q', 'currency', 'timezone', 'access'] });
  };
  const filtered = noMatchesEmpty({
    query: search,
    onClear: clear,
    clearLabel: 'Show every company',
    title: 'No company matches',
    hint: 'Clear the search or filters.',
  });

  const canSwitch = Boolean(
    selected &&
    tenantId &&
    isActiveCompany(selected) &&
    openable.has(companyId(selected)) &&
    !bootstrap.loading &&
    !bootstrap.error &&
    !bootstrap.lastError &&
    !companies.loading &&
    !companies.error &&
    !companies.lastError,
  );
  const switchTo = () => {
    if (!canSwitch || !selected) return;
    workspaces.open({ tenantId, companyId: companyId(selected) });
    void navigate(ERP_PATHS.home);
  };

  return (
    <ErpPage
      size="large"
      icon={Building2Icon}
      eyebrow="Workspace"
      title="Company directory"
      description="Every company in this workspace: where it is, the currency its books are kept in, and who can open it."
      actions={
        <RefreshButton
          loading={companies.loading || members.loading}
          onClick={() => {
            companies.reload();
            members.reload();
            bootstrap.reload();
          }}
          updatedAt={canCount ? [companies.updatedAt, members.updatedAt] : companies.updatedAt}
        />
      }
    >
      {companies.error && !companies.data ? (
        <LoadFailed
          title="Companies could not load"
          error={companies.error}
          onRetry={companies.reload}
        />
      ) : (
        <ErpStack>
          {companies.lastError && (
            <LoadFailed
              title="Could not refresh companies"
              error={companies.lastError}
              onRetry={companies.reload}
            />
          )}
          {companies.data?.truncated && (
            <p role="status" className={cn(chromeText.sm, 'text-warn')}>
              {showingOf(all.length, companies.data.total, 'company', 'companies')}. Counts and
              filters cover only the companies loaded.
            </p>
          )}
          <KpiRow label="Companies at a glance" busy={companies.loading || members.loading}>
            {companies.data ? (
              <>
                <StatTile
                  label="Companies"
                  value={formatCount(companies.data.total)}
                  hint="In this workspace"
                />
                <StatTile
                  label="Active"
                  value={formatCount(activeCount)}
                  tone="good"
                  hint="Trading now"
                />
                <StatTile
                  label="Inactive"
                  value={formatCount(all.length - activeCount)}
                  hint="Kept for history"
                  tone={all.length - activeCount > 0 ? 'warn' : 'neutral'}
                />
                <StatTile
                  label="Currencies"
                  value={formatCount(currencies.length)}
                  hint={currencies.slice(0, 3).join(', ') || '—'}
                />
                <StatTile
                  label="Time zones"
                  value={formatCount(zones.length)}
                  hint={zones[0] ?? '—'}
                />
              </>
            ) : (
              [0, 1, 2, 3, 4].map((n) => <StatTileSkeleton key={n} />)
            )}
            {canCount &&
              (members.data !== undefined || members.error ? (
                <StatTile
                  label="Team members"
                  value={members.data !== undefined ? formatCount(members.data) : '—'}
                  hint={members.error ? 'Could not count' : 'With access to this company'}
                />
              ) : (
                <StatTileSkeleton />
              ))}
          </KpiRow>
          <ErpStack tight>
            <ErpToolbar
              label="Find companies"
              sticky
              start={
                <>
                  <SearchField
                    className="w-full sm:w-72"
                    value={search}
                    onChange={setSearch}
                    label="Find a company"
                    placeholder="Name, code, city, tax ID"
                    slashFocus
                  />
                  <Segments
                    label="Status"
                    options={FILTERS}
                    value={filter}
                    onChange={(value) => setFilter(value, { push: true })}
                  />
                  <select
                    aria-label="Company currency"
                    className={cn(INPUT_CLS, 'w-auto')}
                    value={currency}
                    onChange={(e) => setCurrency(e.target.value)}
                  >
                    <option value="">All currencies</option>
                    {currencies.map((code) => (
                      <option key={code} value={code}>
                        {code}
                      </option>
                    ))}
                  </select>
                  <select
                    aria-label="Company time zone"
                    className={cn(INPUT_CLS, 'w-auto max-w-full')}
                    value={timezone}
                    onChange={(e) => setTimezone(e.target.value)}
                  >
                    <option value="">All time zones</option>
                    {zones.map((zone) => (
                      <option key={zone} value={zone}>
                        {zone}
                      </option>
                    ))}
                  </select>
                  {bootstrap.data && (
                    <select
                      aria-label="Company access"
                      className={cn(INPUT_CLS, 'w-auto')}
                      value={access}
                      onChange={(e) => setAccess(e.target.value)}
                    >
                      <option value="">All companies</option>
                      <option value="openable">Companies I can open</option>
                    </select>
                  )}
                  {(search || currency || timezone || access || filter !== 'all') && (
                    <Btn variant="quiet" onClick={clear}>
                      Reset filters
                    </Btn>
                  )}
                </>
              }
              end={
                <>
                  {companies.data && (
                    <span className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
                      {showingOf(visible.length, all.length, 'company', 'companies')}
                    </span>
                  )}
                  <ViewToggle
                    label="Show companies as"
                    options={VIEW_OPTIONS}
                    value={view}
                    onChange={setView}
                  />
                </>
              }
            />
            {!companies.data ? (
              <ErpGrid min="17rem" role="status" aria-label="Loading companies">
                {[0, 1, 2].map((n) => (
                  <Skeleton key={n} className="h-28 w-full" />
                ))}
              </ErpGrid>
            ) : visible.length === 0 ? (
              all.length === 0 ? (
                <EmptyStatePresentational
                  icon={Building2Icon}
                  title="No companies yet"
                  description="Companies are created when a workspace is set up."
                />
              ) : (
                <ErpEmpty className="py-5" {...filtered} />
              )
            ) : view === 'table' ? (
              <DataTable
                label="Companies"
                columns={companyTableColumns(marksOf)}
                rows={visible}
                rowKey={keyOf}
                onRowActivate={(company) => select(companyId(company))}
                activeKey={cursor.activeKey ?? (selectedId || null)}
                empty={filtered}
              />
            ) : (
              <ErpGrid as="ul" min="17rem" label="Companies">
                {visible.map((company, index) => (
                  <li key={keyOf(company, index)}>
                    <CompanyCard
                      company={company}
                      marks={marksOf(company)}
                      onOpen={() => select(companyId(company))}
                      cursor={cursor.rowProps(keyOf(company, index))}
                    />
                  </li>
                ))}
              </ErpGrid>
            )}
          </ErpStack>
        </ErpStack>
      )}
      <Sheet
        size="lg"
        open={Boolean(selectedId)}
        onClose={() => select(null)}
        title={selected ? str(selected, 'name') || 'Company' : 'Company'}
        subtitle={selected ? companyPlace(selected) || undefined : undefined}
      >
        {selected ? (
          <CompanyDetail
            company={selected}
            current={selected.id === currentId}
            isDefault={openable.get(String(selected.id))?.isDefault === true}
            canSwitch={canSwitch}
            onSwitch={switchTo}
          />
        ) : companies.data ? (
          <EmptyState
            icon={<Building2Icon />}
            title="Company not found"
            hint="It may have been removed, or you cannot open it."
          />
        ) : companies.error ? (
          <LoadFailed
            bare
            quiet
            title="Companies could not load"
            error={companies.error}
            onRetry={companies.reload}
          />
        ) : (
          <Skeleton className="h-40 w-full" />
        )}
      </Sheet>
    </ErpPage>
  );
}
