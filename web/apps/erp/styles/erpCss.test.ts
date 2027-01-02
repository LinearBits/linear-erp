import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

function readCssBundle(filePath: string): string {
  return readFileSync(filePath, 'utf8').replace(
    /@import\s+['"](\.[^'"]+)['"]\s*;/g,
    (_, rel: string) => readCssBundle(resolve(dirname(filePath), rel)),
  );
}

const css = readCssBundle(fileURLToPath(new URL('./erp.css', import.meta.url))).replace(
  /\/\*[\s\S]*?\*\//g,
  '',
);

/** Every declaration block whose selector list names `selector` exactly. */
function blocksFor(selector: string, source = css): string[] {
  const blocks: string[] = [];
  for (const match of source.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    const selectors = match[1]!.split(',').map((part) => part.trim().replace(/\s+/g, ' '));
    if (selectors.includes(selector)) blocks.push(match[2]!);
  }
  return blocks;
}

describe('erp.css', () => {
  it('keeps grouped app cards and launcher matches in two columns with monochrome card art', () => {
    const cards = readCssBundle(
      fileURLToPath(new URL('../components/AppCard.css', import.meta.url)),
    );
    for (const selector of ['.erp-app-groups', '.erp-app-deck.erp-launcher__matches']) {
      expect(blocksFor(selector, cards).join()).toContain(
        'grid-template-columns: repeat(2, minmax(0, 1fr))',
      );
    }
    expect(blocksFor('.erp-app-deck', cards).join()).toContain('grid-template-columns: subgrid');
    expect(blocksFor('.erp-app-card .erp-app-art', cards).join()).toContain('filter: grayscale(1)');
    expect(blocksFor('.erp-app-art', cards).join()).not.toContain('grayscale');
  });

  it('shares compact table and form rules across ERP routes, admin, sheets and modal portals', () => {
    const density = readCssBundle(fileURLToPath(new URL('./erp-density.css', import.meta.url)));
    const admin = readCssBundle(
      fileURLToPath(new URL('../../../erpPlatform/console.css', import.meta.url)),
    );
    for (const entry of [
      readCssBundle(fileURLToPath(new URL('./erp.css', import.meta.url))),
      admin,
    ]) {
      expect(entry).toContain(density);
    }
    for (const scope of [
      '.erp-view',
      '.erp-platform',
      '.erp-overlay',
      '.erp-dialog',
      "[data-slot='sectioned-dialog-overlay']",
      "[role='alertdialog']",
    ]) {
      expect(density).toContain(scope);
    }
    expect(density).toContain(':root:has(.erp-view, .erp-platform)');
    expect(density).toContain('padding: var(--erp-cell-y) var(--erp-cell-x)');
    expect(density).toContain('row-gap: var(--erp-form-gap)');
    expect(density).toContain('max(0.75rem, 12px)');
    expect(density).toContain('--erp-touch-target: max(2.75rem, 44px)');
  });

  it('keeps widget values and padding compact across ERP densities', () => {
    const root = blocksFor(':root').join();
    expect(root).toContain('--erp-widget-value-size: 1.125rem');
    expect(root).toContain('--erp-widget-padding: 0.3125rem 0.5rem');
    for (const selector of ['.erp-stat', '.erp-overview > *', '.erp-metric-strip > div']) {
      expect(blocksFor(selector).join()).toContain('padding: var(--erp-widget-padding)');
    }
    expect(blocksFor(".erp-app[data-density='comfortable']").join()).toContain(
      '--erp-widget-padding: 0.375rem 0.625rem',
    );
    expect(blocksFor(".erp-app[data-density='spacious']").join()).toContain(
      '--erp-widget-padding: 0.5rem 0.75rem',
    );
    const value = blocksFor('.erp-widget-value').join();
    expect(value).toContain('font-size: var(--erp-widget-value-size)');
    expect(value).toContain('font-weight: 500');
  });

  it('separates summary cards on every page, including loading and wrapped rows', () => {
    expect(blocksFor(':root').join()).toContain('--erp-widget-gap: clamp(0.5rem, 1cqi, 0.75rem)');
    for (const selector of ['.erp-kpis', '.erp-overview', '.erp-metric-strip']) {
      expect(blocksFor(selector).join()).toContain('gap: var(--erp-widget-gap)');
    }
    expect(css).toMatch(/\[role='status'\][^{]+> \.erp-stat[^{]+\{\s*gap: var\(--erp-widget-gap\)/);
    expect(css).not.toMatch(/\.erp-kpis[^{]*\{[^}]*\bgap:\s*(?:0|1px)\s*;/);
    expect(blocksFor('.erp-kpis > .erp-stat').join()).not.toMatch(/border(?:-radius)?:\s*0;/);
  });

  it.each([
    ['../components/overviewLinks.css', '.erp-overview-links'],
    ['../../../erpPlatform/console.css', '.erp-platform-figures'],
    [
      '../../../modules/sales/price-tags/dashboard/dashboard-workspace.css',
      '.erp-price-tags .dash-stats',
    ],
  ])('keeps %s on the shared widget spacing scale', (file, selector) => {
    const styles = readCssBundle(fileURLToPath(new URL(file, import.meta.url)));
    const row = styles.split(`${selector} {`)[1]?.split('}')[0];
    expect(row).toContain('gap: var(--erp-widget-gap');
  });

  it('sizes module figures within their own row and keeps the compact and regular cards together', () => {
    expect(css).toContain('.erp-page[data-erp-module-home]');
    expect(css).toContain('& .erp-studio-statbar {');
    expect(css).toContain('container: erp-figures / inline-size');
    expect(css).toContain('@container erp-figures (width < 18rem)');
    expect(css).toMatch(
      /@container erp-figures \(min-width: 57rem\)\s*\{\s*--columns: var\(--large-columns, 6\)/,
    );
    expect(css).toMatch(/@container erp-figures \(min-width: 78rem\)\s*\{\s*--columns: 8/);
  });

  it('includes neutral metrics and preserves semantic status colors', () => {
    expect(css).toContain(
      "& [data-erp-hue]:not([data-tone='good'], [data-tone='warn'], [data-tone='bad'])",
    );
  });

  it.each([
    ['green', ['emerald', 'teal', 'lime', 'rose']],
    ['blue', ['indigo', 'sky', 'cyan', 'slate']],
    ['yellow', ['amber', 'orange', 'violet', 'fuchsia']],
  ] as const)('maps ERP category accents to %s in both themes', (color, hues) => {
    const token = `--erp-${color}-ink`;
    expect(css.split(`${token}:`)).toHaveLength(3);
    for (const hue of hues) {
      const rules = blocksFor(`&[data-erp-hue='${hue}']`);
      expect(rules.join()).toContain(`--eh-ink: var(${token})`);
    }
  });

  it.each([
    '.app-context-tabs__icon',
    '.app-context__chip',
    '.app-context:has(.app-context__crumb) .app-context__chip',
    '.erp-public-nav__icon',
  ])('keeps %s visible in compact headers', (selector) => {
    expect(blocksFor(selector).join()).not.toMatch(/display:\s*none/);
  });

  it('keeps small text readable on pages and in side panels', () => {
    for (const selector of ['.erp-app[data-density]', ':root .erp-overlay']) {
      expect(blocksFor(selector).join()).toContain('--fs-xs: max(0.75rem, 12px)');
    }
    expect(css).toMatch(
      /:where\(\.erp-app, \.erp-overlay\) \.text-xs \{\s*font-size: max\(0\.75rem, 12px\)/,
    );
  });

  it('draws the keyboard-cursor bar on the start edge in either direction', () => {
    expect(blocksFor(".erp-table tr[data-active='true']").join()).toContain('inset 3px 0 0');
    expect(blocksFor("[dir='rtl'] .erp-table tr[data-active='true']").join()).toContain(
      'inset -3px 0 0',
    );
  });

  it('draws the cursor bar on a custom list row too', () => {
    expect(blocksFor(".erp-cursor-row[data-active='true']").join()).toContain('inset 3px 0 0');
    expect(blocksFor("[dir='rtl'] .erp-cursor-row[data-active='true']").join()).toContain(
      'inset -3px 0 0',
    );
  });

  it('keeps a focused cursor row’s focus ring beside its bar', () => {
    for (const selector of [
      ".erp-cursor-row[data-active='true']",
      ".erp-cursor-row[data-active='true']:focus-visible",
      ".erp-table tr[data-active='true']:focus-visible",
    ]) {
      const shadow = blocksFor(selector).join();
      expect(shadow).toContain('var(--erp-cursor-bar)');
      expect(shadow).toContain('var(--tw-ring-shadow, 0 0 #0000)');
      expect(shadow).toContain('var(--tw-ring-offset-shadow, 0 0 #0000)');
    }
    expect(css).not.toMatch(/box-shadow: inset -?3px 0 0 var\(--eh\);/);
  });

  it('rings a focus landing that is no control of its own', () => {
    const ring = blocksFor(
      "[data-erp-landing]:focus-visible:not([class*='focus-visible:ring'])",
    ).join();
    expect(ring).toContain('outline: 2px solid');
    expect(ring).toContain('var(--accent)');
  });

  it('leaves a landing that draws its own focus ring to that ring alone', () => {
    expect(blocksFor('[data-erp-landing]:focus-visible')).toEqual([]);
    expect(css).toContain("[data-erp-landing]:focus-visible:not([class*='focus-visible:ring'])");
  });

  it('is never wrapped in a cascade layer, so its rules meet utilities on specificity', () => {
    expect(css).not.toMatch(/@layer\b/);
  });

  it('offers a dialog backdrop like the sheet one', () => {
    const block = blocksFor('.erp-backdrop').join();
    expect(block).toContain('color-mix(in srgb, var(--bg) 70%, transparent)');
    expect(block).toContain('backdrop-filter');
  });

  it('keeps long stage names and keyboard focus inside the clipped status pipeline', () => {
    const step = blocksFor('.erp-pipeline__step').join();
    expect(step).toContain('max-inline-size: 100%');
    expect(step).toContain('overflow-wrap: anywhere');
    expect(blocksFor('button.erp-pipeline__step:focus-visible').join()).toContain(
      'outline-offset: -2px',
    );
  });

  it('starts columns at sm, md, lg, or xl', () => {
    expect(css).toMatch(
      /@media \(min-width: 640px\) \{\s*:where\(\.erp-columns\[data-from='sm'\]\)/,
    );
    expect(css).toMatch(
      /@media \(min-width: 1024px\) \{\s*:where\(\.erp-columns:not\(\[data-from='xl'\]\)\)/,
    );
    expect(css).toMatch(
      /@media \(min-width: 1280px\) \{\s*:where\(\.erp-columns\[data-from='xl'\]\)/,
    );
  });

  it('stacks a nested sticky bar below the page bar', () => {
    expect(css).toMatch(
      /\.erp-toolbar--sticky-lg\[data-sticky='below'\]\) \{\s*top: var\(--erp-sticky-offset, 0px\);/,
    );
  });

  it('drops the rule above a flush section that opens an inspector', () => {
    expect(blocksFor('.erp-split__aside > header + .erp-section--flush').join()).toContain(
      'border-top-width: 0',
    );
  });

  describe('print', () => {
    const print = css.slice(css.indexOf('@media print'));

    it('prints a toolbar of report parameters, without its buttons and search', () => {
      expect(print).toContain(".erp-toolbar:not(:has(.shared-field), [data-print='params'])");
      expect(print).not.toMatch(/\.erp-toolbar,/);
      expect(print).toMatch(
        /:where\(\.erp-toolbar\)\s*:where\(button, \[role='search'\]:not\(:has\(\.erp-search\)\), input\[type='search'\]\):not\(\s*\.erp-switch,\s*\.erp-segments > \[aria-pressed='true'\]\s*\) \{\s*display: none !important;/,
      );
    });

    it('reads the chosen segment and a switch state as text', () => {
      expect(print).toContain("content: attr(aria-label) ':\\a0'");
      expect(blocksFor(".erp-switch[aria-checked='true']::after").join()).toContain(
        "content: 'On'",
      );
      expect(blocksFor('.erp-switch::after').join()).toContain("content: 'Off'");
      expect(blocksFor('.erp-switch > span').join()).toContain('display: none');
    });

    it('strips parameter controls over their Tailwind utilities', () => {
      const blockAfter = (selector: string) =>
        print.slice(print.indexOf(selector)).match(/\{([^}]*)\}/)?.[1] ?? '';
      const field = blockAfter(':where(.erp-toolbar) :where(input, select) {');
      for (const rule of [
        'border: 0 !important',
        'padding: 0 !important',
        'background: none !important',
        'box-shadow: none !important',
      ]) {
        expect(field).toContain(rule);
      }
      const group = blockAfter(':where(.erp-toolbar) :where(.erp-segments, .erp-stepper) {');
      for (const rule of [
        'border: 0 !important',
        'padding: 0 !important',
        'background: none !important',
      ]) {
        expect(group).toContain(rule);
      }
      const toggle = blockAfter('\n  .erp-switch {');
      expect(toggle).toContain('border: 0 !important');
      expect(toggle).toContain('background: none !important');
    });

    it('wraps a board’s stages to the page width', () => {
      const board = blocksFor(':where(.erp-board)').join();
      expect(board).toContain('display: grid !important');
      expect(board).toContain('overflow: visible !important');
      expect(blocksFor(':where(.erp-board__col)').join()).toContain('width: auto !important');
      expect(blocksFor(':where(.erp-board__col > ul)').join()).toContain(
        'overflow: visible !important',
      );
      expect(blocksFor(':where(.erp-board__card)').join()).toContain('break-inside: avoid');
    });

    it('hides pagers, view toggles, fold chevrons, and inspector buttons', () => {
      for (const selector of [
        '.erp-view-toggle',
        '.erp-section__chevron',
        '.erp-split__aside > header button',
        ".erp-page__body nav:has(> button[aria-keyshortcuts='ArrowLeft'])",
        "[data-print='hide']",
      ]) {
        expect(print).toContain(selector);
      }
    });

    it('prints a search with text as a parameter, and keeps every other search off paper', () => {
      expect(
        blocksFor(".erp-search:not(.erp-toolbar[data-print='params'] .erp-search)").join(),
      ).toContain('display: none !important');
      expect(blocksFor(".erp-toolbar[data-print='params'] .erp-search > *").join()).toContain(
        'display: none !important',
      );
      expect(
        blocksFor(".erp-toolbar[data-print='params'] .erp-search[data-print-text]::before").join(),
      ).toContain('content: attr(data-print-text)');
    });

    it('names a period stepper among the parameters', () => {
      expect(
        blocksFor(':where(.erp-toolbar) .erp-stepper[data-print-label]::before').join(),
      ).toContain("content: attr(data-print-label) ':\\a0'");
    });

    it('gives the remaining columns the full width when one stays off paper', () => {
      expect(blocksFor(":where(.erp-columns:has(> [data-print='hide']))").join()).toContain(
        'grid-template-columns: minmax(0, 1fr) !important',
      );
    });

    it('gives the main area the full width when the inspector stays off paper', () => {
      expect(print).toMatch(
        /:where\(\.erp-split\[data-open='false'\], \.erp-split:has\(> \.erp-split__aside\[data-print='hide'\]\)\) \{\s*grid-template-columns: minmax\(0, 1fr\) !important;/,
      );
    });
  });
});
