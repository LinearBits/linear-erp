import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';
import type { LabelElement, LabelNodeShape } from '../../lib/types';

// renderToStaticMarkup reads useSyncExternalStore's server snapshot, which for
// zustand is the store's initial state, so the panel is fed state directly.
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
const { LayersPanel } = await import('./LayersPanel');
const { InspectorPanel } = await import('./InspectorPanel');

const SIZE = { labelWidthMm: 60, labelHeightMm: 30 };

function element(
  id: string,
  type: 'text' | 'price' | 'shape',
  patch: Partial<LabelElement> = {},
): LabelElement {
  return { ...createLabelElement(type, SIZE), id, ...patch } as LabelElement;
}

function design(elements: LabelElement[]): LabelNodeShape {
  return {
    id: 'design',
    type: 'label',
    position: { x: 0, y: 0 },
    data: {
      name: 'Shelf tag',
      templateId: 'tpl:blue',
      size: { widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' },
      productId: null,
      background: { fill: '#ffffff' },
      elements,
    },
  };
}

function setState(
  nodes: LabelNodeShape[],
  selectedElementIds: string[],
  editingLabelId: string | null = 'design',
): void {
  hoisted.state = {
    ...useProjectStore.getState(),
    nodes,
    selectedElementIds,
    editingLabelId,
  };
}

const render = (nodeId = 'design') => renderToStaticMarkup(createElement(LayersPanel, { nodeId }));

function rowsOf(html: string) {
  return [...html.matchAll(/<div role="row"([^>]*)>/g)].map(([, attrs]) => ({
    id: /data-layer-id="([^"]+)"/.exec(attrs!)?.[1],
    selected: /aria-selected="([^"]+)"/.exec(attrs!)?.[1],
    rowIndex: /aria-rowindex="([^"]+)"/.exec(attrs!)?.[1],
  }));
}

const stack = [
  element('back', 'shape', { name: 'Backdrop' }),
  element('price', 'price', { name: 'price-main' } as never),
  element('front', 'text', { name: 'Badge', locked: true, hidden: true }),
];

beforeEach(() => {
  useProjectStore.getState().loadDoc(emptyDoc('Layers panel test'));
  setState([design(stack)], []);
});

describe('LayersPanel', () => {
  it('lists layers front of the stack first as an accessible grid', () => {
    const html = render();
    expect(html).toContain('role="grid"');
    expect(html).toContain('aria-multiselectable="true"');
    expect(html).toContain('aria-rowcount="3"');
    expect(rowsOf(html).map((row) => row.id)).toEqual(['front', 'price', 'back']);
    expect(rowsOf(html).map((row) => row.rowIndex)).toEqual(['1', '2', '3']);
    const names = [...html.matchAll(/class="layers-grid__label"[^>]*>([^<]+)</g)];
    expect(names.map((match) => match[1])).toEqual(['Badge', 'Price main', 'Backdrop']);
  });

  it('maps the store selection onto the rows and focuses the first selected row', () => {
    setState([design(stack)], ['back', 'price']);
    const html = render();
    const grid = html.slice(html.indexOf('role="grid"'));
    expect(rowsOf(html).map((row) => row.selected)).toEqual(['false', 'true', 'true']);
    expect(grid.match(/tabindex="0"/g)).toHaveLength(1);
    expect(html).toMatch(
      /data-layer-id="price"[^>]*><div role="gridcell" data-column="0" class="layers-grid__name" tabindex="0"/,
    );
  });

  it('puts the roving tab stop on the top row when nothing is selected', () => {
    const html = render();
    const grid = html.slice(html.indexOf('role="grid"'));
    expect(grid.match(/tabindex="0"/g)).toHaveLength(1);
    expect(html).toMatch(
      /data-layer-id="front"[^>]*><div role="gridcell" data-column="0" class="layers-grid__name" tabindex="0"/,
    );
  });

  it('shows lock and visibility as pressed toggles with a spoken status', () => {
    const html = render();
    expect(html).toMatch(/aria-label="Lock Badge" aria-pressed="true"/);
    expect(html).toMatch(/aria-label="Hide Badge" aria-pressed="true"/);
    expect(html).toMatch(/aria-label="Lock Backdrop" aria-pressed="false"/);
    // The tooltip says what a click does; the name stays that of the toggle.
    expect(html).toContain('data-tip="Unlock Badge" aria-label="Lock Badge"');
    expect(html).toContain('data-tip="Show Badge" aria-label="Hide Badge"');
    expect(html).toContain('data-tip="Lock Backdrop" aria-label="Lock Backdrop"');
    expect(html).toContain('data-tip="Hide Backdrop" aria-label="Hide Backdrop"');
    expect(html).not.toMatch(/<button[^>]*title=/);
    expect(html).toContain('<span class="sr-only">, locked, hidden</span>');
    expect(html).toContain('layers-grid__row is-hidden is-locked');
  });

  it('explains an empty design and renders nothing for a missing one', () => {
    setState([design([])], []);
    const empty = render();
    expect(empty).toContain('No elements yet');
    expect(empty).not.toContain('role="grid"');
    expect(render('missing')).toBe('');
  });
});

describe('InspectorPanel', () => {
  it('shows the Layers section only while a design is being edited', () => {
    setState([design(stack)], ['price']);
    const editing = renderToStaticMarkup(createElement(InspectorPanel));
    expect(editing).toContain('Layers');
    expect(editing).toContain('role="grid"');
    expect(editing.indexOf('role="grid"')).toBeLessThan(editing.indexOf('Loading properties…'));

    setState([{ ...design(stack), selected: true }], [], null);
    const selected = renderToStaticMarkup(createElement(InspectorPanel));
    expect(selected).not.toContain('role="grid"');
  });

  it('says how many designs are selected instead of nothing', () => {
    const second = { ...design([]), id: 'second' };
    setState(
      [
        { ...design(stack), selected: true },
        { ...second, selected: true },
      ],
      [],
      null,
    );
    const several = renderToStaticMarkup(createElement(InspectorPanel));
    expect(several).toContain('2 designs selected');
    expect(several).toContain('Drag to move them together');
    expect(several).not.toContain('Nothing selected');

    setState([design(stack), second], [], null);
    const none = renderToStaticMarkup(createElement(InspectorPanel));
    expect(none).toContain('Nothing selected');
    expect(none).not.toContain('designs selected');
  });
});
