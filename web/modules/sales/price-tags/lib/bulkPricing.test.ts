import { describe, expect, it } from 'vitest';
import type { Product, ProjectSettings } from '../types';
import {
  adjustmentIssue,
  adjustProductPrice,
  charmRound,
  isIsoDay,
  isUsableMinor,
  planBulkPricing,
  scaleByPercent,
  type BulkPricingOptions,
  type PriceAdjustment,
  type PriceOutcome,
} from './bulkPricing';

type Money = Pick<ProjectSettings, 'currency' | 'charmEnding'>;

const EGP: Money = { currency: 'EGP', charmEnding: 'none' };
const EGP_99: Money = { currency: 'EGP', charmEnding: '0.99' };
const KWD: Money = { currency: 'KWD', charmEnding: 'none' };
const KWD_99: Money = { currency: 'KWD', charmEnding: '0.99' };

function product(overrides: Partial<Product> = {}): Product {
  return { id: 'p1', name: 'Basmati rice', price: 8999, ...overrides };
}

function opts(settings: Money = EGP, charm = false): BulkPricingOptions {
  return { settings, charm };
}

function next(outcome: PriceOutcome): Product {
  if (outcome.status !== 'changed') throw new Error(`expected a change, got ${outcome.status}`);
  return outcome.next;
}

const lower = (percent: number): PriceAdjustment => ({
  kind: 'percent',
  direction: 'lower',
  percent,
});
const raise = (percent: number): PriceAdjustment => ({
  kind: 'percent',
  direction: 'raise',
  percent,
});

describe('scaleByPercent', () => {
  it('rounds half up on whole minor units', () => {
    expect(scaleByPercent(8999, 20, 'lower')).toBe(7199);
    expect(scaleByPercent(1010, 5, 'lower')).toBe(960);
    expect(scaleByPercent(1000, 12.5, 'lower')).toBe(875);
    expect(scaleByPercent(1450, 7, 'raise')).toBe(1552);
  });

  it('keeps exact results free of floating point drift', () => {
    expect(scaleByPercent(1000, 10, 'raise')).toBe(1100);
    expect(scaleByPercent(2500, 33.33, 'lower')).toBe(1667);
    expect(scaleByPercent(12_500, 15, 'lower')).toBe(10_625);
  });
});

describe('charmRound', () => {
  it('rounds down, up or within the same whole unit', () => {
    expect(charmRound(7120, EGP_99, 'down')).toBe(7099);
    expect(charmRound(7120, EGP_99, 'up')).toBe(7199);
    expect(charmRound(7120, EGP_99, 'same')).toBe(7199);
    expect(charmRound(7199, EGP_99, 'down')).toBe(7199);
    expect(charmRound(7199, EGP_99, 'up')).toBe(7199);
  });

  it('uses whole amounts for a .00 ending', () => {
    const whole: Money = { currency: 'EGP', charmEnding: '0.00' };
    expect(charmRound(7120, whole, 'down')).toBe(7100);
    expect(charmRound(7120, whole, 'up')).toBe(7200);
    expect(charmRound(7200, whole, 'up')).toBe(7200);
  });

  it('scales the ending for three-decimal currencies', () => {
    expect(charmRound(11_250, KWD_99, 'down')).toBe(10_990);
    expect(charmRound(11_250, KWD_99, 'up')).toBe(11_990);
  });

  it('leaves prices alone without a charm ending', () => {
    expect(charmRound(7120, EGP, 'down')).toBe(7120);
  });
});

describe('adjustmentIssue', () => {
  it('accepts well-formed adjustments', () => {
    expect(adjustmentIssue(lower(99.5))).toBeNull();
    expect(adjustmentIssue(raise(1000))).toBeNull();
    expect(adjustmentIssue({ kind: 'endSale' })).toBeNull();
    expect(
      adjustmentIssue({
        kind: 'startSale',
        discount: { by: 'price', price: 500 },
        validUntil: '2026-09-30',
      }),
    ).toBeNull();
  });

  it('rejects percents that would zero or explode prices', () => {
    expect(adjustmentIssue(lower(100))).toBe('percent');
    expect(adjustmentIssue(lower(0))).toBe('percent');
    expect(adjustmentIssue(lower(Number.NaN))).toBe('percent');
    expect(adjustmentIssue(raise(1001))).toBe('percent');
    expect(
      adjustmentIssue({
        kind: 'startSale',
        discount: { by: 'percent', percent: 100 },
      }),
    ).toBe('percent');
  });

  it('rejects amounts, prices and dates that are not usable', () => {
    expect(adjustmentIssue({ kind: 'amount', direction: 'lower', amount: 0 })).toBe('amount');
    expect(adjustmentIssue({ kind: 'amount', direction: 'raise', amount: 1.5 })).toBe('amount');
    expect(adjustmentIssue({ kind: 'set', price: -100 })).toBe('price');
    expect(
      adjustmentIssue({
        kind: 'startSale',
        discount: { by: 'amount', amount: 100 },
        validUntil: '2026-02-30',
      }),
    ).toBe('date');
  });
});

