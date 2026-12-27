import { describe, expect, it } from 'vitest';
import type { Product, ProjectSettings } from '../../lib/types';
import { formatMoney } from '../../lib/pricing';
import { formatOfferDate } from '../../lib/dates';
import { planBulkPricing, type BulkPricingPlan } from '../../lib/bulkPricing';
import {
  ADJUST_ACTION_GROUPS,
  actionUsesCharm,
  actionUsesDate,
  adjustNotice,
  charmLabel,
  describeChange,
  describePrice,
  draftField,
  isAdjustAction,
  isOnSale,
  parsePercentDraft,
  pastDateWarning,
  priceSamples,
  resolveAdjustDraft,
  summarizePlan,
  type AdjustDraft,
} from './adjustPricesModel';

type Settings = Pick<ProjectSettings, 'currency' | 'locale' | 'charmEnding'>;

const EGP: Settings = { currency: 'EGP', locale: 'en-US', charmEnding: 'none' };
const KWD: Settings = { currency: 'KWD', locale: 'en-US', charmEnding: 'none' };

function draft(overrides: Partial<AdjustDraft> = {}): AdjustDraft {
  return {
    action: 'lower-percent',
    percent: '',
    amount: '',
    price: '',
    saleMode: 'percent',
    validUntil: '',
    keepWasPrice: false,
    ...overrides,
  };
}

function item(id: string, overrides: Partial<Product> = {}): Product {
  return { id, name: `Product ${id}`, price: 1000, ...overrides };
}

describe('action lists', () => {
  it('offers every action once and recognizes them', () => {
    const values = ADJUST_ACTION_GROUPS.flatMap((group) =>
      group.actions.map((action) => action.value),
    );
    expect(new Set(values).size).toBe(9);
    for (const value of values) expect(isAdjustAction(value)).toBe(true);
    expect(isAdjustAction('delete')).toBe(false);
  });

  it('knows which field and rounding each action needs', () => {
    expect(draftField(draft({ action: 'raise-percent' }))).toBe('percent');
    expect(draftField(draft({ action: 'lower-amount' }))).toBe('amount');
    expect(draftField(draft({ action: 'set' }))).toBe('price');
    expect(draftField(draft({ action: 'start-sale', saleMode: 'amount' }))).toBe('amount');
    expect(draftField(draft({ action: 'end-sale' }))).toBeNull();
    expect(draftField(draft({ action: 'set-dates' }))).toBeNull();
    expect(actionUsesCharm('start-sale')).toBe(true);
    expect(actionUsesCharm('revert')).toBe(false);
    expect(actionUsesCharm('set-dates')).toBe(false);
    expect(actionUsesDate('start-sale')).toBe(true);
    expect(actionUsesDate('set-dates')).toBe(true);
    expect(actionUsesDate('end-sale')).toBe(false);
  });
});

describe('parsePercentDraft', () => {
  it('reads plain, decimal-comma, Arabic-digit and suffixed percents', () => {
    expect(parsePercentDraft('15')).toBe(15);
    expect(parsePercentDraft(' 12,5 ')).toBe(12.5);
    expect(parsePercentDraft('١٥')).toBe(15);
    expect(parsePercentDraft('١٢٫٥٪')).toBe(12.5);
    expect(parsePercentDraft('١٢،٥')).toBe(12.5);
    expect(parsePercentDraft('20%')).toBe(20);
    expect(parsePercentDraft('.5')).toBe(0.5);
  });

  it('rejects anything that is not a plain positive number', () => {
    for (const text of ['', '-5', 'abc', '1.2.3', '1e3', '%']) {
      expect(parsePercentDraft(text)).toBeNull();
    }
  });
});

