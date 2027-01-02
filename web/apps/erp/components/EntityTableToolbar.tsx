import { useId, useState, type RefObject } from 'react';
import { useHref } from 'react-router-dom';
import {
  ArchiveIcon,
  ArrowDownUpIcon,
  ChevronDownIcon,
  Columns3Icon,
  KanbanSquareIcon,
  LayersIcon,
  LayoutGridIcon,
  PanelRightIcon,
  Rows3Icon,
  Rows4Icon,
  SearchIcon,
  Table2Icon,
  WorkflowIcon,
  XIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { erpPathInCompany } from '@erp/erpPaths';
import { useErpSession } from '@erp/hooks/useErpSession';
import {
  nounInSentence,
  type ErpEntityField,
  type ErpEntitySurface,
  type ErpRecord,
} from '@erp/kit/entity';
import { FILTER_PARAM_PREFIX, type ErpFilterValue } from '@erp/kit/entityViews';
import { isSortable } from '@erp/kit/sortFields';
import {
  ERP_DENSITY_LABEL,
  ERP_DENSITIES,
  updateErpPrefs,
  useErpPrefs,
  withColumnOrder,
  withColumnsReset,
  withHiddenColumns,
  withPinnedColumn,
} from '@erp/hooks/useErpPrefs';
import { useAutomationAccess } from './automationAccess';
import { ARCHIVED_PARAM } from './ArchivedOnlyEmpty';
import { ColumnMenu } from './ColumnMenu';
import { CopyButton } from './CopyButton';
import type { SortValue } from './DataTable';
import { DownloadResultsButton, type ExportFormat } from './DownloadResultsButton';
import { EntityFilterChips, EntityFilterMenu } from './EntityFilterBar';
import { EntityStarterToolbarButton } from './EntityStarterGallery';
import { EntityViewsMenu } from './EntityViewsMenu';
import { ErpMenu } from './ErpMenu';
import { useIsNarrowViewport } from './MobileEntityCardList';
import { NewButton } from './NewButton';
import { ScrollFade } from './ScrollFade';
import { Segments, type SegmentOption } from './Segments';
import type { EntityLayout } from './useEntityTableParams';
import './studioList.css';

interface EntityTableToolbarProps {
  surface: ErpEntitySurface;
  surfaceKey: string;
  tabs: readonly SegmentOption<string>[];
  status: string;
  mode: EntityLayout;
  hasBoard: boolean;
  groupBy?: string | null | undefined;
  groupByFields?: readonly ErpEntityField[] | undefined;
  query: string;
  q: string;
  filters: Record<string, ErpFilterValue>;
  filterFields: readonly ErpEntityField[];
  boardFilter: Record<string, unknown>;
  filter: Record<string, unknown>;
  searchRef: RefObject<HTMLInputElement | null>;
  filterTrigger: () => HTMLElement | null;
  searchFor: (draft: string) => string;
  sort: SortValue;
  onSort: (value: SortValue) => void;
  summaryText: string;
  allColumns: readonly ErpEntityField[];
  shownFields: readonly ErpEntityField[];
  hidden: ReadonlySet<string>;
  exporting: boolean;
  emptyExport: boolean;
  /** Archived records are listed beside the active ones. */
  showArchived?: boolean | undefined;
  /** Absent where the list has no archived records to show. */
  onShowArchivedChange?: ((on: boolean) => void) | undefined;
  onStatusChange: (value: string) => void;
  onQueryChange: (value: string) => void;
  onCompositionStart: () => void;
  onCompositionEnd: (value: string) => void;
  onCommitQuery: (value: string) => void;
  onFilterChange: (key: string, value: ErpFilterValue | null) => void;
  onClearFilters: () => void;
  onGroupByChange?: ((key: string | null) => void) | undefined;
  onModeChange: (mode: EntityLayout) => void;
  onApplySavedSearch: (search: string) => void;
  onOpenAutomations: () => void;
  onExportCsv: (selection?: readonly ErpRecord[], format?: ExportFormat) => Promise<void>;
  /** Absent when the viewer may not create here. */
  onCreate?: (() => void) | undefined;
  createShortcut?: boolean | undefined;
}

function listLinkSearch(current: string, filterFields: readonly ErpEntityField[]) {
  const allowed = new Set([
    'q',
    'status',
    'sort',
    'view',
    'group',
    'size',
    ARCHIVED_PARAM,
    ...filterFields.map((field) => FILTER_PARAM_PREFIX + field.key),
  ]);
  const search = new URLSearchParams();
  for (const [key, value] of new URLSearchParams(current)) {
    if (allowed.has(key)) search.set(key, value);
  }
  return search.toString();
}

/** Status tabs, live search, filters, layout/density/column controls, CSV export, and New at the end. */
export function EntityTableToolbar({
  surface,
  surfaceKey,
  tabs,
  status,
  mode,
  hasBoard,
  groupBy = null,
  groupByFields = [],
  query,
  q,
  filters,
  filterFields,
  boardFilter,
  filter,
  searchRef,
  filterTrigger,
  searchFor,
  sort,
  onSort,
  summaryText,
  allColumns,
  shownFields,
  hidden,
  exporting,
  emptyExport,
  showArchived = false,
  onShowArchivedChange,
  onStatusChange,
  onQueryChange,
  onCompositionStart,
  onCompositionEnd,
  onCommitQuery,
  onFilterChange,
  onClearFilters,
  onGroupByChange,
  onModeChange,
  onApplySavedSearch,
  onOpenAutomations,
  onExportCsv,
  onCreate,
  createShortcut = true,
}: EntityTableToolbarProps) {
  const searchId = useId();
  const toolsId = useId();
  const [toolsOpen, setToolsOpen] = useState(false);
  const automationAccess = useAutomationAccess();
  const prefs = useErpPrefs();
  const narrow = useIsNarrowViewport();
  const current = searchFor(query);
  const viewHref = useHref({ search: listLinkSearch(current, filterFields) });
  const session = useErpSession();
  const selection = session.status === 'ready' ? session.selection : undefined;
  const listHref = selection?.companyId
    ? erpPathInCompany(viewHref, selection.tenantId, selection.companyId)
    : viewHref;
  const sortFields = shownFields.filter((field) => isSortable(surface.entity, field.key));
  const sortOptions = sortFields.flatMap(({ key, label }) => [
    { value: key, label: `${label} · Ascending` },
    { value: `-${key}`, label: `${label} · Descending` },
  ]);
  const defaultLabel = sortOptions.find(({ value }) => value === surface.defaultSort)?.label;
  const options = [
    {
      value: surface.defaultSort,
      label: defaultLabel ? `${defaultLabel} (default)` : 'Default order',
    },
    ...sortOptions.filter(({ value }) => value !== surface.defaultSort),
  ];
  const selectColumns = (columns: readonly string[]) =>
    updateErpPrefs((saved) => withHiddenColumns(saved, surfaceKey, columns));

  return (
    <>
      <div className="erp-studio-tools flex min-w-0 flex-wrap items-center gap-1.5">
        {tabs.length > 0 && mode !== 'board' && (
          <ScrollFade className="erp-studio-filters max-w-full basis-full" revealOnResize>
            <Segments
              label={`${surface.noun} status`}
              options={tabs}
              value={status}
              onChange={onStatusChange}
            />
          </ScrollFade>
        )}
        <div className="relative min-w-0 basis-full sm:max-w-sm sm:min-w-44 sm:flex-1">
          <label className="sr-only" htmlFor={searchId}>
            Search {surface.title}
          </label>
          <SearchIcon
            aria-hidden="true"
            className="pointer-events-none absolute start-2.5 top-1/2 size-3.5 -translate-y-1/2 text-ink3"
          />
          <input
            id={searchId}
            ref={searchRef}
            type="search"
            value={query}
            placeholder={`Search ${surface.title.toLowerCase()}`}
            aria-keyshortcuts="/"
            onChange={(e) => onQueryChange(e.target.value)}
            onCompositionStart={onCompositionStart}
            onCompositionEnd={(e) => onCompositionEnd(e.currentTarget.value)}
            onKeyDown={(e) => {
              if (e.nativeEvent.isComposing) return;
              if (e.key === 'Enter' || (e.key === 'Escape' && (query || q))) {
                e.preventDefault();
                onCommitQuery(e.key === 'Escape' ? '' : query);
              }
            }}
            className={cn(
              INPUT_CLS,
              'shared-text-input border-border-control bg-field ps-8 pe-9 hover:border-border-control-hover [&::-webkit-search-cancel-button]:appearance-none',
            )}
          />
          {query || q ? (
            <button
              tabIndex={0}
              type="button"
              aria-label="Clear record search"
              onClick={() => {
                onCommitQuery('');
                searchRef.current?.focus();
              }}
              className={cn(
                focusRing,
                'absolute end-0.5 top-1/2 grid size-8 -translate-y-1/2 place-items-center rounded text-ink3 hover:bg-surface-200 hover:text-ink',
              )}
            >
              <XIcon aria-hidden="true" className="size-4" />
            </button>
          ) : (
            <kbd
              aria-hidden="true"
              className="erp-kbd pointer-events-none absolute end-2 top-1/2 hidden -translate-y-1/2 sm:inline-flex"
            >
              /
            </kbd>
          )}
        </div>
        <EntityFilterMenu
          fields={filterFields}
          filters={filters}
          onChange={onFilterChange}
          countScope={{
            entity: surface.entity,
            filter: mode === 'board' ? boardFilter : filter,
            q,
            searchFields: surface.searchFields,
          }}
        />
        {onShowArchivedChange && (
          <button
            tabIndex={0}
            type="button"
            title={
              showArchived
                ? `Hide archived ${surface.title.toLowerCase()}`
                : `Show archived ${surface.title.toLowerCase()} too`
            }
            aria-pressed={showArchived}
            onClick={() => onShowArchivedChange(!showArchived)}
            className={cn(
              'erp-tool inline-flex h-7 items-center gap-1 rounded-[calc(var(--radius)-2px)] border border-transparent bg-surface-100/80 px-2 text-[12px] font-medium text-ink2 transition-colors hover:border-border-control hover:bg-surface-200 hover:text-ink focus-visible:ring-2 focus-visible:ring-accent/70 focus-visible:outline-none pointer-coarse:h-11',
              showArchived && 'border-border-control bg-surface-200 text-foreground',
            )}
          >
            <ArchiveIcon aria-hidden="true" className="size-3.5" />
            <span className="max-sm:sr-only">Archived</span>
          </button>
        )}
        <div className="flex min-w-0 flex-wrap items-center gap-1.5 max-sm:order-1 max-sm:w-full max-sm:justify-between sm:ms-auto">
          <p
            className={cn(chromeText.xs, 'px-1 py-0.5 font-medium text-ink3 tabular-nums')}
            aria-live="polite"
          >
            <span dir="ltr" className="inline-block">
              {summaryText}
            </span>
          </p>
          {narrow && (
            <button
              type="button"
              tabIndex={0}
              aria-controls={toolsId}
              aria-expanded={toolsOpen}
              onClick={() => setToolsOpen(!toolsOpen)}
              className="erp-tool inline-flex min-h-11 items-center gap-1 rounded-md border border-border-default bg-surface-100 px-3 text-xs font-medium text-ink2 focus-visible:ring-2 focus-visible:ring-ring"
            >
              List tools
              <ChevronDownIcon
                aria-hidden="true"
                className={cn('size-4', toolsOpen && 'rotate-180')}
              />
            </button>
          )}
          <div
            id={toolsId}
            hidden={narrow && !toolsOpen}
            className="erp-list-tools min-w-0 items-center gap-1 max-sm:w-full max-sm:flex-wrap"
          >
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-0.5">
                <div
                  role="group"
                  aria-label="Layout"
                  className="erp-list-layout flex h-8 items-center rounded-[var(--erp-tile-radius)] border border-border-default bg-surface-75 p-0.5 pointer-coarse:h-11"
                >
                  {(
                    [
                      ['table', 'Table', Table2Icon],
                      ['review', 'Review', PanelRightIcon],
                      ['cards', 'Cards', LayoutGridIcon],
                      ...(hasBoard ? ([['board', 'Board', KanbanSquareIcon]] as const) : []),
                    ] as const
                  ).map(([value, label, ModeIcon]) => (
                    <button
                      tabIndex={0}
                      key={value}
                      type="button"
                      title={`${label} layout`}
                      aria-label={`${label} layout`}
                      aria-pressed={mode === value}
                      onClick={() => onModeChange(value)}
                      className={cn(
                        'grid h-full w-7 place-items-center rounded-[calc(var(--radius)-2px)] text-ink3 hover:text-ink focus-visible:ring-2 focus-visible:ring-accent/70 focus-visible:outline-none pointer-coarse:w-11',
                        mode === value && 'bg-[var(--eh-soft-2)] text-[var(--eh-ink)] shadow-xs',
                      )}
                    >
                      <ModeIcon aria-hidden="true" className="size-3.5" />
                    </button>
                  ))}
                </div>
                {mode === 'table' && groupByFields.length > 0 && onGroupByChange && (
                  <ErpMenu
                    label={
                      groupBy
                        ? `Grouped by ${groupByFields.find((f) => f.key === groupBy)?.label ?? groupBy}`
                        : 'Group rows'
                    }
                    icon={<LayersIcon aria-hidden="true" className="size-3.5" />}
                    text={
                      groupBy
                        ? `By ${groupByFields.find((f) => f.key === groupBy)?.label ?? groupBy}`
                        : undefined
                    }
                  >
                    {(close) => (
                      <div className="flex w-48 flex-col gap-0.5">
                        <p className="heading-meta px-1.5 pb-1 text-foreground-lighter">Group by</p>
                        <button
                          tabIndex={0}
                          type="button"
                          aria-pressed={groupBy === null}
                          onClick={() => {
                            onGroupByChange(null);
                            close();
                          }}
                          className={cn(
                            chromeText.sm,
                            focusRing,
                            'rounded px-1.5 py-1 text-start text-ink2 hover:bg-surface-200 hover:text-ink',
                            groupBy === null && 'bg-surface-200 font-medium text-foreground',
                          )}
                        >
                          None (flat table)
                        </button>
                        {groupByFields.map((field) => (
                          <button
                            tabIndex={0}
                            key={field.key}
                            type="button"
                            aria-pressed={groupBy === field.key}
                            onClick={() => {
                              onGroupByChange(groupBy === field.key ? null : field.key);
                              close();
                            }}
                            className={cn(
                              chromeText.sm,
                              focusRing,
                              'rounded px-1.5 py-1 text-start text-ink2 hover:bg-surface-200 hover:text-ink',
                              groupBy === field.key && 'bg-surface-200 font-medium text-foreground',
                            )}
                          >
                            {field.label}
                          </button>
                        ))}
                      </div>
                    )}
                  </ErpMenu>
                )}
                {(mode !== 'table' || groupBy || narrow) && sortFields.length > 0 && (
                  <ErpMenu
                    label="Sort records"
                    icon={<ArrowDownUpIcon aria-hidden="true" className="size-3.5" />}
                  >
                    {(close) => (
                      <div className="flex max-h-64 w-56 flex-col overflow-y-auto">
                        <p className="heading-meta px-1.5 pb-1 text-foreground-lighter">Sort by</p>
                        {options.map(({ value, label }) => (
                          <button
                            key={value ?? 'default'}
                            tabIndex={0}
                            type="button"
                            aria-pressed={sort === value}
                            onClick={() => {
                              onSort(value);
                              close();
                            }}
                            className={cn(
                              chromeText.sm,
                              focusRing,
                              'rounded px-1.5 py-1 text-start text-ink2 hover:bg-surface-200 hover:text-ink aria-pressed:bg-surface-200 aria-pressed:font-medium',
                            )}
                          >
                            {label}
                          </button>
                        ))}
                      </div>
                    )}
                  </ErpMenu>
                )}
                <EntityViewsMenu
                  surfaceKey={surfaceKey}
                  current={current}
                  onApply={onApplySavedSearch}
                />
                <CopyButton
                  label="Copy list link"
                  value={new URL(listHref, window.location.href).href}
                  className="size-8 pointer-coarse:size-11"
                />
                {mode === 'table' && (
                  <ErpMenu
                    label={`Row density: ${ERP_DENSITY_LABEL[prefs.density]}`}
                    icon={
                      prefs.density === 'compact' ? (
                        <Rows3Icon aria-hidden="true" className="size-3.5" />
                      ) : (
                        <Rows4Icon aria-hidden="true" className="size-3.5" />
                      )
                    }
                  >
                    {() => (
                      <fieldset className="flex flex-col gap-0.5">
                        <legend className="heading-meta px-1.5 pb-1 text-foreground-lighter">
                          Row density
                        </legend>
                        {ERP_DENSITIES.map((density) => (
                          <label
                            key={density}
                            className={cn(
                              chromeText.sm,
                              'flex cursor-pointer items-center gap-2 rounded px-1.5 py-1 hover:bg-surface-200',
                            )}
                          >
                            <input
                              type="radio"
                              name={`density-${searchId}`}
                              checked={prefs.density === density}
                              onChange={() => updateErpPrefs((saved) => ({ ...saved, density }))}
                              className="accent-accent"
                            />
                            {ERP_DENSITY_LABEL[density]}
                          </label>
                        ))}
                      </fieldset>
                    )}
                  </ErpMenu>
                )}
                {mode === 'table' && allColumns.length > 1 && (
                  <ErpMenu
                    label="Choose columns"
                    icon={<Columns3Icon aria-hidden="true" className="size-3.5" />}
                  >
                    {() => (
                      <ColumnMenu
                        columns={allColumns}
                        shownColumns={shownFields}
                        pinnedColumn={prefs.pinnedColumns[surfaceKey]}
                        hasCustomLayout={Boolean(
                          (prefs.columnOrder[surfaceKey]?.length ?? 0) > 0 ||
                          prefs.pinnedColumns[surfaceKey],
                        )}
                        hasHiddenColumns={hidden.size > 0}
                        onToggle={(key) =>
                          selectColumns(
                            hidden.has(key)
                              ? [...hidden].filter((item) => item !== key)
                              : [...hidden, key],
                          )
                        }
                        onReorder={(ordered) =>
                          updateErpPrefs((saved) => withColumnOrder(saved, surfaceKey, ordered))
                        }
                        onPin={(key) =>
                          updateErpPrefs((saved) => withPinnedColumn(saved, surfaceKey, key))
                        }
                        onShowAll={() => selectColumns([])}
                        onResetLayout={() =>
                          updateErpPrefs((saved) => withColumnsReset(saved, surfaceKey))
                        }
                      />
                    )}
                  </ErpMenu>
                )}
                <EntityStarterToolbarButton surface={surface} />
                {automationAccess.any && (
                  <button
                    tabIndex={0}
                    type="button"
                    title="Rules, workflows and approvals that act on these records"
                    aria-label={`Automations for ${surface.title.toLowerCase()}`}
                    onClick={onOpenAutomations}
                    className="erp-tool inline-flex h-7 items-center gap-1 rounded-[calc(var(--radius)-2px)] border border-transparent bg-surface-100/80 px-2 text-[12px] font-medium text-ink2 transition-colors hover:border-border-control hover:bg-surface-200 hover:text-ink focus-visible:ring-2 focus-visible:ring-accent/70 focus-visible:outline-none pointer-coarse:h-11"
                  >
                    <WorkflowIcon aria-hidden="true" className="size-3.5" />
                    <span className="max-sm:sr-only">Automations</span>
                  </button>
                )}
              </div>
            </div>
            <DownloadResultsButton
              title={surface.title}
              disabled={emptyExport}
              busy={exporting}
              onExport={(format) => void onExportCsv(undefined, format)}
            />
          </div>
        </div>
        {onCreate && (
          <NewButton
            noun={nounInSentence(surface.noun)}
            onClick={onCreate}
            shortcut={createShortcut}
            className="max-sm:ms-auto"
          />
        )}
      </div>

      {showArchived && onShowArchivedChange && (
        <p className="mb-2.5">
          <span
            className={cn(
              chromeText.xs,
              RADIUS_CTRL,
              'inline-flex items-center gap-1.5 border border-warn/35 bg-warnbg py-0.5 pe-0.5 ps-2 text-ink',
            )}
          >
            <ArchiveIcon aria-hidden="true" className="size-3 text-warn" />
            <span className="font-medium">
              Archived {surface.title.toLowerCase()} are shown too
            </span>
            <button
              tabIndex={0}
              type="button"
              aria-label={`Hide archived ${surface.title.toLowerCase()}`}
              onClick={() => onShowArchivedChange(false)}
              className={cn(
                focusRing,
                'grid size-5 place-items-center rounded text-ink3 hover:bg-surface-100 hover:text-ink',
              )}
            >
              <XIcon aria-hidden="true" className="size-3" />
            </button>
          </span>
        </p>
      )}
      <EntityFilterChips
        fields={filterFields}
        filters={filters}
        onChange={onFilterChange}
        onClear={onClearFilters}
        fallback={filterTrigger}
      />
    </>
  );
}
