import { describe, expect, it } from 'vitest';
import {
  BLANK_DESIGN_PRESETS,
  EDITOR_BACKDROP_DARK,
  EDITOR_BACKDROP_LIGHT,
  blankDesign,
  blankPresetSize,
  contrastRatio,
  designDisplayName,
  editorBackdrop,
  fitPadding,
  formatMm,
  formatMmPosition,
  formatMmSize,
  formatZoomPercent,
  parseCssColor,
  placeContextMenu,
  typeaheadIndex,
  warningSummary,
  zoomBand,
  zoomSelectionIds,
} from './canvasChrome';
import { DEFAULT_FIELD_STEP, formatFieldValue } from '../inspector/inspectorMath';

describe('zoomBand', () => {
  it('splits the zoom range into chip density bands', () => {
    expect(zoomBand(1)).toBe('near');
    expect(zoomBand(0.42)).toBe('near');
    expect(zoomBand(0.35)).toBe('mid');
    expect(zoomBand(0.3)).toBe('mid');
    expect(zoomBand(0.29)).toBe('far');
    expect(zoomBand(0.1)).toBe('far');
  });

  it('treats a broken zoom as near so chips never vanish', () => {
    expect(zoomBand(Number.NaN)).toBe('near');
  });
});

describe('formatZoomPercent', () => {
  it('rounds to whole percent from 10% up', () => {
    expect(formatZoomPercent(1)).toBe('100%');
    expect(formatZoomPercent(0.6449)).toBe('64%');
    expect(formatZoomPercent(8)).toBe('800%');
  });

  it('keeps one decimal below 10%', () => {
    expect(formatZoomPercent(0.08)).toBe('8%');
    expect(formatZoomPercent(0.085)).toBe('8.5%');
  });

  it('falls back to 100% for invalid zoom', () => {
    expect(formatZoomPercent(0)).toBe('100%');
    expect(formatZoomPercent(Number.POSITIVE_INFINITY)).toBe('100%');
  });
});

describe('fitPadding', () => {
  const room = { top: '76px', right: '24px', left: '24px' };

  it("keeps the minimap's corner clear while the minimap shows", () => {
    expect(fitPadding({ showMinimap: true, minimapHidden: false })).toEqual({
      ...room,
      bottom: '150px',
    });
  });

  it('only clears the zoom bar when the minimap is off', () => {
    expect(fitPadding({ showMinimap: false, minimapHidden: false })).toEqual({
      ...room,
      bottom: '64px',
    });
  });

  it('leaves phones, which hide the minimap, the same room as no minimap', () => {
    expect(fitPadding({ showMinimap: true, minimapHidden: true })).toEqual(
      fitPadding({ showMinimap: false, minimapHidden: false }),
    );
    expect(fitPadding({ showMinimap: false, minimapHidden: true }).bottom).toBe('64px');
  });
});

describe('formatMm', () => {
  it('trims to a single decimal without trailing zeros', () => {
    expect(formatMm(60)).toBe('60');
    expect(formatMm(63.5)).toBe('63.5');
    expect(formatMm(99.06)).toBe('99.1');
    expect(formatMm(-0.01)).toBe('0');
    expect(formatMm(Number.NaN)).toBe('0');
  });

  it('formats a width by height pair as the W and H fields show it', () => {
    expect(formatMmSize(100, 75)).toBe('100 × 75 mm');
    expect(formatMmSize(12.3456, 8)).toBe('12.35 × 8 mm');
    expect(formatMmSize(44.55, 12.1)).toBe(
      `${formatFieldValue(44.55, DEFAULT_FIELD_STEP, 'mm')} × 12.1 mm`,
    );
  });

  it("formats a position with the inspector's X and Y", () => {
    expect(formatMmPosition(0, 133.456)).toBe('X 0 · Y 133.46 mm');
    expect(formatMmPosition(98.7, 218.29)).toBe('X 98.7 · Y 218.29 mm');
    expect(formatMmPosition(-0.02, 7)).toBe('X -0.02 · Y 7 mm');
    expect(formatMmPosition(-0.001, 7)).toBe('X 0 · Y 7 mm');
  });
});

