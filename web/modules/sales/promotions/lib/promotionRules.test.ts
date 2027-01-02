import { describe, expect, it } from 'vitest';
import promotionsModule from '../module';
import {
  describeRule,
  draftFromPromotion,
  newTier,
  nextTier,
  previewDiscount,
  rulesPayload,
  sameRules,
  sectionOfField,
  tierDiscount,
  tierFor,
  type RulesDraft,
} from './promotionRules';
import {
  endingSoon,
  mostUsed,
  promotionStatusOption,
  ruleSummary,
  scheduled,
  typeCounts,
  usageStatus,
} from './promotionsHub';

const base: RulesDraft = {
  type: 'percentage',
  discountValue: '10',
  maxDiscount: '',
  minOrder: '',
  buyQuantity: '',
  getQuantity: '',
  tiers: [],
  appliesTo: 'all',
  productIds: [],
  categoryIds: [],
  customerGroupIds: [],
  customerSegmentIds: [],
};

describe('promotion rules', () => {
  it('uses basket spend for the minimum and eligible spend for the discount', () => {
    const draft = { ...base, minOrder: '100', maxDiscount: '5' };
    expect(previewDiscount(draft, 99, 60, 0)).toMatchObject({ belowMinimum: true, amount: 0 });
    expect(previewDiscount(draft, 100, 30, 0)).toMatchObject({ amount: 3, capped: false });
    expect(previewDiscount(draft, 100, 60, 0)).toMatchObject({ amount: 5, capped: true });
    expect(
      previewDiscount({ ...base, type: 'fixed_amount', discountValue: '100' }, 120, 30, 0).amount,
    ).toBe(30);
  });

  it('counts complete buy and free groups on one line and applies the cap', () => {
    const draft = {
      ...base,
      type: 'buy_x_get_y' as const,
      buyQuantity: '2',
      getQuantity: '1',
      maxDiscount: '15',
    };
    expect(previewDiscount(draft, 100, 70, 7)).toMatchObject({
      freeUnits: 2,
      amount: 15,
      capped: true,
    });
    expect(previewDiscount(draft, 100, 20, 2)).toMatchObject({ freeUnits: 0, amount: 0 });
  });

  it('reads a stored promotion, tiers and id lists included', () => {
    const draft = draftFromPromotion({
      promotion_type: 'tiered_discount',
      tiers: '[{"min_amount":500,"percentage":5},{"min_amount":100,"percentage":2}]',
      applies_to: 'categories',
      category_ids: ['c1', 'c1', ' c2 '],
      customer_group_ids: null,
    });
    expect(draft.type).toBe('tiered_discount');
    expect(draft.tiers.map((t) => t.minAmount)).toEqual(['500', '100']);
    expect(draft.categoryIds).toEqual(['c1', 'c2']);
    expect(draft.customerGroupIds).toEqual([]);
  });

  it('refuses what the server refuses', () => {
    expect(rulesPayload({ ...base, discountValue: '120' })).toMatchObject({
      ok: false,
      field: 'discount_value',
    });
    expect(
      rulesPayload({ ...base, type: 'buy_x_get_y', buyQuantity: '2', getQuantity: '0.5' }),
    ).toMatchObject({ ok: false, field: 'get_quantity' });
    expect(rulesPayload({ ...base, type: 'tiered_discount' })).toMatchObject({
      ok: false,
      field: 'tiers',
    });
    expect(
      rulesPayload({
        ...base,
        type: 'tiered_discount',
        tiers: [newTier('100', '5'), newTier('100', '7')],
      }),
    ).toMatchObject({ ok: false, error: expect.stringContaining('same spend') });
    expect(rulesPayload({ ...base, appliesTo: 'products' })).toMatchObject({
      ok: false,
      field: 'product_ids',
    });
  });

  it('builds the save payload, sorted tiers and cleared stale scopes', () => {
    const result = rulesPayload({
      ...base,
      type: 'tiered_discount',
      tiers: [newTier('1000', '10'), newTier('500', '5')],
      appliesTo: 'categories',
      categoryIds: ['c1'],
      productIds: ['p-stale'],
      minOrder: '50',
    });
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.payload['tiers']).toEqual([
      { min_amount: 500, percentage: 5 },
      { min_amount: 1000, percentage: 10 },
    ]);
    expect(result.payload['product_ids']).toEqual([]);
    expect(result.payload['category_ids']).toEqual(['c1']);
    expect(result.payload['min_order_amount']).toBe(50);
    expect(result.payload['max_discount_amount']).toBeNull();
  });

  it('describes the rule and finds the tier for a spend', () => {
    const draft = {
      ...base,
      type: 'tiered_discount' as const,
      tiers: [newTier('500', '5'), newTier('1000', '10')],
    };
    expect(describeRule(draft, (v) => `$${v}`)).toContain('Spend $1000 or more: 10% off');
    expect(tierFor(draft, 499)).toBe(0);
    expect(tierFor(draft, 750)).toBe(5);
    expect(tierFor(draft, 1200)).toBe(10);
  });

  it('names a bad tier by its row on screen, not its sorted place', () => {
    expect(
      rulesPayload({
        ...base,
        type: 'tiered_discount',
        tiers: [newTier('500', '0'), newTier('100', '5')],
      }),
    ).toMatchObject({ ok: false, error: expect.stringMatching(/^Tier 1 needs a discount/) });
    expect(
      rulesPayload({
        ...base,
        type: 'tiered_discount',
        tiers: [newTier('100', '5'), newTier('', '10')],
      }),
    ).toMatchObject({ ok: false, error: expect.stringMatching(/^Tier 2 needs a minimum spend/) });
  });

  it('previews a tier discount within the cap and the minimum order', () => {
    const draft = { ...base, type: 'tiered_discount' as const, tiers: [newTier('100', '10')] };
    expect(tierDiscount(draft, 750)).toEqual({
      pct: 10,
      amount: 75,
      capped: false,
      belowMinimum: false,
    });
    expect(tierDiscount({ ...draft, maxDiscount: '5' }, 750)).toMatchObject({
      amount: 5,
      capped: true,
    });
    expect(tierDiscount({ ...draft, minOrder: '1000' }, 750)).toMatchObject({
      amount: 0,
      belowMinimum: true,
    });
    expect(tierDiscount(draft, 50)).toMatchObject({ pct: 0, amount: 0, belowMinimum: false });
  });

  it('counts the targets with count-aware nouns', () => {
    const lines = describeRule(
      {
        ...base,
        appliesTo: 'categories',
        categoryIds: ['c1'],
        customerGroupIds: ['g1', 'g2'],
        customerSegmentIds: ['s1'],
      },
      String,
    );
    expect(lines).toContain('On 1 chosen category');
    expect(lines).toContain('For 2 customer groups only');
    expect(lines).toContain('For customers in 1 segment only');
    expect(
      describeRule({ ...base, appliesTo: 'products', productIds: ['p1', 'p2'] }, String),
    ).toContain('On 2 chosen products');
  });

  it('points a failed field at the section that holds it', () => {
    expect(sectionOfField('product_ids')).toBe('applies-to');
    expect(sectionOfField('category_ids')).toBe('applies-to');
    expect(sectionOfField('tiers')).toBe('discount');
    expect(sectionOfField('min_order_amount')).toBe('discount');
    expect(sectionOfField('')).toBeNull();
  });

  it('compares drafts by their rule, not by the keys of their tier rows', () => {
    const tiered = { ...base, type: 'tiered_discount' as const, tiers: [newTier('100', '5')] };
    expect(sameRules(tiered, { ...tiered, tiers: [newTier('100', '5')] })).toBe(true);
    expect(sameRules(tiered, { ...tiered, tiers: [newTier('100', '6')] })).toBe(false);
    expect(sameRules(base, { ...base, customerGroupIds: ['g1'] })).toBe(false);
  });

  it('proposes the next tier from the highest one', () => {
    expect(nextTier([])).toMatchObject({ minAmount: '100', percentage: '5' });
    expect(nextTier([newTier('500', '5'), newTier('250', '2')])).toMatchObject({
      minAmount: '1000',
      percentage: '10',
    });
    expect(nextTier([newTier('0', '98')])).toMatchObject({ minAmount: '100', percentage: '100' });
  });
});

