import { describe, expect, it } from 'vitest';
import {
  adjustBody,
  adjustDraft,
  adjustPath,
  awardedPerDay,
  bySource,
  customerPoints,
  draftChanged,
  errorText,
  isActiveAccount,
  isTakeBack,
  isVoided,
  ledgerSource,
  newAdjustKey,
  pointValueOf,
  recentEntries,
  rewardRate,
  signedPoints,
  summarizeLedger,
  tierLadder,
  tierMix,
  tierMultiplier,
  tierProgress,
} from './loyaltyHub';

describe('summarizeLedger', () => {
  it('splits signed ledger points into awarded, redeemed, and adjustments', () => {
    const summary = summarizeLedger([
      { transaction_type: 'EARN', points: 120, customer_id: 'a' },
      { transaction_type: 'EARN', points: 30, customer_id: 'b' },
      { transaction_type: 'REDEEM', points: -50, customer_id: 'a' },
      { transaction_type: 'VOID', reference_type: 'SALE', points: -30, customer_id: 'b' },
      { transaction_type: 'VOID', reference_type: 'CORRECTION', points: -15, customer_id: 'a' },
      { transaction_type: 'RETURN_RESTORE', points: 10, customer_id: 'a' },
    ]);
    expect(summary).toEqual({
      awarded: 150,
      redeemed: 50,
      adjusted: -35,
      net: 65,
      entries: 6,
      activeCustomers: 2,
    });
  });
});

describe('awardedPerDay', () => {
  it('buckets earned points by day, keeping quiet days at zero', () => {
    const at = (month: number, day: number) => new Date(2026, month - 1, day, 10).toISOString();
    const points = awardedPerDay(
      [
        { transaction_type: 'EARN', points: 10, created_at: at(11, 26) },
        { transaction_type: 'EARN', points: 5, awarded_at: at(11, 28) },
        { transaction_type: 'REDEEM', points: -5, created_at: at(11, 28) },
        { transaction_type: 'EARN', points: 7, created_at: at(10, 1) },
      ],
      '2026-11-26',
      '2026-11-28',
    );
    expect(points.map((p) => [p.date, p.value, p.count])).toEqual([
      ['2026-11-26', 10, 1],
      ['2026-11-27', 0, 0],
      ['2026-11-28', 5, 1],
    ]);
  });

  it('counts points on the viewer’s own day, either side of midnight', () => {
    const points = awardedPerDay(
      [
        {
          transaction_type: 'EARN',
          points: 4,
          awarded_at: new Date(2026, 10, 27, 0, 30).toISOString(),
        },
        {
          transaction_type: 'EARN',
          points: 6,
          created_at: new Date(2026, 10, 27, 23, 30).toISOString(),
        },
      ],
      '2026-11-26',
      '2026-11-28',
    );
    expect(points.map((p) => [p.date, p.value, p.count])).toEqual([
      ['2026-11-26', 0, 0],
      ['2026-11-27', 10, 2],
      ['2026-11-28', 0, 0],
    ]);
  });
});

describe('accounts', () => {
  const accounts = [
    { id: '1', total_points: 40, tier: 'Gold', status: 'active' },
    { id: '2', total_points: 400, tier: 'Silver', status: 'active' },
    { id: '3', total_points: 900, tier: 'Gold', status: 'suspended' },
    { id: '4', total_points: '15', status: 'active' },
  ];

  it('names the accounts without a tier and orders the split by size', () => {
    expect(tierMix({ Silver: 1, Ungrouped: 1, Gold: 2, ' ': 3 })).toEqual([
      { tier: 'No tier', count: 4 },
      { tier: 'Gold', count: 2 },
      { tier: 'Silver', count: 1 },
    ]);
  });

  it('turns a program into its reward rate', () => {
    expect(rewardRate({ points_per_unit: 1, redemption_rate: 0.01 })).toBeCloseTo(1);
    expect(rewardRate({ points_per_unit: 2, redemption_rate: 0.05 })).toBeCloseTo(10);
  });

  it('prices a point by the oldest active program that gives it a value, never a default', () => {
    expect(
      pointValueOf([
        { status: 'active', redemption_rate: 0 },
        { status: 'inactive', redemption_rate: 0.5 },
        { status: 'active', redemption_rate: '0.02' },
        { status: 'active', redemption_rate: 0.03 },
      ]),
    ).toBe(0.02);
    expect(pointValueOf([{ status: 'active', redemption_rate: 0 }])).toBe(0);
    expect(pointValueOf([])).toBe(0);
  });
});

