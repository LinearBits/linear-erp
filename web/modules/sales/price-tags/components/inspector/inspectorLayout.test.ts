import { describe, expect, it } from 'vitest';
import { readStudioCss } from '../../test/studioCss';
import { QR_EC_OPTIONS } from '../../lib/qr';

const css = readStudioCss('src/modules/sales/price-tags/components/inspector/inspector.css');

/** The `fr` weights of a class's `grid-template-columns`, in order. */
function columnWeights(className: string): number[] {
  const body = css.match(new RegExp(`\\.${className}\\s*{([^}]*)}`))?.[1] ?? '';
  const template = body.match(/grid-template-columns:\s*([^;]+);/)?.[1] ?? '';
  return [...template.matchAll(/([\d.]+)fr/g)].map(([, weight]) => Number(weight));
}

/**
 * Measured in Chrome at the default 1440 x 900 layout: the inspector's
 * two-column grid gives its columns 256px between them, a native select
 * spends 40px of that on its padding and arrow, and the widest error
 * correction option — “M — Medium (15%)”, the default — draws 111px of text.
 */
const GRID_COLUMNS_PX = 256;
const SELECT_CHROME_PX = 40;
const WIDEST_OPTION_PX = 111;

describe('inspector-grid--wide-first', () => {
  // Re-measure the width budget below if these option labels ever change.
  it('still offers the options the column width was measured against', () => {
    expect(QR_EC_OPTIONS.map((option) => `${option.id} — ${option.name}`)).toEqual([
      'L — Low (7%)',
      'M — Medium (15%)',
      'Q — Quartile (25%)',
      'H — High (30%)',
    ]);
  });

  it('leaves the select room for that option instead of clipping it', () => {
    const weights = columnWeights('inspector-grid--wide-first');
    expect(weights).toHaveLength(2);
    const total = weights[0]! + weights[1]!;
    const select = (GRID_COLUMNS_PX * weights[0]!) / total;
    // 1.4fr gave the select 109px of text room for a 111px option: half of
    // the closing bracket of “M — Medium (15%)” was sliced off.
    expect(select - SELECT_CHROME_PX).toBeGreaterThanOrEqual(WIDEST_OPTION_PX);
    // The Margin number field beside it still needs its stepper and unit.
    expect(GRID_COLUMNS_PX - select).toBeGreaterThanOrEqual(90);
  });
});

describe('inspector-grid--wide-first in narrow panels', () => {
  /** `@media` blocks of a sheet whose condition matches, joined. */
  const mediaBodies = (sheet: string, condition: string) =>
    [...sheet.matchAll(/@media ([^{]+){((?:[^{}]|{[^{}]*})*)}/g)]
      .filter(([, when]) => when!.trim() === condition)
      .map(([, , body]) => body)
      .join('\n');

  /**
   * Measured in Chrome: at 1100 px and below the right panel shrinks to
   * 260 px and the grid to 227 px, and the phone drawers set field text in
   * 16 px, where the widest option draws 148 px.
   */
  const NARROW_GRID_PX = 227;

  it('stacks at the breakpoint where the side panel narrows', () => {
    const styles = readStudioCss('src/modules/sales/price-tags/styles/styles.css');
    expect(mediaBodies(styles, '(max-width: 1100px)')).toMatch(
      /\.editor__panel--right\s*{\s*width:\s*260px;/,
    );
    // Side by side, the select would clip the default option there.
    const weights = columnWeights('inspector-grid--wide-first');
    const select = (NARROW_GRID_PX * weights[0]!) / (weights[0]! + weights[1]!);
    expect(select - SELECT_CHROME_PX).toBeLessThan(WIDEST_OPTION_PX);
    expect(mediaBodies(css, '(max-width: 1100px)')).toMatch(
      /\.inspector-grid--wide-first\s*{\s*grid-template-columns:\s*minmax\(0, 1fr\);\s*}/,
    );
  });
});
