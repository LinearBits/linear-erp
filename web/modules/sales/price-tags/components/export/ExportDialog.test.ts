import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { LabelPrintSetup } from '../../lib/labelPrinterSetup';
import type { ProjectState } from '../../store/projectStore';
import type { LabelNodeShape, Product, SheetConfig } from '../../lib/types';

// renderToStaticMarkup reads useSyncExternalStore's server snapshot, which for
// zustand is the store's initial state, so the dialog is fed state directly.
const hoisted = vi.hoisted(() => ({
  state: null as unknown as ProjectState,
}));

vi.mock('../../store/projectStore', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../store/projectStore')>();
  const hook = (selector: (state: ProjectState) => unknown) => selector(hoisted.state);
  Object.assign(hook, actual.useProjectStore);
  return { ...actual, useProjectStore: hook };
});

const { getSheetPreset } = await import('../../catalog/sheetPresets');
const { DEFAULT_PRICE_STYLE } = await import('../../lib/elementFactory');
const { collectSheetItems } = await import('../../lib/sheetItems');
const { planSheet } = await import('../../lib/sheetMath');
const { useProjectStore } = await import('../../store/projectStore');
const { ActionNoteStatus, ExportDialog, ImageFileTypeFields } = await import('./ExportDialog');
const { sheetConfigForFormat } = await import('./exportDialogModel');
const { LabelPrinterOptions } = await import('./LabelPrinterPanel');
const { SwitchField } = await import('./exportControls');
const { CUSTOM_STOCK_ID, DEFAULT_LABEL_PRINT_SETUP, resolveLabelPrinter } =
  await import('../../lib/labelPrinterSetup');

const PRESET_ID = 'a4-3x7-63x38';

function setSheetState(patch: Partial<SheetConfig>): void {
  const base = useProjectStore.getState();
  hoisted.state = { ...base, sheet: { ...base.sheet, ...patch } };
}

function renderDialog(): string {
  return renderToStaticMarkup(createElement(ExportDialog, { open: true, onClose: () => {} }));
}

/** The `<label>…</label>` wrapping a control, found by its visible text. */
function controlMarkup(html: string, text: string): string {
  const at = html.indexOf(text);
  expect(at, `no control labelled “${text}”`).toBeGreaterThan(-1);
  return html.slice(html.lastIndexOf('<label', at), html.indexOf('</label>', at));
}

beforeEach(() => {
  setSheetState({});
});

function labelNode(id: string, name: string): LabelNodeShape {
  return {
    id,
    type: 'label',
    position: { x: 0, y: 0 },
    data: {
      name,
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [],
    },
  };
}

describe('zip scope', () => {
  const nodes = [labelNode('a', 'Fresh Milk'), labelNode('b', 'Orange Juice')];

  it('writes one file per tag while the sheet still tiles copies', () => {
    const sheet: SheetConfig = {
      ...useProjectStore.getState().sheet,
      copiesPerProduct: 3,
    };
    const collect = (config: SheetConfig) =>
      collectSheetItems({
        nodes,
        products: {},
        productOrder: [],
        sheet: config,
      }).items;

    expect(collect(sheet)).toHaveLength(6);
    expect(collect(sheetConfigForFormat('zip', sheet)).map((i) => i.data.name)).toEqual([
      'Fresh Milk',
      'Orange Juice',
    ]);
    expect(collect(sheetConfigForFormat('sheet', sheet))).toHaveLength(6);
    expect(collect(sheetConfigForFormat('tags', sheet))).toHaveLength(6);
  });

  it('leaves every other setting on the sheet config untouched', () => {
    const sheet: SheetConfig = {
      ...useProjectStore.getState().sheet,
      copiesPerProduct: 4,
      cropMarks: true,
      bleedMm: 3,
    };

    expect(sheetConfigForFormat('sheet', sheet)).toBe(sheet);
    expect(sheetConfigForFormat('zip', sheet)).toEqual({
      ...sheet,
      copiesPerProduct: 1,
    });
  });
});

