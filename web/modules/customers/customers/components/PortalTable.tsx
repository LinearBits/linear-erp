import { useMemo, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import type { EntityPage } from '@erp-platform/api/client';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection, ErpToolbar } from '@erp/components/PageKit';
import { LoadFailed as CompactLoadFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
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
  readonly footer?: ReactNode;
  /** Retries a section that failed to draw when the customer or a filter changes. */
  readonly resetKeys?: readonly unknown[] | undefined;
}) {
  const page = resource.data;
  const capped = page !== undefined && page.total > page.items.length;
  const [sort, setSort] = useState<string | undefined>(undefined);
  const read = rows ?? page?.items;
  const shown = useMemo(() => sortRowsBy(read ?? [], sort, portalSortValue), [read, sort]);
  return (
    <ErpSection
      title={title}
      count={count ?? page?.total}
      collapsible={collapsible}
      landmark
      resetKeys={resetKeys}
    >
      {filters && (!resource.error || page) && (
        <ErpToolbar
          label={`${label} filters`}
          print="params"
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
          empty={empty}
          sort={sort}
          onSort={setSort}
          sortClearable
          footer={footer}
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
