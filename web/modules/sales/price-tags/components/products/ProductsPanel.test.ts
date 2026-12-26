import { createElement, type ReactElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { formatCount } from '@erp/kit/format';
import type { ProjectState } from '../../store/projectStore';
import type { LabelElement, LabelNodeShape, Product } from '../../lib/types';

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

const { formatShortcut, PALETTE_RETURN_FOCUS, SHORTCUT_GROUPS } =
  await import('../editor/editorChrome');
const { emptyDoc } = await import('../../store/defaults');
const { useProjectStore } = await import('../../store/projectStore');
const { createElement: createLabelElement } = await import('../../lib/elementFactory');
const { ElementInspector } = await import('../inspector/ElementInspector');
const { GeneratePopover, ProductEditForm, ProductsDropCard, ProductsPanel } =
  await import('./ProductsPanel');

const PHOTO = 'data:image/jpeg;base64,AAAA';

const RICE: Product = {
  id: 'rice',
  name: 'Basmati Rice',
  price: 8999,
  oldPrice: 9999,
  packQty: 0.5,
  unit: 'kg',
  origin: 'India',
  note: 'Limit 4 per customer',
};

function setState(products: Product[], nodes: LabelNodeShape[] = []): void {
  hoisted.state = {
    ...useProjectStore.getState(),
    nodes,
    products: Object.fromEntries(products.map((entry) => [entry.id, entry])),
    productOrder: products.map((entry) => entry.id),
  };
}

function renderForm(product: Product): string {
  setState([product]);
  return renderToStaticMarkup(
    createElement(ProductEditForm, {
      id: 'form',
      product,
      autoFocusName: false,
      onDuplicated: () => {},
      onDeleted: () => {},
    }),
  );
}

/** The markup of the labelled field that starts with this caption. */
function field(html: string, caption: string): string {
  const start = html.indexOf(`<span>${caption}</span>`);
  expect(start, caption).toBeGreaterThan(-1);
  return html.slice(start, html.indexOf('</label>', start));
}

beforeEach(() => {
  useProjectStore.getState().loadDoc(emptyDoc('Products panel test'));
  setState([]);
});

describe('product editor fields', () => {
  it('edits the origin and note that templates print', () => {
    const html = renderForm(RICE);
    expect(field(html, 'Origin')).toMatch(
      /<input type="text" dir="auto" placeholder="Country of origin" value="India"\/>/,
    );
    expect(field(html, 'Note')).toMatch(
      /<input type="text" dir="auto" placeholder="Limit 4 per customer" value="Limit 4 per customer"\/>/,
    );
    expect(html.indexOf('<span>Origin</span>')).toBeLessThan(html.indexOf('<span>Sizes</span>'));
  });

  it('shows a half-unit pack size as typed', () => {
    expect(field(renderForm(RICE), 'Pack qty')).toContain('value="0.5"');
    expect(field(renderForm({ ...RICE, packQty: undefined }), 'Pack qty')).toContain('value=""');
  });

  it('names the crossed-out price the was price', () => {
    const html = renderForm(RICE);
    expect(html).toContain('<span>Was price</span>');
    expect(html).not.toContain('Old price');
  });

  it('marks a missing price invalid with the attribute the field styles use', () => {
    const price = field(
      renderForm({ ...RICE, price: undefined as unknown as number }),
      'Price (EGP)',
    );
    expect(price).toMatch(/<input type="text" inputMode="decimal" aria-invalid="true"/);
    expect(price).not.toContain('is-invalid');
    expect(price).toContain('Price is required.');
    expect(field(renderForm(RICE), 'Price (EGP)')).toContain('aria-invalid="false"');
  });

  it('warns about a price that would print as zero', () => {
    const price = field(renderForm({ ...RICE, price: 0 }), 'Price (EGP)');
    expect(price).toContain('lp-field-msg--warning');
    expect(price).toContain('Enter a price above zero');
    expect(field(renderForm(RICE), 'Price (EGP)')).not.toContain('lp-field-msg');
  });
});

function design(id: string): LabelNodeShape {
  return {
    id,
    type: 'label',
    position: { x: 0, y: 0 },
    data: {
      name: 'Shelf tag',
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [],
    },
  };
}

describe('product list', () => {
  it('counts the tags to generate in the right number', () => {
    const render = (selectedIds: string[]) => {
      setState([RICE, { ...RICE, id: 'oil', name: 'Oil' }], [design('base')]);
      return renderToStaticMarkup(
        createElement(GeneratePopover, { selectedIds, onDone: () => {} }),
      );
    };
    expect(render(['rice'])).toMatch(/>Generate 1 tag<\/button>/);
    expect(render([])).toMatch(/>Generate 2 tags<\/button>/);
  });

  it('calls them tags in the summary too, with the products on their own row', () => {
    setState([RICE, { ...RICE, id: 'oil', name: 'Oil' }], [design('base')]);
    const html = renderToStaticMarkup(
      createElement(GeneratePopover, {
        selectedIds: ['rice'],
        onDone: () => {},
      }),
    );
    expect(html).toContain('Adds 1 tag to the canvas');
    expect(html).not.toContain(' label');
    expect(html).not.toContain('field-row');
    const products = html.indexOf('<span>Products</span>');
    expect(products).toBeGreaterThan(html.indexOf('<span>Base design</span>'));
    expect(products).toBeLessThan(html.indexOf('<span>Default copies per product</span>'));
    expect(html).toContain('<option value="all">All products (2)</option>');
  });

  it('groups the print sheet count when copies outnumber the tags', () => {
    setState(
      [
        { ...RICE, copies: 999 },
        { ...RICE, id: 'oil', name: 'Oil', copies: 999 },
      ],
      [design('base')],
    );
    const html = renderToStaticMarkup(
      createElement(GeneratePopover, { selectedIds: [], onDone: () => {} }),
    );
    expect(html).toContain(`Adds 2 tags to the canvas · ${formatCount(1998)} on the print sheet.`);
  });

  it('offers direct pages for more than 300 products without requiring a search', () => {
    const many = Array.from({ length: 302 }, (_, index) => ({
      id: `p${index}`,
      name: `Product ${index}`,
      price: 100 + index,
    }));
    setState(many);
    const html = renderToStaticMarkup(
      createElement(ProductsPanel, {
        onOpenImport: () => {},
        onMatchPhotos: () => {},
      }),
    );
    expect(html).toContain('aria-label="Product pages"');
    expect(html).toContain('1–50 of 302');
    expect(html).toContain('Page 1 of 7');
    expect(html).not.toContain('search or sort to reach them');
    expect(html).toContain('Delete to remove the selected products');
  });

  it('titles row text that can be cut short', () => {
    const deal = { qty: 3, price: 25000, label: 'Family pack of three' };
    setState([
      { ...RICE, nameAr: 'أرز بسمتي هندي فاخر طويل الحبة', multiBuy: deal },
      { id: 'oil', name: 'Oil', price: 100, category: 'Cooking oils' },
      { id: 'salt', name: 'Salt', price: 50, sku: 'SKU-SALT-1KG-FINE' },
    ]);
    const html = renderToStaticMarkup(
      createElement(ProductsPanel, {
        onOpenImport: () => {},
        onMatchPhotos: () => {},
      }),
    );
    expect(html).toContain(
      'class="product-row__name-ar" dir="rtl" lang="ar" title="أرز بسمتي هندي فاخر طويل الحبة"',
    );
    expect(html).toContain(
      '<span class="product-row__category" title="Cooking oils">Cooking oils</span>',
    );
    expect(html).toContain(
      '<span class="product-row__category" title="SKU-SALT-1KG-FINE">SKU-SALT-1KG-FINE</span>',
    );
    expect(html).toMatch(/class="lp-chip lp-chip--violet deal-chip" title="[^"]+"/);
    // Nothing is marked as outside a search nobody typed.
    expect(html).not.toContain('Not a match');
  });

  it('gives the icon actions the shared tooltip with their keys', () => {
    setState([RICE]);
    const html = renderToStaticMarkup(
      createElement(ProductsPanel, {
        onOpenImport: () => {},
        onMatchPhotos: () => {},
      }),
    );
    const tag = (className: string, index = 0) => {
      const tags = html.match(new RegExp(`<(?:button|input)[^>]*class="${className}"[^>]*>`, 'g'));
      expect(tags?.[index], className).toBeDefined();
      expect(tags![index]).not.toContain('title=');
      return tags![index];
    };
    expect(tag('products-panel__icon-button', 0)).toMatch(
      /aria-label="Add product"(?: tabindex="0")? data-tip="Add product"/,
    );
    expect(tag('products-panel__icon-button', 3)).toContain(
      'data-tip="Export products as CSV, Excel or JSON…"',
    );
    expect(tag('products-panel__select-all')).toMatch(
      /data-tip="Select all shown" data-tip-shortcut="(⌘A|Ctrl\+A)" aria-keyshortcuts="(Meta|Control)\+A"/,
    );
    expect(tag('product-row__check')).toContain(
      'data-tip="Select · Shift-click for a range" data-tip-shortcut="X" aria-keyshortcuts="X"',
    );
  });

  it('has the buttons that take focus back from an import or photo match run in Quick actions', () => {
    setState([RICE]);
    const html = renderToStaticMarkup(
      createElement(ProductsPanel, {
        onOpenImport: () => {},
        onMatchPhotos: () => {},
      }),
    );
    expect(html.startsWith('<div class="products-panel"')).toBe(true);
    const buttons = [...html.matchAll(/<button [^>]*>/g)].map((match) => match[0]);
    for (const selector of [PALETTE_RETURN_FOCUS.importCsv, PALETTE_RETURN_FOCUS.matchPhotos]) {
      const label = /^\.products-panel \[aria-label="([^"]+)"\]$/.exec(selector)?.[1];
      expect(label, selector).toBeDefined();
      // The first match is the one a selector query finds.
      expect(
        buttons.find((tag) => tag.includes(`aria-label="${label}"`)),
        selector,
      ).toMatch(/class="products-panel__icon-button"/);
    }
  });

  it('offers view mode buttons (list, grid, compact) to switch product layout', () => {
    setState([RICE]);
    const html = renderToStaticMarkup(
      createElement(ProductsPanel, {
        onOpenImport: () => {},
        onMatchPhotos: () => {},
      }),
    );
    expect(html).toContain('class="products-panel__view-modes"');
    expect(html).toContain('aria-label="List view"');
    expect(html).toContain('aria-label="Grid view"');
    expect(html).toContain('aria-label="Compact view"');
  });

  it('renders an edit dialog trigger button on product rows', () => {
    setState([RICE]);
    const html = renderToStaticMarkup(
      createElement(ProductsPanel, {
        onOpenImport: () => {},
        onMatchPhotos: () => {},
      }),
    );
    expect(html).toContain('class="product-row__dialog-btn"');
    expect(html).toContain('aria-label="Edit Basmati Rice in dialog"');
  });
});