describe('export dialog sheet setup', () => {
  it('locks gutter and centring to the preset while one is selected', () => {
    const preset = getSheetPreset(PRESET_ID);
    expect(preset).not.toBeNull();
    setSheetState({ presetId: PRESET_ID, gutterMm: { x: 4, y: 6 } });
    const html = renderDialog();

    const gutterX = controlMarkup(html, 'Gutter X (mm)');
    expect(gutterX).toContain('disabled');
    expect(gutterX).toContain('Presets fix the grid spacing');
    expect(gutterX).toContain(`value="${preset!.gutterXMm}"`);

    const gutterY = controlMarkup(html, 'Gutter Y (mm)');
    expect(gutterY).toContain('disabled');
    expect(gutterY).toContain(`value="${preset!.gutterYMm}"`);

    const centre = controlMarkup(html, 'Centre the grid on the page');
    expect(centre).toContain('disabled');
    expect(centre).toContain('Presets fix where the grid sits on the page');
    expect(centre).not.toContain('checked');
  });

  it('leaves gutter and centring editable on the auto grid', () => {
    setSheetState({
      presetId: null,
      gutterMm: { x: 4, y: 6 },
      centerOnPage: true,
    });
    const html = renderDialog();

    const gutterX = controlMarkup(html, 'Gutter X (mm)');
    expect(gutterX).not.toContain('disabled');
    expect(gutterX).not.toContain('Presets fix');
    expect(gutterX).toContain('value="4"');

    const gutterY = controlMarkup(html, 'Gutter Y (mm)');
    expect(gutterY).not.toContain('disabled');
    expect(gutterY).toContain('value="6"');

    const centre = controlMarkup(html, 'Centre the grid on the page');
    expect(centre).not.toContain('disabled');
    expect(centre).toContain('checked');
  });

  it('caps copies per product like the print sheet view', () => {
    const copies = controlMarkup(renderDialog(), 'Default copies per product');
    expect(copies).toContain('min="1"');
    expect(copies).toContain('max="999"');
  });

  it('edits all four margins of the auto grid', () => {
    setSheetState({
      presetId: null,
      marginMm: { top: 12, right: 7, bottom: 14, left: 9 },
    });
    const html = renderDialog();
    expect(controlMarkup(html, 'Margin top (mm)')).toContain('value="12"');
    expect(controlMarkup(html, 'Margin right (mm)')).toContain('value="7"');
    expect(controlMarkup(html, 'Margin bottom (mm)')).toContain('value="14"');
    expect(controlMarkup(html, 'Margin left (mm)')).toContain('value="9"');
  });

  it('edits the start label and printer nudge with the test page beside them', () => {
    setSheetState({
      presetId: PRESET_ID,
      startSlot: 4,
      printOffsetMm: { x: 1.5, y: -2 },
    });
    const html = renderDialog();

    const start = controlMarkup(html, 'Start at label');
    expect(start).toContain('value="5"');
    expect(start).toContain('min="1"');
    expect(start).toContain('max="21"');
    const right = controlMarkup(html, 'Nudge right (mm)');
    expect(right).toContain('value="1.5"');
    expect(right).toContain('min="-10"');
    expect(right).toContain('max="10"');
    expect(controlMarkup(html, 'Nudge down (mm)')).toContain('value="-2"');
    expect(html).toContain('Download alignment test page');
  });

  it('keeps the preview inert until choosing a start label is switched on', () => {
    setSheetState({ presetId: PRESET_ID, startSlot: 1 });
    hoisted.state = {
      ...hoisted.state,
      nodes: [labelNode('a', 'Fresh Milk'), labelNode('b', 'Orange Juice')],
    };
    const html = renderDialog();

    expect(html.match(/class="sheet-page__cell"/g)).toHaveLength(2);
    expect(html).not.toContain('sheet-page__pick');
    expect(html).toMatch(
      /<button[^>]*aria-pressed="false"[^>]*>(?:(?!<\/button>).)*Choose on the preview<\/button>/,
    );
  });

  it('plans the same sheet whatever gutter and centring are stored under a preset', () => {
    const preset = getSheetPreset(PRESET_ID);
    setSheetState({ presetId: PRESET_ID });
    const stored = hoisted.state.sheet;
    expect(planSheet(stored, 60, 30, 4, preset)).toEqual(
      planSheet({ ...stored, gutterMm: { x: 20, y: 20 }, centerOnPage: false }, 60, 30, 4, preset),
    );
  });
});

