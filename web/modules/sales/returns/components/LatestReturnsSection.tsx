import { useMemo } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ListIcon, RotateCcwIcon, Rows3Icon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { showingOf } from '@erp/kit/format';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection, ErpSwitch, ViewToggle } from '@erp/components/PageKit';
import { SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { noMatchesEmpty } from '@erp/components/HubParts';
import { Timestamp } from '@erp/components/Timestamp';
import { returnLinks } from '../lib/returnsHub';

type View = 'list' | 'table';
const VIEWS: readonly View[] = ['list', 'table'];
const REFUNDS = erpModulePath('returns', 'refunds');
const SHOWN = 10;
const VOIDED = { value: 'voided', label: 'Voided', tone: 'bad' } as const;

const recordPath = (row: ErpRecord) =>
  `${REFUNDS}?record=${encodeURIComponent(String(row.id ?? ''))}`;
const numberOf = (row: ErpRecord) => String(row['return_number'] ?? '') || 'Return';

/** The day a return was rung up: its return date, or when it was recorded. */
function ReturnDay({ row }: { readonly row: ErpRecord }) {
  return <Timestamp value={row['return_date'] ?? row['created_at']} show="date" />;
}

function ReturnLinks({ row }: { readonly row: ErpRecord }) {
  return (
    <span className="flex min-w-0 flex-1 flex-wrap gap-x-2">
      {returnLinks(row).map((link) => (
        <Link
          key={link.key}
          to={link.to}
          className={cn(
            chromeText.xs,
            focusRing,
            'truncate rounded text-[var(--eh-ink)] hover:underline',
          )}
        >
          {link.label}
        </Link>
      ))}
    </span>
  );
}

/**
 * The latest returns in the window, as a list or a table, each linked to its
 * sale, invoice, and customer, with how many of the window's returns it shows.
 */
export function LatestReturnsSection({
  rows,
  count,
  loading,
  money,
  showVoided,
  onShowVoided,
  onWiden,
  resetKeys,
}: {
  readonly rows: readonly ErpRecord[];
  /** Returns in the window, beyond the rows read. */
  readonly count: number | undefined;
  readonly loading: boolean;
  readonly money: (value: number) => string;
  readonly showVoided: boolean;
  readonly onShowVoided: (show: boolean) => void;
  /** Looks further back; absent at the widest window. */
  readonly onWiden?: (() => void) | undefined;
  /** What the rows follow (the window), so a failed body retries when it changes; the view and voided toggle count too. */
  readonly resetKeys?: readonly unknown[] | undefined;
}) {
  const navigate = useNavigate();
  const [view, setView] = useViewMode<View>(VIEWS, 'list', 'latestView');
  const shown = useMemo(
    () => (showVoided ? rows : rows.filter((row) => row['voided'] !== true)).slice(0, SHOWN),
    [rows, showVoided],
  );
  const hiddenOnly = rows.length > 0 && shown.length === 0;
  const empty = hiddenOnly
    ? noMatchesEmpty({
        icon: <RotateCcwIcon />,
        title: 'No standing returns in this window',
        hint: 'Every return in this window was voided.',
        clearLabel: 'Show voided returns',
        onClear: () => onShowVoided(true),
      })
    : {
        icon: <RotateCcwIcon />,
        title: 'No returns in this window',
        hint: 'Returns are rung up at the till against the original sale.',
        action: onWiden && (
          <Btn size="xs" variant="ghost" onClick={onWiden}>
            Look further back
          </Btn>
        ),
      };
  const columns: readonly DataTableColumn<ErpRecord>[] = [
    {
      key: 'number',
      header: 'Return',
      render: (row) => (
        <span className="inline-flex items-center gap-1.5">
          <Link
            to={recordPath(row)}
            className={cn(focusRing, 'rounded font-medium text-ink hover:underline')}
          >
            {numberOf(row)}
          </Link>
          {row['voided'] === true && <StatusChip option={VOIDED} />}
        </span>
      ),
    },
    {
      key: 'date',
      header: 'Date',
      render: (row) => (
        <span className="whitespace-nowrap tabular-nums">
          <ReturnDay row={row} />
        </span>
      ),
    },
    { key: 'links', header: 'Linked to', render: (row) => <ReturnLinks row={row} /> },
    {
      key: 'refund',
      header: 'Refund',
      align: 'right',
      render: (row) => <span className="erp-num">{money(Number(row['total']) || 0)}</span>,
    },
  ];

  return (
    <ErpSection
      title="Latest returns"
      icon={RotateCcwIcon}
      count={count}
      resetKeys={[...(resetKeys ?? []), view, showVoided]}
      description="An invoice’s page lists the credit notes raised against it and the returns of its sale."
      landmark
      actions={
        <>
          <ErpSwitch label="Show voided" checked={showVoided} onChange={onShowVoided} />
          <ViewToggle<View>
            label="Show latest returns as"
            value={view}
            onChange={setView}
            options={[
              { value: 'list', label: 'List', icon: ListIcon },
              { value: 'table', label: 'Table', icon: Rows3Icon },
            ]}
          />
          <SeeAll to={REFUNDS}>All returns</SeeAll>
        </>
      }
      bodyClassName={view === 'table' ? undefined : 'p-1.5'}
    >
      {view === 'table' ? (
        <DataTable
          label="Latest returns"
          columns={columns}
          rows={shown}
          rowKey={(row, i) => String(row.id ?? i)}
          loading={loading}
          onRowActivate={(row) => void navigate(recordPath(row))}
          empty={empty}
        />
      ) : loading ? (
        <Skeleton className="m-1.5 h-32" ariaLabel="Loading latest returns" />
      ) : shown.length === 0 ? (
        <EmptyState className="py-6" {...empty} />
      ) : (
        <ul aria-label="Latest returns" className="flex flex-col">
          {shown.map((row) => (
            <li
              key={String(row.id)}
              className="flex flex-wrap items-center gap-x-2 gap-y-0.5 rounded px-1.5 py-1.5 hover:bg-panel2"
            >
              <Link
                to={recordPath(row)}
                className={cn(
                  chromeText.sm,
                  focusRing,
                  'w-24 shrink-0 truncate rounded font-medium text-ink hover:underline',
                )}
              >
                {numberOf(row)}
              </Link>
              <span
                className={cn(
                  chromeText.xs,
                  'w-24 shrink-0 whitespace-nowrap text-ink3 tabular-nums',
                )}
              >
                <ReturnDay row={row} />
              </span>
              <ReturnLinks row={row} />
              {row['voided'] === true && <StatusChip option={VOIDED} />}
              <span className={cn(chromeText.sm, 'erp-num min-w-24 shrink-0 font-medium text-ink')}>
                {money(Number(row['total']) || 0)}
              </span>
            </li>
          ))}
        </ul>
      )}
      {!loading && showVoided && (count ?? 0) > shown.length && shown.length > 0 && (
        <p className={cn(chromeText.xs, 'px-2 py-1.5 text-ink3 tabular-nums')}>
          {showingOf(shown.length, count ?? 0, 'return')}
        </p>
      )}
    </ErpSection>
  );
}
