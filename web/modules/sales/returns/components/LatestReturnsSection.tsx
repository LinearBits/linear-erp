import { useEffect, useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ListIcon, RotateCcwIcon, Rows3Icon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, showingOf } from '@erp/kit/format';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection, ErpSwitch, ViewToggle } from '@erp/components/PageKit';
import { SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { Timestamp } from '@erp/components/Timestamp';
import { methodLabel, refundMethod, returnCurrency, returnLinks } from '../lib/returnsHub';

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
  method = '',
  unknownCurrency = false,
  onClearMethod,
  limited = (count ?? 0) > rows.length,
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
  readonly method?: string;
  readonly unknownCurrency?: boolean;
  readonly onClearMethod?: () => void;
  readonly limited?: boolean;
}) {
  const navigate = useNavigate();
  const [view, setView] = useViewMode<View>(VIEWS, 'list', 'latestView');
  const [query, setQuery] = useState('');
  const [page, setPage] = useState(0);
  const term = query.trim().toLowerCase();
  const filtered = Boolean(term || method);
  const matching = useMemo(
    () =>
      rows.filter(
        (row) =>
          (showVoided || row['voided'] !== true) &&
          (!method || (row['voided'] !== true && refundMethod(row) === method)) &&
          (!term ||
            [row['return_number'], row['customer_name'], row['invoice_number']].some((value) =>
              String(value ?? '')
                .toLowerCase()
                .includes(term),
            )),
      ),
    [rows, showVoided, method, term],
  );
  useEffect(() => setPage(0), [method, term, showVoided]);
  const start = Math.min(page * SHOWN, Math.max(0, Math.ceil(matching.length / SHOWN) - 1) * SHOWN);
  const shown = matching.slice(start, start + SHOWN);
  const clear = () => {
    setQuery('');
    onClearMethod?.();
  };
  const hiddenOnly = rows.length > 0 && shown.length === 0;
  const amountOf = (row: ErpRecord) => {
    const code = returnCurrency(row);
    const amount = Number(row['total']) || 0;
    if (!code && unknownCurrency) return `${amount} (currency unavailable)`;
    return code ? formatMoney(amount, code) : money(amount);
  };
  const empty = filtered
    ? noMatchesEmpty({
        query,
        hint: limited
          ? 'Search covers only the returns loaded here. Open All returns to search further.'
          : 'Try another number or clear the filters.',
        onClear: clear,
      })
    : hiddenOnly
      ? noMatchesEmpty({
          icon: <RotateCcwIcon />,
          title: limited
            ? 'No standing returns in the loaded records'
            : 'No standing returns in this window',
          hint: limited
            ? 'Every return loaded here was voided.'
            : 'Every return in this window was voided.',
          clearLabel: 'Show voided returns',
          onClear: () => onShowVoided(true),
        })
      : {
          icon: <RotateCcwIcon />,
          title: limited
            ? 'No matching returns in the loaded records'
            : 'No returns in this window',
          hint: limited
            ? 'Open All returns to search beyond the latest records.'
            : 'Returns are rung up at the till against the original sale.',
          action: !limited && onWiden && (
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
      render: (row) => <span className="erp-num">{amountOf(row)}</span>,
    },
  ];

  return (
    <ErpSection
      title="Latest returns"
      icon={RotateCcwIcon}
      count={count}
      resetKeys={[...(resetKeys ?? []), view, showVoided, method, term, start]}
      description="An invoice’s page lists the credit notes raised against it and the returns of its sale."
      landmark
      actions={
        <>
          <SearchField
            label="Search latest returns"
            value={query}
            onChange={setQuery}
            placeholder="Return, customer or invoice"
            className="w-48 max-w-full"
          />
          {method && (
            <Btn size="xs" variant="quiet" onClick={onClearMethod}>
              Clear {methodLabel(method)} filter
            </Btn>
          )}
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
                {amountOf(row)}
              </span>
            </li>
          ))}
        </ul>
      )}
      {!loading && shown.length > 0 && (matching.length > SHOWN || limited || filtered) && (
        <div className="flex flex-wrap items-center gap-2 px-2 py-1.5">
          <p className={cn(chromeText.xs, 'me-auto text-ink3 tabular-nums')}>
            {start === 0 && !filtered && showVoided
              ? showingOf(shown.length, count ?? rows.length, 'return')
              : `${start + 1}–${start + shown.length} of ${matching.length} matching returns`}
          </p>
          {limited && <span className={cn(chromeText.xs, 'text-ink3')}>Latest records only</span>}
          {matching.length > SHOWN && (
            <>
              <Btn
                size="xs"
                variant="quiet"
                disabled={start === 0}
                onClick={() => setPage(start / SHOWN - 1)}
              >
                Newer
              </Btn>
              <Btn
                size="xs"
                variant="quiet"
                disabled={start + shown.length >= matching.length}
                onClick={() => setPage(start / SHOWN + 1)}
              >
                Older
              </Btn>
            </>
          )}
        </div>
      )}
    </ErpSection>
  );
}
