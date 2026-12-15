import type { ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import type { LucideIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { showingOf } from '@erp/kit/format';
import type { ErpResource } from '@erp-platform/api/useErpResource';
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
  resource,
  recordPath,
  empty,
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
  readonly resource: ErpResource<{ readonly items: readonly ErpRecord[]; readonly total: number }>;
  readonly recordPath: (id: string) => string;
  readonly empty: { readonly icon: ReactNode; readonly title: string; readonly hint: string };
}) {
  const navigate = useNavigate();
  const failure = loadFailureKind([resource]);
  const rows = resource.data?.items ?? [];
  const open = (r: ErpRecord) => {
    if (typeof r.id === 'string') void navigate(recordPath(r.id));
  };
  const { activeKey } = useListCursor(rows, rowKey, { onOpen: open });
  const total = resource.data?.total ?? 0;
  return (
    <ErpPage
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
        {failure !== 'card' && (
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
        )}
        {total > rows.length && (
          <p className={cn(chromeText.xs, 'px-[var(--erp-panel-pad,0.75rem)] py-2 text-ink3')}>
            {showingOf(rows.length, total, noun)}
          </p>
        )}
      </ErpSection>
    </ErpPage>
  );
}