describe('export dialog code notices', () => {
  function withCodes(literal: string): LabelNodeShape {
    const node = labelNode('codes', 'Codes');
    node.data.elements = [
      {
        id: 'barcode',
        type: 'barcode',
        frame: { xMm: 5, yMm: 5, wMm: 40, hMm: 14 },
        symbology: 'EAN13',
        source: 'literal',
        literal,
        showText: true,
        quietZone: true,
        color: '#000000',
        background: '#ffffff',
      },
    ];
    return node;
  }

  function renderWith(node: LabelNodeShape): string {
    const base = useProjectStore.getState();
    hoisted.state = {
      ...base,
      nodes: [node],
      products: {},
      productOrder: [],
      editingLabelId: node.id,
    };
    return renderDialog();
  }

  it('warns that an invalid barcode will be left out of the export', () => {
    const html = renderWith(withCodes('4006381333930'));
    expect(html).toContain('1 barcode or QR code won’t print');
  });

  it('stays quiet for a valid barcode', () => {
    const html = renderWith(withCodes('4006381333931'));
    expect(html).not.toContain('won’t print');
  });
});

describe('export dialog digital formats without a product', () => {
  function adNode(productId: string | null): LabelNodeShape {
    const node = labelNode('ad', 'Hero ad');
    node.data = {
      ...node.data,
      templateId: 'grocery-hero-ad',
      productId,
      elements: [
        {
          id: 'price',
          type: 'price',
          field: 'price',
          frame: { xMm: 5, yMm: 5, wMm: 30, hMm: 10 },
          style: { ...DEFAULT_PRICE_STYLE },
        },
        {
          id: 'barcode',
          type: 'barcode',
          frame: { xMm: 5, yMm: 16, wMm: 40, hMm: 12 },
          symbology: 'EAN13',
          source: 'barcode',
          showText: true,
          quietZone: true,
          color: '#000000',
          background: '#ffffff',
        },
      ],
    };
    return node;
  }

  function renderAd(productId: string | null): string {
    hoisted.state = {
      ...useProjectStore.getState(),
      nodes: [adNode(productId)],
      products: {
        rice: {
          id: 'rice',
          name: 'Basmati Rice',
          price: 9500,
          barcode: '6221031492105',
        },
      },
      productOrder: ['rice'],
      editingLabelId: 'ad',
    };
    return renderDialog();
  }

  it('says product fields come out empty, like the print formats do', () => {
    const html = renderAd(null);
    expect(html).toMatch(/class="export-format is-active"[^>]*>(?:(?!<\/button>)[\s\S])*?Image/);
    expect(html).toContain('1 design has no product');
    expect(html).toContain('Product fields such as the name and price will come out empty.');
    // No barcode box that the PNG would never draw.
    expect(html).not.toContain('label-canvas__code-error');
    expect(html).not.toContain('No barcode value');
  });

  it('stays quiet once a product is bound', () => {
    const html = renderAd('rice');
    expect(html).not.toContain('has no product');
    expect(html).not.toContain('label-canvas__code-error');
  });
});

describe('export dialog print copies', () => {
  function bound(id: string, productId: string): LabelNodeShape {
    const node = labelNode(id, `Design ${id}`);
    return { ...node, data: { ...node.data, productId } };
  }

  const products: Record<string, Product> = {
    milk: { id: 'milk', name: 'Milk', price: 3850, copies: 30 },
    salt: { id: 'salt', name: 'Salt', price: 900 },
  };

  function renderWithCopies(patch: Partial<SheetConfig>): string {
    const base = useProjectStore.getState();
    hoisted.state = {
      ...base,
      nodes: [bound('a', 'milk'), bound('b', 'salt')],
      products,
      productOrder: ['milk', 'salt'],
      sheet: { ...base.sheet, presetId: null, ...patch },
    };
    return renderDialog();
  }

  const fact = (html: string, label: string): string | null => {
    const match = new RegExp(`<dt>${label}</dt><dd>([^<]*)</dd>`).exec(html);
    return match ? match[1]! : null;
  };

  it("counts sheet tags and pages from each product's own copies", () => {
    const html = renderWithCopies({ copiesPerProduct: 2 });
    const plan = planSheet(hoisted.state.sheet, 60, 30, 32);

    expect(fact(html, 'Designs')).toBe('2 designs · 60 × 30 mm');
    expect(fact(html, 'Pages')).toBe(`${plan.pageCount} pages`);
    expect(fact(html, 'Copies')).toBe('1 product sets its own · default 2 · 32 labels');
  });

  it('labels the sheet-wide count as the default', () => {
    const html = renderWithCopies({ copiesPerProduct: 1 });
    const field = controlMarkup(html, 'Default copies per product');
    expect(field).toContain('value="1"');
    expect(field).toContain('max="999"');
    expect(html).not.toContain('>Copies per product<');
  });
});

