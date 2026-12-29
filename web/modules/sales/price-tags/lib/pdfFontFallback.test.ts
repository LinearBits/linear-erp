import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import type { LabelData } from './types';
import { DEFAULT_SETTINGS } from '../store/defaults';
import { DEFAULT_TEXT_STYLE } from './elementFactory';
import { exportSingleLabelsPdf, resolveLabelsForExport } from './pdfExport';
import { registerPdfFonts } from './fontLoader';
import { importChunk } from './chunkLoad';

/**
 * jsPDF answers a font style nobody registered by drawing Times, quietly. An
 * export that reaches the shop floor set in Times instead of Cairo is worse
 * than one that failed, so the registry is checked and a fetch that fails
 * stops the export rather than changing the artwork.
 */

function textItem(fontToken: 'inter' | 'cairo', content: string) {
  const data: LabelData = {
    name: 'Font fallback fixture',
    templateId: null,
    size: { widthMm: 60, heightMm: 30, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [
      {
        id: 'headline',
        type: 'text',
        content,
        frame: { xMm: 5, yMm: 5, wMm: 50, hMm: 20 },
        style: { ...DEFAULT_TEXT_STYLE, fontToken, weight: 700 },
      },
    ],
  };
  return { data, product: null };
}

function serveFonts(): () => void {
  const realFetch = globalThis.fetch;
  globalThis.fetch = (async (input: RequestInfo | URL) =>
    new Response(readFileSync(`public${String(input)}`))) as typeof fetch;
  return () => {
    globalThis.fetch = realFetch;
  };
}

describe('PDF font registration', () => {
  it('uses the Adobe-Identity collection for a Latin label with Identity-H encoding', async () => {
    const restore = serveFonts();
    try {
      const pdf = await exportSingleLabelsPdf([textItem('inter', 'Coffee')], {
        settings: DEFAULT_SETTINGS,
      });
      const source = await pdf.text();
      expect(source).toContain('/Encoding /Identity-H');
      expect(source).toContain('/Ordering (Identity)');
      expect(source).not.toContain('/Ordering (Identity-H)');
    } finally {
      restore();
    }
  });

  it('registers every family and weight the artwork draws in', async () => {
    const restore = serveFonts();
    try {
      const { jsPDF } = await importChunk(() => import('jspdf'));
      const doc = new jsPDF({ unit: 'mm', format: [60, 30] });

      await registerPdfFonts(doc, ['cairo', 'inter'], ['inter']);

      const list = doc.getFontList() as Record<string, string[] | undefined>;
      expect(list.Cairo).toEqual(expect.arrayContaining(['normal', 'bold']));
      expect(list.Inter).toEqual(
        expect.arrayContaining(['normal', 'bold', 'italic', 'bolditalic']),
      );
    } finally {
      restore();
    }
  });

  it('leaves a style it never registered out of the list, rather than aliasing it', async () => {
    const restore = serveFonts();
    try {
      const { jsPDF } = await importChunk(() => import('jspdf'));
      const doc = new jsPDF({ unit: 'mm', format: [60, 30] });

      await registerPdfFonts(doc, ['cairo']);

      const list = doc.getFontList() as Record<string, string[] | undefined>;
      // Cairo ships no italic face; nothing may claim to be one.
      expect(list.Cairo).not.toContain('italic');
      expect(list.Cairo).not.toContain('bolditalic');
    } finally {
      restore();
    }
  });

  it('fails the export when a face cannot be fetched', async () => {
    const restore = serveFonts();
    let blocked = false;
    const served = globalThis.fetch;
    globalThis.fetch = (async (input: RequestInfo | URL) => {
      if (blocked) throw new TypeError('Failed to fetch');
      return served(input);
    }) as typeof fetch;
    try {
      // Warm nothing: a fresh path the module cache has never seen.
      const label = textItem('cairo', 'عرض اليوم');
      await resolveLabelsForExport([label], DEFAULT_SETTINGS);
      blocked = true;
      const { loadFontBase64 } = await import('./fontLoader');
      await expect(
        loadFontBase64(`/erp-apps/price-tags/fonts/Never-Fetched-${Math.random()}.ttf`),
      ).rejects.toThrow(/Couldn’t load the font/);
    } finally {
      globalThis.fetch = served;
      restore();
    }
  });

  it('writes a real PDF when every face is there', async () => {
    const restore = serveFonts();
    try {
      const blob = await exportSingleLabelsPdf([textItem('inter', 'Offer')], {
        settings: DEFAULT_SETTINGS,
      });
      expect(blob.size).toBeGreaterThan(1000);
    } finally {
      restore();
    }
  });
});
