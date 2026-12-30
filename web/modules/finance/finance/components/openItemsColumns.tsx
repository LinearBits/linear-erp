import { Link } from 'react-router-dom';
import { BanknoteIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf, formatCount } from '@erp/kit/format';
import { ButtonLink } from '@erp/components/ButtonLink';
import type { DataTableColumn } from '@erp/components/DataTable';
import {
  daysPastDue,
  halfMinorUnit,
  isOverdue,
  openItemDueDay,
  openItemTypeLabel,
  type OpenItem,
  type OpenItemSide,
  type PartyAging,
} from '../lib/aging';
import { openItemPath, recordPaymentPath } from '../lib/links';

type Money = (value: number) => string;

/** A party row's value for a `partyAgingColumns` sort key (`party`, `total`, `b0`…). */
export function partySortValue(row: PartyAging, key: string): string | number | undefined {
  if (key === 'party') return row.partyName;
  if (key === 'total') return row.total;
  const bucket = /^b(\d+)$/.exec(key);
  return bucket ? (row.buckets[Number(bucket[1])] ?? 0) : undefined;
}

function DueCell({ item, asOf }: { readonly item: OpenItem; readonly asOf: string }) {
  if (item.kind !== 'invoice' || item.amount <= 0) return <span className="text-ink3">—</span>;
  const due = openItemDueDay(item);
  if (!due) return <span className="text-ink3">No due date</span>;
  const days = daysPastDue(item, asOf);
  return (
    <span className="flex flex-col leading-tight">
      <span>{dayMediumLabel(due)}</span>
      <span className={cn(chromeText.tight, days > 0 ? 'font-medium text-bad' : 'text-ink3')}>
        {days > 0
          ? `${countOf(days, 'day')} late`
          : days === 0
            ? 'Due today'
            : `Due in ${countOf(-days, 'day')}`}
      </span>
    </span>
  );
}

/**
 * What each party owes by aging column, then in total: late columns read red
 * and credits green. `detail` adds the open count and the oldest item's age.
 */
export function partyAgingColumns({
  party,
  labels,
  money,
  detail = false,
  decimals = 2,
}: {
  readonly party: string;
  readonly labels: readonly string[];
  readonly money: Money;
  readonly detail?: boolean | undefined;
  readonly decimals?: number;
}): DataTableColumn<PartyAging>[] {
  return [
    {
      key: 'party',
      header: party,
      sortable: true,
      render: (row) =>
        detail ? (
          <span className="flex min-w-0 flex-col leading-tight">
            <span className="truncate font-medium text-ink">{row.partyName}</span>
            <span className={cn(chromeText.tight, 'text-ink3')}>
              {formatCount(row.documents)} open
              {row.oldestDays > 0 ? ` · oldest ${countOf(row.oldestDays, 'day')} late` : ''}
            </span>
          </span>
        ) : (
          <span className="font-medium text-ink">{row.partyName}</span>
        ),
    },
    ...labels.map<DataTableColumn<PartyAging>>((label, i) => ({
      key: `b${i}`,
      header: label,
      align: 'right',
      sortable: true,
      render: (row) => {
        const value = row.buckets[i] ?? 0;
        if (Math.abs(value) < halfMinorUnit(decimals)) return <span className="text-ink3">—</span>;
        return (
          <span className={cn(i >= 2 && value > 0 && 'text-bad', value < 0 && 'text-good')}>
            {money(value)}
          </span>
        );
      },
    })),
    {
      key: 'total',
      header: 'Total',
      align: 'right',
      sortable: true,
      render: (row) => <span className="font-semibold text-ink">{money(row.total)}</span>,
    },
  ];
}

