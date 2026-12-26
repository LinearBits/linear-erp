import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';
import type { LabelNodeShape, LabelSize } from '../../lib/types';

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
const { LabelInspector } = await import('./LabelInspector');

function render(size: LabelSize): string {
  const node: LabelNodeShape = {
    id: 'design',
    type: 'label',
    position: { x: 0, y: 0 },
    selected: true,
    data: {
      name: 'Shelf tag',
      templateId: null,
      size,
      productId: null,
      background: { fill: '#ffffff' },
      elements: [],
    },
  };
  hoisted.state = { ...useProjectStore.getState(), nodes: [node] };
  return renderToStaticMarkup(createElement(LabelInspector, { nodeId: 'design' }));
}

function sizeSection(html: string): string {
  const start = html.indexOf('inspector-section__title">Size<');
  return html.slice(start, html.indexOf('</section>', start));
}

/** The picker whose visible label is `label`. */
function picker(html: string, label: string): string {
  const start = html.indexOf(`${label}</span><select`);
  expect(start, label).toBeGreaterThan(-1);
  return html.slice(start, html.indexOf('</select>', start));
}

beforeEach(() => {
  useProjectStore.getState().loadDoc(emptyDoc('Label inspector test'));
});

describe('LabelInspector size', () => {
  it('shows a stock size selected with no custom fields', () => {
    const html = sizeSection(render({ widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' }));
    expect(picker(html, 'Design size')).toContain('<option value="shelf-60x30" selected="">');
    expect(html).not.toContain('aria-label="Width (mm)"');
  });

  it('treats a stock id the catalog no longer has as a custom size', () => {
    const full = render({
      widthMm: 57,
      heightMm: 32,
      sizeId: 'roll-retired-57x32',
    });
    const html = sizeSection(full);
    expect(picker(html, 'Design size')).toContain(
      '<option value="custom" selected="">Custom size</option>',
    );
    expect(html).toMatch(/aria-label="Width \(mm\)"[^>]*value="57"/);
    expect(html).toMatch(/aria-label="Height \(mm\)"[^>]*value="32"/);
    expect(full).toContain('57 × 32 mm · Custom size');
  });

  it('duplicates at a size picked from the catalog or the current custom size', () => {
    const html = sizeSection(render({ widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' }));
    expect(html).not.toContain('Duplicate at this size');
    const duplicate = picker(html, 'Duplicate at size');
    expect(duplicate).toMatch(
      /^Duplicate at size<\/span><select><option value="" selected="">Choose a size for the copy…<\/option>/,
    );
    expect(duplicate).toContain('<optgroup label="Grocery">');
    expect(duplicate).toContain(
      '<option value="shelf-talker-100x75">Shelf talker 100 x 75 mm</option>',
    );
    expect(duplicate).toContain('<option value="custom">Custom size (60 × 30 mm)</option>');
  });

  it('scales contents on resize unless that was switched off', () => {
    const html = sizeSection(render({ widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' }));
    expect(html).toMatch(
      /Scale contents to fit<\/span>.*?<input type="checkbox" role="switch" class="toggle-row__input"[^>]*checked=""/,
    );
  });
});