describe('isIsoDay and isUsableMinor', () => {
  it('only accepts real calendar days', () => {
    expect(isIsoDay('2028-02-29')).toBe(true);
    expect(isIsoDay('2027-02-29')).toBe(false);
    expect(isIsoDay('2026-9-1')).toBe(false);
  });

  it('only accepts positive whole minor units', () => {
    expect(isUsableMinor(1)).toBe(true);
    expect(isUsableMinor(0)).toBe(false);
    expect(isUsableMinor(12.5)).toBe(false);
    expect(isUsableMinor(Number.POSITIVE_INFINITY)).toBe(false);
    expect(isUsableMinor(undefined)).toBe(false);
  });
});

describe('adjustProductPrice — raise and lower', () => {
  it('lowers and raises by a percent', () => {
    expect(next(adjustProductPrice(product(), lower(20), opts())).price).toBe(7199);
    expect(next(adjustProductPrice(product({ price: 7500 }), raise(10), opts())).price).toBe(8250);
  });

  it('lowers and raises by an amount', () => {
    const off = adjustProductPrice(
      product(),
      { kind: 'amount', direction: 'lower', amount: 1000 },
      opts(),
    );
    expect(next(off).price).toBe(7999);
    const up = adjustProductPrice(
      product(),
      { kind: 'amount', direction: 'raise', amount: 500 },
      opts(),
    );
    expect(next(up).price).toBe(9499);
  });

  it('charm-rounds down when lowering and up when raising', () => {
    const item = product({ price: 7599 });
    expect(next(adjustProductPrice(item, lower(10), opts(EGP_99, true))).price).toBe(6799);
    expect(next(adjustProductPrice(item, raise(10), opts(EGP_99, true))).price).toBe(8399);
    expect(next(adjustProductPrice(product(), lower(20), opts(EGP_99, true))).price).toBe(7199);
  });

  it('flags a charm ending that moves a price far past the asked change', () => {
    // KD 1.250 prints as 1.990; 10% off can only reach the 0.990 ending.
    const cheap = adjustProductPrice(product({ price: 1250 }), lower(10), opts(KWD_99, true));
    expect(cheap).toMatchObject({ status: 'changed', charmOvershoot: true });
    expect(next(cheap).price).toBe(990);
    expect(
      adjustProductPrice(product({ price: 3850 }), lower(10), opts(KWD_99, true)),
    ).toMatchObject({ status: 'changed', charmOvershoot: true });
    // A rounding that only nudges the price is not worth a warning.
    expect(
      adjustProductPrice(product({ price: 2000 }), lower(10), opts(EGP_99, true)),
    ).toMatchObject({ status: 'changed', charmOvershoot: false });
    expect(adjustProductPrice(product(), lower(20), opts(EGP_99, false))).toMatchObject({
      status: 'changed',
      charmOvershoot: false,
    });
  });

  it('flags a charm-rounded sale that discounts far deeper than asked', () => {
    expect(
      adjustProductPrice(
        product({ price: 1250 }),
        { kind: 'startSale', discount: { by: 'percent', percent: 10 } },
        opts(KWD_99, true),
      ),
    ).toMatchObject({
      status: 'changed',
      charmOvershoot: true,
      next: { price: 990, oldPrice: 1990 },
    });
  });

  it('never produces a zero or negative price', () => {
    expect(
      adjustProductPrice(product(), { kind: 'amount', direction: 'lower', amount: 9000 }, opts()),
    ).toMatchObject({ status: 'skipped', reason: 'not-positive' });
    expect(
      adjustProductPrice(
        product({ price: 100 }),
        { kind: 'amount', direction: 'lower', amount: 100 },
        opts(),
      ),
    ).toMatchObject({ status: 'skipped', reason: 'not-positive' });
    expect(
      adjustProductPrice(
        product({ price: 100 }),
        lower(50),
        opts({ currency: 'EGP', charmEnding: '0.00' }, true),
      ),
    ).toMatchObject({ status: 'skipped', reason: 'not-positive' });
  });

  it('skips products without a usable price', () => {
    for (const price of [0, -50, 12.5, Number.NaN]) {
      expect(adjustProductPrice(product({ price }), lower(10), opts())).toMatchObject({
        status: 'skipped',
        reason: 'no-price',
      });
    }
  });

  it('reports a rounding that changes nothing as unchanged', () => {
    expect(adjustProductPrice(product({ price: 5 }), lower(1), opts())).toEqual({
      status: 'unchanged',
      product: product({ price: 5 }),
    });
  });

  it('leaves a stored price alone when the charm ending prints it the same', () => {
    // KD 3.850 and 1.250 both print as X.990, so 10% off the printed price
    // would store 3.591 and 1.791 — the second a rise under "lower by" — for
    // tags nobody could tell apart.
    expect(adjustProductPrice(product({ price: 3850 }), lower(10), opts(KWD_99))).toEqual({
      status: 'unchanged',
      product: product({ price: 3850 }),
      charmHeld: true,
    });
    expect(adjustProductPrice(product({ price: 1250 }), lower(10), opts(KWD_99))).toMatchObject({
      status: 'unchanged',
      charmHeld: true,
    });
    // A price that does reach a different printed number still changes.
    expect(
      next(adjustProductPrice(product({ price: 12_500 }), lower(10), opts(KWD_99))).price,
    ).toBe(11_691);
  });

  it('holds a set price that the charm ending prints the same', () => {
    expect(
      adjustProductPrice(product({ price: 3850 }), { kind: 'set', price: 3500 }, opts(KWD_99)),
    ).toMatchObject({ status: 'unchanged', charmHeld: true });
    expect(
      next(adjustProductPrice(product({ price: 3850 }), { kind: 'set', price: 2500 }, opts(KWD_99)))
        .price,
    ).toBe(2500);
  });

  it('works on the printed price when the project has a charm ending', () => {
    const item = product({ price: 8920 });
    expect(next(adjustProductPrice(item, lower(10), opts(EGP_99))).price).toBe(8099);
  });

  it('keeps three-decimal currencies in their own minor units', () => {
    const item = product({ price: 12_500 });
    expect(next(adjustProductPrice(item, lower(15), opts(KWD))).price).toBe(10_625);
    expect(next(adjustProductPrice(item, lower(10), opts(KWD_99, true))).price).toBe(10_990);
    expect(
      next(adjustProductPrice(item, { kind: 'amount', direction: 'lower', amount: 250 }, opts(KWD)))
        .price,
    ).toBe(12_250);
  });

  it('leaves every other field, multi-buy deals included, untouched', () => {
    const item = product({
      oldPrice: 9999,
      validUntil: '2026-09-30',
      multiBuy: { qty: 2, price: 15_000 },
      copies: 3,
    });
    expect(next(adjustProductPrice(item, lower(10), opts()))).toEqual({
      ...item,
      price: 8099,
    });
  });
});

