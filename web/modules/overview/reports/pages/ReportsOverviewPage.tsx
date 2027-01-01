import { useState } from 'react';
import { Link } from 'react-router-dom';
import {
  BarChart3Icon,
  BookOpenTextIcon,
  CalendarClockIcon,
  Grid3x3Icon,
  LandmarkIcon,
  LayoutGridIcon,
  ListIcon,
  LockIcon,
  PackageXIcon,
  ReceiptIcon,
  ScrollTextIcon,
  ShieldCheckIcon,
  StarIcon,
  WalletIcon,
  type LucideIcon,
} from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { hueForCategory } from '@linearbits/sdk';
import { ErpPage } from '@erp/components/ErpPage';
import { CustomWidgetsSection } from '@erp/components/customWidgets/CustomWidgetsSection';
import { MlInsightsPanel } from '@erp/components/charts/MlInsightsPanel';
import { NoMatches, SearchField } from '@erp/components/HubParts';
import { usePageKeys } from '@erp/components/pageKeys';
import { matchTerms } from '@erp/kit/termSearch';
import {
  ErpColumns,
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import {
  DEFAULT_HUB_RANGE,
  HUB_RANGES,
  isHubRange,
  REPORT_LIBRARY,
  salesReportPath,
  type HubRange,
} from '../lib/reportsHub';
import { PIVOTS_PREF } from '../components/OverviewArea';
import { useModuleOn } from '../hooks/useModuleOn';
import { useQueryPatch } from '../hooks/useReportParams';
import { FinanceArea, InventoryArea, PeopleArea, SalesArea, useHubReads } from './OverviewAreas';

const LIBRARY_MODES = ['cards', 'list'] as const;
const LIBRARY_VIEWS = [
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
  { value: 'list', label: 'List', icon: ListIcon },
] as const;

const LIBRARY_ICONS: Readonly<Record<string, LucideIcon>> = {
  sales: BarChart3Icon,
  transactions: BookOpenTextIcon,
  pivot: Grid3x3Icon,
  schedules: CalendarClockIcon,
  audit: ScrollTextIcon,
  advisors: ShieldCheckIcon,
  'trial-balance': LandmarkIcon,
  'low-stock': PackageXIcon,
  'end-of-day': ReceiptIcon,
  'payroll-runs': WalletIcon,
};

/** `/erp/reports`: headline reports across sales, money owed, stock and payroll, and every report screen. */
export default function ReportsOverviewPage() {
  const currency = useErpCurrency();
  const [params, update] = useQueryPatch();
  const raw = params.get('range');
  const range: HubRange = isHubRange(raw) ? raw : DEFAULT_HUB_RANGE;
  const can = useErpCan();
  const on = useModuleOn();
  const [showPivots, setShowPivots] = useScreenPref<boolean>(PIVOTS_PREF, true);
  const [view, setView] = useViewMode(LIBRARY_MODES, 'cards');
  const [query, setQuery] = useState('');
  const [pinnedRaw, setPinnedRaw] = useScreenPref<string>('pinnedReports', '');
  const pinnedIds = pinnedRaw ? pinnedRaw.split(',').filter(Boolean) : [];
  const togglePin = (id: string) => {
    const next = pinnedIds.includes(id) ? pinnedIds.filter((x) => x !== id) : [...pinnedIds, id];
    setPinnedRaw(next.join(','));
  };
  const areas = {
    sales: on(['sales', 'pos']) && can('reports:view') && can('sales:view'),
    finance: on(['accounting']) && can('reports:view'),
    inventory: on(['inventory']) && can('stocklevel:view'),
    people: on(['payroll']) && can('payroll_runs:view'),
  };
  const areaCount = Object.values(areas).filter(Boolean).length;
  const reads = useHubReads(range, areas);
  const reading = [reads.sales, reads.finance, reads.inventory, reads.payroll].some(
    (read) => read.loading,
  );
  const library = REPORT_LIBRARY.filter(
    (r) => on(r.backendModules) && can(r.permission) && (r.needs ?? []).every(can),
  );
  const categories = [...new Set(library.map((r) => r.category))].sort();
  const category = categories.find((value) => value === params.get('category')) ?? '';
  const favorites = params.get('favorites') === '1';
  const alphabetical = params.get('sort') === 'name';
  const matches = matchTerms(query);
  const visible = library
    .filter(
      (r) =>
        (!category || r.category === category) &&
        (!favorites || pinnedIds.includes(r.id)) &&
        matches(r.category, r.title, r.description),
    )
    .sort((a, b) =>
      alphabetical
        ? a.title.localeCompare(b.title)
        : Number(pinnedIds.includes(b.id)) - Number(pinnedIds.includes(a.id)),
    );
  const clearFilters = () => {
    setQuery('');
    update({ category: null, favorites: null });
  };
  const areaList = (
    <>
      {areas.sales && <SalesArea range={range} reads={reads} />}
      {areas.finance && <FinanceArea resource={reads.finance} />}
      {areas.inventory && <InventoryArea resource={reads.inventory} />}
      {areas.people && <PeopleArea resource={reads.payroll} year={reads.year} />}
    </>
  );

  const reloadHub = () => invalidateErpResources('reports:hub:');
  usePageKeys({ r: { run: reloadHub, label: 'Refresh reports overview' } });
  return (
    <ErpPage
      size="large"
      icon={BarChart3Icon}
      eyebrow="Reports"
      title="Reports overview"
      description="Headline reports across sales, money owed, stock and payroll. Every figure opens the report behind it."
      actions={<RefreshButton loading={reading} onClick={reloadHub} />}
    >
      <ErpStack>
        {areaCount > 0 ? (
          <>
            <ErpToolbar
              label="Overview options"
              start={
                areas.sales && (
                  <Segments
                    label="Sales window"
                    options={HUB_RANGES}
                    value={range}
                    onChange={(next) => update({ range: next === DEFAULT_HUB_RANGE ? null : next })}
                  />
                )
              }
              end={
                <ErpSwitch checked={showPivots} onChange={setShowPivots} label="Pivot shortcuts" />
              }
            />
            {areaCount > 1 ? <ErpColumns cols={2}>{areaList}</ErpColumns> : areaList}
          </>
        ) : (
          <EmptyState
            className="py-10"
            icon={<LockIcon />}
            title="No headline reports for your role"
            hint="Sales, money owed, stock and payroll figures need report, stock or payroll access."
          />
        )}

        {library.length > 0 && (
          <ErpSection
            title="All reports"
            description="Every report screen your role can open"
            count={visible.length}
            landmark
            padded
          >
            <ErpStack>
              <ErpToolbar
                label="Report library"
                start={
                  <>
                    <SearchField
                      label="Search reports"
                      value={query}
                      onChange={setQuery}
                      onClear={() => setQuery('')}
                      className="w-full max-w-sm"
                      slashFocus
                    />
                    <select
                      className={INPUT_CLS}
                      aria-label="Report category"
                      value={category}
                      onChange={(event) => update({ category: event.target.value })}
                    >
                      <option value="">All categories</option>
                      {categories.map((item) => (
                        <option key={item} value={item}>
                          {item}
                        </option>
                      ))}
                    </select>
                    <ErpSwitch
                      label="Favorites only"
                      checked={favorites}
                      onChange={(enabled) => update({ favorites: enabled ? '1' : null })}
                    />
                  </>
                }
                end={
                  <>
                    <select
                      className={INPUT_CLS}
                      aria-label="Sort reports"
                      value={alphabetical ? 'name' : ''}
                      onChange={(event) => update({ sort: event.target.value })}
                    >
                      <option value="">Favorites first</option>
                      <option value="name">Name A–Z</option>
                    </select>
                    <ViewToggle
                      label="Report layout"
                      options={LIBRARY_VIEWS}
                      value={view}
                      onChange={setView}
                    />
                  </>
                }
              />
              {!visible.length ? (
                <NoMatches
                  query={query}
                  hint={
                    favorites
                      ? 'Pin a report to keep it in favorites, or clear the filters.'
                      : 'Try a report name, category or keyword.'
                  }
                  onClear={clearFilters}
                />
              ) : (
                <ErpGrid as="ul" min={view === 'list' ? '100%' : '15rem'}>
                  {visible.map((report) => {
                    const Icon = LIBRARY_ICONS[report.id] ?? BarChart3Icon;
                    const pinned = pinnedIds.includes(report.id);
                    return (
                      <li
                        key={report.id}
                        data-erp-hue={hueForCategory(report.category)}
                        className="relative"
                      >
                        <Link
                          to={report.id === 'sales' ? salesReportPath(range) : report.to}
                          className={cn(
                            focusRing,
                            'erp-card flex h-full min-w-0 items-start gap-2.5 rounded-[var(--radius)] border pe-9',
                            view === 'list' ? 'items-center px-3 py-2' : 'p-3',
                          )}
                        >
                          <span aria-hidden="true" className="erp-chip size-8">
                            <Icon className="size-4" />
                          </span>
                          <span
                            className={cn(
                              'min-w-0 flex-1',
                              view === 'list' &&
                                'md:grid md:grid-cols-[minmax(9rem,1fr)_3fr] md:items-center md:gap-4',
                            )}
                          >
                            <span className={cn(chromeText.sm, 'block font-semibold text-ink')}>
                              {report.title}
                            </span>
                            <span
                              className={cn(
                                chromeText.xs,
                                'block text-ink3',
                                view === 'cards' && 'line-clamp-2',
                              )}
                            >
                              {report.description}
                            </span>
                          </span>
                        </Link>
                        <button
                          tabIndex={0}
                          type="button"
                          aria-pressed={pinned}
                          aria-label={`${pinned ? 'Unpin' : 'Pin'} ${report.title}`}
                          title={pinned ? 'Unpin favorite report' : 'Pin favorite report'}
                          onClick={() => togglePin(report.id)}
                          className={cn(
                            focusRing,
                            'absolute end-2 top-2 grid size-6 place-items-center rounded text-ink3 transition-colors hover:bg-surface-200 hover:text-ink',
                            pinned && 'text-accent-text',
                          )}
                        >
                          <StarIcon
                            aria-hidden="true"
                            className="size-3.5"
                            fill={pinned ? 'currentColor' : 'none'}
                          />
                        </button>
                      </li>
                    );
                  })}
                </ErpGrid>
              )}
            </ErpStack>
          </ErpSection>
        )}

        <MlInsightsPanel title="Scored ML predictions" />
        <CustomWidgetsSection dashboardKey="reports" currency={currency} />
      </ErpStack>
    </ErpPage>
  );
}
