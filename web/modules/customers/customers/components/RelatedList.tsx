import { useState, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import { Pager } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { useListCursor } from '@erp/components/pageKeys';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection } from '@erp/components/PageKit';
import { LoadFailed as CompactLoadFailed, SeeAll } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';

const PAGE_SIZE = 15;

const rowKeyOf = (row: ErpRecord, index = 0) => String(row.id ?? index);

/**
 * One kind of a customer's records (orders, invoices, tickets…), newest
 * first, a page at a time. A row opens the record on its own screen; `j` and
 * `k` move a cursor over the rows and `Enter` opens the one under it.
 */
export function RelatedList({
  label,
  entity,
  filter,
  fields,
  sort,
  columns,
  recordPath,
  seeAll,
  empty,
}: {
  readonly label: string;
  readonly entity: string;
  /** Always includes the customer (`{ customer_id }`). */
  readonly filter: Readonly<Record<string, unknown>>;
  readonly fields: readonly string[];
  readonly sort: string;
  readonly columns: readonly DataTableColumn<ErpRecord>[];
  /** Where a row opens (`/sales/orders?record=…`). */
  readonly recordPath: (record: ErpRecord) => string;
  readonly seeAll?: { readonly to: string; readonly label: string } | undefined;
  readonly empty: { readonly icon: ReactNode; readonly title: string; readonly hint?: string };
}) {
  const navigate = useNavigate();
  const [page, setPage] = useState(0);
  const resource = useErpResource(
    `entity:${entity}:customer360:${JSON.stringify(filter)}:${sort}:${page}`,
    (signal) =>
      listEntities(entity, { filter, fields, sort, page: page + 1, size: PAGE_SIZE, signal }),
  );
  const rows = resource.data?.items ?? [];
  const total = resource.data?.total ?? 0;
  const pageCount = Math.ceil(total / PAGE_SIZE);
  const open = (row: ErpRecord) => {
    void navigate(recordPath(row));
  };
  const { activeKey } = useListCursor(rows, rowKeyOf, { onOpen: open });

  return (
    <ErpSection
      title={label}
      count={resource.data ? total : undefined}
      actions={seeAll && <SeeAll to={seeAll.to}>{seeAll.label}</SeeAll>}
      collapsible={false}
      landmark
      resetKeys={[page]}
    >
      {resource.error && !resource.data && (
        <LoadFailed
          bare
          title={`Could not load ${label.toLowerCase()}.`}
          error={resource.error}
          onRetry={resource.reload}
        />
      )}
      {resource.error && resource.data && (
        <CompactLoadFailed
          quiet
          what={label.toLowerCase()}
          error={resource.error}
          onRetry={resource.reload}
          className="m-[var(--erp-panel-pad,0.75rem)]"
        />
      )}
      {(!resource.error || resource.data) && (
        <DataTable
          label={label}
          columns={columns}
          rows={rows}
          rowKey={rowKeyOf}
          loading={resource.loading}
          failed={resource.error !== null}
          onRowActivate={open}
          activeKey={activeKey}
          empty={empty}
        />
      )}
      {pageCount > 1 && (
        <Pager
          className="border-t border-edge py-2"
          page={page}
          pageCount={pageCount}
          onPageChange={setPage}
          label={`${label} pages`}
        />
      )}
    </ErpSection>
  );
}