describe('image file type fields', () => {
  type FieldProps = Parameters<typeof ImageFileTypeFields>[0];
  const render = (props: Partial<FieldProps>): string =>
    renderToStaticMarkup(
      createElement(ImageFileTypeFields, {
        value: 'png',
        quality: 0.92,
        webpSupported: true,
        onChangeType: () => {},
        onChangeQuality: () => {},
        ...props,
      }),
    );
  const button = (html: string, label: string): string => {
    const at = html.indexOf(`<span>${label}</span>`);
    expect(at, `no ${label} option`).toBeGreaterThan(-1);
    return html.slice(html.lastIndexOf('<button', at), at);
  };

  it('offers PNG, JPEG and WebP with PNG pressed and no quality slider', () => {
    const html = render({});
    expect(button(html, 'PNG')).toContain('aria-pressed="true"');
    expect(button(html, 'JPEG')).toContain('aria-pressed="false"');
    expect(button(html, 'WebP')).not.toContain('aria-disabled');
    expect(html).not.toContain('type="range"');
    expect(html).not.toContain('<span>PDF</span>');
    expect(html).not.toContain('can’t save WebP');
    expect(html).toContain('<span>File type</span>');
    expect(render({ showLabel: false })).not.toContain('<span>File type</span>');
    expect(render({ showLabel: false })).toContain('aria-label="File type"');
  });

  it('shows the quality slider for JPEG and WebP', () => {
    for (const value of ['jpeg', 'webp'] as const) {
      const html = render({ value, quality: 0.85 });
      expect(html).toContain('type="range"');
      expect(html).toContain('min="0.5"');
      expect(html).toContain('max="1"');
      expect(html).toContain('value="0.85"');
      expect(html).toContain('85%');
    }
  });

  it("disables WebP with a tooltip where the browser can't encode it", () => {
    const html = render({ webpSupported: false });
    const webp = button(html, 'WebP');
    expect(webp).toContain('aria-disabled="true"');
    expect(webp).toContain('This browser can’t save WebP images');
    expect(html).toContain('WebP is unavailable here');
  });

  it('adds PDF for the archive and hides quality when it is chosen', () => {
    const html = render({
      includePdf: true,
      value: 'pdf',
      label: 'One file per design',
    });
    expect(html).toContain('One file per design');
    expect(button(html, 'PDF')).toContain('aria-pressed="true"');
    expect(html).not.toContain('type="range"');
  });
});

describe('export dialog copy image', () => {
  it('keeps Copy image off the print formats even where the clipboard takes images', () => {
    vi.stubGlobal('ClipboardItem', class {});
    vi.stubGlobal('navigator', { clipboard: { write: async () => {} } });
    try {
      const html = renderDialog();
      expect(html).toContain('Download PDF');
      expect(html).not.toContain('Copy image');
      expect(html).not.toContain('Share…');
    } finally {
      vi.unstubAllGlobals();
    }
  });
});

