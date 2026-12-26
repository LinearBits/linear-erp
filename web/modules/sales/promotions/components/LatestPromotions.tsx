import { useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import { LayersIcon, ListIcon, PlusIcon, Rows3Icon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, showingOf } from '@erp/kit/format';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpGrid, ErpSection, ErpSwitch, ViewToggle } from '@erp/components/PageKit';
import { SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { noMatchesEmpty } from '@erp/components/HubParts';
import { promotionStatusOption } from '../lib/promotionsHub';
import { PromoDay, PromoRow, rulesPath } from './PromoList';

type View = 'list' | 'table';
const VIEWS: readonly View[] = ['list', 'table'];
const SHOWN = 10;
const ENDED = new Set(['expired', 'cancelled']);

/**
 * The newest promotions as a two-column list or a table, each opening its
 * rules, with how many of all promotions they are.
 */
export function LatestPromotions({
  rows,
  total,
  loading,
  ruleOf,
  newPath,
}: {
  readonly rows: readonly ErpRecord[];
  /** Every promotion there is, beyond the rows read. */
  readonly total: number;
  readonly loading: boolean;
  readonly ruleOf: (row: ErpRecord) => string;
  /** Where "New promotion" goes; absent without create access. */
  readonly newPath?: string | undefined;
}) {
  const navigate = useNavigate();
  const [view, setView] = useViewMode<View>(VIEWS, 'list', 'latestView');
  const [hideEnded, setHideEnded] = useScreenPref<boolean>('hideEnded', false);
  const shown = useMemo(
    () =>
      (hideEnded
        ? rows.filter((row) => !ENDED.has(String(row['status'] ?? '').toLowerCase()))
        : rows
      ).slice(0, SHOWN),
    [rows, hideEnded],
  );
  const hiddenOnly = rows.length > 0 && shown.length === 0;
  const empty = hiddenOnly
    ? noMatchesEmpty({
        icon: <LayersIcon />,
        title: 'No running promotions',
        hint: 'The latest promotions have all expired or been cancelled.',
        clearLabel: 'Show ended',
        onClear: () => setHideEnded(false),
      })
    : {
        icon: <LayersIcon />,
        title: 'No promotions yet',
        hint: 'Create one, then set its tiers and who it is for under its rules.',
        action: newPath && (
          <ButtonLink to={newPath} size="xs" icon={<PlusIcon className="size-3" />}>
            New promotion
          </ButtonLink>
        ),
      };
  const columns: readonly DataTableColumn<ErpRecord>[] = [
    { key: 'name', header: 'Promotion', render: (row) => String(row['name'] ?? 'Promotion') },
    { key: 'rule', header: 'Rule', render: ruleOf },
    {
      key: 'ends',
      header: 'Ends',
      render: (row) =>
        isoDayOf(row['ends_at']) ? (
          <span className="whitespace-nowrap tabular-nums">
            <PromoDay value={row['ends_at']} />
          </span>
        ) : (
          '—'
        ),
    },
    {
      key: 'uses',
      header: 'Uses',
      align: 'right',
      render: (row) => (
        <span className="erp-num">{formatCount(Number(row['current_uses']) || 0)}</span>
      ),
    },
    {
      key: 'status',
      header: 'Status',
      render: (row) => <StatusChip option={promotionStatusOption(row['status'])} />,
    },
  ];

  return (
    <ErpSection
      title="Latest promotions"
      icon={LayersIcon}
      landmark
      resetKeys={[view, hideEnded]}
      actions={
        <>
          <ErpSwitch label="Hide ended" checked={hideEnded} onChange={setHideEnded} />
          <ViewToggle<View>
            label="Show latest promotions as"
            value={view}
            onChange={setView}
            options={[
              { value: 'list', label: 'List', icon: ListIcon },
              { value: 'table', label: 'Table', icon: Rows3Icon },
            ]}
          />
          <SeeAll to={erpModulePath('promotions', 'all')}>All promotions</SeeAll>
        </>
      }
      bodyClassName={view === 'table' ? undefined : 'p-1.5'}
    >
      {view === 'table' ? (
        <DataTable
          label="Latest promotions"
          columns={columns}
          rows={shown}
          rowKey={(row, i) => String(row.id ?? i)}
          loading={loading}
          onRowActivate={(row) => void navigate(rulesPath(row))}
          empty={empty}
        />
      ) : loading ? (
        <Skeleton className="m-1.5 h-24" ariaLabel="Loading latest promotions" />
      ) : shown.length === 0 ? (
        <EmptyState className="py-6" {...empty} />
      ) : (
        <ErpGrid as="ul" min="22rem" label="Latest promotions" className="gap-x-3 gap-y-0">
          {shown.map((row) => (
            <PromoRow
              key={String(row.id)}
              row={row}
              rule={ruleOf(row)}
              badge={<StatusChip option={promotionStatusOption(row['status'])} />}
            />
          ))}
        </ErpGrid>
      )}
      {!loading && !hideEnded && total > shown.length && shown.length > 0 && (
        <p className={cn(chromeText.xs, 'px-2 py-1.5 text-ink3 tabular-nums')}>
          {showingOf(shown.length, total, 'promotion')}
        </p>
      )}
    </ErpSection>
  );
}
