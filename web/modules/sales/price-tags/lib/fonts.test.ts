import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import type { FontToken } from './types';
import { existsSync, readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { readStudioCss } from '../test/studioCss';
import {
  FONT_OPTIONS,
  cssFontFileFor,
  fontFileFor,
  getFont,
  pdfFontFileFor,
  pdfFontFiles,
} from './fonts';

const MODULE_DIR = fileURLToPath(new URL('../', import.meta.url));
const require = createRequire(
  new URL('../../../../../../linear-bits/web/package.json', import.meta.url),
);

/** An npm file wherever the workspace hoisted it. */
function packageFile(path: string): string {
  const [scope, name, ...rest] = path.split('/');
  const root = require.resolve(`${scope}/${name}/package.json`).replace(/package\.json$/, '');
  return `${root}${rest.join('/')}`;
}

describe('cssFontFileFor', () => {
  it('returns the upright face for every family and weight', () => {
    for (const token of FONT_OPTIONS) {
      for (const weight of [400, 700] as const) {
        const file = cssFontFileFor(token, weight, false);
        expect(file, `${token} ${weight}`).not.toBeNull();
        expect(file?.italic).toBe(false);
        expect(file).toEqual(fontFileFor(token, weight));
      }
    }
  });

  it('returns a real italic face only where the family ships one', () => {
    expect(cssFontFileFor('inter', 400, true)?.ttf).toBe(
      '/erp-apps/price-tags/fonts/Inter-Italic.ttf',
    );
    expect(cssFontFileFor('inter', 700, true)?.ttf).toBe(
      '/erp-apps/price-tags/fonts/Inter-BoldItalic.ttf',
    );
    for (const token of ['oswald', 'archivo', 'cairo'] as FontToken[]) {
      expect(cssFontFileFor(token, 400, true), token).toBeNull();
    }
  });

  it('never hands back an upright face when asked for italic', () => {
    for (const token of FONT_OPTIONS) {
      const italic = cssFontFileFor(token, 400, true);
      if (italic) expect(italic.italic).toBe(true);
    }
  });

  it('keeps the screen family aligned with the registry', () => {
    const inter = getFont('inter');
    expect(inter.files.some((file) => file.italic)).toBe(true);
    expect(getFont('oswald').files.some((file) => file.italic)).toBe(false);
  });
});

describe('pdfFontFiles', () => {
  it("embeds Cairo's own glyphs for Arabic, with the generated cmap", () => {
    const cairo = pdfFontFiles('cairo');
    expect(cairo.map((file) => file.ttf)).toEqual([
      '/erp-apps/price-tags/fonts/Cairo-Regular-PDF.ttf',
      '/erp-apps/price-tags/fonts/Cairo-Bold-PDF.ttf',
    ]);
    expect(getFont('cairo').pdfFamily).toBe('Cairo');
    for (const token of FONT_OPTIONS) {
      for (const file of pdfFontFiles(token)) {
        expect(existsSync(`public${file.ttf}`), file.ttf).toBe(true);
        expect(file.ttf).not.toContain('Amiri');
      }
    }
  });

  it('has no italic Cairo, so PDF export shears the upright face', () => {
    expect(pdfFontFileFor('cairo', 400, true)).toBeNull();
    expect(pdfFontFileFor('cairo', 700, true)).toBeNull();
    expect(pdfFontFileFor('cairo', 700, false)?.ttf).toBe(
      '/erp-apps/price-tags/fonts/Cairo-Bold-PDF.ttf',
    );
  });
});

describe('fontFaces.css', () => {
  it('pins Archivo Black to the line metrics exports lay text out with', () => {
    const archivo = getFont('archivo');
    const face =
      readStudioCss(`${MODULE_DIR}/styles/fontFaces.css`).match(
        /@font-face\s*{[^}]*"Archivo Black"[^}]*}/,
      )?.[0] ?? '';
    const percent = (property: string) =>
      Number(face.match(new RegExp(`${property}:\\s*([\\d.]+)%`))?.[1]);
    expect(face).toContain(`font-family: "${archivo.cssFamily}"`);
    expect(percent('ascent-override') / 100).toBeCloseTo(archivo.ascent, 6);
    expect(percent('descent-override') / 100).toBeCloseTo(archivo.descent, 6);
    expect(percent('line-gap-override')).toBe(0);
    const files = [...face.matchAll(/url\("([^"]+)"\)/g)].map((match) => match[1]);
    expect(files).toHaveLength(2);
    for (const file of files) {
      expect(existsSync(packageFile(file!)), file).toBe(true);
    }
  });
});