describe('warningSummary', () => {
  it('pluralises', () => {
    expect(warningSummary(1)).toBe('1 warning');
    expect(warningSummary(3)).toBe('3 warnings');
  });
});

describe('colour contrast', () => {
  it('parses hex and rgb colours', () => {
    expect(parseCssColor('#fff')).toEqual({ r: 255, g: 255, b: 255 });
    expect(parseCssColor('#0B57D0')).toEqual({ r: 11, g: 87, b: 208 });
    expect(parseCssColor('#11223380')).toEqual({ r: 17, g: 34, b: 51 });
    expect(parseCssColor('rgba(10, 20, 300, 0.5)')).toEqual({
      r: 10,
      g: 20,
      b: 255,
    });
    expect(parseCssColor('transparent')).toBeNull();
    expect(parseCssColor('#12345')).toBeNull();
  });

  it('computes WCAG contrast ratios', () => {
    expect(contrastRatio('#000', '#fff')).toBeCloseTo(21, 5);
    expect(contrastRatio('#777', '#777')).toBeCloseTo(1, 5);
    expect(contrastRatio('nope', '#fff')).toBeNull();
  });

  it('keeps the label fill behind text that reads on it', () => {
    expect(editorBackdrop('#16191d', '#fdf6e3')).toBe('#fdf6e3');
    expect(editorBackdrop('#ffffff', '#c8102e')).toBe('#c8102e');
  });

  it('swaps to a contrasting backdrop when text would vanish', () => {
    expect(editorBackdrop('#ffffff', '#ffffff')).toBe(EDITOR_BACKDROP_DARK);
    expect(editorBackdrop('#111111', '#1c1f24')).toBe(EDITOR_BACKDROP_LIGHT);
    expect(editorBackdrop('#ffffff', 'transparent')).toBe(EDITOR_BACKDROP_DARK);
    expect(editorBackdrop('var(--x)', 'transparent')).toBe(EDITOR_BACKDROP_LIGHT);
  });
});

describe('placeContextMenu', () => {
  const viewport = { width: 1000, height: 800 };
  const size = { width: 200, height: 300 };

  it('opens down and to the right when it fits', () => {
    expect(placeContextMenu({ x: 100, y: 100 }, size, viewport)).toEqual({
      left: 100,
      top: 100,
      originX: 'left',
      originY: 'top',
    });
  });

  it('flips against the right and bottom edges', () => {
    expect(placeContextMenu({ x: 950, y: 700 }, size, viewport)).toEqual({
      left: 750,
      top: 400,
      originX: 'right',
      originY: 'bottom',
    });
  });

  it('clamps inside the margin when flipping still overflows', () => {
    const placed = placeContextMenu({ x: 150, y: 250 }, size, { width: 320, height: 400 }, 8);
    expect(placed.left).toBe(8);
    expect(placed.top).toBe(8);
  });
});

describe('typeaheadIndex', () => {
  const labels = ['Duplicate', 'Copy', 'Cut', 'Paste', 'Delete'];
  const enabled = [0, 1, 2, 4];

  it('jumps to the next enabled match after the active item', () => {
    expect(typeaheadIndex(labels, enabled, 1, 'c')).toBe(2);
    expect(typeaheadIndex(labels, enabled, 2, 'C')).toBe(1);
    expect(typeaheadIndex(labels, enabled, 0, 'd')).toBe(4);
    expect(typeaheadIndex(labels, enabled, 4, 'd')).toBe(0);
  });

  it('starts from the top with no active item and skips disabled items', () => {
    expect(typeaheadIndex(labels, enabled, -1, 'd')).toBe(0);
    expect(typeaheadIndex(labels, enabled, 0, 'p')).toBe(-1);
    expect(typeaheadIndex(labels, enabled, 0, ' ')).toBe(-1);
    expect(typeaheadIndex(labels, [], 0, 'd')).toBe(-1);
  });
});