describe('resolveAdjustDraft', () => {
  it('asks for a value before previewing', () => {
    const result = resolveAdjustDraft(draft(), EGP);
    expect(result).toMatchObject({ adjustment: null, empty: true });
    expect(result.problem).toMatch(/Enter a percent/);
    expect(resolveAdjustDraft(draft({ action: 'set' }), EGP).problem).toMatch(/new price/);
  });

  it('explains out-of-range percents', () => {
    expect(resolveAdjustDraft(draft({ percent: '100' }), EGP).problem).toBe(
      'Enter a percent above 0 and below 100.',
    );
    expect(
      resolveAdjustDraft(draft({ action: 'raise-percent', percent: '150' }), EGP).adjustment,
    ).toEqual({ kind: 'percent', direction: 'raise', percent: 150 });
    expect(
      resolveAdjustDraft(draft({ action: 'raise-percent', percent: '5000' }), EGP).problem,
    ).toMatch(/up to 1000/);
  });

  it("parses money in the project's currency", () => {
    expect(
      resolveAdjustDraft(draft({ action: 'lower-amount', amount: '1.25' }), EGP).adjustment,
    ).toEqual({ kind: 'amount', direction: 'lower', amount: 125 });
    expect(
      resolveAdjustDraft(draft({ action: 'raise-amount', amount: '1.250' }), KWD).adjustment,
    ).toEqual({ kind: 'amount', direction: 'raise', amount: 1250 });
    expect(resolveAdjustDraft(draft({ action: 'set', price: 'abc' }), EGP)).toMatchObject({
      adjustment: null,
      empty: false,
      problem: 'Enter a price above zero.',
    });
    expect(resolveAdjustDraft(draft({ action: 'lower-amount', amount: '0' }), EGP).problem).toBe(
      'Enter an amount above zero.',
    );
  });

  it('builds sales with an optional end date', () => {
    expect(
      resolveAdjustDraft(
        draft({
          action: 'start-sale',
          saleMode: 'price',
          price: '49.99',
          validUntil: '2026-09-20',
          keepWasPrice: true,
        }),
        EGP,
      ).adjustment,
    ).toEqual({
      kind: 'startSale',
      discount: { by: 'price', price: 4999 },
      validUntil: '2026-09-20',
      keepWasPrice: true,
    });
    const noDate = resolveAdjustDraft(
      draft({ action: 'start-sale', percent: '20' }),
      EGP,
    ).adjustment;
    expect(noDate).toEqual({
      kind: 'startSale',
      discount: { by: 'percent', percent: 20 },
      keepWasPrice: false,
    });
    expect(
      resolveAdjustDraft(
        draft({
          action: 'start-sale',
          percent: '20',
          validUntil: '2026-13-01',
        }),
        EGP,
      ).problem,
    ).toMatch(/full date/);
  });

  it('stamps offer end dates without a price change', () => {
    expect(
      resolveAdjustDraft(draft({ action: 'set-dates', validUntil: ' 2026-10-31 ' }), EGP),
    ).toEqual({
      adjustment: { kind: 'setDates', validUntil: '2026-10-31' },
      problem: null,
      empty: false,
    });
    expect(resolveAdjustDraft(draft({ action: 'set-dates' }), EGP)).toMatchObject({
      adjustment: null,
      empty: true,
      problem: 'Pick the day the offer ends.',
    });
    expect(
      resolveAdjustDraft(draft({ action: 'set-dates', validUntil: '2026-13-01' }), EGP).problem,
    ).toMatch(/full date/);
  });

  it('needs no value to end or revert a sale', () => {
    expect(resolveAdjustDraft(draft({ action: 'end-sale' }), EGP)).toEqual({
      adjustment: { kind: 'endSale' },
      problem: null,
      empty: false,
    });
    expect(resolveAdjustDraft(draft({ action: 'revert' }), EGP).adjustment).toEqual({
      kind: 'revert',
    });
  });
});

describe('isOnSale and describePrice', () => {
  it('only counts a usable was-price above the printed price', () => {
    expect(isOnSale(item('a', { oldPrice: 1200 }), EGP)).toBe(true);
    expect(isOnSale(item('a', { oldPrice: 900 }), EGP)).toBe(false);
    expect(isOnSale(item('a'), EGP)).toBe(false);
    expect(
      isOnSale(item('a', { price: 1050, oldPrice: 1080 }), {
        ...EGP,
        charmEnding: '0.99',
      }),
    ).toBe(false);
  });

  it('shows the printed price and any was-price in the project currency', () => {
    const money = (minor: number) => formatMoney(minor, 'KWD', { locale: 'en-US' });
    expect(describePrice(item('a', { price: 4750 }), KWD)).toBe(money(4750));
    expect(describePrice(item('a', { price: 3990, oldPrice: 4750 }), KWD)).toBe(
      `${money(3990)} (was ${money(4750)})`,
    );
    expect(money(4750)).toContain('4.750');
  });
});

