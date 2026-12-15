import { describe, expect, it } from 'vitest';
import type { LabelData, Product, ResolvedLabel, ResolvedTextPrimitive, TextRun } from '../types';
import { DEFAULT_SETTINGS } from '../store/defaults';
import { DEFAULT_TEXT_STYLE } from './elementFactory';
import { resolveLabel } from './labelRender';
import { blurredShadowSvg, labelToSvg } from './svgExport';

function label(radiusMm: number): ResolvedLabel {
  return {
    widthMm: 100,
    heightMm: 80,
    background: { fill: '#ffffff' },
    primitives: [
      {
        kind: 'image',
        elementId: 'hero/photo',
        frame: { xMm: 10, yMm: 10, wMm: 60, hMm: 40 },
        src: 'data:image/png;base64,AAAA',
        fit: 'cover',
        radiusMm,
        opacity: 1,
      },
    ],
    warnings: [],
  };
}

describe('SVG image export', () => {
  it('clips rounded images to their frame', () => {
    const svg = labelToSvg(label(6));
    expect(svg).toContain('clipPath id="image-clip-hero-photo"');
    expect(svg).toContain('rx="6"');
    expect(svg).toContain('clip-path="url(#image-clip-hero-photo)"');
  });

  it('does not add a clip path for square images', () => {
    expect(labelToSvg(label(0))).not.toContain('clipPath');
  });
});

function shapeLabel(
  primitives: ResolvedLabel['primitives'],
  background: ResolvedLabel['background'] = { fill: '#ffffff' },
): ResolvedLabel {
  return {
    widthMm: 100,
    heightMm: 80,
    background,
    primitives,
    warnings: [],
  };
}

describe('SVG gradients', () => {
  it('fills a rect from a userSpaceOnUse gradient across its frame', () => {
    const svg = labelToSvg(
      shapeLabel([
        {
          kind: 'rect',
          elementId: 'panel',
          frame: { xMm: 10, yMm: 20, wMm: 40, hMm: 30 },
          fill: '#ffffff',
          gradient: { from: '#ff0000', to: '#0000ff', angleDeg: 0 },
          radiusMm: 0,
          opacity: 1,
        },
      ]),
    );

    expect(svg).toContain('<linearGradient id="shape-gradient-panel"');
    expect(svg).toContain('gradientUnits="userSpaceOnUse"');
    expect(svg).toContain('x1="10" y1="35" x2="50" y2="35"');
    expect(svg).toContain('<stop offset="0" stop-color="#ff0000"/>');
    expect(svg).toContain('fill="url(#shape-gradient-panel)"');
  });

  it('fills the label background from its own gradient', () => {
    const svg = labelToSvg(
      shapeLabel([], {
        fill: '#ffffff',
        gradient: { from: '#000000', to: '#ffffff', angleDeg: 90 },
      }),
    );

    expect(svg).toContain('<linearGradient id="label-background"');
    expect(svg).toContain('fill="url(#label-background)"');
  });

  it('leaves a plain fill alone', () => {
    const svg = labelToSvg(
      shapeLabel([
        {
          kind: 'ellipse',
          elementId: 'badge',
          frame: { xMm: 0, yMm: 0, wMm: 20, hMm: 20 },
          fill: '#ff0044',
          opacity: 1,
        },
      ]),
    );
    expect(svg).not.toContain('linearGradient');
    expect(svg).toContain('fill="#ff0044"');
  });
});

function filterRegion(
  svg: string,
  id: string,
): { xMm: number; yMm: number; wMm: number; hMm: number } {
  const match = svg.match(
    new RegExp(
      `<filter id="${id}"[^>]* x="(-?[\\d.]+)" y="(-?[\\d.]+)" width="([\\d.]+)" height="([\\d.]+)"`,
    ),
  );
  if (!match) throw new Error(`no user-space filter region for ${id}`);
  return {
    xMm: Number(match[1]),
    yMm: Number(match[2]),
    wMm: Number(match[3]),
    hMm: Number(match[4]),
  };
}

