import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';
import type { Product } from '../../lib/types';

// renderToStaticMarkup reads zustand's server snapshot, so components are fed
// state directly.
const hoisted = vi.hoisted(() => ({
  state: null as unknown as ProjectState,
}));

vi.mock('../../store/projectStore', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../store/projectStore')>();
  const hook = (selector: (state: ProjectState) => unknown) => selector(hoisted.state);
  Object.assign(hook, actual.useProjectStore);
  return { ...actual, useProjectStore: hook };
});

const { emptyDoc } = await import('../../store/defaults');
const { useProjectStore } = await import('../../store/projectStore');
const { PhotoMatchDialog } = await import('./PhotoMatchDialog');
const { ProductsPanel } = await import('./ProductsPanel');

const PRODUCTS: Product[] = [
  {
    id: 'rice',
    name: 'Basmati Rice 1kg',
    price: 8999,
    barcode: '6221031492105',
  },
  {
    id: 'shirt',
    name: 'Classic Cotton T-Shirt',
    price: 34900,
    sku: 'TS-1042',
    imageSrc: 'data:image/jpeg;base64,AAAA',
  },
];

function photo(name: string, type = 'image/jpeg'): File {
  return { name, type, size: 4096, lastModified: 1 } as File;
}

function setProducts(products: Product[]): void {
  hoisted.state = {
    ...useProjectStore.getState(),
    products: Object.fromEntries(products.map((entry) => [entry.id, entry])),
    productOrder: products.map((entry) => entry.id),
  };
}

function renderDialog(files: File[]): string {
  return renderToStaticMarkup(
    createElement(PhotoMatchDialog, {
      open: true,
      initialFiles: files,
      onClose: () => {},
    }),
  );
}

beforeEach(() => {
  useProjectStore.getState().loadDoc(emptyDoc('Photo match test'));
  setProducts(PRODUCTS);
});

describe('PhotoMatchDialog', () => {
  it('reviews every file with its match, method and a product select', () => {
    const html = renderDialog([
      photo('IMG_0231.jpg'),
      photo('TS-1042.png', 'image/png'),
      photo('6221031492105.jpg'),
      photo('price-list.pdf', 'application/pdf'),
    ]);
    expect(html).toContain('role="dialog"');
    expect(html).toContain('Match product photos');
    expect(html).toMatch(
      /aria-label="Close photo matching"(?: tabindex="0")? data-tip="Close" data-tip-shortcut="Esc"/,
    );
    expect(html).toContain('2 of 3 matched');
    expect(html).toContain('1 not matched');
    expect(html).toContain('1 can’t be used');
    expect(html).toContain('aria-label="Product for TS-1042.png"');
    expect(html).toContain('aria-label="Product for IMG_0231.jpg"');
    expect(html).not.toContain('aria-label="Product for price-list.pdf"');
    expect(html).toContain('>SKU<');
    expect(html).toContain('>Barcode<');
    expect(html).toContain('Replaces the current photo.');
    expect(html).toContain('Not matched:</strong><span><bdi dir="ltr">IMG_0231.jpg</bdi></span>');
    expect(html).toContain('Add 2 photos');

    const rowOrder = ['TS-1042.png', '6221031492105.jpg', 'IMG_0231.jpg'].map((name) =>
      html.indexOf(`title="${name}"`),
    );
    expect(rowOrder).toEqual([...rowOrder].sort((a, b) => a - b));
  });

  it('keeps an Arabic file name reading like it does on disk', () => {
    // dir="auto" would resolve the whole name RTL and move ".png" to the
    // left of the Arabic run, so every file name is isolated left to right.
    const html = renderDialog([
      photo('شاي-أخضر.png', 'image/png'),
      photo('تمر-عجوة.png', 'image/png'),
    ]);
    expect(html).toContain(
      '<bdi class="photo-match__name" dir="ltr" title="شاي-أخضر.png">شاي-أخضر.png</bdi>',
    );
    expect(html).not.toContain('dir="auto"');
    expect(html).toContain(
      '<span><bdi dir="ltr">شاي-أخضر.png</bdi>, <bdi dir="ltr">تمر-عجوة.png</bdi></span>',
    );
  });

  it('selects the matched product and offers skipping', () => {
    const html = renderDialog([photo('TS-1042.jpg')]);
    expect(html).toMatch(/<option value="shirt" selected="">/);
    expect(html).toContain('<option value="">No product (skip)</option>');
    expect(html).toContain('Basmati Rice 1kg · 6221031492105');
  });

  it('offers a drop zone and picker when opened without files', () => {
    const html = renderDialog([]);
    expect(html).toContain('Drop photos here');
    expect(html).toContain('Choose photos');
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Add photos<\/button>/);
  });

  it('warns when the project has no products to match', () => {
    setProducts([]);
    const html = renderDialog([photo('TS-1042.jpg')]);
    expect(html).toContain('This project has no products yet');
    expect(html).toContain('1 not matched');
  });
});

describe('ProductsPanel photo matching entry', () => {
  function renderPanel(): string {
    return renderToStaticMarkup(
      createElement(ProductsPanel, {
        onOpenImport: () => {},
        onMatchPhotos: () => {},
      }),
    );
  }

  it('offers a multi-file photo picker next to the CSV actions', () => {
    const html = renderPanel();
    expect(html).toMatch(
      /<button[^>]*aria-label="Match photos…"[^>]*data-tip="Match photos by barcode, SKU or name…"/,
    );
    expect(html).toMatch(
      /<input type="file" accept="image\/png,image\/jpeg,image\/webp" multiple="" hidden=""\/>/,
    );
  });

  it('disables the picker until there are products', () => {
    setProducts([]);
    expect(renderPanel()).toMatch(
      /<button[^>]*aria-label="Match photos…"[^>]*data-tip="Add products first"[^>]*disabled=""/,
    );
  });
});
