import { describe, expect, it } from 'vitest';
import {
  agingTotals,
  bucketCounts,
  bucketIndex,
  bucketLabels,
  daysPastDue,
  filterOpenItems,
  isOverdue,
  limitsFromBucketOrder,
  openItemsIncomplete,
  openItemsSummary,
  partyAging,
  readOpenItems,
  type OpenItem,
} from './aging';

const AS_OF = '2026-11-28';

function item(partial: Partial<OpenItem>): OpenItem {
  return {
    kind: 'invoice',
    id: Math.random().toString(36).slice(2),
    type: 'sales',
    number: 'INV-1',
    party_id: 'c1',
    party_name: 'Acme',
    date: '2026-11-01',
    due_date: '2026-11-30',
    amount: 100,
    currency: 'EGP',
    foreign_amount: 100,
    ...partial,
  };
}

describe('aging', () => {
  it('reads the limits behind the server bucket labels', () => {
    expect(limitsFromBucketOrder(['current', '1-30', '31-60', '61-90', '90+'])).toEqual([
      30, 60, 90,
    ]);
    expect(limitsFromBucketOrder(['current', '1-15', '16-45', '45+'])).toEqual([15, 45]);
    expect(limitsFromBucketOrder(null)).toEqual([30, 60, 90]);
    expect(limitsFromBucketOrder(['current', '1-60', '61-30', '30+'])).toEqual([30, 60, 90]);
    expect(bucketLabels([30, 60, 90])).toEqual(['Current', '1–30', '31–60', '61–90', '90+']);
  });

  it('puts days past due in the server columns', () => {
    const limits = [30, 60, 90];
    expect(bucketIndex(limits, -5)).toBe(0);
    expect(bucketIndex(limits, 0)).toBe(0);
    expect(bucketIndex(limits, 1)).toBe(1);
    expect(bucketIndex(limits, 30)).toBe(1);
    expect(bucketIndex(limits, 31)).toBe(2);
    expect(bucketIndex(limits, 90)).toBe(3);
    expect(bucketIndex(limits, 91)).toBe(4);
  });

  it('ages invoices by due date and credits by their own date', () => {
    expect(daysPastDue(item({ due_date: '2026-10-29' }), AS_OF)).toBe(30);
    expect(
      daysPastDue(item({ amount: -50, date: '2026-08-30', due_date: '2026-12-31' }), AS_OF),
    ).toBe(90);
    // A document without a due date (year 1) ages from its date.
    expect(daysPastDue(item({ due_date: '0001-01-01', date: '2026-11-18' }), AS_OF)).toBe(10);
    expect(isOverdue(item({ due_date: '2026-11-27' }), AS_OF)).toBe(true);
    expect(isOverdue(item({ due_date: '2026-11-28' }), AS_OF)).toBe(false);
    expect(isOverdue(item({ amount: -10, date: '2026-01-01' }), AS_OF)).toBe(false);
  });

  it('ages undated balances without reporting them as late', () => {
    const undated = item({ due_date: '0001-01-01', date: '2026-11-18' });
    const [row] = partyAging([undated], AS_OF, [30]);
    expect(row?.buckets).toEqual([0, 100, 0]);
    expect(row?.oldestDays).toBe(0);
    expect(openItemsSummary([undated], AS_OF).overdueCount).toBe(0);
  });

  it('honors the company minor unit when deciding which balances remain open', () => {
    const small = [item({ amount: 0.001 })];
    expect(partyAging(small, AS_OF, [30], 3)).toHaveLength(1);
    expect(openItemsSummary(small, AS_OF, 3).parties).toBe(1);
    expect(partyAging(small, AS_OF, [30], 2)).toHaveLength(0);
    expect(openItemsSummary(small, AS_OF, 2).parties).toBe(0);
  });

  it('groups per party, nets credits, and drops settled parties', () => {
    const items = [
      item({ party_id: 'c1', party_name: 'Acme', due_date: '2026-12-10', amount: 300 }),
      item({ party_id: 'c1', party_name: 'Acme', due_date: '2026-10-01', amount: 200 }),
      item({
        party_id: 'c1',
        kind: 'payment',
        type: 'receipt',
        amount: -50,
        date: '2026-11-20',
        due_date: '0001-01-01',
      }),
      item({ party_id: 'c2', party_name: 'Beta', due_date: '2026-06-01', amount: 80 }),
      item({ party_id: 'c3', party_name: 'Gone', amount: 40 }),
      item({ party_id: 'c3', party_name: 'Gone', kind: 'payment', amount: -40 }),
    ];
    const rows = partyAging(items, AS_OF, [30, 60, 90]);
    expect(rows.map((r) => r.partyName)).toEqual(['Acme', 'Beta']);
    const acme = rows[0]!;
    // The unapplied payment ages from its own date (8 days) and nets in its column.
    expect(acme.buckets).toEqual([300, -50, 200, 0, 0]);
    expect(acme.total).toBe(450);
    expect(acme.overdue).toBe(150);
    expect(acme.documents).toBe(2);
    expect(acme.oldestDays).toBe(58);
    const beta = rows[1]!;
    expect(beta.buckets[4]).toBe(80);
    const totals = agingTotals(rows, 5);
    expect(totals.total).toBe(530);
    expect(totals.overdue).toBe(230);
    expect(totals.buckets).toEqual([300, -50, 200, 0, 80]);
  });

  it('keeps offsets across aging buckets only in the aging report', () => {
    const items = [
      item({ due_date: '2026-10-01', amount: 100 }),
      item({ kind: 'payment', date: AS_OF, amount: -100 }),
    ];
    expect(partyAging(items, AS_OF, [30, 60])).toHaveLength(0);
    expect(partyAging(items, AS_OF, [30, 60], 2, 'buckets')).toMatchObject([
      { total: 0, buckets: [-100, 0, 100, 0], oldestDays: 58 },
    ]);
    expect(
      partyAging(
        [items[0]!, item({ due_date: '2026-10-01', amount: -100, date: '2026-10-01' })],
        AS_OF,
        [30, 60],
        2,
        'buckets',
      ),
    ).toHaveLength(0);
  });

  it('checks the monetary total against the returned items at company precision', () => {
    const items = [item({ amount: 100.1 }), item({ amount: 250.2 })];
    expect(openItemsIncomplete({ items, total: 350.3 }, items, 2)).toBe(false);
    expect(openItemsIncomplete({ items, total: 350.31 }, items, 2)).toBe(true);
    expect(openItemsIncomplete({ items, total: 350.3 }, items.slice(1), 2)).toBe(true);
    const duplicates = [items[0]!, items[0]!];
    expect(openItemsIncomplete({ items: duplicates, total: 200.2 }, duplicates, 2)).toBe(true);
  });

  it('summarizes a side', () => {
    const summary = openItemsSummary(
      [
        item({ party_id: 'a', due_date: '2026-11-01', amount: 100 }),
        item({ party_id: 'a', due_date: '2026-12-02', amount: 60 }),
        item({ party_id: 'b', due_date: '2026-12-31', amount: 40 }),
        item({ party_id: 'c', kind: 'payment', amount: -25 }),
      ],
      AS_OF,
    );
    expect(summary).toEqual({
      outstanding: 175,
      parties: 2,
      documents: 3,
      overdueCount: 1,
      overdueAmount: 100,
      credits: 25,
      dueSoonAmount: 60,
    });
  });

  it('coerces server rows', () => {
    const rows = readOpenItems({
      items: [{ ...item({}), amount: '12.5' as unknown as number }, null as unknown as OpenItem],
    });
    expect(rows).toHaveLength(1);
    expect(rows[0]?.amount).toBe(12.5);
    expect(readOpenItems(undefined)).toEqual([]);
  });
});

