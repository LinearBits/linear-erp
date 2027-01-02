import { useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  BookOpenTextIcon,
  CalendarCheck2Icon,
  CheckCircle2Icon,
  FileBarChartIcon,
  LandmarkIcon,
  ListTreeIcon,
  NotebookPenIcon,
  ScaleIcon,
  WalletIcon,
  type LucideIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatPercent } from '@erp/kit/format';
import { DataTable, type DataTableColumn, type SortValue } from '@erp/components/DataTable';
import { HubLink, SearchField, noMatchesEmpty } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { sortRowsBy } from '@erp/kit/sort';
import { useErpCan } from '@erp/hooks/useErpSession';
import { OverviewLinks } from '@erp/components/OverviewLinks';
import { ErpGrid } from '@erp/components/PageKit';
import { erpModulePath } from '@erp/erpPaths';
import type { OpenItem } from '../lib/aging';
import { financePath, journalPath, recordPath, recordPaymentPath } from '../lib/links';
import { num } from '../lib/statements';

/** `getInvoiceMetrics`: scoped SQL aggregates for sales/purchase invoices. */
export interface InvoiceMetricsSnapshot {
  readonly total_count?: number;
  readonly paid_count?: number;
  readonly open_count?: number;
  readonly total_amount?: number;
  readonly amounts_by_currency?: Record<string, number>;
}

/** A calm "all clear" line inside a panel. */
export function AllClear({ children }: { readonly children: string }) {
  return (
    <p
      className={cn(
        chromeText.sm,
        'm-0 flex items-center gap-2 p-[var(--erp-panel-pad,0.75rem)] text-ink3',
      )}
    >
      <CheckCircle2Icon aria-hidden="true" className="size-4 text-good" />
      {children}
    </p>
  );
}

/** The trend window's totals under the revenue and costs chart. */
export function TrendFigures({
  revenue,
  costs,
  net,
  money,
}: {
  readonly revenue: number;
  readonly costs: number;
  readonly net: number;
  readonly money: (value: number) => string;
}) {
  const figures: readonly (readonly [string, string])[] = [
    ['Revenue', money(revenue)],
    ['Costs', money(costs)],
    ['Net profit', money(net)],
    ['Net margin', revenue ? formatPercent(Math.round((net / revenue) * 100), 0) : '—'],
  ];
  return (
    <ErpGrid as="dl" min="8rem" className={cn(chromeText.xs, 'm-0')}>
      {figures.map(([label, value]) => (
        <div
          key={label}
          className="rounded-[var(--radius)] bg-[var(--eh-soft,var(--panel2))] px-2.5 py-1.5"
        >
          <dt className="text-ink3">{label}</dt>
          <dd className={cn(chromeText.sm, 'm-0 font-semibold tabular-nums text-ink')}>{value}</dd>
        </div>
      ))}
    </ErpGrid>
  );
}

function InvoiceTotalCard({
  to,
  label,
  metrics,
  money,
}: {
  readonly to: string;
  readonly label: string;
  readonly metrics: InvoiceMetricsSnapshot | undefined;
  readonly money: (value: number) => string;
}) {
  return (
    <Link
      to={to}
      className={cn(
        focusRing,
        'rounded-[var(--radius)] border border-edge bg-panel2 px-2.5 py-2 hover:border-[var(--eh-line)]',
      )}
    >
      <span className={cn(chromeText.xs, 'block text-ink3')}>{label}</span>
      <span className={cn(chromeText.sm, 'mt-0.5 block font-semibold tabular-nums text-ink')}>
        {metrics?.total_amount === undefined ? '—' : money(num(metrics.total_amount))}
      </span>
      {metrics?.paid_count !== undefined && metrics.open_count !== undefined && (
        <span className={cn(chromeText.tight, 'block text-ink3')}>
          {formatCount(metrics.paid_count)} paid · {formatCount(metrics.open_count)} open
        </span>
      )}
    </Link>
  );
}

