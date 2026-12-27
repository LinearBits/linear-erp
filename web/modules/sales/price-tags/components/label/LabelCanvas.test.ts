import { describe, expect, it } from 'vitest';
import { readStudioCss } from '../../test/studioCss';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import type { ResolvedLabel, ResolvedPrimitive, ResolvedTextPrimitive } from '../../lib/types';
import { MM_TO_PX } from '../../lib/units';
import { LabelCanvas } from './LabelCanvas';

function label(primitives: ResolvedPrimitive[]): ResolvedLabel {
  return {
    widthMm: 100,
    heightMm: 60,
    background: { fill: '#ffffff' },
    primitives,
    warnings: [],
  };
}

function text(overrides: Partial<ResolvedTextPrimitive>): ResolvedTextPrimitive {
  return {
    kind: 'text',
    elementId: 'headline',
    frame: { xMm: 10, yMm: 10, wMm: 80, hMm: 40 },
    lines: [{ runs: [{ text: 'SALE', scale: 1, riseP: 0 }], widthMm: 30 }],
    fontToken: 'cairo',
    weight: 700,
    italic: false,
    sizePt: 40,
    lineHeight: 1,
    color: '#ffd400',
    align: 'center',
    valign: 'middle',
    letterSpacing: 0,
    rtl: false,
    underline: false,
    opacity: 1,
    ...overrides,
  };
}

const render = (primitives: ResolvedPrimitive[], scale = 1) =>
  renderToStaticMarkup(createElement(LabelCanvas, { resolved: label(primitives), scale }));

const shadow = { dxMm: 0, dyMm: 1, blurMm: 0, color: '#7a1f00' };
const stroke = { color: '#ffd400', widthMm: 0.8 };

describe('LabelCanvas text shadows', () => {
  it('shadows outlined text as one shape instead of per paint pass', () => {
    const markup = render([text({ stroke, shadow })]);
    expect(markup).not.toContain('text-shadow');
    expect(markup).toMatch(
      /<div style="display:flex;flex-direction:column;align-items:center;filter:drop-shadow\(0px 3\.77\d*px 0px #7a1f00\)">/,
    );
    expect(markup.match(/SALE/g)).toHaveLength(1);
  });

  it('keeps a text background out of the outline shadow', () => {
    const markup = render([
      text({
        stroke,
        shadow,
        background: { fill: '#111111', radiusMm: 1, paddingMm: 2 },
      }),
    ]);
    const container = markup.match(/<div style="[^"]*background:#111111[^"]*"/);
    expect(container?.[0]).not.toContain('filter');
    expect(markup).toContain('filter:drop-shadow(');
  });

  it('leaves plain shadowed text on text-shadow', () => {
    const markup = render([text({ shadow })]);
    expect(markup).toContain('text-shadow:0px 3.77');
    expect(markup).not.toContain('filter');
  });
});

describe('LabelCanvas text lines', () => {
  it("keeps a blank line's line box", () => {
    const markup = render([
      text({
        lineHeight: 1.15,
        lines: ['Top', '', 'End'].map((value) => ({
          runs: [{ text: value, scale: 1, riseP: 0 }],
          widthMm: 10,
        })),
      }),
    ]);
    expect(markup.match(/min-height:1\.15em/g)).toHaveLength(1);
  });
});

describe('LabelCanvas rules', () => {
  it('dashes a rule in mm at any scale, as the exports do', () => {
    const markup = render(
      [
        {
          kind: 'line',
          elementId: 'rule',
          frame: { xMm: 10, yMm: 30, wMm: 80, hMm: 0 },
          x1Mm: 10,
          y1Mm: 30,
          x2Mm: 90,
          y2Mm: 30,
          stroke: { color: '#111111', widthMm: 0.3, dash: 'dashed' },
          opacity: 1,
        },
      ],
      2,
    );
    const dash = markup.match(/stroke-dasharray="([\d.]+) ([\d.]+)"/);
    expect(Number(dash?.[1])).toBeCloseTo(1.5 * MM_TO_PX * 2, 6);
    expect(Number(dash?.[2])).toBeCloseTo(1 * MM_TO_PX * 2, 6);
  });
});

describe('LabelCanvas background border', () => {
  const bordered = (borderWidthMm: number) =>
    renderToStaticMarkup(
      createElement(LabelCanvas, {
        resolved: {
          ...label([text({})]),
          background: {
            fill: '#ffffff',
            borderColor: '#d7dce3',
            borderWidthMm,
            radiusMm: 2,
          },
        },
        scale: 2,
      }),
    );
  const firstLayer = (markup: string) =>
    markup.match(/^<div class="label-canvas" style="([^"]*)">(<div [^>]*>)/);
  const spreadPx = (layer: string | undefined) =>
    Number(layer?.match(/box-shadow:inset 0 0 0 ([\d.]+)px/)?.[1]);

  it("draws the border's inner half under the primitives, as the exports do", () => {
    const markup = bordered(0.3);
    const [, container, layer] = firstLayer(markup) ?? [];
    expect(container).toContain('overflow:hidden');
    expect(container).not.toContain('border:');
    expect(layer).toMatch(
      /^<div aria-hidden="true" style="position:absolute;inset:0;border-radius:inherit;box-shadow:inset 0 0 0 [\d.]+px #d7dce3;pointer-events:none">$/,
    );
    expect(spreadPx(layer)).toBeCloseTo((0.3 * MM_TO_PX * 2) / 2, 6);
    expect(markup).toContain(`left:${10 * MM_TO_PX * 2}px;top:${10 * MM_TO_PX * 2}px`);
  });

  it("keeps the exports' minimum stroke width", () => {
    const [, , layer] = firstLayer(bordered(0.01)) ?? [];
    expect(spreadPx(layer)).toBeCloseTo((0.05 * MM_TO_PX * 2) / 2, 6);
  });

  it('adds no border layer to a label without a border', () => {
    expect(render([text({})])).not.toContain('box-shadow:inset');
  });
});

