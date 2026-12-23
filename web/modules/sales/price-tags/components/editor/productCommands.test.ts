import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';

// renderToStaticMarkup reads zustand's server snapshot, so the palette is fed
// the live store state directly; downloads are recorded instead of clicked.
const hoisted = vi.hoisted(() => ({
  state: null as unknown as ProjectState,
  downloads: [] as Array<{ text: string; name: string; type?: string | undefined }>,
}));

vi.mock('../../store/projectStore', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../store/projectStore')>();
  const hook = (selector: (state: ProjectState) => unknown) => selector(hoisted.state);
  Object.assign(hook, actual.useProjectStore);
  return { ...actual, useProjectStore: hook };
});

vi.mock('../../lib/download', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/download')>();
  return {
    ...actual,
    downloadText: (text: string, name: string, type?: string) => {
      hoisted.downloads.push({ text, name, type });
    },
  };
});

const { buildProducts, decodeCsvBytes, guessMapping, parseCsvText } =
  await import('../../lib/csvImport');
const { emptyDoc, withSampleProducts } = await import('../../store/defaults');
const { orderedProducts, useProjectStore } = await import('../../store/projectStore');
const { CommandPalette } = await import('./StudioTools');
const { downloadProductsCsv } = await import('../products/ProductsPanel');
const { exportProductsCsv } = await import('./useStudioCommands');

const noop = () => {};

function paletteLabels(): string[] {
  hoisted.state = useProjectStore.getState();
  const html = renderToStaticMarkup(
    createElement(CommandPalette, {
      open: true,
      focusMode: false,
      onClose: noop,
      onOpenExport: noop,
      onPrintAlignmentTest: noop,
      onAddProduct: noop,
      onOpenImport: noop,
      onOpenPhotoMatch: noop,
      onOpenTemplates: noop,
      onOpenPreflight: noop,
      onOpenShortcuts: noop,
      onOpenFind: noop,
      onGoHome: noop,
      onToggleFocus: noop,
      onSetView: noop,
      onOpenPanel: noop,
      onOpenProps: noop,
      onShowLayers: noop,
    }),
  );
  return [...html.matchAll(/<strong>([^<]+)<\/strong>/g)].map((match) => match[1]!);
}

beforeEach(() => {
  hoisted.downloads = [];
  useProjectStore.getState().loadDoc(emptyDoc('Summer Sale'));
});

describe('palette product commands', () => {
  it('offers Add product before the import even without products', () => {
    const labels = paletteLabels();
    const add = labels.indexOf('Add product');
    expect(add).toBeGreaterThan(-1);
    expect(labels.slice(add, add + 3)).toEqual([
      'Add product',
      'Import products from CSV',
      'Match product photos',
    ]);
    expect(labels).not.toContain('Export products as CSV');
  });

  it('offers the CSV export once the project has products', () => {
    useProjectStore.getState().loadDoc(withSampleProducts(emptyDoc('Summer Sale')));
    const labels = paletteLabels();
    expect(labels.indexOf('Export products as CSV')).toBe(
      labels.indexOf('Match product photos') + 1,
    );
  });

  it('exports every product in list order, named after the project', () => {
    useProjectStore.getState().loadDoc(withSampleProducts(emptyDoc('Summer Sale')));
    downloadProductsCsv();

    expect(hoisted.downloads).toHaveLength(1);
    const { text, name, type } = hoisted.downloads[0]!;
    expect(name).toMatch(/^summer-sale-products-\d{8}-\d{4}\.csv$/);
    expect(type).toBe('text/csv');
    const lines = text.split('\n');
    const products = orderedProducts(useProjectStore.getState());
    expect(lines).toHaveLength(products.length + 1);
    expect(lines[0]).toMatch(/^\uFEFFname,nameAr,price,oldPrice,/);
    expect(lines[1]!.startsWith(`${products[0]!.name},`)).toBe(true);
  });

  it('loads the exporter when the palette command runs', async () => {
    useProjectStore.getState().loadDoc(withSampleProducts(emptyDoc('Summer Sale')));
    await exportProductsCsv();

    expect(hoisted.downloads).toHaveLength(1);
    expect(hoisted.downloads[0]!.name).toMatch(/^summer-sale-products-/);
  });

  it('marks the file as UTF-8 and imports it back as the same products', () => {
    useProjectStore.getState().loadDoc(withSampleProducts(emptyDoc('Summer Sale')));
    downloadProductsCsv();
    const bytes = new TextEncoder().encode(hoisted.downloads[0]!.text);
    // Excel reads a CSV without this byte order mark in the Windows code page.
    expect([...bytes.subarray(0, 3)]).toEqual([0xef, 0xbb, 0xbf]);

    const { text, encoding } = decodeCsvBytes(bytes.buffer);
    expect(encoding).toBe('utf-8');
    for (const csv of [text, hoisted.downloads[0]!.text]) {
      const parsed = parseCsvText(csv);
      expect(parsed.headers.slice(0, 4)).toEqual(['name', 'nameAr', 'price', 'oldPrice']);
      const mapping = guessMapping(parsed.headers);
      expect(mapping).toMatchObject({ name: 0, nameAr: 1, price: 2 });
      const { settings } = useProjectStore.getState();
      let serial = 0;
      const result = buildProducts(
        parsed.rows,
        mapping,
        settings.currency,
        () => `copy-${(serial += 1)}`,
        settings.locale,
      );
      expect(result.issues).toEqual([]);
      const withoutId = ({ id: _id, ...rest }: { id: string }) => rest;
      expect(result.products.map(withoutId)).toEqual(
        orderedProducts(useProjectStore.getState()).map(withoutId),
      );
      expect(result.products[0]!.nameAr).toBe('أرز بسمتي ١ كجم');
    }
  });
});
