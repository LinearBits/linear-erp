import { describe, expect, it } from 'vitest';
import type { LabelElement, LineElement, PriceElement, ShapeElement, TextElement } from '../types';
import {
  DEFAULT_SHAPE_STROKE,
  applyBulkStyle,
  bulkSectionNote,
  bulkStyleCommitKey,
  bulkTargets,
  mixedKeys,
  sharedOpacity,
  sharedShapePaint,
  sharedTextStyle,
  sharedValue,
  sharedValues,
} from './bulkStyle';
import { DEFAULT_PRICE_STYLE, DEFAULT_TEXT_STYLE } from './elementFactory';

const frame = { xMm: 0, yMm: 0, wMm: 10, hMm: 5 };

function text(id: string, style: Partial<TextElement['style']> = {}) {
  return {
    id,
    type: 'text',
    frame,
    content: 'Hello',
    style: { ...DEFAULT_TEXT_STYLE, ...style },
  } satisfies TextElement;
}

function price(id: string, style: Partial<PriceElement['style']> = {}) {
  return {
    id,
    type: 'price',
    field: 'price',
    frame,
    style: { ...DEFAULT_PRICE_STYLE, ...style },
  } satisfies PriceElement;
}

function shape(id: string, patch: Partial<ShapeElement> = {}): ShapeElement {
  return { id, type: 'shape', frame, shape: 'rect', fill: '#0b57d0', ...patch };
}

const line: LineElement = {
  id: 'line',
  type: 'line',
  frame,
  orientation: 'horizontal',
  stroke: { color: '#000000', widthMm: 0.3 },
};

describe('sharedValue', () => {
  it('is null for nothing and reports the first value with a mixed flag', () => {
    expect(sharedValue([], (n: number) => n)).toBeNull();
    expect(sharedValue([2, 2], (n) => n)).toEqual({ value: 2, mixed: false });
    expect(sharedValue([2, 3], (n) => n)).toEqual({ value: 2, mixed: true });
  });

  it('compares colours without regard to case or padding', () => {
    expect(sharedValue(['#FF0000', ' #ff0000'], (c) => c)?.mixed).toBe(false);
  });
});

describe('sharedTextStyle', () => {
  it('ignores elements without typography', () => {
    expect(sharedTextStyle([shape('s'), line])).toBeNull();
  });

  it('reads optional keys with their defaults so undefined matches false and 0', () => {
    const shared = sharedTextStyle([
      text('a', { italic: undefined, uppercase: false, letterSpacing: 0 }),
      text('b', { italic: false, uppercase: undefined }),
    ]);
    expect(shared).not.toBeNull();
    expect(mixedKeys(shared!)).toEqual(new Set());
    expect(sharedValues(shared!)).toMatchObject({
      italic: false,
      uppercase: false,
      letterSpacing: 0,
    });
  });

  it("flags each differing key and keeps the first element's value", () => {
    const shared = sharedTextStyle([
      text('a', { italic: true, sizePt: 12, color: '#111111' }),
      price('p', { sizePt: 30, color: '#111111' }),
      shape('ignored'),
    ])!;
    expect(mixedKeys(shared)).toEqual(
      new Set(['fontToken', 'sizePt', 'weight', 'italic', 'align']),
    );
    expect(shared.sizePt).toEqual({ value: 12, mixed: true });
    expect(shared.color).toEqual({ value: '#111111', mixed: false });
    expect(shared.lineHeight.mixed).toBe(false);
  });

  it('never exposes price-only or single-element keys', () => {
    const shared = sharedTextStyle([price('p'), price('q')])!;
    expect(Object.keys(shared)).not.toContain('centsStyle');
    expect(Object.keys(shared)).not.toContain('stroke');
    expect(Object.keys(shared)).not.toContain('autoFit');
  });
});

describe('bulkTargets', () => {
  it('sorts the unlocked elements by what they can take and counts locked ones', () => {
    const targets = bulkTargets([
      text('a'),
      text('b', {}),
      { ...price('p'), locked: true },
      shape('s'),
      { ...shape('t'), locked: true },
      line,
    ]);
    expect(targets.text.map((element) => element.id)).toEqual(['a', 'b']);
    expect(targets.shapes.map((element) => element.id)).toEqual(['s']);
    expect(targets.all.map((element) => element.id)).toEqual(['a', 'b', 's', 'line']);
    expect(targets.locked).toEqual({ text: 1, shapes: 1, all: 2 });
  });
});