describe('export dialog rail', () => {
  it('badges the image formats with the default PNG and the rest by type', () => {
    const html = renderDialog();
    const badges = [...html.matchAll(/export-format__ext">([^<]+)</g)].map((match) => match[1]);
    expect(badges).toEqual(['PDF', 'PDF', 'PDF', 'PNG', 'PNG', 'SVG', 'ZIP', 'JSON']);
    expect(html).toContain('Download PDF');
  });
});

describe('export dialog label printer', () => {
  function renderWith(node: LabelNodeShape): string {
    hoisted.state = { ...useProjectStore.getState(), nodes: [node] };
    return renderDialog();
  }

  it('opens a roll-sized design on the label printer with its roll picked', () => {
    const node = labelNode('rice', 'Rice tag');
    node.data.size = { widthMm: 90, heightMm: 29, sizeId: 'roll-dk-11201' };
    const html = renderWith(node);

    expect(html).toMatch(
      /class="export-format is-active"[^>]*>(?:(?!<\/button>)[\s\S])*?Label printer/,
    );
    expect(html).toContain('<option value="brother-ql" selected="">');
    expect(html).toContain('<option value="dk-11201" selected="">');
    expect(html).toContain('Actual size · turned 90°');
    expect(html).toContain('29 × 90 mm');
    expect(html).toContain('set Paper size to the 29 × 90 mm label (DK-11201)');
    expect(html).toMatch(/<svg[^>]*lucide-printer[\s\S]*?Print<\/button>/);
  });

  it("moves to a printer that takes the design's roll", () => {
    const node = labelNode('parcel', 'Parcel');
    node.data.size = { widthMm: 102, heightMm: 152, sizeId: 'roll-dk-11241' };
    const html = renderWith(node);
    expect(html).toContain('<option value="brother-ql-wide" selected="">');
    expect(html).toContain('<option value="dk-11241" selected="">');
  });

  it('keeps other designs on the print sheet', () => {
    expect(renderWith(labelNode('a', 'Shelf'))).toMatch(
      /class="export-format is-active"[^>]*>(?:(?!<\/button>)[\s\S])*?Print sheet/,
    );
  });

  it('offers the roll controls without the sheet and image ones', () => {
    const node = labelNode('rice', 'Rice tag');
    node.data.size = { widthMm: 62, heightMm: 29, sizeId: 'roll-dk-11209' };
    const html = renderWith(node);

    // A long roll name is cut short in its select, so the select carries it.
    expect(controlMarkup(html, 'Label roll')).toContain(
      'title="DK-11209 · Small address labels · 62 × 29 mm"',
    );
    expect(controlMarkup(html, '<span>Label printer</span>')).toContain('title="Brother QL"');

    for (const label of ['Label roll', 'Rotation'])
      expect(controlMarkup(html, label)).toContain('<select');
    expect(html).toContain('<option value="brother-ql" selected="">');
    expect(html).toContain('Size on the label');
    // The start slot and printer nudge lay a grid out on a sheet; a roll feeds
    // one design per page, so they stay on the print sheet.
    for (const gone of [
      'Start at label',
      'Nudge right (mm)',
      'Download alignment test page',
      'Crop marks',
      '<span>File type</span>',
      'type="range"',
    ])
      expect(html).not.toContain(gone);
  });

  it('warns about an unprintable code unless a rule hides it', () => {
    const rollNode = (showWhen?: { when: 'has'; field: 'oldPrice' }) => {
      const node = labelNode('codes', 'Codes');
      node.data.size = { widthMm: 62, heightMm: 29, sizeId: 'roll-dk-11209' };
      node.data.productId = 'milk';
      node.data.elements = [
        {
          id: 'barcode',
          type: 'barcode',
          frame: { xMm: 5, yMm: 5, wMm: 40, hMm: 14 },
          symbology: 'EAN13',
          source: 'literal',
          literal: '4006381333930',
          showText: true,
          quietZone: true,
          color: '#000000',
          background: '#ffffff',
          showWhen,
        },
      ];
      return node;
    };
    const render = (node: LabelNodeShape) => {
      const base = useProjectStore.getState();
      hoisted.state = {
        ...base,
        nodes: [node],
        products: {
          milk: { id: 'milk', name: 'Milk', price: 3850 },
        } as Record<string, Product>,
        productOrder: ['milk'],
      };
      return renderDialog();
    };

    expect(render(rollNode())).toContain('1 barcode or QR code won’t print');
    expect(render(rollNode({ when: 'has', field: 'oldPrice' }))).not.toContain('won’t print');
  });

  it("counts each product's own print copies as its own label", () => {
    const base = useProjectStore.getState();
    const bound = (id: string, productId: string) => {
      const node = labelNode(id, `Design ${id}`);
      node.data.size = { widthMm: 62, heightMm: 29, sizeId: 'roll-dk-11209' };
      return { ...node, data: { ...node.data, productId } };
    };
    hoisted.state = {
      ...base,
      nodes: [bound('a', 'milk'), bound('b', 'salt')],
      products: {
        milk: { id: 'milk', name: 'Milk', price: 3850, copies: 30 },
        salt: { id: 'salt', name: 'Salt', price: 900 },
      } as Record<string, Product>,
      productOrder: ['milk', 'salt'],
      sheet: { ...base.sheet, copiesPerProduct: 2 },
    };
    const html = renderDialog();
    const fact = (label: string) =>
      new RegExp(`<dt>${label}</dt><dd>([^<]*)</dd>`).exec(html)?.[1] ?? null;

    expect(fact('Labels')).toBe('32 labels');
    expect(fact('Copies')).toBe('1 product sets its own · default 2');
    expect(fact('Roll')).toContain('DK-11209');
  });
});

describe('export dialog spacing fields', () => {
  it('types gutters with the same bounds as the margins', () => {
    setSheetState({ presetId: null, gutterMm: { x: 4, y: 6 } });
    const html = renderDialog();
    const margin = controlMarkup(html, 'Margin top (mm)');
    for (const label of ['Gutter X (mm)', 'Gutter Y (mm)']) {
      const gutter = controlMarkup(html, label);
      for (const attr of ['min="0"', 'max="2000"', 'step="0.5"']) {
        expect(gutter).toContain(attr);
        expect(margin).toContain(attr);
      }
    }
  });
});

describe('custom label roll fields', () => {
  function renderRoll(patch: Partial<LabelPrintSetup>): string {
    const setup: LabelPrintSetup = {
      ...DEFAULT_LABEL_PRINT_SETUP,
      stockId: CUSTOM_STOCK_ID,
      ...patch,
    };
    return renderToStaticMarkup(
      createElement(LabelPrinterOptions, {
        setup,
        resolved: resolveLabelPrinter(setup),
        onChange: () => {},
      }),
    );
  }

  it('shows the width and edge the roll is built with, not the raw ones', () => {
    // 100 mm is wider than a Brother QL takes and a 10 mm edge is more than a
    // 30 mm label allows, so the stage and PDF use 62 mm and 7.5 mm.
    const html = renderRoll({
      printerId: 'brother-ql',
      custom: { kind: 'die-cut', widthMm: 100, lengthMm: 30, marginMm: 10 },
    });
    expect(controlMarkup(html, 'Width across (mm)')).toContain('value="62"');
    expect(controlMarkup(html, 'Width across (mm)')).toContain('max="62"');
    expect(controlMarkup(html, 'Length (mm)')).toContain('value="30"');
    const edge = controlMarkup(html, 'Unprinted edge (mm)');
    expect(edge).toContain('value="7.5"');
    expect(edge).toContain('max="7.5"');
  });

  it('keeps values that fit as typed', () => {
    const html = renderRoll({
      printerId: 'other',
      custom: { kind: 'die-cut', widthMm: 100, lengthMm: 60, marginMm: 2 },
    });
    expect(controlMarkup(html, 'Width across (mm)')).toContain('value="100"');
    expect(controlMarkup(html, 'Unprinted edge (mm)')).toContain('value="2"');
  });
});

describe('export dialog scope picker', () => {
  function renderWithSelection(selected: boolean[]): string {
    const base = useProjectStore.getState();
    hoisted.state = {
      ...base,
      nodes: selected.map((isSelected, index) => ({
        ...labelNode(`n${index}`, `Design ${index}`),
        selected: isSelected,
      })),
      products: {},
      productOrder: [],
      sheet: { ...base.sheet, presetId: null },
    };
    return renderDialog();
  }

  it('counts the selected designs', () => {
    const html = renderWithSelection([true, false, true]);
    expect(html).toContain('<option value="selected">Selected designs (2)</option>');
  });

  it('disables “Selected designs” with a reason while nothing is selected', () => {
    const html = renderWithSelection([false, false]);
    expect(html).toContain(
      '<option value="selected" disabled="" title="Select designs on the canvas first">Selected designs</option>',
    );
    expect(html).toContain('<option value="all" selected="">Everything on canvas</option>');
  });
});

describe('export dialog start label picker', () => {
  const pickButton = (html: string): string => {
    const match = /<button[^>]*>(?:(?!<\/button>).)*Choose on the preview<\/button>/.exec(html);
    expect(match, 'no Choose on the preview button').not.toBeNull();
    return match![0];
  };

  it("says why the preview can't be picked from", () => {
    setSheetState({ presetId: null });
    hoisted.state = { ...hoisted.state, nodes: [] };
    const pick = pickButton(renderDialog());
    expect(pick).toContain('disabled');
    expect(pick).toContain('title="Add a design to print first"');
  });

  it('carries no reason while picking is available', () => {
    setSheetState({ presetId: PRESET_ID });
    hoisted.state = {
      ...hoisted.state,
      nodes: [labelNode('a', 'Fresh Milk')],
    };
    const pick = pickButton(renderDialog());
    expect(pick).not.toContain('disabled');
    expect(pick).not.toContain('title=');
  });
});

describe("export dialog sheet that doesn't fit", () => {
  const button = (html: string, text: string): string => {
    const match = new RegExp(`<button[^>]*>(?:(?!</button>).)*${text}</button>`).exec(html);
    expect(match, `no ${text} button`).not.toBeNull();
    return match![0];
  };
  const fact = (html: string, label: string): string | null =>
    new RegExp(`<dt>${label}</dt><dd>([^<]*)</dd>`).exec(html)?.[1] ?? null;
  const reason = 'The design doesn’t fit on the page yet — fix that first';

  function renderTall(top: number): string {
    setSheetState({
      presetId: null,
      copiesPerProduct: 30,
      marginMm: { top, right: 10, bottom: 10, left: 10 },
    });
    hoisted.state = {
      ...hoisted.state,
      nodes: [labelNode('a', 'Fresh Milk')],
      products: {},
      productOrder: [],
    };
    return renderDialog();
  }

  it("has no layout or pages and can't be downloaded or printed", () => {
    const html = renderTall(280);
    expect(fact(html, 'Layout')).toBe('Doesn’t fit the page');
    expect(fact(html, 'Pages')).toBe('—');
    const download = button(html, 'Download PDF');
    expect(download).toContain('disabled');
    expect(download).toContain(`data-tip="${reason}"`);
    expect(download).not.toContain('data-tip-shortcut');
    const print = button(html, 'Print');
    expect(print).toContain('disabled');
    expect(print).toContain(`data-tip="${reason}"`);
    // Only the first page is previewed, so there are no pages to step through.
    expect(html).not.toContain('aria-label="Preview pages"');
    expect(html).toContain('aria-label="Page 1 of 1: 3 designs');
    expect(html).toContain('Label is taller than the printable area');
  });

  it('lays out and exports once the designs fit', () => {
    const html = renderTall(10);
    expect(fact(html, 'Layout')).toBe('3 × 8 · 24 per page');
    expect(fact(html, 'Pages')).toBe('2 pages');
    const download = button(html, 'Download PDF');
    expect(download).not.toContain('disabled');
    expect(download).toContain('data-tip="Download PDF"');
    expect(button(html, 'Print')).not.toContain('disabled');
    expect(html).toContain('<span aria-live="polite">Page 1 of 2</span>');
  });
});

describe('export dialog long names', () => {
  it('titles the heading, stage caption and file name, which can be cut short', () => {
    const base = useProjectStore.getState();
    const projectName = 'Ramadan offers for every branch across the region';
    hoisted.state = {
      ...base,
      meta: { ...base.meta, name: projectName },
      nodes: [labelNode('a', 'Fresh Milk'), labelNode('b', 'Orange Juice')],
      products: {},
      productOrder: [],
      sheet: { ...base.sheet, presetId: null },
    };
    const html = renderDialog();

    const heading = `${projectName} · 2 designs · 0 products`;
    expect(html).toContain(`<p dir="auto" title="${heading}">${heading}</p>`);
    expect(html).toMatch(
      /<span class="export-stage__caption" dir="auto" title="(A4 portrait · 210 × 297 mm)">\1<\/span>/,
    );
    expect(html).toMatch(
      /<dd dir="auto" title="(ramadan-offers-for-every-branch-across-the-region-sheet-[^"]+\.pdf)">\1<\/dd>/,
    );
  });
});