describe('LabelCanvas shape outlines', () => {
  const rect = (
    overrides: Partial<Extract<ResolvedPrimitive, { kind: 'rect' }>> = {},
  ): ResolvedPrimitive => ({
    kind: 'rect',
    elementId: 'panel',
    frame: { xMm: 10, yMm: 5, wMm: 30, hMm: 15 },
    fill: '#00aa00',
    stroke: { color: '#ff0000', widthMm: 2 },
    radiusMm: 0,
    opacity: 1,
    ...overrides,
  });
  const attr = (markup: string, tag: string, name: string) =>
    Number(markup.match(new RegExp(`<${tag}(?: [^>]*)? ${name}="([\\d.]+)"`))?.[1]);

  it('centers a rect outline on the frame edge, as the exports do', () => {
    const markup = render([rect()], 2);
    const k = MM_TO_PX * 2;
    expect(markup).not.toContain('border:');
    expect(attr(markup, 'rect', 'x')).toBe(0);
    expect(attr(markup, 'rect', 'y')).toBe(0);
    expect(attr(markup, 'rect', 'width')).toBeCloseTo(30 * k, 6);
    expect(attr(markup, 'rect', 'height')).toBeCloseTo(15 * k, 6);
    expect(attr(markup, 'rect', 'stroke-width')).toBeCloseTo(2 * k, 6);
    expect(markup).toContain('fill="#00aa00"');
    expect(markup).toContain('stroke="#ff0000"');
    expect(markup).toMatch(/<svg style="[^"]*overflow:visible/);
  });

  it('centers an ellipse outline on the frame edge', () => {
    const markup = render([{ ...rect(), kind: 'ellipse' } as ResolvedPrimitive], 1);
    expect(markup).not.toContain('border:');
    expect(attr(markup, 'ellipse', 'cx')).toBeCloseTo(15 * MM_TO_PX, 6);
    expect(attr(markup, 'ellipse', 'cy')).toBeCloseTo(7.5 * MM_TO_PX, 6);
    expect(attr(markup, 'ellipse', 'rx')).toBeCloseTo(15 * MM_TO_PX, 6);
    expect(attr(markup, 'ellipse', 'ry')).toBeCloseTo(7.5 * MM_TO_PX, 6);
    expect(attr(markup, 'ellipse', 'stroke-width')).toBeCloseTo(2 * MM_TO_PX, 6);
  });

  it('dashes rect and ellipse outlines in mm at any scale', () => {
    for (const kind of ['rect', 'ellipse'] as const) {
      const markup = render(
        [
          {
            ...rect({ stroke: { color: '#f00', widthMm: 1, dash: 'dotted' } }),
            kind,
          } as ResolvedPrimitive,
        ],
        3,
      );
      const dash = markup.match(/stroke-dasharray="([\d.]+) ([\d.]+)"/);
      expect(Number(dash?.[1])).toBeCloseTo(0.4 * MM_TO_PX * 3, 6);
      expect(Number(dash?.[2])).toBeCloseTo(0.8 * MM_TO_PX * 3, 6);
    }
  });

  it("clamps a rect's corner radius to half its short side, as the exports do", () => {
    const markup = render([rect({ radiusMm: 12 })], 1);
    expect(attr(markup, 'rect', 'rx')).toBeCloseTo(7.5 * MM_TO_PX, 6);
    expect(markup).not.toMatch(/<rect [^>]* ry=/);
  });

  it('shadows the painted outline rather than the frame box', () => {
    const markup = render(
      [
        rect({
          fill: 'transparent',
          shadow: { dxMm: 1, dyMm: 1, blurMm: 0, color: '#000000' },
        }),
      ],
      1,
    );
    expect(markup).not.toContain('box-shadow');
    expect(markup).toMatch(/<svg style="[^"]*filter:drop-shadow\(/);
  });

  it("fills a gradient across the frame from the exports' axis", () => {
    const markup = render(
      [
        rect({
          stroke: undefined,
          gradient: { from: '#ff0000', to: '#0000ff', angleDeg: 0 },
        }),
      ],
      1,
    );
    expect(markup).toContain('gradientUnits="userSpaceOnUse"');
    expect(attr(markup, 'linearGradient', 'x1')).toBe(0);
    expect(attr(markup, 'linearGradient', 'x2')).toBeCloseTo(30 * MM_TO_PX, 6);
    expect(markup).toMatch(/<rect [^>]*fill="url\(#pt-grad-/);
  });
});

