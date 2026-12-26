import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';
import type { LabelElement, LabelNodeShape } from '../../lib/types';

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
const { createElement: createLabelElement, DEFAULT_TEXT_STYLE } =
  await import('../../lib/elementFactory');
const { ElementInspector } = await import('./ElementInspector');

const SIZE = { labelWidthMm: 60, labelHeightMm: 30 };

function element<T extends LabelElement>(
  id: string,
  type: T['type'],
  patch: Partial<T> = {},
): LabelElement {
  return { ...createLabelElement(type, SIZE), id, ...patch } as LabelElement;
}

function render(elements: LabelElement[], selected: string[]): string {
  const node: LabelNodeShape = {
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
  };
  hoisted.state = {
    ...useProjectStore.getState(),
    nodes: [node],
    selectedElementIds: selected,
    editingLabelId: 'design',
  };
  return renderToStaticMarkup(createElement(ElementInspector, { nodeId: 'design' }));
}

function sectionTitles(html: string): string[] {
  return [...html.matchAll(/class="inspector-section__title">([^<]+)</g)].map((match) => match[1]!);
}

function sectionBody(html: string, title: string): string {
  const start = html.indexOf(`inspector-section__title">${title}<`);
  const end = html.indexOf('</section>', start);
  return html.slice(start, end);
}

beforeEach(() => {
  useProjectStore.getState().loadDoc(emptyDoc('Multi inspector test'));
});