/** Sales invoices beside supplier bills, each opening its list. */
export function InvoiceLedgerSummary({
  sales,
  purchase,
  money,
}: {
  readonly sales: InvoiceMetricsSnapshot | undefined;
  readonly purchase: InvoiceMetricsSnapshot | undefined;
  readonly money: (value: number) => string;
}) {
  return (
    <ErpGrid min="9rem" className="p-[var(--erp-panel-pad,0.75rem)]">
      <InvoiceTotalCard
        to={erpModulePath('sales', 'invoices')}
        label="Sales invoices"
        metrics={sales}
        money={money}
      />
      <InvoiceTotalCard
        to={financePath('bills')}
        label="Supplier bills"
        metrics={purchase}
        money={money}
      />
    </ErpGrid>
  );
}

/** Bills falling due soon, each with a way to pay it. */
export function BillsDueList({
  bills,
  money,
  canPay,
}: {
  readonly bills: readonly OpenItem[];
  readonly money: (value: number) => string;
  readonly canPay: boolean;
}) {
  const [expanded, setExpanded] = useState(false);
  const visible = expanded ? bills : bills.slice(0, 6);
  return (
    <>
      <ul className="m-0 flex list-none flex-col p-0">
        {visible.map((bill) => (
          <li
            key={bill.id}
            className="flex items-center gap-2 border-b border-edge px-[var(--erp-panel-pad,0.75rem)] py-1.5 last:border-0"
          >
            <span className="min-w-0 flex-1">
              <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                {bill.party_name || 'Supplier'}
              </span>
              <Link
                to={recordPath('finance', 'bills', bill.id)}
                className={cn(chromeText.tight, focusRing, 'block text-ink3 hover:underline')}
              >
                {bill.number || 'Bill'} · due {dayMediumLabel(bill.due_date.slice(0, 10))}
              </Link>
            </span>
            <span className={cn(chromeText.sm, 'erp-num text-ink')}>{money(bill.amount)}</span>
            {canPay && (
              <Link
                to={recordPaymentPath('payable', bill)}
                className={cn(
                  focusRing,
                  chromeText.xs,
                  'rounded font-medium text-[var(--eh-ink)] hover:underline',
                )}
                aria-label={`Pay ${bill.number || 'bill'} to ${bill.party_name || 'the supplier'}`}
              >
                Pay
              </Link>
            )}
          </li>
        ))}
      </ul>
      {bills.length > 6 && (
        <div className="px-3 py-2">
          <Btn
            variant="quiet"
            size="sm"
            aria-expanded={expanded}
            onClick={() => setExpanded(!expanded)}
          >
            {expanded ? 'Show first 6 bills' : `Show all ${formatCount(bills.length)} bills`}
          </Btn>
        </div>
      )}
    </>
  );
}

/** The latest posted journals: number, date, description, amount. */
export function latestJournalColumns(
  money: (value: number) => string,
): DataTableColumn<ErpRecord>[] {
  return [
    {
      key: 'journal_number',
      header: 'Journal',
      sortable: true,
      render: (r) => (
        <span className="font-mono text-ink">{String(r['journal_number'] ?? '—')}</span>
      ),
    },
    {
      key: 'journal_date',
      header: 'Date',
      sortable: true,
      render: (r) => dayMediumLabel(String(r['journal_date'] ?? '').slice(0, 10)) || '—',
    },
    {
      key: 'description',
      header: 'Description',
      sortable: true,
      render: (r) => <span className="text-ink2">{String(r['description'] ?? '') || '—'}</span>,
    },
    {
      key: 'total_debit',
      header: 'Amount',
      sortable: true,
      align: 'right',
      render: (r) => money(num(r['total_debit'])),
    },
  ];
}