describe('adjustProductPrice — set a price', () => {
  it('sets the same price on every product, even ones without a price', () => {
    expect(
      next(adjustProductPrice(product({ price: 0 }), { kind: 'set', price: 4999 }, opts())).price,
    ).toBe(4999);
    expect(adjustProductPrice(product(), { kind: 'set', price: 8999 }, opts()).status).toBe(
      'unchanged',
    );
  });

  it('charm-rounds within the same whole amount, like the tag prints', () => {
    expect(
      next(adjustProductPrice(product(), { kind: 'set', price: 5020 }, opts(EGP_99, true))).price,
    ).toBe(5099);
  });

  it('skips a charm rounding that would reach zero', () => {
    const whole: Money = { currency: 'EGP', charmEnding: '0.00' };
    expect(
      adjustProductPrice(product(), { kind: 'set', price: 50 }, opts(whole, true)),
    ).toMatchObject({ status: 'skipped', reason: 'not-positive' });
  });
});

describe('adjustProductPrice — sales', () => {
  const sale = (
    discount: Extract<PriceAdjustment, { kind: 'startSale' }>['discount'],
    extra: Partial<Extract<PriceAdjustment, { kind: 'startSale' }>> = {},
  ): PriceAdjustment => ({ kind: 'startSale', discount, ...extra });

  it('starts a sale with the current price as the was-price', () => {
    const result = next(
      adjustProductPrice(
        product(),
        sale({ by: 'percent', percent: 20 }, { validUntil: '2026-09-20' }),
        opts(),
      ),
    );
    expect(result).toMatchObject({
      price: 7199,
      oldPrice: 8999,
      validUntil: '2026-09-20',
    });
  });

  it('supports an amount off and a target price', () => {
    expect(
      next(adjustProductPrice(product(), sale({ by: 'amount', amount: 1500 }), opts())),
    ).toMatchObject({ price: 7499, oldPrice: 8999 });
    expect(
      next(adjustProductPrice(product(), sale({ by: 'price', price: 6500 }), opts())),
    ).toMatchObject({ price: 6500, oldPrice: 8999 });
  });

  it('keeps an existing end date when none is given', () => {
    const item = product({ validUntil: '2026-10-01' });
    expect(
      next(adjustProductPrice(item, sale({ by: 'percent', percent: 10 }), opts())).validUntil,
    ).toBe('2026-10-01');
  });

  it('skips sales that would not reduce the price', () => {
    expect(adjustProductPrice(product(), sale({ by: 'price', price: 8999 }), opts())).toMatchObject(
      { status: 'skipped', reason: 'not-lower' },
    );
    expect(adjustProductPrice(product(), sale({ by: 'price', price: 9999 }), opts())).toMatchObject(
      { status: 'skipped', reason: 'not-lower' },
    );
    expect(
      adjustProductPrice(product(), sale({ by: 'amount', amount: 8999 }), opts()),
    ).toMatchObject({ status: 'skipped', reason: 'not-positive' });
    expect(
      adjustProductPrice(product({ price: 0 }), sale({ by: 'percent', percent: 10 }), opts()),
    ).toMatchObject({ status: 'skipped', reason: 'no-price' });
  });

  it('skips a sale whose printed price would not be below the was-price', () => {
    for (const discount of [
      { by: 'price', price: 8950 },
      { by: 'percent', percent: 0.5 },
    ] as const) {
      expect(
        adjustProductPrice(product(), sale(discount), opts(EGP_99, false)),
        discount.by,
      ).toMatchObject({ status: 'skipped', reason: 'not-lower' });
    }
    expect(
      next(adjustProductPrice(product(), sale({ by: 'price', price: 7950 }), opts(EGP_99, false))),
    ).toMatchObject({ price: 7950, oldPrice: 8999 });
  });

  it('skips a new price that would print as zero', () => {
    const whole: Money = { currency: 'EGP', charmEnding: '0.00' };
    const cheap = product({ price: 150 });
    expect(
      adjustProductPrice(cheap, sale({ by: 'price', price: 50 }), opts(whole, false)),
    ).toMatchObject({ status: 'skipped', reason: 'not-positive' });
    expect(adjustProductPrice(cheap, lower(50), opts(whole, false))).toMatchObject({
      status: 'skipped',
      reason: 'not-positive',
    });
    expect(adjustProductPrice(cheap, { kind: 'set', price: 50 }, opts(whole, false))).toMatchObject(
      { status: 'skipped', reason: 'not-positive' },
    );
  });

  it('stacks on a running sale unless the was-price is kept', () => {
    const onSale = product({ price: 7199, oldPrice: 8999 });
    expect(
      next(adjustProductPrice(onSale, sale({ by: 'percent', percent: 10 }), opts())),
    ).toMatchObject({ price: 6479, oldPrice: 7199 });
    expect(
      next(
        adjustProductPrice(
          onSale,
          sale({ by: 'percent', percent: 25 }, { keepWasPrice: true }),
          opts(),
        ),
      ),
    ).toMatchObject({ price: 6749, oldPrice: 8999 });
  });

  it('never raises the shelf price of a deeply discounted product', () => {
    // 20.00 already marked down from 80.00: 10% off the was-price is 72.00.
    const clearance = product({ price: 2000, oldPrice: 8000 });
    for (const discount of [
      { by: 'percent', percent: 10 },
      { by: 'amount', amount: 800 },
      { by: 'price', price: 6749 },
    ] as const) {
      expect(
        adjustProductPrice(clearance, sale(discount, { keepWasPrice: true }), opts()),
        discount.by,
      ).toMatchObject({ status: 'skipped', reason: 'raises-price' });
    }
    // A cut that still lands below today's price goes through.
    expect(
      next(
        adjustProductPrice(
          clearance,
          sale({ by: 'price', price: 1500 }, { keepWasPrice: true }),
          opts(),
        ),
      ),
    ).toMatchObject({ price: 1500, oldPrice: 8000 });
  });

  it('reports a sale above the was-price as not-lower, not as a raise', () => {
    expect(
      adjustProductPrice(
        product({ price: 2000, oldPrice: 8000 }),
        sale({ by: 'price', price: 9000 }, { keepWasPrice: true }),
        opts(),
      ),
    ).toMatchObject({ status: 'skipped', reason: 'not-lower' });
  });

  it('guards the printed price, charm ending included', () => {
    // Prints 20.99 today; 10% off the 80.99 was-price prints 72.99.
    const clearance = product({ price: 2000, oldPrice: 8099 });
    expect(
      adjustProductPrice(
        clearance,
        sale({ by: 'percent', percent: 10 }, { keepWasPrice: true }),
        opts(EGP_99, true),
      ),
    ).toMatchObject({ status: 'skipped', reason: 'raises-price' });
  });

  it('ignores keepWasPrice when the was-price is not above the price', () => {
    const stale = product({ price: 8999, oldPrice: 5000 });
    expect(
      next(
        adjustProductPrice(
          stale,
          sale({ by: 'percent', percent: 10 }, { keepWasPrice: true }),
          opts(),
        ),
      ),
    ).toMatchObject({ price: 8099, oldPrice: 8999 });
  });

  it('charm-rounds the sale price down and uses the printed price as the was-price', () => {
    const item = product({ price: 8920 });
    expect(
      next(adjustProductPrice(item, sale({ by: 'percent', percent: 15 }), opts(EGP_99, true))),
    ).toMatchObject({ price: 7599, oldPrice: 8999 });
  });

  it('runs sales in three-decimal currencies', () => {
    expect(
      next(
        adjustProductPrice(product({ price: 4750 }), sale({ by: 'price', price: 3990 }), opts(KWD)),
      ),
    ).toMatchObject({ price: 3990, oldPrice: 4750 });
  });

  it('ends a sale keeping the current price', () => {
    const onSale = product({
      price: 7199,
      oldPrice: 8999,
      validUntil: '2026-09-20',
    });
    const ended = next(adjustProductPrice(onSale, { kind: 'endSale' }, opts()));
    expect(ended).toEqual({ id: 'p1', name: 'Basmati rice', price: 7199 });
    expect('oldPrice' in ended).toBe(false);
    expect('validUntil' in ended).toBe(false);
    expect(adjustProductPrice(product(), { kind: 'endSale' }, opts()).status).toBe('unchanged');
  });

  it('reverts to the was-price', () => {
    const onSale = product({
      price: 7199,
      oldPrice: 8999,
      validUntil: '2026-09-20',
      multiBuy: { qty: 2, price: 13_000 },
    });
    expect(next(adjustProductPrice(onSale, { kind: 'revert' }, opts()))).toEqual({
      id: 'p1',
      name: 'Basmati rice',
      price: 8999,
      multiBuy: { qty: 2, price: 13_000 },
    });
    expect(adjustProductPrice(product(), { kind: 'revert' }, opts()).status).toBe('unchanged');
    for (const oldPrice of [0, 12.5]) {
      expect(adjustProductPrice(product({ oldPrice }), { kind: 'revert' }, opts())).toMatchObject({
        status: 'skipped',
        reason: 'bad-was-price',
      });
    }
  });

  it('round-trips a sale back to the original price', () => {
    const item = product({ validUntil: undefined });
    const started = next(adjustProductPrice(item, sale({ by: 'percent', percent: 25 }), opts()));
    const reverted = next(adjustProductPrice(started, { kind: 'revert' }, opts()));
    expect(reverted).toEqual({ id: 'p1', name: 'Basmati rice', price: 8999 });
  });

  it('stamps an offer end date without touching prices', () => {
    const stamped = next(
      adjustProductPrice(
        product({ price: 7199, oldPrice: 8999 }),
        { kind: 'setDates', validUntil: '2026-10-31' },
        opts(),
      ),
    );
    expect(stamped).toEqual({
      id: 'p1',
      name: 'Basmati rice',
      price: 7199,
      oldPrice: 8999,
      validUntil: '2026-10-31',
    });
    // Products already on that day, and products without a usable price, do not
    // block the stamp being a no-op or a change.
    expect(
      adjustProductPrice(
        product({ validUntil: '2026-10-31' }),
        { kind: 'setDates', validUntil: '2026-10-31' },
        opts(),
      ).status,
    ).toBe('unchanged');
    expect(
      next(
        adjustProductPrice(
          product({ price: 0 }),
          { kind: 'setDates', validUntil: '2026-10-31' },
          opts(),
        ),
      ).validUntil,
    ).toBe('2026-10-31');
    expect(adjustmentIssue({ kind: 'setDates', validUntil: '2026-02-30' })).toBe('date');
    expect(adjustmentIssue({ kind: 'setDates', validUntil: '' })).toBe('date');
    expect(
      adjustProductPrice(product(), { kind: 'setDates', validUntil: 'nope' }, opts()).status,
    ).toBe('unchanged');
  });

  it('changes nothing for an invalid adjustment', () => {
    expect(adjustProductPrice(product(), lower(120), opts()).status).toBe('unchanged');
  });
});

