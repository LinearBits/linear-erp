import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';
import type { LabelNodeShape } from '../../lib/types';

// renderToStaticMarkup reads zustand's initial state, so the report is fed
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

const { useProjectStore } = await import('../../store/projectStore');
const { PreflightDialog } = await import('./StudioTools');

const noop = () => {};

/** A design with a price but no product, which the report flags. */
function unboundDesign(id: string, name: string): LabelNodeShape {
  return {
    id,
    type: 'label',
    position: { x: 0, y: 0 },
    data: {
      name,
      templateId: null,
      size: { widthMm: 60, heightMm: 40, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [
        {
          id: `${id}-price`,
          type: 'price',
          name: 'price',
          frame: { xMm: 0, yMm: 0, wMm: 30, hMm: 10 },
          field: 'price',
          style: {
            fontToken: 'inter',
            sizePt: 20,
            weight: 700,
            color: '#000000',
            align: 'left',
            valign: 'middle',
            lineHeight: 1,
            currencyDisplay: 'symbol',
            currencyPosition: 'before',
            centsStyle: 'inline',
            centsScale: 0.5,
          },
        },
      ],
    },
  };
}

describe('preflight dialog jumps', () => {
  it('let each design name set its own direction', () => {
    hoisted.state = {
      ...useProjectStore.getState(),
      nodes: [unboundDesign('n1', 'عرض الأسبوع'), unboundDesign('n2', 'Weekend deal')],
    };
    const html = renderToStaticMarkup(
      createElement(PreflightDialog, {
        open: true,
        onClose: noop,
        onExport: noop,
        onJump: noop,
      }),
    );
    expect(html).toContain('<span dir="auto">عرض الأسبوع</span>');
    expect(html).toContain('<span dir="auto">Weekend deal</span>');
  });
});