describe('tiers and adjustments', () => {
  const ladder = tierLadder([
    { id: 'g', name: 'Gold', points_required: 1000, status: 'active' },
    { id: 's', name: 'Silver', points_required: 300, status: 'active' },
    { id: 'x', name: 'Retired', points_required: 10, status: 'inactive' },
  ]);

  it('orders the ladder and finds progress by lifetime points', () => {
    expect(ladder.map((t) => t.name)).toEqual(['Silver', 'Gold']);
    const mid = tierProgress({ total_earned: 650, tier: 'Silver' }, ladder);
    expect(mid).toMatchObject({ toGo: 350, promotable: false });
    expect(mid.reached?.name).toBe('Silver');
    expect(mid.progress).toBeCloseTo(0.5);
    const due = tierProgress({ total_earned: 1200, tier: 'silver' }, ladder);
    expect(due).toMatchObject({ next: null, progress: 1, promotable: true });
    expect(tierProgress({ total_earned: 100 }, ladder)).toMatchObject({
      reached: null,
      promotable: false,
    });
    expect(tierMultiplier('Gold')).toBe(2);
  });

  it('groups points by source', () => {
    expect(
      bySource([
        { reference_type: 'sale', points: 100 },
        { reference_type: 'sale', points: -40 },
        { reference_type: 'goodwill', points: 10 },
        { reference_type: 'SALE', transaction_type: 'VOID', points: -60 },
      ]),
    ).toEqual([
      { source: 'sale', earned: 100, spent: 100 },
      { source: 'goodwill', earned: 10, spent: 0 },
    ]);
  });

  it('names where points came from and which way they moved', () => {
    expect(ledgerSource({ reference_type: 'WELCOME' })).toBe('Welcome points');
    expect(ledgerSource({ reference_type: 'service_recovery' })).toBe('Service recovery');
    expect(ledgerSource({})).toBe('Other');
    expect([signedPoints(50), signedPoints(-20), signedPoints(0)]).toEqual(['+50', '−20', '0']);
  });

  it('reads a points account, and none from an answer without a balance', () => {
    expect(customerPoints({ total_points: '80', total_earned: 100, tier: 'Gold' })).toEqual({
      balance: 80,
      earned: 100,
      redeemed: 0,
      tier: 'Gold',
      status: 'active',
      joinedAt: '',
    });
    expect(customerPoints({ customer_id: 'c1' })).toBeNull();
    expect(customerPoints(null)).toBeNull();
  });

  it('builds the adjustment body and refuses reserved or impossible ones', () => {
    expect(
      adjustBody({
        kind: 'award',
        customerId: 'c',
        points: '50',
        reason: 'goodwill',
        reference: 'TKT 42',
        balance: 0,
        key: 'k1',
      }),
    ).toEqual({
      ok: true,
      body: {
        customer_id: 'c',
        points: 50,
        reference_type: 'goodwill',
        reference_id: 'TKT-42#k1',
      },
    });
    expect(
      adjustBody({
        kind: 'take-back',
        customerId: 'c',
        points: '50',
        reason: 'goodwill',
        reference: '',
        balance: 1,
        key: 'k1',
      }),
    ).toEqual({ ok: false, field: 'points', error: 'They hold only 1 point.' });
    expect(
      adjustBody({
        kind: 'award',
        customerId: 'c',
        points: '5',
        reason: 'sale',
        reference: '',
        balance: null,
        key: 'k1',
      }).ok,
    ).toBe(false);
    expect(
      adjustBody({ ...adjustDraft('c'), reason: 'welcome', balance: null, key: 'k1' }).ok,
    ).toBe(false);
    expect(
      adjustBody({
        kind: 'award',
        customerId: 'c',
        points: '2.5',
        reason: 'goodwill',
        reference: '',
        balance: null,
        key: 'k1',
      }).ok,
    ).toBe(false);
    expect(
      adjustBody({
        kind: 'award',
        customerId: 'c',
        points: '5',
        reason: 'goodwill',
        reference: '',
        balance: null,
        key: 'k7',
      }),
    ).toMatchObject({ ok: true, body: { reference_id: 'manual-k7' } });
  });

  it('names every adjustment apart, so a second grant with one ticket is not taken for a retry', () => {
    const keys = new Set(Array.from({ length: 50 }, () => newAdjustKey()));
    expect(keys.size).toBe(50);
    for (const key of keys) expect(key).toMatch(/^[0-9a-z]{12}$/);
    const grant = (key: string) =>
      adjustBody({
        kind: 'award',
        customerId: 'c',
        points: '10',
        reason: 'goodwill',
        reference: 'TKT-9',
        balance: null,
        key,
      });
    const [first, second] = [...keys];
    expect(grant(first as string)).not.toEqual(grant(second as string));
    expect(grant(first as string)).toEqual(grant(first as string));
  });

  it('takes points back through the take-back route, not as a redemption', () => {
    expect(adjustPath('award')).toBe('/api/v1/loyalty/award');
    expect(adjustPath('take-back')).toBe('/api/v1/loyalty/take-back');
  });
});