describe('SVG shadows and outlines', () => {
  it('halves the blur into the Gaussian deviation the filter takes', () => {
    const svg = labelToSvg(
      shapeLabel([
        {
          kind: 'polygon',
          elementId: 'star',
          frame: { xMm: 0, yMm: 0, wMm: 20, hMm: 20 },
          points: [
            { xMm: 0, yMm: 0 },
            { xMm: 20, yMm: 0 },
            { xMm: 10, yMm: 20 },
          ],
          fill: '#ffcc00',
          shadow: { dxMm: 1, dyMm: 1.5, blurMm: 3, color: '#00000055' },
          opacity: 1,
        },
      ]),
    );

    expect(svg).toContain('<filter id="shape-shadow-star"');
    expect(svg).toContain(
      '<feDropShadow dx="1" dy="1.5" stdDeviation="1.5" flood-color="#00000055"/>',
    );
    expect(svg).toContain('filter="url(#shape-shadow-star)"');
  });

  it('outlines text under the fill and shadows only the glyphs', () => {
    const svg = labelToSvg(
      shapeLabel([
        {
          kind: 'text',
          elementId: 'headline',
          frame: { xMm: 0, yMm: 0, wMm: 60, hMm: 20 },
          lines: [{ runs: [{ text: 'SALE', scale: 1, riseP: 0 }], widthMm: 30 }],
          fontToken: 'inter',
          weight: 700,
          italic: false,
          sizePt: 24,
          lineHeight: 1.1,
          color: '#111418',
          align: 'center',
          valign: 'middle',
          letterSpacing: 0,
          rtl: false,
          underline: false,
          opacity: 1,
          background: { fill: '#ffffff', radiusMm: 2, paddingMm: 1 },
          stroke: { color: '#ffffff', widthMm: 0.5 },
          shadow: { dxMm: 0, dyMm: 1, blurMm: 2, color: '#000000' },
        },
      ]),
    );

    expect(svg).toContain('stroke="#ffffff" stroke-width="0.5"');
    expect(svg).toContain('paint-order="stroke fill"');
    expect(svg).toContain('<g filter="url(#text-shadow-headline)"><text');
    expect(svg.indexOf('<rect')).toBeLessThan(svg.indexOf('<g filter='));
  });

  it("sizes the filter region from the shadow's reach, not the frame", () => {
    const svg = labelToSvg(
      shapeLabel([
        {
          kind: 'rect',
          elementId: 'divider',
          frame: { xMm: 20, yMm: 40, wMm: 60, hMm: 2 },
          fill: '#111418',
          radiusMm: 0,
          shadow: { dxMm: 0, dyMm: 2, blurMm: 3, color: '#000000' },
          opacity: 1,
        },
      ]),
    );

    const region = filterRegion(svg, 'shape-shadow-divider');
    expect(svg).toContain('<filter id="shape-shadow-divider" filterUnits="userSpaceOnUse"');
    expect(region.yMm).toBeLessThanOrEqual(40 - (2 + 1.5 * 3));
    expect(region.yMm + region.hMm).toBeGreaterThanOrEqual(42 + 2 + 1.5 * 3);
    expect(region.xMm).toBeLessThanOrEqual(20 - 1.5 * 3);
    expect(region.xMm + region.wMm).toBeGreaterThanOrEqual(80 + 1.5 * 3);
  });

  it('still covers the frame when the shadow has no offset or blur', () => {
    const svg = labelToSvg(
      shapeLabel([
        {
          kind: 'rect',
          elementId: 'flat',
          frame: { xMm: 10, yMm: 10, wMm: 40, hMm: 30 },
          fill: '#111418',
          radiusMm: 0,
          shadow: { dxMm: 0, dyMm: 0, blurMm: 0, color: '#000000' },
          opacity: 1,
        },
      ]),
    );

    const region = filterRegion(svg, 'shape-shadow-flat');
    expect(region).toEqual({ xMm: -10, yMm: -5, wMm: 80, hMm: 60 });
    expect(svg).toContain('stdDeviation="0"');
  });

  it('anchors a text shadow region on the text frame', () => {
    const svg = labelToSvg(
      shapeLabel([
        {
          kind: 'text',
          elementId: 'price',
          frame: { xMm: 30, yMm: 50, wMm: 40, hMm: 6 },
          lines: [{ runs: [{ text: '9.99', scale: 1, riseP: 0 }], widthMm: 20 }],
          fontToken: 'inter',
          weight: 700,
          italic: false,
          sizePt: 14,
          lineHeight: 1.1,
          color: '#111418',
          align: 'center',
          valign: 'middle',
          letterSpacing: 0,
          rtl: false,
          underline: false,
          opacity: 1,
          shadow: { dxMm: 1, dyMm: 4, blurMm: 6, color: '#000000' },
        },
      ]),
    );

    const region = filterRegion(svg, 'text-shadow-price');
    expect(region.yMm).toBeLessThanOrEqual(50 - (4 + 1.5 * 6));
    expect(region.yMm + region.hMm).toBeGreaterThanOrEqual(56 + 4 + 1.5 * 6);
    expect(region.xMm + region.wMm).toBeGreaterThanOrEqual(70 + 1 + 1.5 * 6);
  });
});

