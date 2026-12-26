import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import type { Product, ShowWhen } from '../../lib/types';
import { ShowWhenBadge, ShowWhenSection, commonShowWhen, ruleForChoice } from './ShowWhenSection';

const product: Product = { id: 'p1', name: 'Green tea', price: 500 };
const noop = () => {};

const section = (
  rules: Array<ShowWhen | undefined>,
  options: { product?: Product | null | undefined; offCount?: number | undefined } = {},
) =>
  renderToStaticMarkup(
    createElement(ShowWhenSection, {
      rules,
      product: options.product ?? null,
      offCount: options.offCount,
      onChange: noop,
    }),
  );
const note = (markup: string) => /<p class="inspector__note"[^>]*>([^<]*)<\/p>/.exec(markup)?.[1];

describe('ruleForChoice', () => {
  it('maps each choice to a rule', () => {
    expect(ruleForChoice('always', { when: 'onSale' })).toBeNull();
    expect(ruleForChoice('onSale', null)).toEqual({ when: 'onSale' });
    expect(ruleForChoice('has', null)).toEqual({
      when: 'has',
      field: 'oldPrice',
    });
  });

  it('keeps the chosen field when switching between has and lacks', () => {
    expect(ruleForChoice('lacks', { when: 'has', field: 'sku' })).toEqual({
      when: 'lacks',
      field: 'sku',
    });
  });
});

describe('commonShowWhen', () => {
  it('returns the shared rule, null for none, or mixed', () => {
    expect(commonShowWhen([undefined, undefined])).toBeNull();
    expect(
      commonShowWhen([
        { when: 'has', field: 'brand' },
        { when: 'has', field: 'brand' },
      ]),
    ).toEqual({ when: 'has', field: 'brand' });
    expect(
      commonShowWhen([
        { when: 'has', field: 'brand' },
        { when: 'has', field: 'sku' },
      ]),
    ).toBe('mixed');
    expect(commonShowWhen([{ when: 'onSale' }, undefined])).toBe('mixed');
  });
});

describe('ShowWhenSection', () => {
  it('offers the kinds with Always selected and no field picker by default', () => {
    const markup = section([undefined]);
    expect(markup).toContain('Show only when…');
    expect(markup).toMatch(/<option value="always" selected="">Always<\/option>/);
    expect(markup).toContain('Product is on sale');
    expect(markup).not.toContain('>Field<');
  });

  it('shows the field picker for has and lacks rules', () => {
    const markup = section([{ when: 'lacks', field: 'barcode' }]);
    expect(markup).toMatch(/<option value="lacks" selected="">/);
    expect(markup).toMatch(/<option value="barcode" selected="">Barcode/);
  });

  it('explains how the rule applies to the bound product', () => {
    const rule: ShowWhen = { when: 'onSale' };
    expect(section([rule])).toContain('Unlinked designs show every element.');
    expect(note(section([rule], { product, offCount: 1 }))).toBe(
      'Not printed for Green tea. It stays ghosted on the canvas while you edit.',
    );
    expect(note(section([rule], { product, offCount: 0 }))).toBe('Printed for Green tea.');
  });

  it('says a multi-selection sharing a failing rule is not printed', () => {
    const rule: ShowWhen = { when: 'onSale' };
    expect(note(section([rule, rule], { product, offCount: 2 }))).toBe(
      'Not printed for Green tea. They stay ghosted on the canvas while you edit.',
    );
    expect(note(section([rule, rule, rule], { product, offCount: 2 }))).toBe(
      '2 of 3 not printed for Green tea.',
    );
    expect(note(section([rule, rule], { product }))).toBe('Printed for Green tea.');
  });

  it('counts dropped elements in a selection with different rules', () => {
    const rules: ShowWhen[] = [{ when: 'onSale' }, { when: 'has', field: 'brand' }];
    expect(note(section(rules, { product, offCount: 1 }))).toBe(
      'The selected elements use different rules. 1 of 2 not printed for Green tea.',
    );
    expect(note(section(rules, { product, offCount: 2 }))).toBe(
      'The selected elements use different rules. None are printed for Green tea.',
    );
    expect(note(section(rules, { product }))).toBe('The selected elements use different rules.');
  });

  it('shows a disabled mixed choice for disagreeing selections', () => {
    const markup = section([{ when: 'onSale' }, undefined]);
    expect(markup).toMatch(/<option value="mixed" disabled="" selected="">Mixed<\/option>/);
  });
});

describe('ShowWhenBadge', () => {
  it('labels the rule and flags when the product drops the element', () => {
    const on = renderToStaticMarkup(
      createElement(ShowWhenBadge, {
        rule: { when: 'has', field: 'oldPrice' },
        off: false,
      }),
    );
    expect(on).toContain('Has was price');
    expect(on).not.toContain('is-off');

    const off = renderToStaticMarkup(
      createElement(ShowWhenBadge, { rule: { when: 'onSale' }, off: true }),
    );
    expect(off).toContain('inspector-rule-badge is-off');
    expect(off).toContain('not printed for this product');
  });
});
