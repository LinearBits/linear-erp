import { expect, it } from 'vitest';
import { readStudioCss } from './studioCss';

const root = 'src/modules/sales/price-tags/';
const styles = readStudioCss(root + 'styles/styles.css');

it('defines every corner radius used by products and their dialogs', () => {
  const products = readStudioCss(root + 'components/products/products.css');
  const radii = new Set([...products.matchAll(/var\((--radius[\w-]*)\)/g)].map((m) => m[1]));
  expect(radii.size).toBeGreaterThan(0);
  for (const radius of radii) expect(styles).toContain(`${radius}:`);
});

it('preserves a keyboard focus indicator when forced colors suppress shadows', () => {
  expect(styles).toMatch(
    /@media \(forced-colors: active\)\s*\{\s*:focus-visible\s*\{\s*outline: 2px solid Highlight/,
  );
});

it('keeps solid warning and destructive actions paired with their own text colors', () => {
  for (const [selector, tone] of [
    ['.label-node__warning', 'warn'],
    ['.button--danger.button--primary', 'bad'],
  ] as const) {
    const block = styles.split(`${selector} {`)[1]?.split('}')[0];
    expect(block).toContain(`background: var(--${tone})`);
    expect(block).toContain(`color: var(--${tone}-contrast)`);
  }
});
