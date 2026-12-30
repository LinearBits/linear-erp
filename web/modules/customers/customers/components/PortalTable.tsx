import { useMemo, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { Btn, chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { humanize, type ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import type { EntityPage } from '@erp-platform/api/client';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection, ErpToolbar } from '@erp/components/PageKit';
import { LoadFailed as CompactLoadFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { portalSortValue } from '../lib/portal';

/**
 * One portal list: its title and live count, a load failure with retry, the
 * filters that narrow it (printed with the list), the table (its `sortable`
 * columns order the rows read, by the row field of the column's key; a third
 * click goes back to the server's newest-first order),
 * and — when the server holds more than the portal reads — how many are
 * shown, with a link to the full list.
 */
export function PortalTable({
  title,
  label,
  resource,
  columns,
  empty,
  rows,
  count,
  filters,
  moreTo,
  collapsible = false,
  footer,
  searchFields,
  currency,
  resetKeys,
}: {
  readonly title: string;
  /** The table's accessible name. */
  readonly label: string;
  readonly resource: ErpResource<EntityPage>;
  readonly columns: readonly DataTableColumn<ErpRecord>[];
  readonly empty: {
    readonly icon: ReactNode;
    readonly title: string;
    readonly hint?: string;
    readonly action?: ReactNode;
  };
  /** The rows to show when they are a filtered view of what was read. */
  readonly rows?: readonly ErpRecord[] | undefined;
  /** The figure beside the title; the server's total by default. */
  readonly count?: number | undefined;
  /** Controls that narrow the rows, printed as the list's parameters ("Unpaid only: On"). */
  readonly filters?: ReactNode;
  /** Where the full list lives (the customer's profile tab). */
  readonly moreTo?: string | undefined;
  readonly collapsible?: boolean | undefined;
  /** A totals row (`<tr>`) under the table. */
  readonly footer?: ((shown: readonly ErpRecord[], filtered: boolean) => ReactNode) | undefined;
  readonly searchFields?: readonly string[] | undefined;
  readonly currency?: string | undefined;
  /** Retries a section that failed to draw when the customer or a filter changes. */
  readonly resetKeys?: readonly unknown[] | undefined;
}) {
  const page = resource.data;
  const capped = page !== undefined && page.total > page.items.length;
  const [sort, setSort] = useState<string | undefined>(undefined);
  const [query, setQuery] = useState('');
  const [status, setStatus] = useState('');
  const read = rows ?? page?.items;
  const term = query.trim().toLowerCase();
  const filtered = Boolean(term || status);
  const clear = () => {
    setQuery('');
    setStatus('');
  };
  const statuses = [
    ...new Set((read ?? []).map((row) => String(row['status'] ?? '')).filter(Boolean)),
  ];
  const shown = useMemo(() => {
    const matches = (read ?? []).filter(
      (row) =>
        (!status || row['status'] === status) &&
        (!term ||
          searchFields?.some((key) =>
            String(row[key] ?? '')
              .toLowerCase()
              .includes(term),
          )),
    );
    const ordered = sortRowsBy(matches, sort, portalSortValue);
    if (!sort || !['total', 'balance_due'].includes(sort.replace(/^-/, ''))) return ordered;
    return sortRowsBy(ordered, 'currency', (row) =>
      (String(row['currency'] ?? '').trim() || currency || '').toUpperCase(),
    );
  }, [read, sort, searchFields, term, status, currency]);
  return (
    <ErpSection
      title={title}
      count={filtered ? shown.length : (count ?? page?.total)}
      collapsible={collapsible}
      landmark
      resetKeys={resetKeys}
    >
      {(filters || (searchFields && Boolean(page?.items.length))) && (!resource.error || page) && (
        <ErpToolbar
          label={`${label} filters`}
          print="params"
          start={
            searchFields && (
              <>
                <SearchField
                  label={`Search ${label.toLowerCase()}`}
                  value={query}
                  onChange={setQuery}
                  onClear={() => setQuery('')}
                  placeholder="Find a record"
                  className="w-48 max-w-full"
                  slashFocus
                />
                {(statuses.length > 1 || status) && (
                  <select
                    className={cn(INPUT_CLS, 'w-auto max-w-full')}
                    aria-label={`${label} status`}
                    value={status}
                    onChange={(event) => setStatus(event.target.value)}
                  >
                    <option value="">All statuses</option>
                    {statuses.map((value) => (
                      <option key={value} value={value}>
                        {humanize(value)}
                      </option>
                    ))}
                  </select>
                )}
                {filtered && shown.length > 0 && (
                  <Btn variant="quiet" onClick={clear}>
                    Clear filters
                  </Btn>
                )}
              </>
            )
          }
          end={filters}
          className="border-b border-edge px-[var(--erp-panel-pad,0.75rem)] py-1.5"
        />
      )}
      {resource.error && !page && (
        <LoadFailed
          bare
          title={`Could not load ${label.toLowerCase()}.`}
          error={resource.error}
          onRetry={resource.reload}
        />
      )}
      {resource.error && page && (
        <CompactLoadFailed
          quiet
          what={label.toLowerCase()}
          error={resource.error}
          onRetry={resource.reload}
          className="m-[var(--erp-panel-pad,0.75rem)]"
        />
      )}
      {(!resource.error || page) && (
        <DataTable
          label={label}
          columns={columns}
          rows={shown}
          rowKey={(row, i) => String(row.id ?? i)}
          loading={resource.loading}
          failed={resource.error !== null}
          empty={filtered ? noMatchesEmpty({ query, onClear: clear }) : empty}
          sort={sort}
          onSort={setSort}
          sortClearable
          footer={footer?.(shown, filtered)}
        />
      )}
      {capped && (
        <p
          className={cn(
            chromeText.xs,
            'flex flex-wrap items-center gap-x-2 border-t border-edge px-[var(--erp-panel-pad,0.75rem)] py-2 text-ink3',
          )}
        >
          <span>{`Showing the latest ${formatCount(page.items.length)} of ${formatCount(page.total)}.`}</span>
          {moreTo && (
            <Link
              to={moreTo}
              data-print="hide"
              className={cn(focusRing, 'rounded font-medium text-[var(--eh-ink)] hover:underline')}
            >
              See all in Customer 360
            </Link>
          )}
        </p>
      )}
    </ErpSection>
  );
}