describe('SVG image adjustments', () => {
  it('filters and flips the image without touching a neutral one', () => {
    const adjusted = labelToSvg(
      shapeLabel([
        {
          kind: 'image',
          elementId: 'photo',
          frame: { xMm: 10, yMm: 10, wMm: 60, hMm: 40 },
          src: 'data:image/png;base64,AAAA',
          fit: 'cover',
          radiusMm: 0,
          opacity: 1,
          adjust: {
            brightness: 1,
            contrast: 1,
            saturation: 1,
            grayscale: 1,
            flipH: true,
          },
        },
      ]),
    );

    expect(adjusted).toContain('<filter id="image-adjust-photo"');
    expect(adjusted).toContain('<feColorMatrix type="saturate" values="0"/>');
    expect(adjusted).toContain('filter="url(#image-adjust-photo)"');
    expect(adjusted).toContain('transform="translate(80 0) scale(-1 1)"');

    const neutral = labelToSvg(
      shapeLabel([
        {
          kind: 'image',
          elementId: 'photo',
          frame: { xMm: 10, yMm: 10, wMm: 60, hMm: 40 },
          src: 'data:image/png;base64,AAAA',
          fit: 'cover',
          radiusMm: 0,
          opacity: 1,
          adjust: {
            brightness: 1,
            contrast: 1,
            saturation: 1,
            grayscale: 0,
          },
        },
      ]),
    );
    expect(neutral).not.toContain('image-adjust');
    expect(neutral).not.toContain('transform=');
  });
});

describe('SVG line rotation', () => {
  const line: ResolvedLabel['primitives'][number] = {
    kind: 'line',
    elementId: 'rule',
    frame: { xMm: 10, yMm: 20, wMm: 40, hMm: 2, rotationDeg: 45 },
    x1Mm: 10,
    y1Mm: 21,
    x2Mm: 50,
    y2Mm: 21,
    stroke: { color: '#111418', widthMm: 0.4, dash: 'solid' },
    opacity: 1,
  };

  it('rotates the rule about its frame centre', () => {
    const svg = labelToSvg(shapeLabel([line]));
    expect(svg).toContain('<g transform="rotate(45 30 21)"><line');
  });

  it('leaves an unrotated rule untransformed', () => {
    const svg = labelToSvg(shapeLabel([{ ...line, frame: { ...line.frame, rotationDeg: 0 } }]));
    expect(svg).not.toContain('rotate(');
  });
});

describe('SVG label background', () => {
  const bordered: ResolvedLabel['background'] = {
    fill: '#fffdf7',
    borderColor: '#16191d',
    borderWidthMm: 0.8,
    radiusMm: 3,
  };

  it('keeps the border when the background fill is suppressed', () => {
    const svg = labelToSvg(shapeLabel([], bordered), { background: false });
    expect(svg).toContain(
      '<rect x="0" y="0" width="100" height="80" rx="3" fill="none"' +
        ' stroke="#16191d" stroke-width="0.8"/>',
    );
    expect(svg).not.toContain('fill="#fffdf7"');
  });

  it('draws the fill and the border for an opaque export', () => {
    const svg = labelToSvg(shapeLabel([], bordered));
    expect(svg).toContain('<rect x="0" y="0" width="100" height="80" rx="3" fill="#fffdf7"/>');
    expect(svg).toContain('stroke="#16191d" stroke-width="0.8"');
  });

  it('emits no label rect at all when there is no border', () => {
    const svg = labelToSvg(shapeLabel([], { fill: '#ffffff' }), {
      background: false,
    });
    expect(svg).not.toContain('<rect');
  });
});

