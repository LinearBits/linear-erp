import { listEntities } from '@erp-platform/api/client';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import type { LedgerLine } from '../lib/ledger';
import type { DayRange } from '../lib/periods';

const PAGE_SIZE = 200;
const MAX_PAGES = 5;
const LINE_FIELDS = [
  'id',
  'transaction_date',
  'reference_number',
  'notes',
  'description',
  'debit',
  'credit',
  'journal_id',
  'transaction_type',
  'reference_type',
  'reference_id',
];

interface LedgerLines {
  readonly lines: readonly LedgerLine[];
  readonly total: number;
  /** More lines were posted than were read (up to 1,000 are). */
  readonly truncated: boolean;
}

/** One account's posted ledger lines in a period, oldest first; skipped without both. */
export function useLedgerLines(
  accountId: string,
  range: DayRange | null,
): ErpResource<LedgerLines> {
  return useReviewResource<LedgerLines>(
    accountId && range
      ? `entity:TransactionLedger:account:${accountId}:${range.from}:${range.to}`
      : null,
    async (signal) => {
      const out: LedgerLine[] = [];
      let total = 0;
      let more = true;
      for (let page = 1; page <= MAX_PAGES && more; page += 1) {
        const result = await listEntities('TransactionLedger', {
          filter: {
            account_id: accountId,
            status: 'posted',
            transaction_date: { $gte: range?.from, $lte: range?.to },
          },
          sort: 'transaction_date,created_at,journal_id,id',
          page,
          size: PAGE_SIZE,
          fields: LINE_FIELDS,
          signal,
        });
        total = Math.max(total, result.total);
        out.push(...(result.items as unknown as LedgerLine[]));
        more = result.hasMore || out.length < result.total;
        if (result.items.length === 0) break;
      }
      return {
        lines: out,
        total: Math.max(total, out.length),
        truncated: more || out.length < total,
      };
    },
  );
}
