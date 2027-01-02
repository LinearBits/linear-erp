import { describe, expect, it } from 'vitest';
import b2bModule from '../module';
import {
  activeValue,
  endingByMonth,
  endingContracts,
  expiryBuckets,
  otherCurrencyContracts,
  tierSummary,
} from './b2bHub';

const today = '2026-11-28';
const contracts = [
  { id: 'a', status: 'active', end_date: '2026-11-20', contract_value: 100, tier_id: 'g' },
  { id: 'b', status: 'active', end_date: '2026-12-10', contract_value: 200, tier_id: 'g' },
  { id: 'c', status: 'active', end_date: '2027-02-15', contract_value: 300, tier_id: 's' },
  { id: 'd', status: 'active', contract_value: 50 },
  { id: 'e', status: 'terminated', end_date: '2026-12-01', contract_value: 999, tier_id: 'g' },
];

describe('b2b hub', () => {
  it('buckets active contracts by how soon they end', () => {
    const buckets = Object.fromEntries(
      expiryBuckets(contracts, today).map((b) => [b.key, b.count]),
    );
    expect(buckets).toEqual({ past: 1, '30': 1, '90': 1, '180': 0, later: 0, open: 1 });
  });

  it('lists what ends by the horizon, past ones first', () => {
    expect(endingContracts(contracts, '2026-12-31').map((c) => c.id)).toEqual(['a', 'b']);
    expect(endingContracts([{ ...contracts[0], end_date: '2026-11-31' }], '2026-12-31')).toEqual(
      [],
    );
  });

  it('spreads endings over the months ahead', () => {
    const months = endingByMonth(contracts, today, 4);
    expect(months.map((m) => m.month)).toEqual(['2026-11', '2026-12', '2027-01', '2027-02']);
    expect(months.map((m) => m.count)).toEqual([1, 1, 0, 1]);
    const axis = new Intl.DateTimeFormat(undefined, { month: 'short', timeZone: 'UTC' });
    expect(months.map((m) => m.label)).toEqual(
      ['2026-11-01', '2026-12-01', '2027-01-01', '2027-02-01'].map((day) =>
        axis.format(new Date(`${day}T00:00:00Z`)),
      ),
    );
  });

  it('summarizes tiers with their active contracts', () => {
    const tiers = tierSummary(
      [
        { id: 's', name: 'Silver', discount_percent: 5, min_order_amount: 100 },
        { id: 'g', name: 'Gold', discount_percent: 10, status: 'active' },
      ],
      contracts,
    );
    expect(tiers.map((t) => [t.name, t.contracts, t.value])).toEqual([
      ['Gold', 2, 300],
      ['Silver', 1, 300],
    ]);
  });

  it('adds up the value of active contracts only', () => {
    expect(activeValue(contracts)).toBe(650);
    expect(activeValue([])).toBe(0);
  });

  it('adds up values in the company currency only', () => {
    const mixed = [
      {
        id: 'u',
        status: 'active',
        end_date: '2026-12-10',
        contract_value: 100,
        currency: 'usd',
        tier_id: 'g',
      },
      {
        id: 'k',
        status: 'active',
        end_date: '2026-12-12',
        contract_value: 5000,
        currency: 'KWD',
        tier_id: 'g',
      },
      { id: 'n', status: 'active', end_date: '2026-12-14', contract_value: 20, tier_id: 'g' },
    ];
    expect(activeValue(mixed, 'USD')).toBe(120);
    expect(otherCurrencyContracts(mixed, 'USD')).toBe(1);
    expect(endingByMonth(mixed, today, 2, 'USD').map((m) => [m.count, m.value])).toEqual([
      [0, 0],
      [3, 120],
    ]);
    expect(expiryBuckets(mixed, today, 'USD').find((b) => b.key === '30')?.value).toBe(120);
    const [gold] = tierSummary([{ id: 'g', name: 'Gold', currency: 'kwd' }], mixed, 'USD');
    expect([gold?.contracts, gold?.value, gold?.currency]).toEqual([3, 120, 'KWD']);
  });

  it('returns no months instead of throwing on an invalid today string', () => {
    expect(endingByMonth(contracts, 'not-a-date')).toEqual([]);
    expect(endingByMonth(contracts, '2026-11-31')).toEqual([]);
  });

  it('marks contracts archivable only outside active status and editable before termination', () => {
    const contractsSurface = b2bModule.entities?.find((e) => e.entity === 'B2bContract');
    const tiersSurface = b2bModule.entities?.find((e) => e.entity === 'B2bTier');
    expect(contractsSurface?.allowDelete).toBe(true);
    expect(contractsSurface?.deletableIn).toEqual(['draft', 'terminated']);
    expect(contractsSurface?.fields.find((f) => f.key === 'contract_value')?.editableIn).toEqual([
      'draft',
      'active',
    ]);
    expect(tiersSurface?.allowDelete).toBe(true);
  });
});
