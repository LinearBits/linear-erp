import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it } from 'vitest';
import type { Product } from '../../lib/types';
import { emptyDoc } from '../../store/defaults';
import { useProjectStore } from '../../store/projectStore';
import { finishImport, ImportDialog } from './ImportDialog';

function store() {
  return useProjectStore.getState();
}

const OIL: Product = { id: 'oil', name: 'Olive Oil', price: 24900 };

beforeEach(() => {
  store().loadDoc(emptyDoc('Import test'));
  store().upsertProducts([OIL]);
});

describe('finishImport', () => {
  it('reports the result once the import is the step Undo reverts', () => {
    const reports: Array<{ notice: string; undoable: boolean }> = [];
    const before = store().past.length;
    finishImport(
      {
        products: [
          { ...OIL, price: 22900 },
          { id: 'rice', name: 'Rice', price: 8999 },
        ],
        updated: 1,
        added: 1,
      },
      undefined,
      { name: 0, price: 1 },
      (notice) =>
        reports.push({
          notice,
          undoable: store().past.length === before + 1,
        }),
    );

    expect(reports).toEqual([
      { notice: 'Imported 2 products: 1 updated, 1 added.', undoable: true },
    ]);
    expect(store().productOrder).toEqual(['oil', 'rice']);
    store().undo();
    expect(store().productOrder).toEqual(['oil']);
    expect(store().products.oil!.price).toBe(24900);
  });

  it('imports without a listener', () => {
    finishImport(
      {
        products: [{ id: 'tea', name: 'Tea', price: 500 }],
        updated: 0,
        added: 1,
      },
      ['Name', 'Price'],
      { name: 0, price: 1 },
    );
    expect(store().productOrder).toEqual(['oil', 'tea']);
  });
});

describe('ImportDialog opened with a dropped file', () => {
  const render = (...initialFiles: File[]) =>
    renderToStaticMarkup(
      createElement(ImportDialog, {
        open: true,
        initialFiles,
        onClose: () => {},
      }),
    );
  const dropZone = (html: string) => {
    const start = html.indexOf('<div class="import-drop');
    expect(start).toBeGreaterThan(-1);
    return html.slice(start, html.indexOf('</div>', start));
  };

  it('starts reading a price list as a drop on its drop zone does', () => {
    const html = render(new File(['Name,Price\nRice,9.50\n'], 'prices.csv', { type: 'text/csv' }));
    expect(dropZone(html)).toContain('aria-busy="true"');
    expect(dropZone(html)).toContain('Reading your price list…');
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>.*Reading…<\/button>/);
    expect(html).not.toContain('role="alert"');
  });

  it("explains a file it can't read instead of dropping it", () => {
    const html = render(new File(['\u0089PNG'], 'photo.png', { type: 'image/png' }));
    expect(dropZone(html)).toContain('import-drop has-error');
    expect(dropZone(html)).not.toContain('aria-busy');
    expect(html).toContain(
      '“photo.png” isn’t a price list. Choose a CSV, an Excel .xlsx workbook or a JSON file.',
    );
  });

  it('waits for a file when none was dropped', () => {
    const html = render();
    expect(dropZone(html)).not.toContain('aria-busy');
    expect(html).toContain('Drop a .csv, .xlsx or .json file here');
    expect(html).not.toContain('role="alert"');
    expect(html).not.toContain('One price list imports at a time');
  });

  it('reads the usable price list of several and says the rest wait', () => {
    const html = render(
      new File(['%PDF'], 'menu.pdf', { type: 'application/pdf' }),
      new File(['Name,Price\n'], 'week-1.csv', { type: 'text/csv' }),
      new File(['Name,Price\n'], 'week-2.csv', { type: 'text/csv' }),
    );
    expect(dropZone(html)).toContain('aria-busy="true"');
    expect(html).not.toContain('role="alert"');
    expect(html).toContain('One price list imports at a time, so 2 other files weren’t loaded.');
    expect(
      render(
        new File(['Name,Price\n'], 'a.csv', { type: 'text/csv' }),
        new File(['Name,Price\n'], 'b.csv', { type: 'text/csv' }),
      ),
    ).toContain('One price list imports at a time, so “b.csv” wasn’t loaded — import it next.');
  });
});

describe('ImportDialog paste box', () => {
  it('heads its example with the Was Price column the sample data uses', () => {
    const html = renderToStaticMarkup(
      createElement(ImportDialog, { open: true, onClose: () => {} }),
    );
    expect(html).toContain('placeholder="Name,Price,Was Price\nBasmati Rice 5kg,289.95,325.00"');
    expect(html).not.toContain('Old Price');
  });
});

describe('ImportDialog shortcut hint', () => {
  it("names the platform's modifier on the first step", () => {
    const html = renderToStaticMarkup(
      createElement(ImportDialog, { open: true, onClose: () => {} }),
    );
    expect(html).toMatch(
      /<span class="import-dialog__kbd"><kbd>(⌘|Ctrl)<\/kbd><kbd>↵<\/kbd> to continue<\/span>/,
    );
    expect(html).toMatch(
      /data-tip="Continue" data-tip-shortcut="(⌘↵|Ctrl\+Enter)" aria-keyshortcuts="(Meta|Control)\+Enter"/,
    );
    expect(html).toMatch(
      /aria-label="Close product import"(?: tabindex="0")? data-tip="Close" data-tip-shortcut="Esc"/,
    );
    expect(html).not.toMatch(/<button[^>]*title=/);
  });
});