describe('MultiInspector bulk styling', () => {
  it('shows shared typography with common values and mixed placeholders', () => {
    const html = render(
      [
        element('a', 'text', {
          style: { ...DEFAULT_TEXT_STYLE, sizePt: 12 },
        } as never),
        element('b', 'price'),
      ],
      ['a', 'b'],
    );
    expect(sectionTitles(html)).toEqual([
      'Align &amp; distribute',
      'Layer',
      'Show only when…',
      'Typography',
    ]);
    const typography = sectionBody(html, 'Typography');
    expect(typography).toContain('<option value="" disabled="" selected="">Mixed</option>');
    expect(typography).toMatch(
      /aria-label="Size \(pt\)" aria-valuetext="Mixed"[^>]*placeholder="Mixed" value=""/,
    );
    expect(typography).toMatch(/aria-label="Bold" aria-pressed="mixed"/);
    expect(typography).toMatch(/aria-label="Italic" aria-pressed="false"/);
    expect(typography).not.toMatch(/aria-label="(Left|Centre|Right)" aria-pressed="true"/);
    expect(typography).toMatch(/aria-label="Middle" aria-pressed="true"/);
    expect(typography).not.toContain('Underline');
    expect(typography).not.toContain('Right to left');
    expect(typography).not.toContain('Auto-fit text');
    expect(typography).toMatch(/aria-label="Line height \(×\)" aria-valuenow="1.15"/);
  });

  it('shows a shared value instead of Mixed when every element agrees', () => {
    const style = { color: '#ff0000', sizePt: 20 };
    const html = render(
      [
        element('a', 'text', {
          style: { ...DEFAULT_TEXT_STYLE, ...style },
        } as never),
        element('b', 'text', {
          style: { ...DEFAULT_TEXT_STYLE, ...style },
        } as never),
      ],
      ['a', 'b'],
    );
    const typography = sectionBody(html, 'Typography');
    expect(typography).not.toContain('placeholder="Mixed"');
    expect(typography).toMatch(/aria-label="Size \(pt\)" aria-valuenow="20"/);
    expect(typography).toContain('value="FF0000"');
    expect(typography).toContain('class="color-field__well"');
  });

  it('offers fill and stroke for shapes with a hatched well for mixed colours', () => {
    const html = render(
      [
        element('s', 'shape', { fill: '#ff0000' }),
        element('t', 'shape', {
          fill: '#00ff00',
          stroke: { color: '#222222', widthMm: 0.5 },
        }),
        element('x', 'text'),
      ],
      ['s', 't', 'x'],
    );
    expect(sectionTitles(html)).toEqual([
      'Align &amp; distribute',
      'Layer',
      'Show only when…',
      'Typography',
      'Fill',
      'Stroke',
    ]);
    const fill = sectionBody(html, 'Fill');
    expect(fill).toContain('Applies to the 2 shapes only.');
    expect(fill).toContain('class="color-field__well is-mixed"');
    const stroke = sectionBody(html, 'Stroke');
    expect(stroke).toContain('Mixed: only some shapes have one');
    expect(stroke).toContain('value="222222"');
    expect(stroke).toMatch(/aria-label="Width \(mm\)" aria-valuenow="0.5"/);
    expect(sectionBody(html, 'Typography')).toContain('Applies to the text element only.');
  });

  it('explains that locked elements are skipped', () => {
    const html = render(
      [
        element('a', 'text', { locked: true }),
        element('b', 'text', { locked: true }),
        element('c', 'shape'),
      ],
      ['a', 'b', 'c'],
    );
    expect(html).toContain(
      '<p class="inspector-header__meta" title="2 locked · 2 text · 1 shape">2 locked · 2 text · 1 shape</p>',
    );
    expect(sectionBody(html, 'Layer')).toContain(
      'Applies to 1 element; 2 locked ones are left unchanged.',
    );
    const typography = sectionBody(html, 'Typography');
    expect(typography).toContain('All 2 text elements are locked. Unlock them to restyle.');
    expect(typography).not.toContain('Font');
  });

  it('disables opacity when every element is locked', () => {
    const html = render(
      [element('a', 'line', { locked: true }), element('b', 'barcode', { locked: true })],
      ['a', 'b'],
    );
    expect(sectionBody(html, 'Layer')).toMatch(/aria-label="Opacity \(%\)"[^>]*disabled=""/);
    expect(sectionTitles(html)).toEqual(['Align &amp; distribute', 'Layer', 'Show only when…']);
  });

  it('steps a selection forward or backward like the Layers list', () => {
    const html = render(
      [element('a', 'shape'), element('b', 'shape'), element('c', 'text')],
      ['b', 'c'],
    );
    const layer = sectionBody(html, 'Layer');
    const button = (name: string) =>
      new RegExp(`aria-label="${name}"[^>]*>`).exec(layer)?.[0] ?? '';
    expect(button('Bring forward')).toContain('disabled=""');
    expect(button('Bring to front')).toContain('disabled=""');
    expect(button('Send backward')).not.toContain('disabled');
    expect(button('Send to back')).not.toContain('disabled');

    const back = sectionBody(
      render([element('a', 'shape'), element('b', 'shape'), element('c', 'text')], ['a', 'b']),
      'Layer',
    );
    expect(back).toMatch(/aria-label="Send backward"[^>]*disabled=""/);
    expect(back).toMatch(/aria-label="Send to back"[^>]*disabled=""/);
    expect(back).not.toMatch(/aria-label="Bring forward"[^>]*disabled/);
  });

  it('offers no step past hidden layers alone, as the menu does', () => {
    const layer = sectionBody(
      render(
        [element('a', 'shape'), element('b', 'text'), element('h', 'shape', { hidden: true })],
        ['a', 'b'],
      ),
      'Layer',
    );
    expect(layer).toMatch(/aria-label="Bring forward"[^>]*disabled=""/);
    expect(layer).not.toMatch(/aria-label="Bring to front"[^>]*disabled/);
  });

  it('leaves locked elements out of a shared show-when rule', () => {
    const partly = render(
      [element('a', 'text', { locked: true }), element('b', 'shape')],
      ['a', 'b'],
    );
    const rule = sectionBody(partly, 'Show only when…');
    expect(rule).toContain('Applies to 1 element; 1 locked one is left unchanged.');
    expect(rule).not.toContain('disabled');

    const all = render(
      [element('a', 'text', { locked: true }), element('b', 'shape', { locked: true })],
      ['a', 'b'],
    );
    const locked = sectionBody(all, 'Show only when…');
    expect(locked).toContain('All 2 elements are locked. Unlock them to change the rule.');
    expect(locked).toMatch(/<select disabled="">/);
    expect(sectionBody(all, 'Layer')).toContain(
      'data-tip="Unlock these first — a lock also blocks deleting"',
    );
  });

  it('names the header toggles by what a click does', () => {
    const html = render(
      [
        element('a', 'text', { locked: true, hidden: true }),
        element('b', 'shape', { locked: true, hidden: true }),
      ],
      ['a', 'b'],
    );
    expect(html).toMatch(/data-tip="Unlock all"[^>]*aria-label="Lock all"[^>]*aria-pressed="true"/);
    expect(html).toMatch(/data-tip="Show all"[^>]*aria-label="Hide all"[^>]*aria-pressed="true"/);
  });

  it('keeps the full typography controls for a single element', () => {
    const html = render([element('a', 'text')], ['a']);
    const typography = sectionBody(html, 'Typography');
    expect(typography).toContain('Underline');
    expect(typography).toContain('Auto-fit text');
    expect(typography).not.toContain('Mixed');
  });
});
