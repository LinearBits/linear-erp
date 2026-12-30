import { describe, expect, it } from 'vitest';
import {
  batchPayload,
  countStates,
  couponUsage,
  discountRule,
  generateCodes,
  redemptionsByCoupon,
  redemptionsPerDay,
  type BatchDraft,
} from './coupons';

const draft: BatchDraft = {
  prefix: 'xmas',
  count: '10',
  name: 'Winter flyer',
  discountType: 'percentage',
  discountValue: '15',
  maxUses: '',
  minOrder: '',
  validFrom: '2026-12-01',
  validTo: '2026-12-31',
};

describe('coupons', () => {
  it('reads where a coupon stands', () => {
    const today = '2026-11-28';
    expect(couponUsage({ current_uses: 5, max_uses: 10 }, today)).toMatchObject({
      fill: 0.5,
      left: 5,
      state: 'live',
    });
    expect(couponUsage({ current_uses: 10, max_uses: 10 }, today).state).toBe('used_up');
    expect(couponUsage({ valid_to: '2026-11-01' }, today).state).toBe('ended');
    expect(couponUsage({ valid_from: '2026-12-01T00:00:00Z' }, today).state).toBe('scheduled');
    expect(couponUsage({ status: 'inactive' }, today).state).toBe('off');
    expect(couponUsage({ current_uses: 3 }, today)).toMatchObject({ fill: null, left: null });
    expect(couponUsage({ valid_to: '2026-12-05' }, today).expiring).toBe(true);
    expect(couponUsage({ valid_to: '2026-12-06' }, today).expiring).toBe(false);
    expect(couponUsage({ status: 'inactive', valid_to: '2026-12-05' }, today).expiring).toBe(false);
  });

  it('counts redemptions per day and per coupon, released ones left out', () => {
    const rows = [
      { coupon_id: 'a', discount_amount: 5, created_at: '2026-11-27T10:00:00Z' },
      { coupon_id: 'a', discount_amount: 3, created_at: '2026-11-28T10:00:00Z' },
      { coupon_id: 'b', discount_amount: 9, created_at: '2026-11-28T11:00:00Z', released: true },
    ];
    const days = redemptionsPerDay(rows, '2026-11-27', '2026-11-28');
    expect(days.map((d) => [d.count, d.value])).toEqual([
      [1, 5],
      [1, 3],
    ]);
    expect(redemptionsByCoupon(rows).get('a')).toEqual({ count: 2, discount: 8 });
    expect(redemptionsByCoupon(rows, { from: '2026-11-27', to: '2026-11-27' }).get('a')).toEqual({
      count: 1,
      discount: 5,
    });
    expect(redemptionsByCoupon(rows).has('b')).toBe(false);
  });

  it('adds discounts without float drift', () => {
    const rows = [10.1, 20.2].map((discount_amount) => ({
      coupon_id: 'a',
      discount_amount,
      created_at: '2026-11-27',
    }));
    expect(redemptionsByCoupon(rows).get('a')?.discount).toBe(30.3);
    expect(redemptionsPerDay(rows, '2026-11-27', '2026-11-27')[0]?.value).toBe(30.3);
  });

  it("counts a redemption on the viewer's day, late evening and just after midnight alike", () => {
    const rows = [
      {
        coupon_id: 'a',
        discount_amount: 5,
        created_at: new Date(2026, 10, 27, 23, 30).toISOString(),
      },
      {
        coupon_id: 'a',
        discount_amount: 3,
        created_at: new Date(2026, 10, 28, 0, 15).toISOString(),
      },
    ];
    expect(
      redemptionsPerDay(rows, '2026-11-27', '2026-11-28').map((d) => [d.date, d.count, d.value]),
    ).toEqual([
      ['2026-11-27', 1, 5],
      ['2026-11-28', 1, 3],
    ]);
  });

  it('generates distinct readable codes that avoid taken ones', () => {
    let seed = 0;
    const random = () => (seed = (seed * 9301 + 49297) % 233280) / 233280;
    const codes = generateCodes('xmas', 20, 6, new Set(['XMAS-AAAAAA']), random);
    expect(codes).toHaveLength(20);
    expect(new Set(codes).size).toBe(20);
    for (const code of codes) expect(code).toMatch(/^XMAS-[A-HJKMNP-Z2-9]{6}$/);
  });

  it('validates the batch form', () => {
    const ok = batchPayload(draft);
    expect(ok).toMatchObject({ ok: true, count: 10 });
    if (ok.ok)
      expect(ok.record).toMatchObject({ max_uses: 1, discount_value: 15, valid_to: '2026-12-31' });
    expect(batchPayload({ ...draft, count: '101' }).ok).toBe(false);
    expect(batchPayload({ ...draft, discountValue: '150' }).ok).toBe(false);
    expect(batchPayload({ ...draft, prefix: 'bad prefix!' }).ok).toBe(false);
    expect(batchPayload({ ...draft, validTo: '2026-11-01' }).ok).toBe(false);
    expect(batchPayload({ ...draft, maxUses: '1.5' }).ok).toBe(false);
  });

  it('names the field a batch is refused for', () => {
    const fieldOf = (patch: Partial<BatchDraft>) => {
      const result = batchPayload({ ...draft, ...patch });
      return result.ok ? null : result.field;
    };
    expect(fieldOf({ prefix: 'bad prefix!' })).toBe('prefix');
    expect(fieldOf({ count: '0' })).toBe('count');
    expect(fieldOf({ discountValue: '150' })).toBe('discountValue');
    expect(fieldOf({ maxUses: '-1' })).toBe('maxUses');
    expect(fieldOf({ minOrder: 'lots' })).toBe('minOrder');
    expect(fieldOf({ validTo: '2026-11-01' })).toBe('validTo');
    expect(fieldOf({})).toBeNull();
  });

  it('counts coupons per state', () => {
    expect(countStates(['live', 'live', 'off'])).toEqual({
      live: 2,
      scheduled: 0,
      ended: 0,
      used_up: 0,
      off: 1,
    });
  });

  it('reads a discount the way a customer does', () => {
    const money = (value: number) => `$${value.toFixed(2)}`;
    expect(discountRule({ discount_type: 'fixed_amount', discount_value: 5 }, money)).toBe(
      '$5.00 off',
    );
    expect(discountRule({ discount_type: 'percentage', discount_value: '15' }, money)).toBe(
      '15% off',
    );
    expect(discountRule({ discount_type: 'free_shipping', discount_value: 0 }, money)).toBe(
      'Free shipping',
    );
  });
});