describe('blankDesign', () => {
  it('creates an empty white design at the preset size', () => {
    const design = blankDesign('shelf-60x30');
    expect(design.name).toBe('Untitled shelf label');
    expect(design.size).toEqual({
      widthMm: 60,
      heightMm: 30,
      sizeId: 'shelf-60x30',
    });
    expect(design.elements).toEqual([]);
    expect(design.productId).toBeNull();
    expect(design.templateId).toBeNull();
    expect(design.background.fill).toBe('#ffffff');
  });

  it('has a real catalog size for every preset', () => {
    for (const preset of BLANK_DESIGN_PRESETS) {
      const design = blankDesign(preset.sizeId);
      expect(design.size.sizeId).toBe(preset.sizeId);
      expect(blankPresetSize(preset.sizeId)).toEqual({
        widthMm: design.size.widthMm,
        heightMm: design.size.heightMm,
      });
    }
    expect(blankPresetSize('sign-a4')).toEqual({ widthMm: 210, heightMm: 297 });
  });

  it('falls back to the default size for unknown ids', () => {
    const design = blankDesign('nope');
    expect(design.name).toBe('Untitled design');
    expect(design.size.sizeId).toBe('shelf-60x30');
  });
});

describe('designDisplayName', () => {
  const text = (content: string, rtl?: boolean) =>
    ({
      id: content,
      type: 'text',
      frame: { xMm: 0, yMm: 0, wMm: 10, hMm: 10 },
      content,
      style: {
        fontToken: 'cairo',
        sizePt: 10,
        weight: 400,
        color: '#000000',
        align: 'left',
        valign: 'top',
        lineHeight: 1,
        rtl,
      },
    }) as const;

  it('uses the design name until a product is bound', () => {
    expect(designDisplayName({ name: 'Shelf', elements: [] }, null)).toBe('Shelf');
    expect(designDisplayName({ name: 'Shelf', elements: [] }, { name: 'Coffee' })).toBe('Coffee');
  });

  it('prefers the Arabic name when the label prints {nameAr}', () => {
    const product = { name: 'Coffee', nameAr: 'قهوة' };
    expect(designDisplayName({ name: 'Shelf', elements: [text('{nameAr}')] }, product)).toBe(
      'قهوة',
    );
    expect(
      designDisplayName(
        { name: 'Shelf', elements: [text('Hi', true)] },
        {
          name: 'Coffee',
        },
      ),
    ).toBe('Coffee');
    expect(
      designDisplayName(
        { name: 'Shelf', elements: [text('{nameAr}')] },
        { name: 'Coffee', nameAr: '   ' },
      ),
    ).toBe('Coffee');
  });

  it('ignores Arabic that is not the product name', () => {
    const product = { name: 'Basmati Rice 1kg', nameAr: 'أرز بسمتي ١ كجم' };
    // A bilingual badge is not the name element: the header keeps printing
    // the name the label shows.
    expect(
      designDisplayName(
        { name: 'Shelf', elements: [text('{name}'), text('تخفيضات', true)] },
        product,
      ),
    ).toBe('Basmati Rice 1kg');
    // An Arabic line with no product token says nothing about the name either.
    expect(designDisplayName({ name: 'Shelf', elements: [text('عرض خاص')] }, product)).toBe(
      'Basmati Rice 1kg',
    );
    // A bilingual name block prints both, so the list stays on the Latin one.
    expect(
      designDisplayName({ name: 'Shelf', elements: [text('{nameAr}'), text('{name}')] }, product),
    ).toBe('Basmati Rice 1kg');
  });
});

describe('zoomSelectionIds', () => {
  const nodes = [
    { id: 'a', selected: true },
    { id: 'b', selected: false },
    { id: 'c', selected: true },
  ];

  it('frames the selected designs first', () => {
    expect(zoomSelectionIds(nodes, 'b')).toEqual(['a', 'c']);
  });

  it('falls back to the design being edited', () => {
    const none = nodes.map((node) => ({ ...node, selected: false }));
    expect(zoomSelectionIds(none, 'b')).toEqual(['b']);
    expect(zoomSelectionIds(none, null)).toEqual([]);
    expect(zoomSelectionIds(none, 'gone')).toEqual([]);
  });
});