describe('sharedShapePaint', () => {
  it('is null without shapes', () => {
    expect(sharedShapePaint([text('a'), line])).toBeNull();
  });

  it('shares a solid fill and treats any gradient as a different paint', () => {
    expect(sharedShapePaint([shape('a'), shape('b', { fill: '#0B57D0' })])?.fill).toEqual({
      value: '#0b57d0',
      mixed: false,
    });

    const gradient = { from: '#ff0000', to: '#ffffff', angleDeg: 90 };
    const withGradient = sharedShapePaint([shape('a', { gradient }), shape('b')])!;
    expect(withGradient.fill).toEqual({ value: '#ff0000', mixed: true });
    expect(withGradient.gradients).toBe(1);

    const same = sharedShapePaint([
      shape('a', { gradient }),
      shape('b', { fill: '#000000', gradient: { ...gradient } }),
    ])!;
    expect(same.fill.mixed).toBe(false);
    expect(same.gradients).toBe(2);
  });

  it('reads stroke colour and width only from shapes that have an outline', () => {
    const none = sharedShapePaint([shape('a'), shape('b')])!;
    expect(none.outline).toEqual({ value: false, mixed: false });
    expect(none.strokeColor).toBeNull();
    expect(none.strokeWidthMm).toBeNull();

    const some = sharedShapePaint([
      shape('a'),
      shape('b', { stroke: { color: '#222222', widthMm: 0.5 } }),
      shape('c', { stroke: { color: '#222222', widthMm: 1 } }),
    ])!;
    expect(some.outline.mixed).toBe(true);
    expect(some.strokeColor).toEqual({ value: '#222222', mixed: false });
    expect(some.strokeWidthMm).toEqual({ value: 0.5, mixed: true });
  });
});

describe('sharedOpacity', () => {
  it('counts a missing opacity as fully opaque', () => {
    expect(sharedOpacity([text('a'), { ...line, opacity: 1 }])).toEqual({
      value: 1,
      mixed: false,
    });
    expect(sharedOpacity([text('a'), { ...line, opacity: 0.5 }])?.mixed).toBe(true);
  });
});

describe('applyBulkStyle', () => {
  it('applies typography to text and price elements only', () => {
    const patch = { text: { fontToken: 'oswald', sizePt: 18 } } as const;
    const nextText = applyBulkStyle(text('a'), patch) as TextElement;
    const nextPrice = applyBulkStyle(price('p'), patch) as PriceElement;
    expect(nextText.style).toMatchObject({ fontToken: 'oswald', sizePt: 18 });
    expect(nextPrice.style).toMatchObject({
      fontToken: 'oswald',
      sizePt: 18,
      centsStyle: 'superscript',
      currencyDisplay: 'symbol',
    });
    const rect = shape('s');
    expect(applyBulkStyle(rect, patch)).toBe(rect);
    expect(applyBulkStyle(line, patch)).toBe(line);
  });

  it('returns the same element when nothing changes, counting undefined as the default', () => {
    const element = text('a', { italic: undefined, letterSpacing: undefined });
    expect(
      applyBulkStyle(element, {
        text: { italic: false, letterSpacing: 0, color: '#111418' },
        opacity: 1,
      }),
    ).toBe(element);
  });

  it('skips locked elements entirely', () => {
    const locked: LabelElement = { ...text('a'), locked: true };
    expect(applyBulkStyle(locked, { text: { sizePt: 40 }, opacity: 0.2 })).toBe(locked);
    const lockedShape: LabelElement = { ...shape('s'), locked: true };
    expect(applyBulkStyle(lockedShape, { shape: { fill: '#ff0000' } })).toBe(lockedShape);
  });

  it('sets opacity on any element type', () => {
    expect(applyBulkStyle(line, { opacity: 0.4 }).opacity).toBe(0.4);
    expect(applyBulkStyle(shape('s'), { opacity: 0.4 }).opacity).toBe(0.4);
  });

  it('replaces a gradient when a fill colour is picked', () => {
    const next = applyBulkStyle(
      shape('s', {
        fill: '#ff0000',
        gradient: { from: '#ff0000', to: '#ffffff', angleDeg: 0 },
      }),
      { shape: { fill: '#ff0000' } },
    ) as ShapeElement;
    expect(next.fill).toBe('#ff0000');
    expect('gradient' in next).toBe(false);
  });

  it('adds and removes outlines and restyles only outlines that exist', () => {
    const bare = shape('a');
    const outlined = shape('b', {
      stroke: { color: '#222222', widthMm: 1, dash: 'dashed' },
    });

    expect(applyBulkStyle(bare, { shape: { strokeColor: '#ff0000' } })).toBe(bare);
    expect(
      (
        applyBulkStyle(outlined, {
          shape: { strokeColor: '#ff0000' },
        }) as ShapeElement
      ).stroke,
    ).toEqual({ color: '#ff0000', widthMm: 1, dash: 'dashed' });
    expect(
      (
        applyBulkStyle(outlined, {
          shape: { strokeWidthMm: 2 },
        }) as ShapeElement
      ).stroke,
    ).toEqual({ color: '#222222', widthMm: 2, dash: 'dashed' });

    const added = applyBulkStyle(bare, {
      shape: { outline: true },
    }) as ShapeElement;
    expect(added.stroke).toEqual(DEFAULT_SHAPE_STROKE);
    expect(added.stroke).not.toBe(DEFAULT_SHAPE_STROKE);
    expect(applyBulkStyle(outlined, { shape: { outline: true } })).toBe(outlined);

    const removed = applyBulkStyle(outlined, {
      shape: { outline: false },
    }) as ShapeElement;
    expect('stroke' in removed).toBe(false);
  });

  it("does not touch a line's stroke", () => {
    expect(
      applyBulkStyle(line, {
        shape: { strokeColor: '#ff0000', outline: false },
      }),
    ).toBe(line);
  });
});

