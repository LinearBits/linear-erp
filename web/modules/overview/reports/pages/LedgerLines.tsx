import { useMemo, useRef, type ReactNode } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ListFilterIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, Pager } from '@linearbits/sdk/ui';
import { dayRangeLabel } from '@erp/kit/days';
import { formatMoney, showingOf } from '@erp/kit/format';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { Timestamp } from '@erp/components/Timestamp';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import type { ParamPatch } from '../lib/params';
import type { ReportWindow } from '../lib/salesReport';
import {
  accountLedgerLink,
  accountText,
  DEFAULT_LINE_SORT,
  journalLink,
  typeLabel,
  type AccountName,
  type LedgerLine,
  type LineFilter,
  type TransactionsView,
} from '../lib/transactions';
import { InlineField, SELECT_CLS } from '../components/ReportParts';

const PAGE_SIZE = 50;
const FILTER_SELECT = cn(SELECT_CLS, 'min-w-0 flex-1');

export interface LedgerFilter extends LineFilter {
  /** Zero-based page of the matching lines. */
  readonly page: number;
  /** The table's order (`lineSortOf`). */
  readonly sort: string;
}

export const CLEAR_LEDGER_FILTERS = {
  account: null,
  type: null,
  q: null,
  page: null,
  journal: null,
  side: null,
  differences: null,
} as const;

const amount = (value: number, money: (value: number) => string) =>
  value ? <span className="erp-num">{money(value)}</span> : <span className="text-ink3">—</span>;

/** The `j`/`k` cursor over the shown lines; it lives in the section body, so a folded section keeps no keys. */
function LineCursor({
  lines,
  onOpen,
  children,
}: {
  readonly lines: readonly LedgerLine[];
  readonly onOpen: (line: LedgerLine) => void;
  readonly children: (activeKey: string | null) => ReactNode;
}) {
  const { activeKey } = useListCursor(lines, (line) => line.id, { onOpen });
  return <>{children(activeKey)}</>;
}

/**
 * The ledger lines themselves: filters, the paged and sortable table with its
 * totals, and a link to each journal (`j`/`k` move a cursor, Enter opens it).
 */