describe('SVG rounded label corners', () => {
  const band = {
    kind: 'rect' as const,
    elementId: 'band',
    frame: { xMm: 0, yMm: 0, wMm: 100, hMm: 80 },
    fill: '#0000ff',
    radiusMm: 0,
    opacity: 1,
  };

  it('clips the border, artwork and marks to the rounded outline, as the canvas does', () => {
    const svg = labelToSvg(
      {
        ...shapeLabel([band], {
          fill: '#ffffff',
          borderColor: '#ff0000',
          borderWidthMm: 2,
          radiusMm: 8,
        }),
        foldLine: true,
      },
      { background: false },
    );
    expect(svg).toContain(
      '<clipPath id="label-clip" clipPathUnits="userSpaceOnUse">' +
        '<rect x="0" y="0" width="100" height="80" rx="8" fill="#ffffff"/></clipPath>',
    );
    const body = svg.slice(svg.indexOf('<g clip-path="url(#label-clip)">'));
    expect(body).not.toBe(svg);
    expect(body).toContain('stroke="#ff0000" stroke-width="2"');
    expect(body).toContain('fill="#0000ff"');
    expect(body).toContain('<line');
    expect(body.endsWith('</g></svg>')).toBe(true);
  });

  it('clamps the clip radius like the background it follows', () => {
    const svg = labelToSvg(shapeLabel([band], { fill: '#ffffff', radiusMm: 60 }));
    expect(svg).toContain(
      '<clipPath id="label-clip" clipPathUnits="userSpaceOnUse">' +
        '<rect x="0" y="0" width="100" height="80" rx="40" fill="#ffffff"/>',
    );
  });

  it('leaves a square label unclipped', () => {
    const svg = labelToSvg(shapeLabel([band], { fill: '#ffffff', radiusMm: 0 }));
    expect(svg).not.toContain('label-clip');
  });
});

describe('SVG price run order', () => {
  function priceText(runs: TextRun[], rtl: boolean): string {
    const primitive: ResolvedTextPrimitive = {
      kind: 'text',
      elementId: 'price',
      frame: { xMm: 10, yMm: 10, wMm: 60, hMm: 20 },
      lines: [{ runs, widthMm: 30 }],
      fontToken: 'inter',
      weight: 700,
      italic: false,
      sizePt: 28,
      lineHeight: 1.1,
      color: '#111418',
      align: 'center',
      valign: 'middle',
      letterSpacing: 0,
      rtl,
      underline: false,
      opacity: 1,
    };
    const svg = labelToSvg(shapeLabel([primitive]));
    return svg.slice(svg.indexOf('<text'), svg.indexOf('</text>') + 7);
  }

  const run = (text: string, role?: TextRun['role']): TextRun => ({
    text,
    scale: 1,
    riseP: 0,
    role,
  });

  it('isolates an RTL amount as one LTR group in the order the canvas draws', () => {
    const text = priceText(
      [
        run('٧٢', 'amount'),
        { ...run('٥٠', 'amount'), scale: 0.5, riseP: 9 },
        { ...run('ج.م', 'currency'), scale: 0.5 },
      ],
      true,
    );

    expect(text).toMatch(/^<text [^>]*direction="ltr" unicode-bidi="isolate"/);
    expect(text).toContain(
      '<tspan font-size="4.939" direction="rtl" unicode-bidi="isolate">ج.م</tspan>' +
        '<tspan direction="ltr" unicode-bidi="isolate"><tspan>٧٢</tspan>' +
        '<tspan font-size="4.939" dy="-3.175">٥٠</tspan></tspan></text>',
    );
  });

  it('returns to the baseline after raised cents', () => {
    expect(
      priceText(
        [
          run('72', 'amount'),
          { ...run('50', 'amount'), scale: 0.5, riseP: 9 },
          { ...run('E£', 'currency'), scale: 0.5 },
        ],
        false,
      ),
    ).toContain(
      '<tspan font-size="4.939" dy="-3.175">50</tspan></tspan>' +
        '<tspan font-size="4.939" dy="3.175" direction="ltr" unicode-bidi="isolate">E£</tspan></text>',
    );
  });

  it("mirrors an RTL line's groups and isolates each affix in its own direction", () => {
    expect(
      priceText(
        [run('72', 'amount'), run('50', 'amount'), run('E£', 'currency'), run('/kg')],
        true,
      ),
    ).toContain(
      '<tspan direction="rtl" unicode-bidi="isolate">/kg</tspan>' +
        '<tspan direction="ltr" unicode-bidi="isolate">E£</tspan>' +
        '<tspan direction="ltr" unicode-bidi="isolate"><tspan>72</tspan><tspan>50</tspan></tspan></text>',
    );
    expect(priceText([run('E£', 'currency'), run('72', 'amount'), run('/kg')], false)).toMatch(
      /direction="ltr" unicode-bidi="isolate"><tspan direction="ltr" unicode-bidi="isolate">E£<\/tspan><tspan direction="ltr" unicode-bidi="isolate">72<\/tspan><tspan direction="ltr" unicode-bidi="isolate">\/kg<\/tspan><\/text>$/,
    );
  });

  it("keeps a suffix's leading space when an RTL line draws the suffix first", () => {
    const text = priceText([run('٤٠٫٠٠', 'amount'), run(' للقطعة')], true);
    expect(text).toMatch(/^<text [^>]*xml:space="preserve"/);
    expect(text).toMatch(/^<text [^>]*><tspan [^>]*> للقطعة<\/tspan>/);
  });
});