describe('priceSamples', () => {
  it('lists up to three changed products, before and after', () => {
    const products = [
      item('a', { price: 0 }),
      item('b', { name: '  ' }),
      item('c'),
      item('d'),
      item('e'),
    ];
    const plan = planBulkPricing(
      products,
      { kind: 'startSale', discount: { by: 'percent', percent: 10 } },
      { settings: EGP },
    );
    const samples = priceSamples(plan, EGP);
    const money = (minor: number) => formatMoney(minor, 'EGP', { locale: 'en-US' });
    expect(samples.map((sample) => sample.id)).toEqual(['b', 'c', 'd']);
    expect(samples[0]).toEqual({
      id: 'b',
      name: 'Untitled product',
      before: money(1000),
      after: `${money(900)} (was ${money(1000)})`,
    });
    expect(priceSamples(plan, EGP, 2)).toHaveLength(2);
  });

  it('shows the offer end date when only the date moves', () => {
    const products = [item('a'), item('b', { validUntil: '2026-09-01' })];
    const plan = planBulkPricing(
      products,
      { kind: 'setDates', validUntil: '2026-10-31' },
      { settings: EGP },
    );
    const samples = priceSamples(plan, EGP);
    const day = (iso: string) => `ends ${formatOfferDate(iso, EGP.locale)}`;
    expect(samples.map((sample) => [sample.before, sample.after])).toEqual([
      ['no end date', day('2026-10-31')],
      [day('2026-09-01'), day('2026-10-31')],
    ]);
    expect(samples[0]!.after).toMatch(/Oct/);
  });

  it('shows the offer end date when a sale only moves the date', () => {
    const products = [item('a', { price: 4000, oldPrice: 5000 })];
    const plan = planBulkPricing(
      products,
      {
        kind: 'startSale',
        discount: { by: 'price', price: 4000 },
        keepWasPrice: true,
        validUntil: '2026-10-31',
      },
      { settings: EGP },
    );
    expect(priceSamples(plan, EGP)[0]).toMatchObject({
      before: 'no end date',
      after: `ends ${formatOfferDate('2026-10-31', EGP.locale)}`,
    });
  });

  it('keeps a price action about money, never about dates', () => {
    const charmed: Settings = { ...KWD, charmEnding: '0.99' };
    const before = item('milk', { price: 3850 });
    // A stored price the charm ending prints the same is not a change, but the
    // line must still read as money if one ever reaches the preview.
    expect(describeChange(before, { ...before, price: 3591 }, charmed)).toEqual({
      before: describePrice(before, charmed),
      after: describePrice({ ...before, price: 3591 }, charmed),
    });
  });

  it('previews the money, and only the movers, under a charm ending', () => {
    const charmed: Settings = { ...KWD, charmEnding: '0.99' };
    const products = [
      item('milk', { price: 3850 }),
      item('tea', { price: 1250 }),
      item('rice', { price: 12_500 }),
    ];
    const plan = planBulkPricing(
      products,
      { kind: 'percent', direction: 'lower', percent: 10 },
      { settings: charmed },
    );
    const money = (minor: number) => formatMoney(minor, 'KWD', { locale: 'en-US' });
    expect(priceSamples(plan, charmed)).toEqual([
      {
        id: 'rice',
        name: 'Product rice',
        before: money(12_990),
        after: money(11_990),
      },
    ]);
    const summary = summarizePlan(plan, 'lower-percent', products);
    expect(summary.headline).toBe('Changes 1 of 3 selected products.');
    expect(summary.notes).toEqual([
      '2 products stay at the same price.',
      'The charm ending rounds them back to the same printed price.',
    ]);
  });

  it('leads with a product the charm ending carried past the asked change', () => {
    const charmed: Settings = { ...KWD, charmEnding: '0.99' };
    const products = [
      item('a', { price: 12_500 }),
      item('b', { price: 24_000 }),
      item('c', { price: 36_000 }),
      item('tea', { price: 1250 }),
    ];
    const plan = planBulkPricing(
      products,
      { kind: 'percent', direction: 'lower', percent: 10 },
      { settings: charmed, charm: true },
    );
    expect(plan.charmOvershoot).toBe(1);
    const samples = priceSamples(plan, charmed);
    expect(samples.map((sample) => sample.id)).toEqual(['tea', 'a', 'b']);
    expect(samples[0]!.after).toContain('0.990');
  });
});

