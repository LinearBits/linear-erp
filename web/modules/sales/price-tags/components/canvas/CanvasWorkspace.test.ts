import { readStudioCss } from '../../test/studioCss';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { afterEach, describe, expect, it } from 'vitest';
import { CanvasWorkspace, contextMenuSelection } from './CanvasWorkspace';
import { MINIMAP_HIDDEN_QUERY } from './canvasChrome';
import { updateCanvasPreferences } from './canvasPreferences';

function renderWorkspace(): string {
  return renderToStaticMarkup(createElement(CanvasWorkspace, { focusMode: false }));
}

describe('CanvasWorkspace', () => {
  it('keeps React Flow from moving designs with the arrow keys', () => {
    const markup = renderWorkspace();

    expect(markup).toContain('react-flow__renderer');
    // React Flow only describes and announces arrow-key node moves while its
    // keyboard handling is on; those moves bypass the undo history.
    expect(markup).not.toContain('arrow keys');
    expect(markup).not.toContain('aria-live');
  });

  it('disables Fit all designs with a reason while the canvas is empty', () => {
    const markup = renderWorkspace();
    const fit = /<button[^>]*aria-label="Fit all designs"[^>]*>/.exec(markup);
    expect(fit?.[0]).toContain('disabled=""');
    expect(fit?.[0]).toContain('data-tip="No designs on the canvas yet"');
    expect(fit?.[0]).not.toContain('title=');
  });

  it('gives the transform handles a touch-sized grab area on coarse pointers', () => {
    const css = readStudioCss('src/modules/sales/price-tags/components/canvas/canvas.css');
    const coarse = [...css.matchAll(/@media ([^{]+){((?:[^{}]|{[^{}]*})*)}/g)]
      .filter(([, condition]) => condition!.trim() === '(pointer: coarse)')
      .map(([, , body]) => body)
      .join('\n');
    expect(coarse).toMatch(
      /\.element-layer__handle::after,\s*\.canvas-workspace \.element-layer__rotate::after\s*{\s*inset: calc\(-15px \/ var\(--canvas-zoom, 1\)\);/,
    );
    expect(coarse).toMatch(/\.element-layer__rotate::after\s*{\s*bottom: 50%;/);
    // The drawn handles keep their size; only the grab area grows.
    expect(coarse).not.toMatch(/\.element-layer__handle\s*{/);
  });

  it('hides the Map toggle on phones, where the minimap is hidden', () => {
    expect(renderWorkspace()).toContain('class="canvas-control-strip__map is-active"');
    const css = readStudioCss('src/modules/sales/price-tags/components/canvas/canvas.css');
    const phoneRules = [...css.matchAll(/@media ([^{]+){((?:[^{}]|{[^{}]*})*)}/g)]
      .filter(([, condition]) => condition!.trim() === MINIMAP_HIDDEN_QUERY)
      .map(([, , body]) => body)
      .join('\n');
    expect(phoneRules).toMatch(
      /\.canvas-minimap,\s*\.canvas-workspace \.canvas-control-strip \.canvas-control-strip__map\s*{\s*display:\s*none;/,
    );
  });

  it('names the strip button after the zoom it performs, as it reads', () => {
    const markup = renderWorkspace();

    const button = /<button[^>]*aria-label="Zoom to selection"[^>]*>(.*?)<\/button>/.exec(markup);
    expect(button?.[0]).toContain('data-tip="Select a design to zoom to it"');
    expect(button?.[1]).toContain('<span>Zoom to selection</span>');
  });
});

describe('canvas preferences', () => {
  afterEach(() => {
    updateCanvasPreferences(() => ({
      gridStyle: 'dots',
      snapToGrid: false,
      showMinimap: true,
      compactMode: false,
    }));
  });

  it('draws the control strip from the preferences Quick actions changes', () => {
    const before = renderWorkspace();
    expect(before).toContain('aria-label="Canvas grid: Dots. Change grid style."');
    expect(before).toContain('aria-label="Snap designs to the canvas grid" aria-pressed="false"');

    updateCanvasPreferences((current) => ({
      ...current,
      gridStyle: 'lines',
      snapToGrid: true,
    }));
    const after = renderWorkspace();
    expect(after).toContain('aria-label="Canvas grid: Lines. Change grid style."');
    expect(after).toContain('aria-label="Snap designs to the canvas grid" aria-pressed="true"');
  });
});

describe('contextMenuSelection', () => {
  const nodes = [{ id: 'a', selected: true }, { id: 'b', selected: false }, { id: 'c' }];

  it('makes an unselected design the only selection', () => {
    expect(contextMenuSelection(nodes, 'c')).toEqual([
      { id: 'a', type: 'select', selected: false },
      { id: 'c', type: 'select', selected: true },
    ]);
    expect(contextMenuSelection([{ id: 'solo' }], 'solo')).toEqual([
      { id: 'solo', type: 'select', selected: true },
    ]);
  });

  it('keeps a selection the design already belongs to', () => {
    expect(contextMenuSelection([...nodes, { id: 'd', selected: true }], 'a')).toEqual([]);
  });

  it('ignores a design that is gone', () => {
    expect(contextMenuSelection(nodes, 'missing')).toEqual([]);
  });
});