describe('SVG custom path shapes', () => {
  it('rotates, gradient-fills, outlines and fades a path polygon', () => {
    const resolved = resolveLabel(
      {
        name: 'Path',
        templateId: null,
        size: { widthMm: 100, heightMm: 80, sizeId: null },
        productId: null,
        background: { fill: '#ffffff' },
        elements: [
          {
            id: 'wedge',
            type: 'shape',
            shape: 'path',
            fill: '#ff3131',
            gradient: { from: '#ff3131', to: '#990000', angleDeg: 90 },
            stroke: { color: '#111418', widthMm: 0.5, dash: 'solid' },
            opacity: 0.6,
            frame: { xMm: 10, yMm: 20, wMm: 40, hMm: 20, rotationDeg: 30 },
            vertices: [
              { x: 0, y: 0 },
              { x: 1, y: 0 },
              { x: 0, y: 1 },
            ],
          },
        ],
      },
      null,
      { settings: DEFAULT_SETTINGS },
    );
    const svg = labelToSvg(resolved);

    expect(svg).toContain('<g transform="rotate(30 30 30)" opacity="0.6">');
    expect(svg).toContain('id="shape-gradient-wedge"');
    expect(svg).toContain(
      '<polygon points="10,20 50,20 10,40" fill="url(#shape-gradient-wedge)" stroke="#111418" stroke-width="0.5"/>',
    );
  });
});

describe('SVG text anchoring', () => {
  function anchorOf(align: 'left' | 'right', runs: TextRun[]): string {
    const svg = labelToSvg(
      shapeLabel([
        {
          kind: 'text',
          elementId: 'copy',
          frame: { xMm: 10, yMm: 10, wMm: 60, hMm: 20 },
          lines: [{ runs, widthMm: 30 }],
          fontToken: 'cairo',
          weight: 700,
          italic: false,
          sizePt: 28,
          lineHeight: 1,
          color: '#111418',
          align,
          valign: 'middle',
          letterSpacing: 0,
          rtl: true,
          underline: false,
          opacity: 1,
        },
      ]),
    );
    const text = svg.match(/<text x="([^"]+)"[^>]* text-anchor="([^"]+)"/);
    return `${text?.[1]} ${text?.[2]}`;
  }

  it('reads start and end in the direction of the first group it draws', () => {
    const amount = { text: '٢٩', scale: 1, riseP: 0, role: 'amount' as const };
    const currency = {
      text: 'ر.س',
      scale: 0.5,
      riseP: 0,
      role: 'currency' as const,
    };
    // The RTL currency is drawn first, so its right edge is "start".
    expect(anchorOf('right', [amount, currency])).toBe('70 start');
    expect(anchorOf('left', [amount, currency])).toBe('10 end');
    // An LTR currency first keeps start on the left.
    const latin = { ...currency, text: 'SAR' };
    expect(anchorOf('right', [amount, latin])).toBe('70 end');
    expect(anchorOf('left', [amount, latin])).toBe('10 start');
  });
});