describe('export dialog status notes', () => {
  const render = (note: Parameters<typeof ActionNoteStatus>[0]['note']) =>
    renderToStaticMarkup(createElement(ActionNoteStatus, { note }));

  it("warns when settings can't be remembered on this device", () => {
    const html = render('unsaved');
    expect(html).toContain('data-note="unsaved"');
    expect(html).toContain('role="status"');
    expect(html).toContain('Settings couldn’t be saved — browser storage is full or blocked');
    expect(html).toContain('lucide-circle-alert');
    expect(html).not.toContain('lucide-check');
  });

  it('keeps the tick for a finished copy', () => {
    const html = render('copied');
    expect(html).toContain('lucide-check');
    expect(html).toContain('title="Copied as a PNG. Paste it anywhere."');
  });
});

describe('export dialog preview pager', () => {
  const rollNode = (id: string): LabelNodeShape => {
    const node = labelNode(id, `Rice ${id}`);
    node.data.size = { widthMm: 62, heightMm: 29, sizeId: 'roll-dk-11209' };
    return node;
  };

  it('pages through labels on the label printer', () => {
    hoisted.state = {
      ...useProjectStore.getState(),
      nodes: [rollNode('a'), rollNode('b'), rollNode('c')],
      products: {},
      productOrder: [],
    };
    const html = renderDialog();
    expect(html).toContain('aria-label="Preview labels"');
    expect(html).toContain('<span aria-live="polite">Label 1 of 3</span>');
    expect(html).toMatch(
      /aria-label="Previous label"(?: tabindex="(?:0|-1)")? data-tip="Previous label"/,
    );
    expect(html).toMatch(/aria-label="Next label"(?: tabindex="(?:0|-1)")? data-tip="Next label"/);
    expect(html).not.toContain('Page 1 of 3');
  });

  it('keeps pages for the print-ready PDF and the sheet', () => {
    setSheetState({ presetId: PRESET_ID, copiesPerProduct: 30 });
    hoisted.state = {
      ...hoisted.state,
      nodes: [labelNode('a', 'Fresh Milk')],
      products: {},
      productOrder: [],
    };
    const html = renderDialog();
    expect(html).toContain('<span aria-live="polite">Page 1 of 2</span>');
    expect(html).toMatch(/aria-label="Next page"(?: tabindex="(?:0|-1)")? data-tip="Next page"/);
  });
});