describe('files dropped on the panel', () => {
  type PanelProps = Parameters<typeof ProductsPanel>[0];
  type DropTarget = ReactElement<{ onDrop(event: unknown): void }>;

  /** The panel's root element from a real render, so its handlers can run. */
  function dropTarget(props: PanelProps): DropTarget {
    let root: DropTarget | null = null;
    const Probe = () => {
      root = ProductsPanel(props) as DropTarget;
      return null;
    };
    renderToStaticMarkup(createElement(Probe));
    if (!root) throw new Error('The panel did not render');
    return root;
  }

  function dropFiles(files: File[]) {
    const onOpenImport = vi.fn<PanelProps['onOpenImport']>();
    const onMatchPhotos = vi.fn<PanelProps['onMatchPhotos']>();
    dropTarget({ onOpenImport, onMatchPhotos }).props.onDrop({
      dataTransfer: { types: ['Files'], files },
      preventDefault: () => {},
    });
    return { onOpenImport, onMatchPhotos };
  }

  it('opens the import with the dropped price list', () => {
    setState([RICE]);
    const csv = new File(['Name,Price\n'], 'prices.csv', { type: 'text/csv' });
    const { onOpenImport, onMatchPhotos } = dropFiles([csv]);
    expect(onOpenImport).toHaveBeenCalledOnce();
    expect(onOpenImport).toHaveBeenCalledWith(expect.any(Function), [csv]);
    expect(onMatchPhotos).not.toHaveBeenCalled();
  });

  it('hands a spreadsheet to the import too, which explains it', () => {
    const sheet = new File(['PK'], 'prices.xlsx');
    expect(dropFiles([sheet]).onOpenImport).toHaveBeenCalledWith(expect.any(Function), [sheet]);
  });

  it('hands every dropped price list over, so the import can say which waits', () => {
    const week1 = new File(['Name,Price\n'], 'week-1.csv', {
      type: 'text/csv',
    });
    const week2 = new File(['Name,Price\n'], 'week-2.csv', {
      type: 'text/csv',
    });
    expect(dropFiles([week1, week2]).onOpenImport).toHaveBeenCalledWith(expect.any(Function), [
      week1,
      week2,
    ]);
  });

  it('says what a held drag will do, for price lists as for photos', () => {
    const card = (kind: 'photos' | 'prices') =>
      renderToStaticMarkup(createElement(ProductsDropCard, { kind }));
    expect(card('prices')).toContain('Drop a price list to import it');
    expect(card('prices')).toContain('lucide-file-up');
    expect(card('photos')).toContain('Drop photos to match them');
    expect(card('photos')).toContain('class="products-panel__drop" aria-hidden="true"');
  });

  it('sends photos to photo matching', () => {
    setState([RICE]);
    const photo = new File(['x'], 'rice.jpg', { type: 'image/jpeg' });
    const { onOpenImport, onMatchPhotos } = dropFiles([photo]);
    expect(onMatchPhotos).toHaveBeenCalledWith([photo], expect.any(Function));
    expect(onOpenImport).not.toHaveBeenCalled();
  });
});

