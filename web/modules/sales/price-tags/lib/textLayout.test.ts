import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { brotliDecompressSync } from 'node:zlib';
import type { FontToken, ResolvedTextPrimitive, TextLine } from '../types';
import { FONTS } from './fonts';
import { baselineInLineBox, textBaselines } from './textLayout';
import { ptToMm } from './units';

const fontsourceRoot = createRequire(
  new URL('../../../../../../linear-bits-oss/web/package.json', import.meta.url),
)
  .resolve('@fontsource/inter/package.json')
  .replace(/inter\/package\.json$/, '');

const WOFF2_TAGS = ['cmap', 'head', 'hhea', 'hmtx', 'maxp', 'name', 'OS/2'];

/** head, hhea and OS/2 from a WOFF2 file, enough to read vertical metrics. */
function woff2Metrics(path: string) {
  const file = readFileSync(path);
  let offset = 48;
  const base128 = () => {
    let value = 0;
    for (let i = 0; i < 5; i += 1) {
      const byte = file[offset++];
      value = value * 128 + (byte! & 0x7f);
      if (!(byte! & 0x80)) break;
    }
    return value;
  };
  const directory: Array<{ tag: string; length: number }> = [];
  for (let i = file.readUInt16BE(12); i > 0; i -= 1) {
    const flags = file[offset++];
    const tag =
      (flags! & 0x3f) === 0x3f
        ? file.toString('latin1', offset, (offset += 4))
        : (WOFF2_TAGS[flags! & 0x3f] ?? `#${flags! & 0x3f}`);
    const length = base128();
    const version = flags! >> 6;
    // glyf (10) and loca (11) are transformed at version 0, every other at 1+.
    const index = flags! & 0x3f;
    const transformed = index === 10 || index === 11 ? version === 0 : version !== 0;
    directory.push({ tag, length: transformed ? base128() : length });
  }
  const data = brotliDecompressSync(file.subarray(offset, offset + file.readUInt32BE(20)));
  const tables = new Map<string, Buffer>();
  let cursor = 0;
  for (const { tag, length } of directory) {
    tables.set(tag, data.subarray(cursor, (cursor += length)));
  }
  const upm = tables.get('head')!.readUInt16BE(18);
  const hhea = tables.get('hhea')!;
  const os2 = tables.get('OS/2')!;
  return {
    hhea: [hhea.readInt16BE(4) / upm, -hhea.readInt16BE(6) / upm],
    typo: [os2.readInt16BE(68) / upm, -os2.readInt16BE(70) / upm],
  };
}

const SCREEN_FACES: Array<[FontToken, string]> = [
  ['inter', 'inter/files/inter-latin-400-normal.woff2'],
  ['inter', 'inter/files/inter-latin-700-italic.woff2'],
  ['archivo', 'archivo-black/files/archivo-black-latin-400-normal.woff2'],
  ['oswald', 'oswald/files/oswald-latin-700-normal.woff2'],
  ['cairo', 'cairo/files/cairo-latin-400-normal.woff2'],
  ['cairo', 'cairo/files/cairo-arabic-700-normal.woff2'],
];

describe('font vertical metrics', () => {
  it('match the faces the screen draws with', () => {
    for (const [token, face] of SCREEN_FACES) {
      const metrics = woff2Metrics(`${fontsourceRoot}${face}`);
      expect(FONTS[token].ascent).toBeCloseTo(metrics.hhea[0]!, 6);
      expect(FONTS[token].descent).toBeCloseTo(metrics.hhea[1]!, 6);
      // Typo metrics agree, so the result is the same whichever table is used.
      expect(metrics.typo).toEqual(metrics.hhea);
    }
  });
});

const run = (text: string, scale = 1) => ({ text, scale, riseP: 0 });
const line = (...runs: TextLine['runs']): TextLine => ({ runs, widthMm: 20 });

function block(
  overrides: Partial<ResolvedTextPrimitive>,
): Pick<ResolvedTextPrimitive, 'fontToken' | 'sizePt' | 'lineHeight' | 'lines' | 'valign'> {
  return {
    fontToken: 'inter',
    sizePt: 36,
    lineHeight: 1,
    valign: 'top',
    lines: [line(run('Hxgp'))],
    ...overrides,
  };
}

describe('baselineInLineBox', () => {
  it("centres the face's ascent and descent in the line box", () => {
    expect(baselineInLineBox('cairo', 10, 1)).toBeCloseTo(8.66, 9);
    expect(baselineInLineBox('oswald', 10, 1)).toBeCloseTo(9.52, 9);
    expect(baselineInLineBox('archivo', 10, 1.3)).toBeCloseTo(9.84, 9);
    expect(baselineInLineBox('inter', 10, 0.95)).toBeCloseTo(
      (10 * (0.95 + 1984 / 2048 - 494 / 2048)) / 2,
      9,
    );
  });
});

describe('textBaselines', () => {
  const em = ptToMm(36);

  it('aligns the block of lines to the top, middle or bottom', () => {
    const lh = 1.15;
    const above = baselineInLineBox('oswald', em, lh);
    const two = [line(run('One')), line(run('Two'))];
    const base = { fontToken: 'oswald' as const, lineHeight: lh, lines: two };
    expect(textBaselines(block({ ...base, valign: 'top' }), 10, 40)).toEqual([
      10 + above,
      10 + em * lh + above,
    ]);
    const middle = textBaselines(block({ ...base, valign: 'middle' }), 10, 40);
    expect(middle[0]).toBeCloseTo(10 + (40 - 2 * em * lh) / 2 + above, 9);
    const bottom = textBaselines(block({ ...base, valign: 'bottom' }), 10, 40);
    expect(bottom[1]).toBeCloseTo(50 - em * lh + above, 9);
  });

  it("keeps a blank line's full line box", () => {
    const lines = [line(run('Top')), line(run('')), line(run('End'))];
    const [top, , end] = textBaselines(block({ lines }), 0, 100);
    expect(end! - top!).toBeCloseTo(2 * em, 9);
  });

  it('shares a baseline across scaled runs and grows for a larger run', () => {
    const above = baselineInLineBox('cairo', em, 1);
    const cents = [line(run('12'), run('99', 0.5)), line(run('Next'))];
    const [first, second] = textBaselines(block({ fontToken: 'cairo', lines: cents }), 0, 100);
    expect(first).toBeCloseTo(above, 9);
    expect(second! - first!).toBeCloseTo(em, 9);

    const big = [line(run('1'), run('2', 1.5)), line(run('Next'))];
    const [bigFirst, bigSecond] = textBaselines(block({ fontToken: 'cairo', lines: big }), 0, 100);
    expect(bigFirst).toBeCloseTo(1.5 * above, 9);
    expect(bigSecond! - bigFirst!).toBeCloseTo(1.5 * (em - above) + above, 9);
  });
});
