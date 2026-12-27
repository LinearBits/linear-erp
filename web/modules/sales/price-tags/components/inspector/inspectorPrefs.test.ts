import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';
import type { LabelElement, LabelNodeShape } from '../../lib/types';
import type { ProjectSettings } from '../../lib/types';
import { MemoryStorage } from '../../test/memoryStorage';

// Remembered state is cached on first read, so storage is in place (with
// these sections collapsed or expanded) before any component module loads.
const memory = new MemoryStorage();
const SECTIONS = {
  adjust: false,
  'content.modifiers': true,
  'project.store': false,
  'project.vat': false,
  'project.variables': false,
  'project.projects': false,
  'project.storage': false,
  'project.shortcuts': true,
};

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

beforeAll(() => {
  (globalThis as { window?: unknown }).window = {
    localStorage: memory,
    dispatchEvent: () => true,
  };
  memory.setItem('lb.erp.price-tags.inspector-sections:v1', JSON.stringify(SECTIONS));
});

function setState(patch: Partial<ProjectState>): void {
  hoisted.state = { ...useProjectStore.getState(), ...patch };
}

beforeEach(() => {
  useProjectStore.getState().loadDoc(emptyDoc('Inspector prefs test'));
  setState({});
});

function design(elements: LabelElement[], selected = false): LabelNodeShape {
  return {
    id: 'design',
    type: 'label',
    position: { x: 0, y: 0 },
    selected,
    data: {
      name: 'Shelf tag',
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' },
      productId: null,
      background: { fill: '#ffffff' },
      elements,
    },
  };
}

function summaryOf(html: string, title: string): string | undefined {
  return new RegExp(
    `inspector-section__title">${title}</span><span class="inspector-section__summary">([^<]*)<`,
  ).exec(html)?.[1];
}

describe('a collapsed Adjustments section', () => {
  it('summarizes the photo by what prints', async () => {
    const { createElement: createLabelElement } = await import('../../lib/elementFactory');
    const { ElementInspector } = await import('./ElementInspector');
    const render = (adjust: Partial<LabelElement> = {}) => {
      const image = {
        ...createLabelElement('image', { labelWidthMm: 60, labelHeightMm: 30 }),
        id: 'i',
        ...adjust,
      } as LabelElement;
      setState({
        nodes: [design([image])],
        selectedElementIds: ['i'],
        editingLabelId: 'design',
      });
      return renderToStaticMarkup(createElement(ElementInspector, { nodeId: 'design' }));
    };
    const neutral = { brightness: 1, contrast: 1, saturation: 1, grayscale: 0 };
    expect(summaryOf(render(), 'Adjustments')).toBe('Original');
    expect(summaryOf(render({ adjust: neutral }), 'Adjustments')).toBe('Original');
    expect(summaryOf(render({ adjust: { ...neutral, flipH: true } }), 'Adjustments')).toBe(
      'Edited',
    );
  });
});

describe('the refit switch', () => {
  it('keeps the last choice between designs', async () => {
    const { LabelInspector } = await import('./LabelInspector');
    const { REFIT_ON_RESIZE_KEY } = await import('./labelInspectorModel');
    setState({ nodes: [design([], true)] });
    const refitSwitch = () =>
      /Scale contents to fit<\/span>.*?(<input[^>]*>)/.exec(
        renderToStaticMarkup(createElement(LabelInspector, { nodeId: 'design' })),
      )?.[1];
    expect(refitSwitch()).toContain('checked=""');
    memory.setItem(REFIT_ON_RESIZE_KEY, 'false');
    expect(refitSwitch()).not.toContain('checked');
    memory.removeItem(REFIT_ON_RESIZE_KEY);
  });
});

describe('the modifier cheat sheet', () => {
  it('opens the way it was left', async () => {
    const { TokenModifierSheet } = await import('./TokenModifierSheet');
    const html = renderToStaticMarkup(
      createElement(TokenModifierSheet, {
        content: '{name}',
        onAdd: () => undefined,
      }),
    );
    expect(html).toContain('<details class="token-modifiers" open="">');
  });
});

describe('ProjectInspector sections', () => {
  const settings = (patch: Partial<ProjectSettings>) => ({
    ...useProjectStore.getState().settings,
    ...patch,
  });
  const render = async () => {
    const { ProjectInspector } = await import('./ProjectInspector');
    return renderToStaticMarkup(createElement(ProjectInspector));
  };

  it('collapses like the other inspectors, with a summary for each', async () => {
    setState({
      settings: settings({
        currency: 'SAR',
        storeName: 'Nile Market',
        vatRate: 15,
      }),
    });
    const html = await render();
    expect(html).not.toContain('panel__section');
    expect(summaryOf(html, 'Store settings')).toBe('SAR · Nile Market');
    expect(summaryOf(html, 'VAT')).toBe('15%');
    expect(summaryOf(html, 'Variables')).toBe('None');
    expect(summaryOf(html, 'Projects')).toBe('1 project');
    expect(summaryOf(html, 'Storage')).toMatch(/^\d+ KB$/);
    // Left open, Shortcuts shows its table instead of a summary.
    expect(summaryOf(html, 'Shortcuts')).toBeUndefined();
    expect(html).toMatch(
      /aria-expanded="true"[^>]*><svg[^]*?<\/svg><span class="inspector-section__title">Shortcuts</,
    );
  });

  it('counts variables and reports VAT off', async () => {
    setState({
      settings: settings({
        vatRate: undefined,
        variables: [
          { key: 'hotline', value: '19999' },
          { key: 'campaign', value: 'Ramadan' },
        ],
      }),
    });
    const html = await render();
    expect(summaryOf(html, 'VAT')).toBe('Off');
    expect(summaryOf(html, 'Variables')).toBe('2 variables');
  });

  it('puts storage trouble in the collapsed summary', async () => {
    setState({ saveFailed: true });
    expect(summaryOf(await render(), 'Storage')).toBe('Not saving');

    setState({ saveFailed: false });
    memory.setItem('lb.erp.price-tags.big', 'x'.repeat(4_000_000));
    try {
      expect(summaryOf(await render(), 'Storage')).toBe('76% used');
    } finally {
      memory.removeItem('lb.erp.price-tags.big');
    }
  });
});