describe('bulkStyleCommitKey', () => {
  it('coalesces continuous fields per selection regardless of id order', () => {
    const a = bulkStyleCommitKey(['b', 'a'], { text: { sizePt: 12 } });
    expect(a).toBe('bulk:text.sizePt:a,b');
    expect(bulkStyleCommitKey(['a', 'b'], { text: { sizePt: 14 } })).toBe(a);
    expect(bulkStyleCommitKey(['a', 'b'], { text: { color: '#000' } })).not.toBe(a);
    expect(bulkStyleCommitKey(['a', 'c'], { text: { sizePt: 12 } })).not.toBe(a);
    expect(bulkStyleCommitKey(['a'], { opacity: 0.5 })).toBe('bulk:opacity:a');
    expect(bulkStyleCommitKey(['a'], { shape: { strokeWidthMm: 1 } })).toBe(
      'bulk:shape.strokeWidthMm:a',
    );
  });

  it('gives discrete edits their own undo step', () => {
    expect(bulkStyleCommitKey(['a'], { text: { weight: 700 } })).toBeUndefined();
    expect(bulkStyleCommitKey(['a'], { text: { align: 'center' } })).toBeUndefined();
    expect(bulkStyleCommitKey(['a'], { shape: { outline: true } })).toBeUndefined();
    expect(bulkStyleCommitKey(['a'], { text: { sizePt: 10, italic: true } })).toBeUndefined();
    expect(bulkStyleCommitKey(['a'], {})).toBeUndefined();
  });
});

describe('bulkSectionNote', () => {
  const nouns = ['text element', 'text elements'] as const;

  it('says nothing when the section covers the whole selection', () => {
    expect(bulkSectionNote({ applies: 3, locked: 0, selected: 3 }, nouns)).toBe(null);
    expect(bulkSectionNote({ applies: 0, locked: 0, selected: 3 }, nouns)).toBe(null);
  });

  it('names the part of a mixed selection it changes', () => {
    expect(bulkSectionNote({ applies: 2, locked: 0, selected: 4 }, nouns)).toBe(
      'Applies to the 2 text elements only.',
    );
    expect(bulkSectionNote({ applies: 1, locked: 0, selected: 2 }, nouns)).toBe(
      'Applies to the text element only.',
    );
  });

  it('explains skipped locked elements', () => {
    expect(bulkSectionNote({ applies: 2, locked: 1, selected: 3 }, nouns)).toBe(
      'Applies to 2 text elements; 1 locked one is left unchanged.',
    );
    expect(bulkSectionNote({ applies: 1, locked: 2, selected: 3 }, nouns)).toBe(
      'Applies to 1 text element; 2 locked ones are left unchanged.',
    );
    expect(bulkSectionNote({ applies: 0, locked: 1, selected: 2 }, nouns)).toBe(
      'The text element is locked. Unlock it to restyle.',
    );
    expect(bulkSectionNote({ applies: 0, locked: 2, selected: 2 }, nouns)).toBe(
      'All 2 text elements are locked. Unlock them to restyle.',
    );
  });
});