/** Every open document with when it falls due, what is open, and the way to settle it. */
export function openItemColumns({
  side,
  party,
  asOf,
  money,
  canPay,
  canApply,
  applying,
  onApply,
}: {
  readonly side: OpenItemSide;
  readonly party: string;
  readonly asOf: string;
  readonly money: Money;
  readonly canPay: boolean;
  readonly canApply: boolean;
  /** The payment being applied, if any; every apply button waits for it. */
  readonly applying: string | null;
  readonly onApply: (item: OpenItem) => void;
}): DataTableColumn<OpenItem>[] {
  return [
    {
      key: 'party',
      header: party,
      sortable: true,
      render: (item) => (
        <span className="flex min-w-0 flex-col leading-tight">
          <span className="truncate font-medium text-ink">{item.party_name || '—'}</span>
          <span className={cn(chromeText.tight, 'text-ink3')}>
            {openItemTypeLabel(item)} {item.number}
          </span>
        </span>
      ),
    },
    {
      key: 'date',
      header: 'Date',
      sortable: true,
      render: (item) => dayMediumLabel(item.date.slice(0, 10)) || '—',
    },
    {
      key: 'due',
      header: 'Due',
      sortable: true,
      render: (item) => <DueCell item={item} asOf={asOf} />,
    },
    {
      key: 'amount',
      header: 'Open',
      align: 'right',
      sortable: true,
      render: (item) => (
        <span
          className={cn(
            item.amount < 0 ? 'text-good' : 'font-semibold text-ink',
            isOverdue(item, asOf) && 'text-bad',
          )}
        >
          {money(item.amount)}
        </span>
      ),
    },
    {
      key: 'actions',
      header: 'Actions',
      headerHidden: true,
      align: 'right',
      render: (item) => (
        <span className="inline-flex items-center justify-end gap-1">
          {item.kind === 'invoice' && item.amount > 0 && canPay && (
            <ButtonLink
              size="xs"
              variant="quiet"
              to={recordPaymentPath(side, item)}
              icon={<BanknoteIcon className="size-3" />}
            >
              {side === 'receivable' ? 'Record receipt' : 'Pay'}
            </ButtonLink>
          )}
          {item.kind === 'payment' && item.amount < 0 && canApply && (
            <Btn
              size="xs"
              variant="quiet"
              disabled={applying !== null && applying !== item.id}
              loading={applying === item.id}
              onClick={() => onApply(item)}
            >
              {applying === item.id ? 'Applying…' : 'Apply to open'}
            </Btn>
          )}
          <Link
            to={openItemPath(item)}
            className={cn(
              chromeText.xs,
              focusRing,
              'rounded px-1 text-[var(--eh-ink,var(--accent))] hover:underline',
            )}
            aria-label={`Open ${openItemTypeLabel(item)} ${item.number}`}
          >
            Open
          </Link>
        </span>
      ),
    },
  ];
}

/** The CSV of what the screen shows: per party with its aging columns, or every open item. */
export function openItemsCsv({
  view,
  party,
  labels,
  parties,
  items,
  asOf,
  decimals = 2,
}: {
  readonly view: 'party' | 'items';
  readonly party: string;
  readonly labels: readonly string[];
  readonly parties: readonly PartyAging[];
  readonly items: readonly OpenItem[];
  readonly asOf: string;
  /** The currency's minor-unit digits the amounts are written with. */
  readonly decimals?: number | undefined;
}): { readonly header: string[]; readonly rows: () => (string | number)[][] } {
  return view === 'party'
    ? {
        header: [party, ...labels, 'Total'],
        rows: () =>
          parties.map((p) => [
            p.partyName,
            ...p.buckets.map((v) => v.toFixed(decimals)),
            p.total.toFixed(decimals),
          ]),
      }
    : {
        header: [party, 'Document', 'Number', 'Date', 'Due', 'Days late', 'Open'],
        rows: () =>
          items.map((i) => [
            i.party_name,
            openItemTypeLabel(i),
            i.number,
            i.date.slice(0, 10),
            openItemDueDay(i) ?? '',
            isOverdue(i, asOf) ? daysPastDue(i, asOf) : 0,
            i.amount.toFixed(decimals),
          ]),
      };
}