describe('planBulkPricing', () => {
  it('counts changes, skips and unchanged products in input order', () => {
    const items: Product[] = [
      product({ id: 'a', price: 1000 }),
      product({ id: 'b', price: 0 }),
      product({ id: 'c', price: 5 }),
      product({ id: 'd', price: 2000, oldPrice: 2100 }),
      product({ id: 'e', price: Number.NaN }),
    ];
    const snapshot = structuredClone(items);
    const plan = planBulkPricing(items, lower(1), opts());

    expect(plan.updates.map((item) => [item.id, item.price])).toEqual([
      ['a', 990],
      ['d', 1980],
    ]);
    expect(plan.outcomes.map((outcome) => outcome.status)).toEqual([
      'changed',
      'skipped',
      'unchanged',
      'changed',
      'skipped',
    ]);
    expect(plan.skipped).toBe(2);
    expect(plan.skippedBy).toEqual({ 'no-price': 2 });
    expect(plan.unchanged).toBe(1);
    expect(plan.atOrAboveWasPrice).toBe(0);
    expect(plan.charmOvershoot).toBe(0);
    expect(items).toEqual(snapshot);
  });

  it('counts prices the charm ending rounded back to the same printed value', () => {
    const plan = planBulkPricing(
      [
        product({ id: 'milk', price: 3850 }),
        product({ id: 'tea', price: 1250 }),
        product({ id: 'rice', price: 12_500 }),
      ],
      lower(10),
      opts(KWD_99),
    );
    expect(plan.updates.map((item) => [item.id, item.price])).toEqual([['rice', 11_691]]);
    expect(plan.unchanged).toBe(2);
    expect(plan.charmHeld).toBe(2);
    expect(plan.skipped).toBe(0);
  });

  it('counts prices the charm ending carried past the asked change', () => {
    const plan = planBulkPricing(
      [product({ id: 'a', price: 1250 }), product({ id: 'b', price: 12_500 })],
      lower(10),
      opts(KWD_99, true),
    );
    expect(plan.updates.map((item) => [item.id, item.price])).toEqual([
      ['a', 990],
      ['b', 10_990],
    ]);
    expect(plan.charmOvershoot).toBe(1);
  });

  it('counts sales that would raise a shelf price as skipped', () => {
    const plan = planBulkPricing(
      [product({ id: 'a', price: 2000, oldPrice: 8000 }), product({ id: 'b', price: 5000 })],
      {
        kind: 'startSale',
        discount: { by: 'percent', percent: 10 },
        keepWasPrice: true,
      },
      opts(),
    );
    expect(plan.updates.map((item) => item.id)).toEqual(['b']);
    expect(plan.skippedBy).toEqual({ 'raises-price': 1 });
    expect(plan.atOrAboveWasPrice).toBe(0);
  });

  it('flags raised prices that reach their was-price', () => {
    const plan = planBulkPricing(
      [
        product({ id: 'a', price: 900, oldPrice: 1000 }),
        product({ id: 'b', price: 500, oldPrice: 1000 }),
      ],
      raise(20),
      opts(),
    );
    expect(plan.updates).toHaveLength(2);
    expect(plan.atOrAboveWasPrice).toBe(1);
  });

  it('groups skip reasons', () => {
    const plan = planBulkPricing(
      [
        product({ id: 'a', price: 500 }),
        product({ id: 'b', price: 0 }),
        product({ id: 'c', price: 2000 }),
      ],
      { kind: 'startSale', discount: { by: 'price', price: 1000 } },
      opts(),
    );
    expect(plan.updates.map((item) => item.id)).toEqual(['c']);
    expect(plan.skippedBy).toEqual({ 'not-lower': 1, 'no-price': 1 });
  });
});
