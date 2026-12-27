import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

const read = (path: string) => readFileSync(fileURLToPath(new URL(path, import.meta.url)), 'utf8');
const css = read('./canvas.css').replace(/\/\*[\s\S]*?\*\//g, '');

/** What the sheet declares for exactly this selector. */
function declared(selector: string): Readonly<Record<string, string>> {
  const found: Record<string, string> = {};
  for (const [, selectors = '', block = ''] of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    if (!selectors.split(',').some((one) => one.trim() === selector)) continue;
    for (const line of block.split(';')) {
      const [name = '', ...value] = line.split(':');
      if (name.trim()) found[name.trim()] = value.join(':').trim();
    }
  }
  return found;
}

describe('the look of a canvas on an ERP page', () => {
  it('gives the zoom buttons and the names of wires the colors of the theme', () => {
    const canvas = declared('.erp-canvas');
    for (const part of [
      'controls-button-background-color',
      'controls-button-background-color-hover',
      'controls-button-color',
      'controls-button-color-hover',
      'controls-button-border-color',
      'edge-label-background-color',
      'edge-label-color',
      'edge-stroke',
    ]) {
      expect(canvas[`--xy-${part}`], part).toMatch(/^var\(--[a-z0-9-]+\)$/);
    }
    expect(css).not.toMatch(/#[0-9a-f]{3,8}\b|\b(?:rgb|hsl)a?\(/i);
  });

  it('puts the name of a wire on its wire, above the wires of a selected step', () => {
    expect(declared('.erp-canvas .edge-pill')).toMatchObject({
      position: 'absolute',
      'z-index': '1001',
    });
  });

  it('lets a click reach the button that removes a connection', () => {
    expect(declared('.erp-canvas .edge-pill--active')['pointer-events']).toBe('all');
  });

  it('shows which step and which wire is selected', () => {
    expect(declared('.erp-canvas .panel-node.selected')['box-shadow']).toContain('var(--accent)');
    expect(css).toMatch(/__edge:is\(\.selected, :focus-visible\)[^{]*\{\s*stroke: var\(--accent\)/);
  });

  it.each([
    'automation/workflow/designer/DesignerCanvas.tsx',
    'automation/workflow/decision-graph/TreeCanvas.tsx',
    'people/hr/orgChart/OrgCanvas.tsx',
  ])('is what %s draws with', (path) => {
    const canvas = read(`../../../modules/${path}`);
    expect(canvas).toContain("import '@erp/components/canvas.css';");
    expect(canvas).toContain('className="erp-canvas ');
  });
});
