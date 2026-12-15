import { afterEach, describe, expect, it, vi } from 'vitest';
import type { FontToken, ResolvedLabel } from '../types';
import { cssFontFileFor, getFont } from './fonts';
import { fontFaceCss } from './fontLoader';

function labelUsing(...tokens: FontToken[]): ResolvedLabel {
  return {
    widthMm: 60,
    heightMm: 40,
    background: { fill: '#ffffff' },
    warnings: [],
    primitives: tokens.map((fontToken, index) => ({
      kind: 'text',
      elementId: `t${index}`,
      frame: { xMm: 0, yMm: 0, wMm: 60, hMm: 10 },
      lines: [{ runs: [{ text: 'Offer' }] }],
      fontToken,
      weight: 400,
      italic: false,
      sizePt: 12,
      lineHeight: 1.2,
      color: '#111418',
      align: 'start',
      valign: 'top',
      letterSpacing: 0,
      rtl: false,
      underline: false,
      opacity: 1,
    })),
  } as unknown as ResolvedLabel;
}

/** Serves every font file except the ones whose path is listed. */
function stubFetch(missing: readonly string[]): void {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: string) => {
      if (missing.includes(input)) throw new TypeError('Failed to fetch');
      return {
        ok: true,
        arrayBuffer: async () => new Uint8Array([0, 1, 2, 3]).buffer,
      };
    }),
  );
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('fontFaceCss', () => {
  it('embeds the faces it can fetch', async () => {
    stubFetch([]);
    const css = await fontFaceCss([labelUsing('inter')]);
    expect(css).toContain(`font-family:'${getFont('inter').cssFamily}'`);
  });

  it('degrades to the fallback stack when a face will not load', async () => {
    const oswald = cssFontFileFor('oswald', 400, false);
    expect(oswald).not.toBeNull();
    stubFetch([oswald?.ttf ?? '']);

    // One unreachable font used to reject, losing the whole export; the
    // family falls back to its cssStack in the SVG instead.
    const css = await fontFaceCss([labelUsing('oswald', 'inter')]);
    expect(css).not.toContain(`font-family:'${getFont('oswald').cssFamily}'`);
    expect(css).toContain(`font-family:'${getFont('inter').cssFamily}'`);
    expect(getFont('oswald').cssStack).toMatch(/sans-serif/);
  });

  it('returns empty CSS rather than throwing when no face loads', async () => {
    stubFetch([cssFontFileFor('archivo', 400, false)?.ttf ?? '']);
    await expect(fontFaceCss([labelUsing('archivo')])).resolves.toBe('');
  });
});
