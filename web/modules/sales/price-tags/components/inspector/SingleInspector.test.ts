import { createElement, isValidElement } from 'react';
import type { FunctionComponent, ReactElement, ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';
import type { LabelElement, LabelNodeShape, Product, ProjectSettings } from '../../lib/types';
import type { PriceElement } from '../../lib/types';

// renderToStaticMarkup reads zustand's server snapshot, so state is fed directly.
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
const { createElement: createLabelElement } = await import('../../lib/elementFactory');
const { ElementInspector } = await import('./ElementInspector');

const SIZE = { labelWidthMm: 60, labelHeightMm: 30 };

function element<T extends LabelElement>(
  id: string,
  type: T['type'],
  patch: Partial<T> = {},
): LabelElement {
  return { ...createLabelElement(type, SIZE), id, ...patch } as LabelElement;
}

function render(
  item: LabelElement,
  options: {
    product?: Product | undefined;
    settings?: Partial<ProjectSettings> | undefined;
  } = {},
): string {
  const node: LabelNodeShape = {
    id: 'design',
    type: 'label',
    position: { x: 0, y: 0 },
    data: {
      name: 'Shelf tag',
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId: options.product ? options.product.id : null,
      background: { fill: '#ffffff' },
      elements: [item],
    },
  };
  const base = useProjectStore.getState();
  hoisted.state = {
    ...base,
    nodes: [node],
    products: options.product ? { [options.product.id]: options.product } : {},
    settings: { ...base.settings, ...options.settings },
    selectedElementIds: [item.id],
    editingLabelId: 'design',
  };
  return renderToStaticMarkup(createElement(ElementInspector, { nodeId: 'design' }));
}

function fieldsets(html: string): string[] {
  return [...html.matchAll(/<fieldset class="inspector-section__fields"[^>]*>/g)].map(
    ([tag]) => tag,
  );
}

beforeEach(() => {
  useProjectStore.getState().loadDoc(emptyDoc('Single inspector test'));
});

describe('a locked element', () => {
  it('keeps its content and style read-only but lock and hide usable', () => {
    const html = render(element('t', 'text', { locked: true }));
    expect(html).toContain('Locked — unlock to move, edit or delete it.');
    expect(html).toMatch(/<\/svg>Unlock<\/button>/);
    const [layoutBody, ...rest] = fieldsets(html);
    expect(layoutBody).not.toContain('disabled');
    expect(html).toContain(
      '<fieldset class="inspector-grid inspector-grid--frame" role="none" disabled="">',
    );
    // Show when, Content, Typography and Effects.
    expect(rest).toHaveLength(4);
    for (const set of rest) expect(set).toContain('disabled=""');
    expect(html).toMatch(
      /data-tip="Unlock" data-tip-shortcut="[^"]+" aria-keyshortcuts="[^"]+" aria-label="Lock" aria-pressed="true">/,
    );
    expect(html).not.toMatch(/aria-label="Lock"[^>]*disabled/);
    expect(html).toMatch(
      /data-tip="Unlock it first — a lock also blocks deleting" aria-label="Unlock it first — a lock also blocks deleting"[^>]*disabled=""/,
    );
    expect(html).toMatch(/aria-label="Duplicate"[^>]*>/);
    expect(html).not.toMatch(/aria-label="Duplicate"[^>]*disabled/);
  });

  it('leaves an unlocked element editable', () => {
    const html = render(element('t', 'text'));
    expect(html).not.toContain('Locked — unlock');
    expect(html).not.toMatch(/<fieldset[^>]*disabled/);
    expect(html).toMatch(
      /data-tip="Lock" data-tip-shortcut="[^"]+" aria-keyshortcuts="[^"]+" aria-label="Lock"/,
    );
    expect(html).toMatch(
      /data-tip="Hide" data-tip-shortcut="[^"]+" aria-keyshortcuts="[^"]+" aria-label="Hide"/,
    );
    expect(html).not.toMatch(/<button[^>]*class="icon-btn[^>]*title=/);
  });

  it('shows the layer step shortcuts on Bring forward and Send backward', () => {
    const html = render(element('t', 'text'));
    expect(html).toMatch(
      /data-tip="Bring forward" data-tip-shortcut="(⌥↑|Alt\+↑)" aria-keyshortcuts="Alt\+ArrowUp" aria-label="Bring forward"/,
    );
    expect(html).toMatch(
      /data-tip="Send backward" data-tip-shortcut="(⌥↓|Alt\+↓)" aria-keyshortcuts="Alt\+ArrowDown" aria-label="Send backward"/,
    );
    expect(html).toMatch(/data-tip="Bring to front" data-tip-shortcut="(⌘\]|Ctrl\+\])"/);
  });

  it('names the pressed lock and hide toggles by what a click does', () => {
    const html = render(element('t', 'text', { locked: true, hidden: true }));
    expect(html).toMatch(/data-tip="Unlock"[^>]*aria-label="Lock"[^>]*aria-pressed="true"/);
    expect(html).toMatch(/data-tip="Show"[^>]*aria-label="Hide"[^>]*aria-pressed="true"/);
  });

  it('leads the header line with its status and keeps it whole as a title', () => {
    const html = render(element('t', 'text', { locked: true, hidden: true }));
    expect(html).toMatch(
      /<p class="inspector-header__meta" title="(Locked · Hidden · Text · [^"]+ mm)">\1<\/p>/,
    );
    const ruled = render(element('t', 'text', { hidden: true, showWhen: { when: 'onSale' } }));
    expect(ruled).toMatch(
      /<p class="inspector-header__meta" title="Hidden · Text · [^"]+ mm"><span class="inspector-rule-badge/,
    );
  });
});

