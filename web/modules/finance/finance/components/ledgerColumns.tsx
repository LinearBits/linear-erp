import { Link } from 'react-router-dom';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { humanize } from '@erp/kit/entity';
import type { DataTableColumn } from '@erp/components/DataTable';
import type { LedgerRow } from '../lib/ledger';
import { journalPath } from '../lib/links';
import { sourceDocumentLink } from '../lib/sourceDocs';
import { num, type TrialBalanceRow } from '../lib/statements';

type Money = (value: number) => string;

/** The id of the ledger's first row: the balance the account opened the period with. */
export const OPENING_ID = '__opening';

const LINK = cn(focusRing, 'rounded text-[var(--eh-ink,var(--accent))] hover:underline');

/** One account's posted lines with the balance after each; the opening row has no date or source. */
export function ledgerRowColumns(money: Money): DataTableColumn<LedgerRow>[] {
  return [
    {
      key: 'date',
      header: 'Date',
      render: (row) => (row.id === OPENING_ID ? null : dayMediumLabel(row.date) || '—'),
    },
    {
      key: 'journal',
      header: 'Journal',
      render: (row) =>
        row.journalId ? (
          <Link to={journalPath(row.journalId)} className={cn(LINK, 'font-mono')}>
            {row.reference || 'Journal'}
          </Link>
        ) : (
          <span className="text-ink3">{row.reference}</span>
        ),
    },
    {
      key: 'memo',
      header: 'Description',
      render: (row) =>
        row.id === OPENING_ID ? (
          <span className="font-medium text-ink">Opening balance</span>
        ) : (
          <span className="flex flex-col leading-tight">
            <span className="truncate text-ink2">{row.memo || '—'}</span>
            {row.postedBy && (
              <span className={cn(chromeText.tight, 'text-ink3')}>{humanize(row.postedBy)}</span>
            )}
          </span>
        ),
    },
    {
      key: 'source',
      header: 'Source',
      render: (row) => {
        const source = sourceDocumentLink(row.sourceType, row.sourceId);
        return source ? (
          <Link to={source.to} className={LINK}>
            {source.label}
          </Link>
        ) : (
          <span className="text-ink3">{row.id === OPENING_ID ? '' : '—'}</span>
        );
      },
    },
    {
      key: 'debit',
      header: 'Debit',
      align: 'right',
      render: (row) => (row.debit ? money(row.debit) : <span className="text-ink3">—</span>),
    },
    {
      key: 'credit',
      header: 'Credit',
      align: 'right',
      render: (row) => (row.credit ? money(row.credit) : <span className="text-ink3">—</span>),
    },
    {
      key: 'balance',
      header: 'Balance',
      align: 'right',
      render: (row) => (
        <span className={cn('font-medium', row.balance < 0 ? 'text-bad' : 'text-ink')}>
          {money(row.balance)}
        </span>
      ),
    },
  ];
}

/** The period's debits, credits, and net movement on every account. */
export function accountMovementColumns(money: Money): DataTableColumn<TrialBalanceRow>[] {
  return [
    {
      key: 'account_code',
      header: 'Code',
      sortable: true,
      render: (row) => <span className="font-mono text-ink3">{row.account_code}</span>,
    },
    {
      key: 'account_name',
      header: 'Account',
      sortable: true,
      render: (row) => <span className="font-medium text-ink">{row.account_name}</span>,
    },
    {
      key: 'account_type',
      header: 'Type',
      sortable: true,
      render: (row) => <Chip icon={null}>{humanize(row.account_type)}</Chip>,
    },
    {
      key: 'debit',
      header: 'Debits',
      align: 'right',
      sortable: true,
      render: (row) => money(num(row.debit)),
    },
    {
      key: 'credit',
      header: 'Credits',
      align: 'right',
      sortable: true,
      render: (row) => money(num(row.credit)),
    },
    {
      key: 'net',
      header: 'Net',
      align: 'right',
      sortable: true,
      render: (row) => (
        <span className="font-medium text-ink">
          {money(num(row.debit_balance) - num(row.credit_balance))}
        </span>
      ),
    },
  ];
}