describe('export dialog tooltips', () => {
  it('uses the shared tooltip for Close and the export shortcut', () => {
    hoisted.state = {
      ...useProjectStore.getState(),
      nodes: [labelNode('a', 'Fresh Milk')],
      products: {},
      productOrder: [],
    };
    const html = renderDialog();
    const close = /<button[^>]*aria-label="Close export"[^>]*>/.exec(html);
    expect(close?.[0]).toContain(
      'data-tip="Close" data-tip-shortcut="Esc" aria-keyshortcuts="Escape"',
    );
    expect(close?.[0]).not.toContain('title=');
    const primary = /<button[^>]*class="button button--primary"[^>]*>/.exec(html);
    expect(primary?.[0]).toMatch(
      /data-tip="[^"]+" data-tip-shortcut="(⌘↵|Ctrl\+Enter)" aria-keyshortcuts="(Meta|Control)\+Enter"/,
    );
    expect(primary?.[0]).not.toContain('title=');
  });
});

describe('export dialog switches', () => {
  it('draw the shared switch track right after their switch input', () => {
    const html = renderToStaticMarkup(
      createElement(SwitchField, {
        label: 'Transparent background',
        checked: true,
        onChange: () => {},
      }),
    );
    expect(html).toMatch(
      /<input type="checkbox" role="switch"[^>]*checked=""\/><span class="switch export-switch__track" aria-hidden="true"><\/span>/,
    );
  });

  it('are named by their label alone and described by their hint', () => {
    const html = renderToStaticMarkup(
      createElement(SwitchField, {
        label: 'Transparent background',
        hint: 'PNG only',
        checked: false,
        onChange: () => {},
      }),
    );
    const labelId = /<span id="([^"]+)" class="export-switch__label">/.exec(html)?.[1];
    const hintId = /<span id="([^"]+)" class="export-switch__hint">/.exec(html)?.[1];
    expect(labelId).toBeTruthy();
    expect(hintId).toBeTruthy();
    expect(html).toContain(`aria-labelledby="${labelId}" aria-describedby="${hintId}"`);
  });

  it('tell screen readers why a locked switch is locked', () => {
    const html = renderToStaticMarkup(
      createElement(SwitchField, {
        label: 'Centre the grid on the page',
        hint: 'Equal white space on every side',
        checked: false,
        disabled: true,
        title: 'Presets fix where the grid sits on the page',
        onChange: () => {},
      }),
    );
    const hintId = /<span id="([^"]+)" class="export-switch__hint">/.exec(html)?.[1];
    const titleId =
      /<span id="([^"]+)" class="lp-sr-only">Presets fix where the grid sits on the page<\/span>/.exec(
        html,
      )?.[1];
    expect(titleId).toBeTruthy();
    expect(html).toContain(`aria-describedby="${hintId} ${titleId}"`);
  });
});