type AnyProps = Record<string, unknown> & { children?: ReactNode | undefined };

/** Every element in a tree, props that hold elements included. */
function elementsIn(node: unknown): ReactElement<AnyProps>[] {
  if (Array.isArray(node)) return node.flatMap(elementsIn);
  if (!isValidElement<AnyProps>(node)) return [];
  return [node, ...Object.values(node.props).flatMap(elementsIn)];
}

function textOf(node: unknown): string {
  if (typeof node === 'string') return node;
  if (Array.isArray(node)) return node.map(textOf).join('');
  return isValidElement<AnyProps>(node) ? textOf(node.props.children) : '';
}

/** The single inspector's own element tree, rendered with the given state. */
function inspectorTree(
  elements: LabelElement[],
  selected: string,
  actions: Partial<ProjectState>,
): ReactElement<AnyProps>[] {
  hoisted.state = {
    ...useProjectStore.getState(),
    nodes: [
      {
        id: 'design',
        type: 'label',
        position: { x: 0, y: 0 },
        data: {
          name: 'Shelf tag',
          templateId: null,
          size: { widthMm: 60, heightMm: 30, sizeId: null },
          productId: null,
          background: { fill: '#ffffff' },
          elements,
        },
      },
    ],
    selectedElementIds: [selected],
    editingLabelId: 'design',
    ...actions,
  };
  let tree: ReactNode = null;
  const Probe = () => {
    const single = ElementInspector({ nodeId: 'design' });
    tree = (single.type as FunctionComponent<AnyProps>)(single.props) as ReactNode;
    return null;
  };
  renderToStaticMarkup(createElement(Probe));
  return elementsIn(tree);
}

describe('handoffs', () => {
  it('moves focus to the lock toggle before Unlock removes the callout', () => {
    const updateElement = vi.fn();
    const tree = inspectorTree([element('t', 'text', { locked: true })], 't', {
      updateElement,
    });
    const lock = tree.find((entry) => entry.props.title === 'Lock' && 'buttonRef' in entry.props);
    const focus = vi.fn();
    (lock?.props.buttonRef as { current: unknown }).current = { focus };
    const unlock = tree.find(
      (entry) => entry.type === 'button' && textOf(entry).includes('Unlock'),
    );
    (unlock?.props.onClick as () => void)();

    expect(focus).toHaveBeenCalledOnce();
    expect(updateElement).toHaveBeenCalledWith(
      'design',
      't',
      { locked: undefined },
      expect.any(String),
    );
    expect(focus.mock.invocationCallOrder[0]).toBeLessThan(
      updateElement.mock.invocationCallOrder[0]!,
    );
  });
});