export function LedgerLines({
  view,
  names,
  currency,
  reportWindow,
  filter,
  matches,
  setFilter,
  setQuery,
}: {
  readonly view: TransactionsView;
  readonly names: ReadonlyMap<string, AccountName>;
  readonly currency: string | undefined;
  readonly reportWindow: ReportWindow;
  readonly filter: LedgerFilter;
  readonly matches: readonly LedgerLine[];
  readonly setFilter: (patch: ParamPatch) => void;
  /** Types into `?q=` (`useQueryText`): the lines follow at once, the address once typing rests. */
  readonly setQuery: (query: string) => void;
}) {
  const navigate = useNavigate();
  const searchRef = useRef<HTMLInputElement>(null);
  const [showDescriptions, setShowDescriptions] = useScreenPref<boolean>('descriptions', true);
  const money = (value: number) => formatMoney(value, currency);
  const { debit, credit } = useMemo(() => {
    let debitSum = 0;
    let creditSum = 0;
    for (const line of matches) {
      debitSum += line.debit;
      creditSum += line.credit;
    }
    return { debit: debitSum, credit: creditSum };
  }, [matches]);
  const pageCount = Math.max(1, Math.ceil(matches.length / PAGE_SIZE));
  const page = Math.min(filter.page, pageCount - 1);
  const rows = matches.slice(page * PAGE_SIZE, (page + 1) * PAGE_SIZE);
  const query = filter.q.trim();
  const filtered = Boolean(
    filter.account ||
    filter.type ||
    filter.side ||
    filter.journal ||
    filter.differencesOnly ||
    query,
  );
  const journal = filter.journal && view.lines.find((line) => line.journalId === filter.journal);
  const openJournal = (line: LedgerLine) => {
    if (line.journalId) void navigate(journalLink(line.journalId));
  };
  const search = (next: string) => {
    setQuery(next);
    if (filter.page > 0) setFilter(next ? { page: null } : { q: null, page: null });
  };
  const clearFilters = () => {
    setQuery('');
    setFilter(CLEAR_LEDGER_FILTERS);
  };
  const scope = [
    dayRangeLabel(view.from, view.to),
    filter.account && accountText(names, filter.account),
    filter.type && typeLabel(filter.type === '-' ? '' : filter.type),
    filter.side && (filter.side === 'debit' ? 'Debits' : 'Credits'),
    filter.differencesOnly && 'Journals with differences',
    filter.journal && ((journal && journal.reference) || filter.journal),
    query && `“${query}”`,
  ]
    .filter(Boolean)
    .join(' · ');

  const columns: DataTableColumn<LedgerLine>[] = [
    {
      key: 'date',
      header: 'Date',
      sortable: true,
      render: (line) =>
        line.date ? (
          <Timestamp value={line.date} show="date" className="whitespace-nowrap tabular-nums" />
        ) : (
          '—'
        ),
    },
    {
      key: 'reference',
      header: 'Reference',
      render: (line) =>
        line.journalId ? (
          <span className="inline-flex items-center gap-1">
            <Link
              to={journalLink(line.journalId)}
              className={cn(focusRing, 'font-mono text-[var(--eh-ink)] hover:underline')}
            >
              {line.reference || 'Journal'}
            </Link>
            {!filter.journal && (
              <Btn
                variant="ghost"
                aria-label={`Show all lines for ${line.reference || line.journalId}`}
                icon={<ListFilterIcon className="size-3.5" />}
                onClick={(event) => {
                  event.stopPropagation();
                  setQuery('');
                  setFilter({ ...CLEAR_LEDGER_FILTERS, journal: line.journalId });
                }}
              />
            )}
          </span>
        ) : (
          <span className="font-mono">{line.reference || '—'}</span>
        ),
    },
    {
      key: 'account',
      header: 'Account',
      render: (line) =>
        line.accountId ? (
          <Link
            to={accountLedgerLink(line.accountId, reportWindow)}
            className={cn(focusRing, 'text-ink hover:underline')}
          >
            {accountText(names, line.accountId)}
          </Link>
        ) : (
          '—'
        ),
    },
    ...(showDescriptions
      ? [
          {
            key: 'description',
            header: 'Description',
            render: (line: LedgerLine) => (
              <span title={line.description}>{line.description || '—'}</span>
            ),
          },
        ]
      : []),
    { key: 'type', header: 'Posted by', render: (line) => typeLabel(line.type) },
    {
      key: 'debit',
      header: 'Debit',
      align: 'right',
      sortable: true,
      render: (line) => amount(line.debit, money),
    },
    {
      key: 'credit',
      header: 'Credit',
      align: 'right',
      sortable: true,
      render: (line) => amount(line.credit, money),
    },
  ];

  return (
    <ErpSection
      title="Ledger lines"
      description={scope}
      count={view.lines.length}
      landmark
      resetKeys={[scope, filter.sort, page]}
    >
      <ErpToolbar
        label="Ledger line filters"
        print="params"
        className="border-b border-edge p-[var(--erp-panel-pad,0.75rem)]"
        start={
          <>
            <InlineField label="Account" className="w-72 max-w-full">
              <select
                className={FILTER_SELECT}
                value={filter.account}
                onChange={(e) => setFilter({ account: e.target.value || null, page: null })}
              >
                <option value="">Every account</option>
                {view.byAccount.map((a) => (
                  <option key={a.accountId} value={a.accountId}>
                    {accountText(names, a.accountId)}
                  </option>
                ))}
              </select>
            </InlineField>
            <InlineField label="Posted by" className="w-56 max-w-full">
              <select
                className={FILTER_SELECT}
                value={filter.type}
                onChange={(e) => setFilter({ type: e.target.value || null, page: null })}
              >
                <option value="">Anything</option>
                {view.byType.map((t) => (
                  <option key={t.type || '-'} value={t.type || '-'}>
                    {t.label}
                  </option>
                ))}
              </select>
            </InlineField>
            <InlineField label="Side" className="w-44 max-w-full">
              <select
                className={FILTER_SELECT}
                value={filter.side}
                onChange={(e) => setFilter({ side: e.target.value || null, page: null })}
              >
                <option value="">Both sides</option>
                <option value="debit">Debits</option>
                <option value="credit">Credits</option>
              </select>
            </InlineField>
            {!view.incomplete && (view.differences.size > 0 || filter.differencesOnly) && (
              <ErpSwitch
                checked={Boolean(filter.differencesOnly)}
                onChange={(on) => setFilter({ differences: on ? '1' : null, page: null })}
                label={`Journals with differences (${view.differences.size})`}
              />
            )}
            {filter.journal && (
              <Btn variant="quiet" onClick={() => setFilter({ journal: null, page: null })}>
                All journals
              </Btn>
            )}
            <SearchField
              className="w-64 max-w-full"
              label="Find a reference or description"
              placeholder="Reference or description"
              slashFocus
              inputRef={searchRef}
              value={filter.q}
              onChange={search}
              onClear={() => search('')}
            />
            {filtered && (
              <Btn
                variant="quiet"
                onClick={() => {
                  clearFilters();
                  searchRef.current?.focus();
                }}
              >
                Clear filters
              </Btn>
            )}
          </>
        }
        end={
          <>
            <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')} aria-live="polite">
              {showingOf(matches.length, view.lines.length, 'line')}
            </span>
            <ErpSwitch
              checked={showDescriptions}
              onChange={setShowDescriptions}
              label="Descriptions"
            />
          </>
        }
      />
      <LineCursor lines={rows} onOpen={openJournal}>
        {(activeKey) => (
          <DataTable
            label="Ledger lines"
            columns={columns}
            rows={rows}
            rowKey={(line) => line.id}
            activeKey={activeKey}
            onRowActivate={openJournal}
            sort={filter.sort}
            onSort={(next) =>
              setFilter({ sort: !next || next === DEFAULT_LINE_SORT ? null : next, page: null })
            }
            empty={noMatchesEmpty({
              query,
              onClear: clearFilters,
              title: query ? undefined : 'No lines match',
              hint: 'Clear a filter or search for something else.',
            })}
            footer={
              <tr>
                <th scope="row" colSpan={columns.length - 2} className="text-start font-medium">
                  {filtered ? 'Total of the matching lines' : 'Total'}
                </th>
                <td className="erp-num">{money(debit)}</td>
                <td className="erp-num">{money(credit)}</td>
              </tr>
            }
          />
        )}
      </LineCursor>
      {pageCount > 1 && (
        <Pager
          className="border-t border-edge px-[var(--erp-panel-pad,0.75rem)] py-2"
          page={page}
          pageCount={pageCount}
          onPageChange={(next) => setFilter({ page: next > 0 ? String(next + 1) : null })}
          label="Ledger line pages"
        />
      )}
    </ErpSection>
  );
}
