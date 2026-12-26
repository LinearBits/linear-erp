import { useEffect, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import type { LucideIcon } from 'lucide-react';
import { chromeText, cn, EmptyStatePresentational, Pager } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, showingOf } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { SeeAll } from '@erp/components/CommerceBlocks';
import { ErpSection } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { loadFailureKind } from '../lib/failure';
import { SectionLoadFailed } from './SectionLoadFailed';

const rowKey = (r: ErpRecord, i: number) => String(r.id ?? i);

/**
 * A record screen opened without `?id=`: the latest records of its kind, one
 * click (or `j`/`k` and Enter) from opening.
 */
export function RecordPicker({
  icon,
  title,
  description,
  heading,
  seeAll,
  what,
  noun,
  tableLabel,
  columns,
  query,
  recordPath,
  empty,
  firstVisit,
}: {
  readonly icon: LucideIcon;
  readonly title: string;
  readonly description: string;
  /** "Open a run" */
  readonly heading: string;
  readonly seeAll: { readonly to: string; readonly label: string };
  /** "the runs", for the load failure. */
  readonly what: string;
  /** "run": counts the latest records against all of them. */
  readonly noun: string;
  readonly tableLabel: string;
  readonly columns: readonly DataTableColumn<ErpRecord>[];
  readonly query: {
    readonly entity: 'PayrollRun' | 'Payslip' | 'Employee';
    readonly filter?: Readonly<Record<string, unknown>>;
    readonly fields: readonly string[];
    readonly sort: string;
    readonly size: number;
  };
  readonly recordPath: (id: string) => string;
  readonly empty: { readonly icon: ReactNode; readonly title: string; readonly hint: string };
  /** Replaces the empty table while there is no record at all, for a viewer who may start one. */
  readonly firstVisit?:
    | { readonly title: string; readonly description: string; readonly action: ReactNode }
    | undefined;
}) {
  const navigate = useNavigate();
  const [pageParam, setPage] = useQueryParam('page', '');
  const parsed = Number(pageParam);
  const page = Number.isSafeInteger(parsed) && parsed > 0 ? parsed : 1;
  const { entity, fields, filter, sort, size } = query;
  const resource = useReviewResource(
    `entity:${entity}:payroll-pick${page === 1 ? '' : `:${page}`}`,
    (signal) =>
      listEntities(entity, { fields, sort, page, size, signal, ...(filter ? { filter } : {}) }),
  );
  const failure = loadFailureKind([resource]);
  const rows = resource.data?.items ?? [];
  const open = (r: ErpRecord) => {
    if (typeof r.id === 'string') void navigate(recordPath(r.id));
  };
  const { activeKey } = useListCursor(rows, rowKey, { onOpen: open });
  const total = resource.data?.total ?? 0;
  const pageCount = resource.data ? Math.max(1, Math.ceil(total / size)) : page;
  const offset = (page - 1) * size;
  const range =
    rows.length === 1
      ? formatCount(offset + 1)
      : `${formatCount(offset + 1)}–${formatCount(offset + rows.length)}`;
  useEffect(() => {
    if (resource.data && !resource.error && page > pageCount)
      setPage(pageCount > 1 ? String(pageCount) : null);
  }, [resource.data, resource.error, page, pageCount, setPage]);
  return (
    <ErpPage
      size="default"
      icon={icon}
      eyebrow="Payroll"
      title={title}
      description={description}
      actions={
        <RefreshButton
          loading={resource.loading}
          onClick={resource.reload}
          updatedAt={resource.updatedAt ?? null}
        />
      }
    >
      <ErpSection
        title={heading}
        collapsible={false}
        landmark
        count={resource.data?.items.length}
        actions={<SeeAll to={seeAll.to}>{seeAll.label}</SeeAll>}
      >
        <SectionLoadFailed
          kind={failure}
          what={what}
          error={resource.error}
          onRetry={resource.reload}
          lineClassName="m-[var(--erp-panel-pad,0.75rem)]"
        />
        {failure !== 'card' &&
          (firstVisit && !resource.error && resource.data?.total === 0 ? (
            <div className="p-[var(--erp-panel-pad,0.75rem)]">
              <EmptyStatePresentational
                icon={icon}
                title={firstVisit.title}
                description={firstVisit.description}
              >
                {firstVisit.action}
              </EmptyStatePresentational>
            </div>
          ) : (
            <DataTable
              label={tableLabel}
              columns={columns}
              rows={rows}
              rowKey={rowKey}
              loading={resource.loading}
              failed={resource.error !== null}
              activeKey={activeKey}
              onRowActivate={open}
              empty={empty}
            />
          ))}
        {(pageCount > 1 || page > 1) && (
          <div
            className={cn(
              chromeText.xs,
              'flex flex-wrap items-center justify-between gap-2 border-t border-edge px-[var(--erp-panel-pad,0.75rem)] py-2 text-ink3',
            )}
          >
            <span role="status">
              {rows.length > 0 &&
                (page === 1
                  ? showingOf(rows.length, total, noun)
                  : `${range} of ${countOf(total, noun)}`)}
            </span>
            <div data-print="hide">
              <Pager
                label={`${title} pages`}
                page={Math.min(page, pageCount) - 1}
                pageCount={pageCount}
                onPageChange={(next) => setPage(next > 0 ? String(next + 1) : null)}
              />
            </div>
          </div>
        )}
      </ErpSection>
    </ErpPage>
  );
}