describe('filterOpenItems', () => {
  const limits = [30, 60, 90];
  const items = [
    item({ id: 'a', party_id: 'c1', party_name: 'Acme', number: 'INV-1', due_date: '2026-11-30' }),
    item({
      id: 'b',
      party_id: 'c2',
      party_name: 'Globex',
      number: 'INV-2',
      due_date: '2026-10-10',
    }),
    item({ id: 'c', party_id: 'c1', party_name: 'Acme', number: 'INV-3', due_date: '2026-08-01' }),
  ];
  const ids = (list: readonly OpenItem[]) => list.map((i) => i.id);

  it('keeps everything without a filter', () => {
    expect(
      ids(filterOpenItems(items, { partyId: '', bucket: null, query: '', limits, asOf: AS_OF })),
    ).toEqual(['a', 'b', 'c']);
  });

  it('narrows by party, aging column, and a case-blind search', () => {
    expect(
      ids(filterOpenItems(items, { partyId: 'c1', bucket: null, query: '', limits, asOf: AS_OF })),
    ).toEqual(['a', 'c']);
    expect(
      ids(filterOpenItems(items, { partyId: '', bucket: 2, query: '', limits, asOf: AS_OF })),
    ).toEqual(['b']);
    expect(
      ids(
        filterOpenItems(items, {
          partyId: '',
          bucket: null,
          query: ' inv-3 ',
          limits,
          asOf: AS_OF,
        }),
      ),
    ).toEqual(['c']);
    expect(
      ids(
        filterOpenItems(items, { partyId: '', bucket: null, query: 'glob', limits, asOf: AS_OF }),
      ),
    ).toEqual(['b']);
  });
});

describe('bucketCounts', () => {
  it('counts items per aging column, one column per label', () => {
    const limits = [30, 60, 90];
    const counts = bucketCounts(
      [
        item({ due_date: '2026-12-05' }),
        item({ due_date: '2026-11-20' }),
        item({ due_date: '2026-10-10' }),
        item({ due_date: '2026-01-01' }),
      ],
      limits,
      AS_OF,
    );
    expect(counts).toEqual([1, 1, 1, 0, 1]);
    expect(counts).toHaveLength(bucketLabels(limits).length);
  });
});