function sectionBody(html: string, title: string): string {
  const start = html.indexOf(`inspector-section__title">${title}<`);
  expect(start, `section ${title}`).toBeGreaterThan(-1);
  const end = html.indexOf('</section>', start);
  return html.slice(start, end);
}

describe('arrange', () => {
  it('steps past hidden layers like the element menu and ⌥↑', () => {
    const stepElements = vi.fn();
    const tree = inspectorTree(
      [element('a', 'text'), element('b', 'shape'), element('h', 'shape', { hidden: true })],
      'b',
      { stepElements },
    );
    const arrange = tree.find((entry) => 'onStep' in entry.props);
    const canMove = arrange?.props.canMove as (to: string) => boolean;
    expect(canMove('up')).toBe(false);
    expect(canMove('front')).toBe(true);
    expect(canMove('down')).toBe(true);
    (arrange?.props.onStep as (to: string) => void)('down');
    expect(stepElements).toHaveBeenCalledWith('design', ['b'], 'down');
  });
});

describe('layout', () => {
  it('bounds typed positions like a drag', () => {
    const html = render(
      element('t', 'text', {
        frame: { xMm: 10, yMm: 5, wMm: 20, hMm: 10 },
      }),
    );
    const layout = sectionBody(html, 'Layout');
    expect(layout).toMatch(
      /aria-label="X position \(mm\)" aria-valuenow="10" aria-valuemin="-2" aria-valuemax="42"/,
    );
    expect(layout).toMatch(
      /aria-label="Y position \(mm\)" aria-valuenow="5" aria-valuemin="-2" aria-valuemax="22"/,
    );
  });
});

function summaryOf(html: string, title: string): string | undefined {
  return new RegExp(
    `inspector-section__title">${title}</span><span class="inspector-section__summary">([^<]*)<`,
  ).exec(html)?.[1];
}

/** The switch that follows a toggle row's label. */
function toggle(html: string, label: string): string {
  const match = new RegExp(`toggle-row__label">${label}</span>.*?(<input[^>]*>)`).exec(html);
  expect(match, `toggle ${label}`).not.toBeNull();
  return match?.[1] ?? '';
}

describe('text and price background box', () => {
  it('offers the box switched off until the element has one', () => {
    const html = render(element('t', 'text'));
    const effects = sectionBody(html, 'Effects');
    expect(toggle(effects, 'Background box')).not.toContain('checked');
    expect(effects).toContain('Fills the frame behind the text');
    expect(effects).not.toContain('Box colour');
    expect(summaryOf(html, 'Effects')).toBe('None');
  });

  it('edits the box a text element prints', () => {
    const html = render(
      element('t', 'text', {
        background: { fill: '#ffe14d', radiusMm: 2, paddingMm: 1.5 },
      }),
    );
    const effects = sectionBody(html, 'Effects');
    expect(toggle(effects, 'Background box')).toContain('checked=""');
    expect(effects).not.toContain('Fills the frame behind the text');
    expect(effects).toContain('aria-label="Box colour hex value"');
    expect(effects).toContain('value="FFE14D"');
    expect(effects).toMatch(/aria-label="Padding \(mm\)" aria-valuenow="1.5"/);
    expect(effects).toMatch(/aria-label="Corner radius \(mm\)" aria-valuenow="2"/);
    expect(summaryOf(html, 'Effects')).toBe('Box');
  });

  it('offers the same box on price elements', () => {
    const html = render(
      element('p', 'price', {
        background: { fill: '#111827', radiusMm: 0, paddingMm: 0 },
      }),
    );
    const effects = sectionBody(html, 'Effects');
    expect(toggle(effects, 'Background box')).toContain('checked=""');
    expect(effects).toContain('value="111827"');
    expect(summaryOf(html, 'Effects')).toBe('Box');
  });
});