describe('SVG text baselines', () => {
  function baselineOf(fontToken: ResolvedTextPrimitive['fontToken'], lineHeight: number): number {
    const svg = labelToSvg(
      shapeLabel([
        {
          kind: 'text',
          elementId: 'copy',
          frame: { xMm: 10, yMm: 10, wMm: 60, hMm: 30 },
          lines: [{ runs: [{ text: 'Hxgp', scale: 1, riseP: 0 }], widthMm: 30 }],
          fontToken,
          weight: 700,
          italic: false,
          sizePt: 36,
          lineHeight,
          color: '#111418',
          align: 'center',
          valign: 'top',
          letterSpacing: 0,
          rtl: false,
          underline: false,
          opacity: 1,
        },
      ]),
    );
    return Number(svg.match(/<text x="[^"]+" y="([^"]+)"/)?.[1]);
  }

  it("puts each face's baseline where its CSS line box does", () => {
    const em = (36 * 25.4) / 72;
    expect(baselineOf('cairo', 1)).toBeCloseTo(10 + (em * (1 + 1.303 - 0.571)) / 2, 2);
    expect(baselineOf('oswald', 1.3)).toBeCloseTo(10 + (em * (1.3 + 1.193 - 0.289)) / 2, 2);
    expect(baselineOf('archivo', 0.95)).toBeCloseTo(10 + (em * (0.95 + 0.878 - 0.21)) / 2, 2);
  });

  it('drops a barcode caption to the same line box baseline', () => {
    const svg = labelToSvg(
      shapeLabel([
        {
          kind: 'modules',
          elementId: 'barcode',
          frame: { xMm: 10, yMm: 40, wMm: 50, hMm: 20 },
          rects: [{ xMm: 10, yMm: 40, wMm: 1, hMm: 15 }],
          color: '#111418',
          opacity: 1,
          caption: {
            text: '4006381333931',
            yMm: 56,
            sizePt: 8,
            fontToken: 'inter',
          },
        },
      ]),
    );
    const em = (8 * 25.4) / 72;
    const y = Number(svg.match(/<text x="[^"]+" y="([^"]+)"/)?.[1]);
    expect(y).toBeCloseTo(56 + (em * (1.1 + 1984 / 2048 - 494 / 2048)) / 2, 2);
  });
});

describe('SVG stroke joins and faded shadows', () => {
  it("mitres text outlines with the canvas's limit", () => {
    const svg = labelToSvg(
      shapeLabel([
        {
          kind: 'text',
          elementId: 'big',
          frame: { xMm: 0, yMm: 0, wMm: 100, hMm: 40 },
          lines: [{ runs: [{ text: '50%', scale: 1, riseP: 0 }], widthMm: 40 }],
          fontToken: 'cairo',
          weight: 700,
          italic: false,
          sizePt: 60,
          lineHeight: 1,
          color: '#ffffff',
          align: 'center',
          valign: 'middle',
          letterSpacing: 0,
          rtl: false,
          underline: false,
          opacity: 1,
          stroke: { color: '#ffffff', widthMm: 1.2 },
        },
      ]),
    );
    expect(svg).toContain(
      'stroke-linejoin="miter" stroke-miterlimit="4" paint-order="stroke fill"',
    );
  });

  it('fades a shadowed path as one group, as a rect or an ellipse', () => {
    const points = [
      { xMm: 10, yMm: 10 },
      { xMm: 50, yMm: 10 },
      { xMm: 30, yMm: 40 },
    ];
    const polygon = (shadow?: { dxMm: number; dyMm: number; blurMm: number; color: string }) =>
      labelToSvg(
        shapeLabel([
          {
            kind: 'polygon',
            elementId: 'arrow',
            frame: { xMm: 10, yMm: 10, wMm: 40, hMm: 30, rotationDeg: 15 },
            points,
            fill: '#1d3557',
            opacity: 0.7,
            shadow,
          },
        ]),
      );

    const shadowed = polygon({ dxMm: 2, dyMm: 3, blurMm: 0, color: '#ff3131' });
    expect(shadowed).toContain('<g transform="rotate(15 30 25)" opacity="0.7">');
    expect(shadowed).toContain(
      '<polygon points="10,10 50,10 30,40" fill="#1d3557" filter="url(#shape-shadow-arrow)"/></g>',
    );
    expect(shadowed).not.toContain('opacity="0.7"/>');

    expect(polygon()).toContain(
      '<g transform="rotate(15 30 25)" opacity="0.7"><polygon points="10,10 50,10 30,40" fill="#1d3557"/></g>',
    );
  });
});

describe('SVG blurred shadow rasters', () => {
  const box = {
    kind: 'rect' as const,
    elementId: 'box',
    frame: { xMm: 10, yMm: 10, wMm: 20, hMm: 10, rotationDeg: 30 },
    fill: '#00aa00',
    stroke: { color: '#ff0000', widthMm: 1 },
    radiusMm: 2,
    opacity: 0.5,
    shadow: { dxMm: 1, dyMm: 2, blurMm: 1, color: 'rgba(0,0,0,0.45)' },
  };

  it("draws the shadow alone over its shape's own ink", () => {
    const raster = blurredShadowSvg(box);
    // Frame grown by the half outline, 3 sigma and the offset on each axis.
    expect(raster?.frame).toEqual({ xMm: 7, yMm: 6, wMm: 26, hMm: 18 });
    expect(raster?.widthPx).toBe(156);
    expect(raster?.heightPx).toBe(108);
    expect(raster?.svg).toMatch(
      /^<svg xmlns="http:\/\/www.w3.org\/2000\/svg" width="156" height="108" viewBox="7 6 26 18" preserveAspectRatio="none">/,
    );
    expect(raster?.svg).toContain(
      '<filter id="shadow" filterUnits="userSpaceOnUse" x="7" y="6" width="26" height="18"',
    );
    expect(raster?.svg).toContain(
      '<feGaussianBlur in="SourceAlpha" stdDeviation="0.5"/>' +
        '<feOffset dx="1" dy="2" result="shadow"/>' +
        '<feFlood flood-color="rgba(0,0,0,0.45)"/>' +
        '<feComposite in2="shadow" operator="in"/></filter>',
    );
    expect(raster?.svg).toContain(
      '<g filter="url(#shadow)"><rect x="10" y="10" width="20" height="10" rx="2"' +
        ' fill="#00aa00" stroke="#ff0000" stroke-width="1"/></g></svg>',
    );
    expect(raster?.svg).not.toContain('rotate(');
    expect(raster?.svg).not.toContain('opacity');
    expect(raster?.svg).not.toContain('feDropShadow');
  });

  it('has nothing to rasterise without a visible blur', () => {
    expect(blurredShadowSvg({ ...box, shadow: { ...box.shadow, blurMm: 0 } })).toBeNull();
    expect(blurredShadowSvg({ ...box, shadow: { ...box.shadow, blurMm: 0.15 } })).toBeNull();
    expect(blurredShadowSvg({ ...box, shadow: undefined })).toBeNull();
  });

  it("keeps a polygon's points and mitred corners inside the raster", () => {
    const raster = blurredShadowSvg({
      kind: 'polygon',
      elementId: 'burst',
      frame: { xMm: 10, yMm: 10, wMm: 20, hMm: 20 },
      points: [
        { xMm: 10, yMm: 10 },
        { xMm: 32, yMm: 20 },
        { xMm: 10, yMm: 30 },
      ],
      fill: '#e11d48',
      stroke: { color: '#111111', widthMm: 0.5 },
      opacity: 1,
      shadow: { dxMm: -1, dyMm: 0, blurMm: 0.4, color: '#000000' },
    });
    // Points reach x 32; reach is 3 sigma (0.6) plus two stroke widths (1).
    expect(raster?.frame.xMm).toBeCloseTo(7.4, 6);
    expect(raster?.frame.yMm).toBeCloseTo(8.4, 6);
    expect(raster?.frame.wMm).toBeCloseTo(27.2, 6);
    expect(raster?.frame.hMm).toBeCloseTo(23.2, 6);
  });

  it('gives text room to spill and samples its blur more sparsely', () => {
    const raster = blurredShadowSvg({
      kind: 'text',
      elementId: 'name',
      frame: { xMm: 4, yMm: 4, wMm: 62, hMm: 12 },
      lines: [{ runs: [{ text: 'Tea', scale: 1, riseP: 0 }], widthMm: 10 }],
      fontToken: 'inter',
      weight: 700,
      italic: false,
      sizePt: 16,
      lineHeight: 1.2,
      color: '#111111',
      align: 'left',
      valign: 'top',
      letterSpacing: 0,
      rtl: false,
      underline: false,
      opacity: 1,
      shadow: { dxMm: 0.6, dyMm: 0.6, blurMm: 0.8, color: '#000000' },
    });
    expect(raster?.frame).toEqual({ xMm: -27, yMm: -2, wMm: 124, hMm: 24 });
    // 2 px a sigma (0.4 mm) where a shape takes 3.
    expect(raster?.widthPx).toBe(620);
    expect(raster?.heightPx).toBe(120);
  });

  it('embeds the fonts and keeps a text background out of the silhouette', () => {
    const raster = blurredShadowSvg(
      {
        kind: 'text',
        elementId: 'date',
        frame: { xMm: 0, yMm: 0, wMm: 60, hMm: 20 },
        lines: [{ runs: [{ text: 'SALE', scale: 1, riseP: 0 }], widthMm: 30 }],
        fontToken: 'inter',
        weight: 700,
        italic: false,
        sizePt: 24,
        lineHeight: 1.1,
        color: '#ffffff',
        align: 'center',
        valign: 'middle',
        letterSpacing: 0,
        rtl: false,
        underline: false,
        opacity: 1,
        background: { fill: '#111111', radiusMm: 2, paddingMm: 1 },
        shadow: { dxMm: 0, dyMm: 0, blurMm: 2, color: '#ffcf6b' },
      },
      "@font-face{font-family:'Inter'}",
    );
    expect(raster?.svg).toContain("<defs><style>@font-face{font-family:'Inter'}</style></defs>");
    expect(raster?.svg).not.toContain('#111111');
    expect(raster?.svg).toContain('<rect x="0" y="0" width="60" height="20" rx="2" fill="none"/>');
    expect(raster?.svg).toContain('>SALE</tspan></text></g></svg>');
    expect(raster?.svg).not.toContain('text-shadow-date');
  });

  it('caps the raster of a large, soft shadow', () => {
    const raster = blurredShadowSvg({
      ...box,
      frame: { xMm: 0, yMm: 0, wMm: 1000, hMm: 400 },
      shadow: { dxMm: 0, dyMm: 0, blurMm: 20, color: '#000000' },
    });
    expect(raster?.widthPx).toBe(4096);
    expect(raster?.heightPx).toBe(1780);
  });
});

describe('SVG showWhen rules', () => {
  const data: LabelData = {
    name: 'Promo tag',
    templateId: null,
    size: { widthMm: 60, heightMm: 40, sizeId: null },
    productId: 'p1',
    background: { fill: '#ffffff' },
    elements: [
      {
        id: 'burst',
        type: 'shape',
        shape: 'starburst',
        fill: '#e11d48',
        frame: { xMm: 5, yMm: 5, wMm: 20, hMm: 20 },
        showWhen: { when: 'onSale' },
      },
      {
        id: 'offer',
        type: 'text',
        content: 'OFFER',
        frame: { xMm: 30, yMm: 5, wMm: 25, hMm: 10 },
        style: { ...DEFAULT_TEXT_STYLE },
        showWhen: { when: 'onSale' },
      },
    ],
  };
  const regular: Product = { id: 'p1', name: 'Tea', price: 500 };
  const sale: Product = { ...regular, oldPrice: 900 };
  const svgFor = (product: Product | null) =>
    labelToSvg(resolveLabel(data, product, { settings: DEFAULT_SETTINGS }));

  it('omits a rule-hidden starburst and its text for a full-price product', () => {
    const svg = svgFor(regular);
    expect(svg).not.toContain('<polygon');
    expect(svg).not.toContain('#e11d48');
    expect(svg).not.toContain('OFFER');
  });

  it('draws them for a product on sale and for an unbound design', () => {
    for (const product of [sale, null]) {
      const svg = svgFor(product);
      expect(svg).toContain('<polygon');
      expect(svg).toContain('OFFER');
    }
  });
});