describe('editor font faces', () => {
  interface Face {
    family: string;
    style: string;
    weights: [number, number];
    ranges: Array<[number, number]> | null;
  }

  function editorFaces(): Face[] {
    const entry = readFileSync(`${MODULE_DIR}/frame/base.ts`, 'utf8');
    const sheets = [...entry.matchAll(/^import ["']([^"']+\.css)["'];$/gm)]
      .map(([, path]) =>
        path!.startsWith('../')
          ? `${MODULE_DIR}/${path!.slice(3)}`
          : path!.startsWith('./')
            ? `${MODULE_DIR}/frame/${path!.slice(2)}`
            : packageFile(path!),
      )
      .filter(
        (path) =>
          path !== `${MODULE_DIR}/styles/styles.css` && path !== `${MODULE_DIR}/frame/frame.css`,
      );
    return sheets.flatMap((sheet) =>
      [...readStudioCss(sheet).matchAll(/@font-face\s*{([^}]*)}/g)].map(([, body]) => {
        const descriptor = (name: string) =>
          body!.match(new RegExp(`${name}:\\s*([^;]+);`))?.[1]!.trim();
        const [low, high = low] = (descriptor('font-weight') ?? '400').split(/\s+/).map(Number);
        const range = descriptor('unicode-range');
        return {
          family: (descriptor('font-family') ?? '').replace(/['"]/g, ''),
          style: descriptor('font-style') ?? 'normal',
          weights: [low, high] as [number, number],
          ranges: range
            ? range.split(',').map((part) => {
                const [from, to = from] = part
                  .trim()
                  .replace(/^U\+/i, '')
                  .split('-')
                  .map((hex) => parseInt(hex, 16));
                return [from, to] as [number, number];
              })
            : null,
        };
      }),
    );
  }

  function facesFor(token: FontToken, weight: number, italic: boolean) {
    return editorFaces().filter(
      (face) =>
        face.family === getFont(token).cssFamily &&
        face.style === (italic ? 'italic' : 'normal') &&
        face.weights[0] <= weight &&
        weight <= face.weights[1],
    );
  }

  it('declares a real face for every weight the exports embed, so the canvas never synthesises bold', () => {
    for (const token of FONT_OPTIONS) {
      for (const file of getFont(token).files) {
        expect(
          facesFor(token, file.weight, file.italic).length,
          `${token} ${file.weight}${file.italic ? ' italic' : ''}`,
        ).toBeGreaterThan(0);
      }
    }
  });

  it('covers the Latin Extended letters the embedded export fonts draw', () => {
    const covers = (faces: Face[], character: string) =>
      faces.some((face) => {
        const code = character.codePointAt(0) ?? 0;
        return face.ranges?.some(([from, to]) => from <= code && code <= to);
      });
    for (const token of FONT_OPTIONS) {
      for (const file of getFont(token).files) {
        const faces = facesFor(token, file.weight, file.italic);
        const name = `${token} ${file.weight}${file.italic ? ' italic' : ''}`;
        // A face without a unicode-range claims every character it lacks.
        expect(
          faces.every((face) => face.ranges !== null),
          name,
        ).toBe(true);
        for (const character of ['A', 'ł', 'Ş', 'ő']) {
          expect(covers(faces, character), `${name} ${character}`).toBe(true);
        }
        if (getFont(token).supportsArabic) {
          expect(covers(faces, 'ب'), name).toBe(true);
        }
      }
    }
  });
});