describe('effect summaries', () => {
  it('leaves out an outline and a shadow the renderer skips', () => {
    const text = element('t', 'text');
    if (text.type !== 'text') throw new Error('expected text');
    const html = render({
      ...text,
      style: {
        ...text.style,
        stroke: { color: '#000000', widthMm: 0 },
        shadow: { dxMm: 0, dyMm: 0, blurMm: 0, color: '#000000' },
      },
    });
    expect(summaryOf(html, 'Effects')).toBe('None');
    // The switches still show what is stored, so the effect can be tuned.
    expect(toggle(html, 'Outline')).toContain('checked=""');
    expect(toggle(html, 'Shadow')).toContain('checked=""');
  });

  it('names the effects that draw', () => {
    const text = element('t', 'text');
    if (text.type !== 'text') throw new Error('expected text');
    const html = render({
      ...text,
      style: {
        ...text.style,
        stroke: { color: '#000000', widthMm: 0.3 },
        shadow: { dxMm: 0, dyMm: 0, blurMm: 0.5, color: '#000000' },
      },
    });
    expect(summaryOf(html, 'Effects')).toBe('Outline · Shadow');
  });

  it('does the same for a shape shadow', () => {
    const flat = { dxMm: 0, dyMm: 0, blurMm: 0, color: '#000000' };
    expect(summaryOf(render(element('s', 'shape', { shadow: flat })), 'Effects')).toBe('None');
    expect(
      summaryOf(render(element('s', 'shape', { shadow: { ...flat, dyMm: 0.4 } })), 'Effects'),
    ).toBe('Shadow');
  });

  it('offers Reset only for a photo that is really adjusted', () => {
    const neutral = {
      brightness: 1,
      contrast: 1,
      saturation: 1,
      grayscale: 0,
    };
    const reset = (html: string) =>
      /<button(?: tabindex="(?:0|-1)")? type="button" class="button button--small"( disabled="")?>[^]*?Reset<\/button>/.exec(
        html,
      );
    expect(reset(render(element('i', 'image')))?.[1]).toBeDefined();
    expect(reset(render(element('i', 'image', { adjust: neutral })))?.[1]).toBeDefined();
    const edited = reset(render(element('i', 'image', { adjust: { ...neutral, contrast: 1.2 } })));
    expect(edited).not.toBeNull();
    expect(edited?.[1]).toBeUndefined();
  });
});

const product: Product = { id: 'p1', name: 'Green tea', price: 1250 };