describe('promotions hub', () => {
  it('distinguishes upcoming, exhausted and nearly exhausted active offers', () => {
    const offers = [
      { id: 'next', status: 'active', starts_at: '2026-12-01', ends_at: '2026-12-04' },
      { id: 'full', status: 'active', current_uses: 10, max_uses: 10, ends_at: '2026-12-02' },
      { id: 'low', status: 'active', current_uses: 8, max_uses: 10, ends_at: '2026-12-02' },
    ];
    expect(endingSoon(offers, '2026-11-28', '2026-12-05').map((row) => row.id)).toEqual(['low']);
    expect(scheduled(offers, '2026-11-28').map((row) => row.id)).toEqual(['next']);
    expect(offers.map(usageStatus)).toEqual(['uncapped', 'exhausted', 'low']);
  });

  const rows = [
    {
      id: 'a',
      status: 'active',
      ends_at: '2026-12-01',
      current_uses: 5,
      max_uses: 10,
      promotion_type: 'percentage',
    },
    {
      id: 'b',
      status: 'active',
      ends_at: '2027-02-01',
      current_uses: 9,
      promotion_type: 'percentage',
    },
    { id: 'c', status: 'draft', starts_at: '2026-12-10', promotion_type: 'buy_x_get_y' },
  ];
  it('finds what ends soon and what is scheduled', () => {
    expect(endingSoon(rows, '2026-11-28', '2026-12-05').map((r) => r.id)).toEqual(['a']);
    expect(scheduled(rows, '2026-11-28').map((r) => r.id)).toEqual(['c']);
  });
  it('ranks use and counts types', () => {
    expect(mostUsed(rows).map((e) => [e.row.id, e.fill])).toEqual([
      ['b', null],
      ['a', 0.5],
    ]);
    expect(typeCounts(rows)).toEqual({ percentage: 2, buy_x_get_y: 1 });
  });
  it('reads statuses and rules for list rows', () => {
    expect(promotionStatusOption('ACTIVE')).toMatchObject({ label: 'Active', tone: 'good' });
    expect(promotionStatusOption('odd')).toEqual({ value: 'odd', label: 'odd', tone: 'neutral' });
    const money = (v: number) => `$${v}`;
    expect(ruleSummary({ promotion_type: 'percentage', discount_value: 15 }, money)).toBe(
      '15% off',
    );
    expect(ruleSummary({ promotion_type: 'fixed_amount', discount_value: '5' }, money)).toBe(
      '$5 off',
    );
    expect(ruleSummary({ promotion_type: 'tiered_discount' }, money)).toBe('Spend tiers');
    expect(ruleSummary({}, money)).toBe('');
  });

  it('never produces NaN or Infinity in discount preview for blank or invalid inputs', () => {
    const emptyBogo = previewDiscount(
      { ...base, type: 'buy_x_get_y', buyQuantity: '', getQuantity: '' },
      100,
      100,
      4,
    );
    expect(Number.isFinite(emptyBogo.amount)).toBe(true);
    expect(emptyBogo).toMatchObject({ amount: 0, freeUnits: 0 });
    const badPercent = previewDiscount({ ...base, discountValue: 'abc' }, 100, 100, 1);
    expect(badPercent.amount).toBe(0);
    const badFixed = previewDiscount(
      { ...base, type: 'fixed_amount', discountValue: 'abc' },
      100,
      100,
      1,
    );
    expect(badFixed.amount).toBe(0);
  });

  it('exposes cancelled tab, archival settings, and editable statuses on Promotion', () => {
    const surface = promotionsModule.entities?.find((e) => e.entity === 'Promotion');
    expect(surface?.allowDelete).toBe(true);
    expect(surface?.statusTabs).toContain('cancelled');
    expect(surface?.deletableIn).toEqual(['draft', 'expired', 'cancelled']);
    expect(surface?.fields.find((f) => f.key === 'name')?.editableIn).toEqual([
      'draft',
      'active',
      'paused',
    ]);
  });
});