describe('LabelCanvas rule-hidden ghosts', () => {
  it('wraps primitives a showWhen rule hides in a faded ghost layer', () => {
    const markup = renderToStaticMarkup(
      createElement(LabelCanvas, {
        resolved: {
          ...label([text({ elementId: 'offer' }), text({ elementId: 'name' })]),
          ruleHiddenIds: ['offer'],
        },
      }),
    );
    expect(markup.match(/class="label-canvas__ghost"/g)).toHaveLength(1);
    expect(markup).toContain('data-rule-hidden="offer"');
    expect(markup).not.toContain('data-rule-hidden="name"');
  });

  it('draws no ghost layer when nothing is rule-hidden', () => {
    expect(render([text({ elementId: 'offer' })])).not.toContain('label-canvas__ghost');
  });
});

describe('LabelCanvas fills', () => {
  it("paints a 'none' fill transparent, as the exports do", () => {
    const markup = renderToStaticMarkup(
      createElement(LabelCanvas, {
        resolved: {
          ...label([
            {
              kind: 'rect',
              elementId: 'panel',
              frame: { xMm: 10, yMm: 10, wMm: 20, hMm: 10 },
              fill: 'none',
              radiusMm: 0,
              opacity: 1,
            },
          ]),
          background: { fill: 'none' },
        },
      }),
    );
    // The label root is a CSS box; shapes draw as SVG, where "none" is valid.
    expect(markup).not.toContain('background-color:none');
    expect(markup.match(/background-color:transparent/g)).toHaveLength(1);
    expect(markup).toMatch(/<rect [^>]*fill="none"/);
  });
});

describe('label artwork line height', () => {
  const styles = readStudioCss('src/modules/sales/price-tags/styles/styles.css');
  const rule = (selector: string) =>
    styles.match(new RegExp(`(^|\\n)${selector.replace('.', '\\.')}\\s*{([^}]*)}`))?.[2] ?? '';

  // Thumbnail wrappers (dashboard cards, export previews) set line-height: 0
  // to drop the descender gap under the artwork. Inherited into the canvas it
  // stacks every wrapped line of the code placeholders on one baseline.
  it('keeps a real line-height for text the artwork wraps itself', () => {
    expect(rule('.label-canvas')).toMatch(/line-height:\s*normal/);
    expect(rule('.label-canvas__code-error')).not.toMatch(/line-height/);
  });

  it('is only inherited where a primitive sets none of its own', () => {
    const markup = render([
      text({ lineHeight: 1.4 }),
      {
        kind: 'modules',
        elementId: 'code',
        frame: { xMm: 4, yMm: 4, wMm: 30, hMm: 12 },
        rects: [],
        color: '#000000',
        background: '#ffffff',
        opacity: 1,
        error: 'No barcode value',
      },
    ]);
    expect(markup).toContain('line-height:1.4');
    expect(markup).toContain('<div class="label-canvas__code-error">No barcode value</div>');
  });
});

describe('LabelCanvas code error boxes', () => {
  const broken: ResolvedPrimitive = {
    kind: 'modules',
    elementId: 'barcode',
    frame: { xMm: 5, yMm: 5, wMm: 40, hMm: 12 },
    rects: [],
    color: '#000000',
    background: '#ffffff',
    opacity: 1,
    error: 'No barcode value',
  };

  it("flags a code that can't be drawn on the canvas", () => {
    expect(render([broken])).toContain(
      '<div class="label-canvas__code-error">No barcode value</div>',
    );
  });

  it('leaves it out of export previews, which print nothing there', () => {
    const markup = renderToStaticMarkup(
      createElement(LabelCanvas, {
        resolved: label([broken, text({})]),
        showCodeErrors: false,
      }),
    );
    expect(markup).not.toContain('label-canvas__code-error');
    expect(markup).not.toContain('No barcode value');
    expect(markup).toContain('SALE');
  });
});

describe('LabelCanvas barcode captions', () => {
  it('center the digits on the bars, as the exports do', () => {
    const markup = render([
      {
        kind: 'modules',
        elementId: 'barcode',
        frame: { xMm: 5, yMm: 5, wMm: 15, hMm: 12 },
        rects: [{ xMm: 6, yMm: 5, wMm: 0.3, hMm: 9 }],
        color: '#000000',
        opacity: 1,
        caption: {
          text: '6221031492105',
          yMm: 14,
          sizePt: 4.2,
          fontToken: 'inter',
        },
      },
    ]);
    const caption = /<div style="([^"]*)">6221031492105<\/div>/.exec(markup);
    expect(caption?.[1]).toContain('left:50%');
    expect(caption?.[1]).toContain('transform:translateX(-50%)');
    expect(caption?.[1]).not.toContain('right:0');
    expect(caption?.[1]).toContain('white-space:pre');
  });
});
