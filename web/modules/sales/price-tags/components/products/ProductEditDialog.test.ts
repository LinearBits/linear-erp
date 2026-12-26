import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';
import type { Product } from '../../lib/types';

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
const { ProductEditDialog } = await import('./ProductEditDialog');

const SAMPLE_PRODUCTS: Product[] = [
  {
    id: 'p1',
    name: 'Artisan Olive Oil',
    nameAr: 'زيت زيتون بكر',
    price: 18500,
    oldPrice: 22000,
    sku: 'OIL-001',
    barcode: '6221234567890',
    category: 'Gourmet',
    brand: 'Mediterranean Co',
    origin: 'Greece',
    sizes: ['500ml', '1L'],
    packQty: 500,
    unit: 'ml',
    note: 'Cold pressed first extraction',
    validFrom: '2026-09-01',
    validUntil: '2026-10-31',
    copies: 3,
    multiBuy: { qty: 2, price: 32000 },
  },
];

function setProducts(products: Product[]): void {
  const doc = emptyDoc('Product edit dialog test');
  hoisted.state = {
    ...useProjectStore.getState(),
    ...doc,
    products: Object.fromEntries(products.map((entry) => [entry.id, entry])),
    productOrder: products.map((entry) => entry.id),
  };
}

function renderDialog(open = true, productId: string | null = 'p1'): string {
  return renderToStaticMarkup(
    createElement(ProductEditDialog, {
      open,
      productId,
      onClose: () => {},
    }),
  );
}

beforeEach(() => {
  useProjectStore.getState().loadDoc(emptyDoc('Product edit dialog test'));
  setProducts(SAMPLE_PRODUCTS);
});

describe('ProductEditDialog', () => {
  it('renders nothing when closed or when product is missing', () => {
    expect(renderDialog(false, 'p1')).toBe('');
    expect(renderDialog(true, 'non-existent')).toBe('');
  });

  it('renders accessible modal with product details and 2-column layout', () => {
    const html = renderDialog(true, 'p1');
    expect(html).toContain('role="dialog"');
    expect(html).toContain('aria-modal="true"');
    expect(html).toContain('Artisan Olive Oil');
    expect(html).toContain('زيت زيتون بكر');
    expect(html).toContain('Gourmet');
    expect(html).toContain('Mediterranean Co');
    expect(html).toContain('Greece');
    expect(html).toContain('OIL-001');
    expect(html).toContain('6221234567890');
    expect(html).toContain('Cold pressed first extraction');
    expect(html).toContain('Duplicate');
    expect(html).toContain('Delete');
    expect(html).toContain('Done');
  });

  it('displays multi-buy deal and unit pricing in the pricing column', () => {
    const html = renderDialog(true, 'p1');
    expect(html).toContain('Multi-buy bundle qty');
    expect(html).toContain('Bundle price');
    expect(html).toContain('Pack Qty');
    expect(html).toContain('Unit of Measure');
  });

  it('renders print copies stepper and offer dates', () => {
    const html = renderDialog(true, 'p1');
    expect(html).toContain('Print Copies (on sheet)');
    expect(html).toContain('Valid from');
    expect(html).toContain('Valid until');
  });
});