describe('summarizePlan', () => {
  const plan = (
    products: Product[],
    adjustment: Parameters<typeof planBulkPricing>[1],
  ): BulkPricingPlan => planBulkPricing(products, adjustment, { settings: EGP });

  it('headlines how many selected products change', () => {
    const lower = {
      kind: 'percent',
      direction: 'lower',
      percent: 10,
    } as const;
    expect(summarizePlan(plan([item('a'), item('b')], lower), 'lower-percent', []).headline).toBe(
      'Changes all 2 selected products.',
    );
    expect(summarizePlan(plan([item('a')], lower), 'lower-percent', []).headline).toBe(
      'Changes the selected product.',
    );
    expect(
      summarizePlan(plan([item('a'), item('b', { price: 0 })], lower), 'lower-percent', [])
        .headline,
    ).toBe('Changes 1 of 2 selected products.');
    expect(
      summarizePlan(plan([item('a'), item('b')], { kind: 'revert' }), 'revert', []).headline,
    ).toBe('None of the 2 selected products change.');
  });

  it('explains skipped, unchanged and risky products', () => {
    const products = [
      item('a', { price: 0 }),
      item('b', { price: 0 }),
      item('c', { price: 100 }),
      item('d', { price: 5 }),
      item('e', {
        price: 950,
        oldPrice: 1000,
        multiBuy: { qty: 2, price: 1500 },
      }),
    ];
    const summary = summarizePlan(
      plan(products, { kind: 'amount', direction: 'raise', amount: 100 }),
      'raise-amount',
      products,
    );
    expect(summary.skipped).toEqual(['2 products have no price to change.']);
    expect(summary.notes).toEqual(['Multi-buy deals are not changed.']);
    expect(summary.warnings).toEqual(['1 product would cost at least its was price.']);

    const lowered = summarizePlan(
      plan(products, { kind: 'amount', direction: 'lower', amount: 100 }),
      'lower-amount',
      [],
    );
    expect(lowered.skipped).toEqual([
      '2 products have no price to change.',
      '2 prices would drop to zero or below.',
    ]);
  });

  it('warns that a sale would raise a deeply discounted price', () => {
    const products = [item('clearance', { price: 200, oldPrice: 800 }), item('rice')];
    const summary = summarizePlan(
      plan(products, {
        kind: 'startSale',
        discount: { by: 'percent', percent: 10 },
        keepWasPrice: true,
      }),
      'start-sale',
      products,
    );
    expect(summary.headline).toBe('Changes 1 of 2 selected products.');
    expect(summary.skipped).toEqual(["1 sale price would land above today's price."]);
  });

  it('warns when the charm ending moves a price far past the asked change', () => {
    const charmed: Settings = { ...KWD, charmEnding: '0.99' };
    const products = [item('tea', { price: 1250 }), item('dates', { price: 12_500 })];
    const summary = summarizePlan(
      planBulkPricing(
        products,
        { kind: 'percent', direction: 'lower', percent: 10 },
        { settings: charmed, charm: true },
      ),
      'lower-percent',
      products,
    );
    expect(summary.warnings).toEqual([
      '1 price moves more than twice as far as asked, to reach the charm ending.',
    ]);
  });

  it('says which products already carry the offer end date', () => {
    const products = [
      item('a', { validUntil: '2026-10-31' }),
      item('b', { multiBuy: { qty: 2, price: 1500 } }),
    ];
    const summary = summarizePlan(
      plan(products, { kind: 'setDates', validUntil: '2026-10-31' }),
      'set-dates',
      products,
    );
    expect(summary.headline).toBe('Changes 1 of 2 selected products.');
    expect(summary.notes).toEqual(['1 product already ends on that date.']);
  });

  it('says which products are not on sale', () => {
    const summary = summarizePlan(
      plan([item('a'), item('b', { oldPrice: 1500 })], { kind: 'endSale' }),
      'end-sale',
      [],
    );
    expect(summary.notes).toEqual(['1 product is not on sale.']);
    const stays = summarizePlan(
      plan([item('a'), item('b')], { kind: 'set', price: 1000 }),
      'set',
      [],
    );
    expect(stays.notes).toEqual(['2 products stay at the same price.']);
  });
});

describe('adjustNotice', () => {
  it('names what the undo notice undoes', () => {
    const one = { updates: [item('a')], skipped: 0 };
    const many = { updates: [item('a'), item('b')], skipped: 3 };
    expect(adjustNotice('lower-percent', one)).toBe('Changed 1 price.');
    expect(adjustNotice('set', many)).toBe('Changed 2 prices. Skipped 3.');
    expect(adjustNotice('start-sale', many)).toBe('Started a sale on 2 products. Skipped 3.');
    expect(adjustNotice('end-sale', one)).toBe('Ended the sale on 1 product.');
    expect(adjustNotice('set-dates', one)).toBe('Set the offer end date on 1 product.');
    expect(adjustNotice('revert', many)).toBe('Restored 2 was prices. Skipped 3.');
  });
});

describe('charmLabel and pastDateWarning', () => {
  it("names the project's charm ending", () => {
    expect(charmLabel('0.99')).toBe('Round to .99 endings');
    expect(charmLabel('0.00')).toBe('Round to whole amounts');
    expect(charmLabel('none')).toBe('Round to a charm ending');
  });

  it('warns about end dates that have passed', () => {
    expect(pastDateWarning('2026-09-14', '2026-09-15')).toMatch(/passed/);
    expect(pastDateWarning('2026-09-15', '2026-09-15')).toBeNull();
    expect(pastDateWarning('', '2026-09-15')).toBeNull();
  });
});