describe('price fields', () => {
  it('lets a price element show the multi-buy deal', () => {
    const html = render(element('p', 'price'));
    expect(html).toContain('<option value="multiBuyPrice">Multi-buy deal</option>');
    expect(html).toContain('<option value="multiBuyUnit">Multi-buy unit price</option>');
  });

  it('explains what fills each field', async () => {
    const { priceFieldNote } = await import('./ElementInspector');
    const settings = { vatRate: undefined, showUnitPrice: true };
    expect(priceFieldNote('multiBuyPrice', product, settings)).toBe(
      'Green tea has no multi-buy deal yet. Add a deal price in the Products panel to fill this field.',
    );
    expect(
      priceFieldNote('multiBuyUnit', { ...product, multiBuy: { qty: 2, price: 2000 } }, settings),
    ).toBe('Filled from the multi-buy deal on Green tea.');
    expect(priceFieldNote('unitPrice', product, settings)).toBe('Filled from Green tea.');
    expect(
      priceFieldNote('unitPrice', product, {
        ...settings,
        showUnitPrice: false,
      }),
    ).toBe('Turn on Show unit price in Project settings to fill this field.');
    expect(priceFieldNote('price', product, settings)).toBe(
      'Filled from Green tea. Changing an amount here updates that product everywhere.',
    );
    expect(priceFieldNote('vatAmount', null, settings)).toBe(
      'Set a VAT rate in Project settings to fill this field.',
    );
  });

  it("labels the bound product's was price as the Products panel does", () => {
    const html = render(element('p', 'price', { field: 'oldPrice' } as Partial<PriceElement>), {
      product: { ...product, oldPrice: 1500 },
    });
    const price = sectionBody(html, 'Price');
    expect(price).toContain('<span>Was price (EGP)</span>');
    expect(price).not.toMatch(/old price/i);
  });

  it('shows the unit price hint in the inspector', () => {
    const html = render(element('p', 'price', { field: 'unitPrice' }), {
      product,
      settings: { showUnitPrice: false },
    });
    expect(sectionBody(html, 'Price')).toContain(
      'Turn on Show unit price in Project settings to fill this field.',
    );
  });

  const priceWith = (style: Partial<PriceElement['style']>, field = 'price') => {
    const price = element('p', 'price', { field } as Partial<PriceElement>);
    if (price.type !== 'price') throw new Error('expected price');
    return render({ ...price, style: { ...price.style, ...style } });
  };

  it('switches off the currency position when no currency is shown', () => {
    const shown = sectionBody(priceWith({ currencyDisplay: 'symbol' }), 'Currency &amp; cents');
    expect(shown).toMatch(/aria-label="Currency position"><button/);
    const none = sectionBody(priceWith({ currencyDisplay: 'none' }), 'Currency &amp; cents');
    expect(none).toContain(
      'class="segmented is-disabled" role="group" aria-label="Currency position"',
    );
    expect(none).toMatch(/title="Before" aria-pressed="[a-z]+" disabled=""/);
  });

  it('switches off the cents controls hidden cents ignore', () => {
    const hidden = sectionBody(priceWith({ centsStyle: 'hidden' }), 'Currency &amp; cents');
    expect(toggle(hidden, 'Hide .00 cents')).toContain('disabled=""');
    expect(hidden).toContain('class="slider-row is-disabled"');
    expect(hidden).toContain('Applies to raised cents');
  });

  it('keeps Cents size for raised cents and for fields with a suffix', () => {
    const raised = sectionBody(priceWith({ centsStyle: 'superscript' }), 'Currency &amp; cents');
    expect(raised).not.toContain('is-disabled');
    const inlineUnit = sectionBody(
      priceWith({ centsStyle: 'inline' }, 'unitPrice'),
      'Currency &amp; cents',
    );
    expect(inlineUnit).toContain('class="slider-row"');
    expect(inlineUnit).not.toContain('Applies to raised cents');
    const inlinePrice = sectionBody(priceWith({ centsStyle: 'inline' }), 'Currency &amp; cents');
    expect(inlinePrice).toContain('class="slider-row is-disabled"');
    expect(toggle(inlinePrice, 'Hide .00 cents')).not.toContain('disabled');
  });
});

describe('wording', () => {
  it('spells greyscale the way the rest of the app spells colour', () => {
    expect(render(element('i', 'image'))).toContain('>Greyscale<');
  });
});

describe('codes', () => {
  it('asks for a value when a custom QR code is empty', () => {
    const html = render(element('q', 'qrcode', { source: 'literal', literal: '' }));
    expect(sectionBody(html, 'QR code')).toContain('Type a value to encode.');
    const bound = render(element('q', 'qrcode', { source: 'sku' }), {
      product,
    });
    expect(sectionBody(bound, 'QR code')).toContain(
      'The bound product has no value for this field yet.',
    );
  });

  it('spells out the QR margin unit', () => {
    const html = render(element('q', 'qrcode'));
    expect(html).toMatch(/aria-label="Quiet margin \(modules\)"/);
    expect(html).toContain('<span class="num-field__unit" aria-hidden="true">modules</span>');
  });
});