describe('adjust drafts', () => {
  it('starts at 100 goodwill points and notices any real change', () => {
    const start = adjustDraft('c1');
    expect(start).toEqual({
      kind: 'award',
      customerId: 'c1',
      points: '100',
      reason: 'goodwill',
      reference: '',
    });
    expect(draftChanged(start, start)).toBe(false);
    expect(draftChanged({ ...start, reference: '  ' }, start)).toBe(false);
    expect(draftChanged({ ...start, points: '50' }, start)).toBe(true);
    expect(draftChanged({ ...start, kind: 'take-back' }, start)).toBe(true);
    expect(draftChanged(adjustDraft(), start)).toBe(true);
  });

  it('puts each refusal on its field', () => {
    const base = { ...adjustDraft(), balance: null, key: 'k' };
    expect(adjustBody(base)).toMatchObject({ ok: false, field: 'customer' });
    expect(adjustBody({ ...base, customerId: '   ' })).toMatchObject({
      ok: false,
      field: 'customer',
    });
    expect(adjustBody({ ...base, customerId: ' c1 ' })).toMatchObject({
      ok: true,
      body: expect.objectContaining({ customer_id: 'c1' }),
    });
    expect(adjustBody({ ...base, customerId: 'c', points: '0' })).toMatchObject({
      ok: false,
      field: 'points',
    });
    expect(adjustBody({ ...base, customerId: 'c', reason: 'return' })).toMatchObject({
      ok: false,
      field: 'reason',
    });
  });

  it('does not treat a blank tier_id as matching an untiered step id', () => {
    const ladder = [{ id: '', name: 'Bronze', required: 100, discount: 0 }];
    const progress = tierProgress({ total_earned: 150, tier: '', tier_id: '   ' }, ladder);
    expect(progress.promotable).toBe(true);
  });
});

describe('errorText', () => {
  it('reads a thrown error’s message and falls back otherwise', () => {
    expect(errorText(new Error('Account frozen'), 'Failed')).toBe('Account frozen');
    expect(errorText(new Error(''), 'Failed')).toBe('Failed');
    expect(errorText('nope', 'Failed')).toBe('Failed');
  });
});

describe('ledger and account predicates', () => {
  it('treats a missing account status as active and spots voided sales and take-backs', () => {
    expect(isActiveAccount({})).toBe(true);
    expect(isActiveAccount({ status: 'Suspended' })).toBe(false);
    expect(isVoided({ transaction_type: 'VOID', reference_type: 'SALE' })).toBe(true);
    expect(isVoided({ transaction_type: 'void', reference_type: 'sale' })).toBe(true);
    expect(isVoided({ transaction_type: 'VOID', reference_type: 'GOODWILL' })).toBe(false);
    expect(isVoided({ transaction_type: 'EARN', status: 'voided' })).toBe(false);
    expect(isTakeBack({ transaction_type: 'VOID', reference_type: 'CORRECTION' })).toBe(true);
    expect(isTakeBack({ transaction_type: 'VOID', reference_type: 'SALE' })).toBe(false);
    expect(isTakeBack({ transaction_type: 'REDEEM', reference_type: 'GOODWILL' })).toBe(false);
  });

  it('keeps the newest entries, optionally leaving voided sales out', () => {
    const rows = [
      { id: 'a', transaction_type: 'VOID', reference_type: 'SALE' },
      { id: 'b', transaction_type: 'EARN', reference_type: 'SALE' },
      { id: 'c', transaction_type: 'VOID', reference_type: 'CORRECTION' },
      { id: 'd', transaction_type: 'REDEEM', reference_type: 'SALE' },
    ];
    expect(recentEntries(rows, 2).map((r) => r.id)).toEqual(['a', 'b']);
    expect(recentEntries(rows, 2, false).map((r) => r.id)).toEqual(['b', 'c']);
  });
});