export function LatestPostings({
  journals,
  loading,
  money,
}: {
  readonly journals: readonly ErpRecord[];
  readonly loading: boolean;
  readonly money: (value: number) => string;
}) {
  const navigate = useNavigate();
  const [query, setQuery] = useState('');
  const [sort, setSort] = useState<SortValue>();
  const term = query.trim().toLowerCase();
  const rows = useMemo(() => {
    const filtered = journals.filter(
      (row) =>
        !term ||
        [row['journal_number'], row['description']].some((value) =>
          String(value ?? '')
            .toLowerCase()
            .includes(term),
        ),
    );
    return sortRowsBy(filtered, sort, {
      journal_number: (row) => String(row['journal_number'] ?? ''),
      journal_date: (row) => String(row['journal_date'] ?? ''),
      description: (row) => String(row['description'] ?? ''),
      total_debit: (row) => num(row['total_debit']),
    });
  }, [journals, sort, term]);
  const open = (row: ErpRecord) => {
    if (typeof row.id === 'string') void navigate(journalPath(row.id));
  };
  const cursor = useListCursor(rows, (row) => String(row.id), { enabled: !loading, onOpen: open });
  return (
    <>
      {journals.length > 1 && (
        <div className="px-3 py-2">
          <SearchField
            label="Search latest postings"
            placeholder="Journal or description"
            value={query}
            onChange={setQuery}
            onClear={() => setQuery('')}
          />
        </div>
      )}
      <DataTable
        label="Latest posted journals"
        columns={latestJournalColumns(money)}
        rows={rows}
        rowKey={(r, i) => (typeof r.id === 'string' ? r.id : String(i))}
        loading={loading}
        sort={sort}
        onSort={setSort}
        activeKey={cursor.activeKey}
        onRowActivate={open}
        empty={
          term
            ? noMatchesEmpty({ query, onClear: () => setQuery(''), title: 'No matching postings' })
            : {
                icon: <BookOpenTextIcon />,
                title: 'No journals posted yet',
                hint: 'Sales, invoices, payments, and expenses post their journals here.',
              }
        }
      />
    </>
  );
}

const SHORTCUTS: readonly {
  readonly path: string;
  readonly permission: string;
  readonly icon: LucideIcon;
  readonly title: string;
  readonly hint: string;
}[] = [
  {
    path: 'statements',
    permission: 'journalentry:view',
    icon: FileBarChartIcon,
    title: 'Financial statements',
    hint: 'Profit and loss, balance sheet, cash flow',
  },
  {
    path: 'chart-of-accounts',
    permission: 'account:view',
    icon: ListTreeIcon,
    title: 'Account tree',
    hint: 'Every account under its parent, with balances',
  },
  {
    path: 'journal-entry',
    permission: 'journalentry:create',
    icon: NotebookPenIcon,
    title: 'New journal',
    hint: 'Debit and credit lines, checked as you type',
  },
  {
    path: 'period-close',
    permission: 'fiscalperiod:view',
    icon: CalendarCheck2Icon,
    title: 'Period close',
    hint: 'What is loose before a month is closed',
  },
  {
    path: 'bank-reconciliation',
    permission: 'journalentry:view',
    icon: LandmarkIcon,
    title: 'Bank reconciliation',
    hint: 'Match statement lines to the ledger',
  },
  {
    path: 'account-ledger',
    permission: 'journalentry:view',
    icon: BookOpenTextIcon,
    title: 'Account ledger',
    hint: "Any account's postings with a running balance",
  },
  {
    path: 'trial-balance',
    permission: 'journalentry:view',
    icon: ScaleIcon,
    title: 'Trial balance',
    hint: 'Debits against credits',
  },
  {
    path: 'tax-compliance',
    permission: 'taxreport:view',
    icon: WalletIcon,
    title: 'Tax compliance',
    hint: 'Returns due, filed, and accepted',
  },
];

/** The finance screens a bookkeeper opens most, as cards. */
export function FinanceShortcuts({ exclude = [] }: { readonly exclude?: readonly string[] }) {
  const can = useErpCan();
  return (
    <OverviewLinks compact label="Finance shortcuts" className="p-[var(--erp-panel-pad,0.75rem)]">
      {SHORTCUTS.filter((s) => can(s.permission) && !exclude.includes(financePath(s.path))).map(
        (s) => (
          <HubLink
            key={s.path}
            to={financePath(s.path)}
            icon={s.icon}
            title={s.title}
            hint={s.hint}
          />
        ),
      )}
    </OverviewLinks>
  );
}