describe('product list shortcut reference', () => {
  it('lists the selection keys the rows handle', () => {
    const group = SHORTCUT_GROUPS.find((entry) => entry.name === 'Product list');
    expect(
      group?.entries.map((entry) => [
        entry.label,
        entry.keys.map((combo) => formatShortcut(combo, 'mac')).join(' / '),
      ]),
    ).toEqual([
      ['Select product', 'X'],
      ['Extend selection', '⇧↑ / ⇧↓'],
      ['Select all shown', '⌘A'],
      ['Delete selected products', '⌫'],
      ['More / fewer print copies', '+ / −'],
      ['Collapse / clear selection', 'Esc'],
    ]);
  });
});

describe('product photo controls', () => {
  function photoField(html: string): string {
    const start = html.indexOf('class="field photo-field"');
    expect(start).toBeGreaterThan(-1);
    return html.slice(start, html.indexOf('</fieldset>', start));
  }

  it('offers to add a photo when the product has none', () => {
    const html = photoField(renderForm(RICE));
    expect(html).toContain('role="group"');
    expect(html).toContain('>Photo</span>');
    expect(html).toContain('aria-label="Add product photo"');
    expect(html).toContain('Add photo…');
    expect(html).not.toContain('<img');
    expect(html).not.toContain('Remove');
    expect(html).toMatch(
      /<input type="file" accept="image\/png,image\/jpeg,image\/webp" hidden=""\/>/,
    );
  });

  it('shows the photo with Replace and Remove once there is one', () => {
    const html = photoField(renderForm({ ...RICE, imageSrc: PHOTO }));
    expect(html).toContain(`<img src="${PHOTO}" alt=""/>`);
    expect(html).toContain('aria-label="Replace product photo"');
    expect(html).toContain('Replace…');
    expect(html).toMatch(
      /<button(?: tabindex="0")? type="button" class="products-panel__text-button" aria-label="Remove product photo">Remove<\/button>/,
    );
  });

  it('lets the inspector drop a product photo a placeholder is showing', () => {
    const placeholder = {
      ...createLabelElement('image', { labelWidthMm: 60, labelHeightMm: 30 }),
      id: 'photo',
      src: '',
    } as LabelElement;
    const node: LabelNodeShape = {
      id: 'design',
      type: 'label',
      position: { x: 0, y: 0 },
      data: {
        name: 'Shelf tag',
        templateId: null,
        size: { widthMm: 60, heightMm: 30, sizeId: null },
        productId: 'rice',
        background: { fill: '#ffffff' },
        elements: [placeholder],
      },
    };
    const render = (product: Product) => {
      setState([product], [node]);
      hoisted.state = {
        ...hoisted.state,
        editingLabelId: 'design',
        selectedElementIds: ['photo'],
      };
      return renderToStaticMarkup(createElement(ElementInspector, { nodeId: 'design' }));
    };

    const withPhoto = render({ ...RICE, imageSrc: PHOTO });
    expect(withPhoto).toContain('Using the photo for Basmati Rice.');
    expect(withPhoto).toMatch(
      /<button(?: tabindex="0")? type="button" class="lp-note__action">Remove product photo<\/button>/,
    );
    expect(render(RICE)).not.toContain('Remove product photo');
  });
});
