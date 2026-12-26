import { describe, expect, it } from 'vitest';
import type { LabelElement, ShapeElement, TextElement } from '../../lib/types';
import {
  clampNumber,
  colorOpacity,
  controlKey,
  defaultTextBox,
  distributeFrames,
  drawsShadow,
  drawsStroke,
  elementDisplayName,
  elementFallbackName,
  evaluateNumericInput,
  fieldDecimals,
  formatDimensions,
  formatFieldValue,
  formatNumber,
  isBadHexDraft,
  isSectionOpen,
  labelSizeMeta,
  lockedDeleteTitle,
  markToneOn,
  movableFrameUpdates,
  normalizeHex,
  normalizeRecentColors,
  normalizeSectionState,
  offsetBySteps,
  parseHex,
  positionLimits,
  pushRecentColor,
  quickSwatches,
  RECENT_COLOR_LIMIT,
  draftCommit,
  resolveDraft,
  scrubValue,
  selectionCanMove,
  setSectionOpen,
  sizeFieldPatch,
  summarizeSelection,
  toggledAspectLock,
  typedPosition,
  withColorOpacity,
} from './inspectorMath';

const frame = { xMm: 0, yMm: 0, wMm: 10, hMm: 5 };

const text = (content: string, name?: string): TextElement => ({
  id: 't',
  type: 'text',
  frame,
  content,
  name,
  style: {
    fontToken: 'inter',
    sizePt: 12,
    weight: 400,
    color: '#000000',
    align: 'left',
    valign: 'top',
    lineHeight: 1.2,
  },
});

const shape = (kind: ShapeElement['shape']): ShapeElement => ({
  id: 's',
  type: 'shape',
  frame,
  shape: kind,
  fill: '#ff0000',
});

describe('formatNumber / clampNumber', () => {
  it('trims float noise to three decimals', () => {
    expect(formatNumber(0.1 + 0.2)).toBe('0.3');
    expect(formatNumber(12)).toBe('12');
    expect(formatNumber(Number.NaN)).toBe('0');
  });

  it('rounds to a requested number of decimals without trailing zeros', () => {
    expect(formatNumber(33.612, 1)).toBe('33.6');
    expect(formatNumber(12.5, 2)).toBe('12.5');
    expect(formatNumber(-0.2, 0)).toBe('0');
  });

  it('clamps only against the bounds it is given', () => {
    expect(clampNumber(5, 0, 3)).toBe(3);
    expect(clampNumber(-5, 0)).toBe(0);
    expect(clampNumber(50)).toBe(50);
  });
});

describe('field display precision', () => {
  it('shows the finest (Alt) step, capped per unit', () => {
    expect(fieldDecimals(1, 'pt')).toBe(1);
    expect(fieldDecimals(0.5, 'mm')).toBe(2);
    expect(fieldDecimals(0.05, 'mm')).toBe(2);
    expect(fieldDecimals(1, '%')).toBe(0);
    expect(fieldDecimals(0.05, '×')).toBe(2);
    expect(fieldDecimals(1, '°')).toBe(1);
    expect(fieldDecimals(5)).toBe(1);
  });

  it('formats a computed font size at field precision', () => {
    expect(formatFieldValue(33.612, 1, 'pt')).toBe('33.6');
    expect(formatFieldValue(12.3456, 0.5, 'mm')).toBe('12.35');
    expect(formatFieldValue(49.6, 1, '%')).toBe('50');
    expect(formatFieldValue(1.2, 0.05, '×')).toBe('1.2');
  });

  it('keeps the exact stored value while the shown text is untouched', () => {
    const shown = { text: '33.6', value: 33.612 };
    expect(resolveDraft('33.6', shown)).toBe(33.612);
    expect(resolveDraft('34', shown)).toBe(34);
    expect(resolveDraft('33.60', shown)).toBe(33.6);
    expect(resolveDraft('abc', shown)).toBeNull();
  });

  it('commits a typed draft only when it changes the value', () => {
    const shown = { text: '12', value: 12 };
    expect(draftCommit('12', shown, 12)).toBeNull();
    expect(draftCommit('12.0', shown, 12)).toBeNull();
    expect(draftCommit('14', shown, 12)).toBe(14);
    expect(draftCommit('', shown, 12)).toBeNull();
  });

  it('leaves a mixed field alone until something is typed, then always commits', () => {
    const shown = { text: '', value: 12 };
    expect(draftCommit('', shown, 12, true)).toBeNull();
    expect(draftCommit('12', shown, 12, true)).toBe(12);
    expect(draftCommit('6*3', shown, 12, true)).toBe(18);
    expect(draftCommit('nope', shown, 12, true)).toBeNull();
  });
});

describe('scrub and nudge maths', () => {
  it('moves one step per two pixels', () => {
    expect(scrubValue(10, 10, { step: 0.5 })).toBe(12.5);
    expect(scrubValue(10, -7, { step: 1 })).toBe(7);
    expect(scrubValue(10, 1, { step: 1 })).toBe(10);
  });

  it('applies shift (×10) and alt (×0.1) multipliers', () => {
    expect(scrubValue(10, 4, { step: 1, fast: true })).toBe(30);
    expect(scrubValue(10, 4, { step: 1, fine: true })).toBe(10.2);
  });

  it("keeps the starting value's own precision", () => {
    expect(scrubValue(12.37, 2, { step: 0.5 })).toBe(12.87);
    expect(offsetBySteps(0.1, 2, { step: 0.1 })).toBe(0.3);
  });

  it('clamps to min and max', () => {
    expect(scrubValue(2, -100, { step: 1, min: 0 })).toBe(0);
    expect(offsetBySteps(99, 5, { step: 1, max: 100 })).toBe(100);
  });
});

describe('evaluateNumericInput', () => {
  it('reads plain numbers, comma decimals and units', () => {
    expect(evaluateNumericInput('12')).toBe(12);
    expect(evaluateNumericInput(' 12,5 ')).toBe(12.5);
    expect(evaluateNumericInput('12mm')).toBe(12);
    expect(evaluateNumericInput('45°')).toBe(45);
    expect(evaluateNumericInput('.5')).toBe(0.5);
    expect(evaluateNumericInput('-4')).toBe(-4);
  });

  it('evaluates arithmetic with precedence and parentheses', () => {
    expect(evaluateNumericInput('10+2*3')).toBe(16);
    expect(evaluateNumericInput('(10 + 2) * 3')).toBe(36);
    expect(evaluateNumericInput('40/4-1')).toBe(9);
    expect(evaluateNumericInput('3x4')).toBe(12);
    expect(evaluateNumericInput('--2')).toBe(2);
  });

  it('rejects garbage, dangling operators and division by zero', () => {
    expect(evaluateNumericInput('')).toBeNull();
    expect(evaluateNumericInput('abc')).toBeNull();
    expect(evaluateNumericInput('2 +')).toBeNull();
    expect(evaluateNumericInput('(2')).toBeNull();
    expect(evaluateNumericInput('1/0')).toBeNull();
    expect(evaluateNumericInput('4 4')).toBeNull();
  });
});

describe('hex colours', () => {
  it('parses long, short and hashless hex', () => {
    expect(parseHex('#0B57D0')).toBe('#0b57d0');
    expect(parseHex('abc')).toBe('#aabbcc');
    expect(parseHex('0b57d0')).toBe('#0b57d0');
    expect(parseHex('rgba(0,0,0,0.4)')).toBeNull();
    expect(normalizeHex('nope')).toBe('#000000');
  });

  it('reads the colour of translucent hex and rgb() values', () => {
    expect(parseHex('ff000080')).toBeNull();
    expect(normalizeHex('rgba(0,0,0,0.45)')).toBe('#000000');
    expect(normalizeHex('rgba(255, 128, 0, 0.5)')).toBe('#ff8000');
    expect(normalizeHex('rgb(12.4 200 300 / 40%)')).toBe('#0cc8ff');
    expect(normalizeHex('#FF000080')).toBe('#ff0000');
    expect(normalizeHex('#f008')).toBe('#ff0000');
    expect(normalizeHex('rgba(1.2.3, 0, 0)')).toBe('#000000');
  });

  it("reads a colour's opacity", () => {
    expect(colorOpacity('rgba(0,0,0,0.45)')).toBe(0.45);
    expect(colorOpacity('rgb(0 0 0 / 40%)')).toBe(0.4);
    expect(colorOpacity('#00000080')).toBeCloseTo(128 / 255);
    expect(colorOpacity('#0008')).toBeCloseTo(136 / 255);
    expect(colorOpacity('rgba(0,0,0,7)')).toBe(1);
    expect(colorOpacity('#123456')).toBe(1);
    expect(colorOpacity('rgb(1,2,3)')).toBe(1);
    expect(colorOpacity('nope')).toBe(1);
  });

  it('writes an opacity onto a colour, opaque colours as plain hex', () => {
    expect(withColorOpacity('#ff0000', 0.45)).toBe('rgba(255,0,0,0.45)');
    expect(withColorOpacity('rgba(0,0,0,0.45)', 0.2)).toBe('rgba(0,0,0,0.2)');
    expect(withColorOpacity('#00ff00', 1 / 3)).toBe('rgba(0,255,0,0.333)');
    expect(withColorOpacity('rgba(0,0,0,0.45)', 1)).toBe('#000000');
    expect(withColorOpacity('#ff0000', 1.5)).toBe('#ff0000');
    expect(withColorOpacity('#ff0000', -1)).toBe('rgba(255,0,0,0)');
  });

  it('flags a hex draft only once more typing cannot fix it', () => {
    for (const draft of ['', '#', '0', '0B5', '0b57', '#0B57D0', ' 0b57d0 '])
      expect(isBadHexDraft(draft), draft).toBe(false);
    for (const draft of ['0G', '#0B57D0F', '0B57D00', '##0B', 'red', '0 B'])
      expect(isBadHexDraft(draft), draft).toBe(true);
  });

  it('picks a readable mark tone', () => {
    expect(markToneOn('#ffffff')).toBe('dark');
    expect(markToneOn('#ffe600')).toBe('dark');
    expect(markToneOn('#000000')).toBe('light');
    expect(markToneOn('#0b57d0')).toBe('light');
  });
});

describe('recent colours', () => {
  it('puts the newest first without duplicates', () => {
    const list = pushRecentColor(['#111111', '#222222'], '#222222');
    expect(list).toEqual(['#222222', '#111111']);
  });

  it('returns the same list when nothing changes', () => {
    const list = ['#111111'];
    expect(pushRecentColor(list, '#111111')).toBe(list);
    expect(pushRecentColor(list, 'not a colour')).toBe(list);
  });

  it('caps the list', () => {
    let list: readonly string[] = [];
    for (let i = 0; i < 12; i += 1) list = pushRecentColor(list, `#00000${i.toString(16)}`);
    expect(list).toHaveLength(RECENT_COLOR_LIMIT);
    expect(list[0]).toBe('#00000b');
  });

  it('normalises whatever storage hands back', () => {
    expect(normalizeRecentColors('x')).toEqual([]);
    expect(normalizeRecentColors(['#ABC', 4, '#aabbcc', 'nope'])).toEqual(['#aabbcc']);
  });

  it('builds brand and recent swatches without repeating brand colours', () => {
    const swatches = quickSwatches(
      { primary: '#0B57D0', secondary: '#172033', accent: '#ef4444' },
      ['#0b57d0', '#123456', '#654321'],
      1,
    );
    expect(swatches.brand).toEqual([
      { color: '#0b57d0', label: 'Brand primary' },
      { color: '#172033', label: 'Brand ink' },
      { color: '#ef4444', label: 'Brand offer' },
    ]);
    expect(swatches.recent).toEqual([{ color: '#123456', label: 'Recent colour' }]);
    expect(quickSwatches(undefined, []).brand).toEqual([]);
  });
});

describe('section state', () => {
  it('drops non-boolean entries', () => {
    expect(normalizeSectionState({ a: true, b: 'x', c: false })).toEqual({
      a: true,
      c: false,
    });
    expect(normalizeSectionState(null)).toEqual({});
    expect(normalizeSectionState([true])).toEqual({});
  });

  it("falls back to each section's default", () => {
    expect(isSectionOpen({}, 'layout')).toBe(true);
    expect(isSectionOpen({}, 'effects', false)).toBe(false);
    expect(isSectionOpen({ effects: true }, 'effects', false)).toBe(true);
  });

  it('only stores sections that differ from their default', () => {
    const closed = setSectionOpen({}, 'layout', false);
    expect(closed).toEqual({ layout: false });
    expect(setSectionOpen(closed, 'layout', true)).toEqual({});
    expect(setSectionOpen({}, 'effects', true, false)).toEqual({
      effects: true,
    });
  });
});

describe('element naming', () => {
  it("prefers the element's own name", () => {
    expect(elementDisplayName(text('Hello', '  Headline '))).toBe('Headline');
    expect(elementDisplayName(text('Hello', 'Top Band'))).toBe('Top Band');
    expect(elementDisplayName(text('Hello', 'top_band'))).toBe('top_band');
  });

  it('turns template slugs into words', () => {
    expect(elementDisplayName(text('Hello', 'top-band'))).toBe('Top band');
    expect(elementDisplayName(text('Hello', ' price '))).toBe('Price');
    expect(elementDisplayName(text('Hello', 'save-2-for-1'))).toBe('Save 2 for 1');
    expect(elementDisplayName(text('Hello', 'top--band'))).toBe('top--band');
  });

  it('falls back when the name is blank', () => {
    expect(elementDisplayName(text('Hello', '   '))).toBe('Hello');
    expect(elementDisplayName(shape('rect'))).toBe('Rectangle');
  });

  it('previews text content and truncates long runs', () => {
    expect(elementDisplayName(text('Fresh\n  milk'))).toBe('Fresh milk');
    const long = elementFallbackName(text('x'.repeat(60)));
    expect(long.endsWith('…')).toBe(true);
    expect(long.length).toBeLessThanOrEqual(32);
    expect(elementFallbackName(text('   '))).toBe('Text');
  });

  it('names shapes by kind', () => {
    expect(elementDisplayName(shape('starburst'))).toBe('Starburst');
    expect(elementDisplayName(shape('path'))).toBe('Custom shape');
  });

  it('summarises a mixed selection', () => {
    const elements: LabelElement[] = [text('a'), shape('rect'), text('b')];
    expect(summarizeSelection(elements)).toBe('2 text · 1 shape');
  });

  it('formats dimensions to a tenth of a millimetre', () => {
    expect(formatDimensions(40, 12.345)).toBe('40 × 12.3 mm');
  });

  it('does not repeat dimensions a size name already spells out', () => {
    expect(labelSizeMeta('Shelf label 60 x 30 mm', 60, 30)).toBe('Shelf label 60 x 30 mm');
    expect(labelSizeMeta('Shelf label 60 × 30 mm', 60, 30)).toBe('Shelf label 60 × 30 mm');
    expect(labelSizeMeta('Shelf label 60 x 30 mm', 30, 60)).toBe(
      '30 × 60 mm · Shelf label 60 x 30 mm',
    );
    expect(labelSizeMeta('Custom size', 55.5, 20)).toBe('55.5 × 20 mm · Custom size');
  });
});

describe('movableFrameUpdates', () => {
  const shape = (id: string, xMm: number, locked?: boolean): ShapeElement => ({
    id,
    type: 'shape',
    shape: 'rect',
    frame: { xMm, yMm: 0, wMm: 10, hMm: 5 },
    fill: '#000000',
    locked,
  });

  it('keeps locked elements and unchanged frames out of an align or distribute', () => {
    const elements = [shape('locked', 20, true), shape('moved', 10), shape('settled', 0)];
    const placed = elements.map((element) => ({
      id: element.id,
      frame: { ...element.frame, xMm: 0 },
    }));

    expect(movableFrameUpdates(elements, placed)).toEqual([
      { id: 'moved', frame: { xMm: 0, yMm: 0, wMm: 10, hMm: 5 } },
    ]);
    expect(movableFrameUpdates([], placed)).toEqual([]);
  });
});

describe('distributeFrames', () => {
  it('needs at least three frames', () => {
    expect(distributeFrames([{ id: 'a', frame }], 'x')).toBeNull();
  });

  it('spaces frames evenly between the outermost two', () => {
    const placed = distributeFrames(
      [
        { id: 'c', frame: { xMm: 50, yMm: 0, wMm: 10, hMm: 5 } },
        { id: 'a', frame: { xMm: 0, yMm: 0, wMm: 10, hMm: 5 } },
        { id: 'b', frame: { xMm: 12, yMm: 0, wMm: 10, hMm: 5 } },
      ],
      'x',
    );
    expect(placed?.map((entry) => [entry.id, entry.frame.xMm])).toEqual([
      ['a', 0],
      ['b', 25],
      ['c', 50],
    ]);
  });
});

describe('sizeFieldPatch', () => {
  const wide = { xMm: 5, yMm: 5, wMm: 40, hMm: 10 };

  it('changes only the typed side while unlocked', () => {
    expect(sizeFieldPatch(wide, 'wMm', 32.04, false)).toEqual({
      wMm: 32,
      hMm: 10,
    });
    expect(sizeFieldPatch(wide, 'hMm', 12, false)).toEqual({
      wMm: 40,
      hMm: 12,
    });
  });

  it('scales the other side at the current ratio while locked', () => {
    expect(sizeFieldPatch(wide, 'wMm', 60, true)).toEqual({ wMm: 60, hMm: 15 });
    expect(sizeFieldPatch(wide, 'hMm', 2.5, true)).toEqual({
      wMm: 10,
      hMm: 2.5,
    });
  });

  it('does not drift across a scrub of many small steps', () => {
    let frame = { xMm: 0, yMm: 0, wMm: 30, hMm: 7 };
    for (let step = 1; step <= 40; step += 1) {
      frame = {
        ...frame,
        ...sizeFieldPatch(frame, 'wMm', 30 + step * 0.5, true),
      };
    }
    expect(frame.wMm).toBe(50);
    expect(frame.wMm / frame.hMm).toBeCloseTo(30 / 7, 3);
  });

  it('holds the minimum on the following side without bending the ratio', () => {
    expect(sizeFieldPatch(wide, 'wMm', 2, true)).toEqual({ wMm: 4, hMm: 1 });
    expect(sizeFieldPatch({ xMm: 0, yMm: 0, wMm: 10, hMm: 40 }, 'hMm', 2, true)).toEqual({
      wMm: 1,
      hMm: 4,
    });
  });

  it('falls back to a free resize for a degenerate frame', () => {
    expect(sizeFieldPatch({ xMm: 0, yMm: 0, wMm: 20, hMm: 0 }, 'wMm', 30, true)).toEqual({
      wMm: 30,
      hMm: 0,
    });
  });
});

describe('toggledAspectLock', () => {
  it('stores an explicit lock only where it differs from the type default', () => {
    expect(toggledAspectLock({ type: 'shape' })).toBe(true);
    expect(toggledAspectLock({ type: 'shape', lockAspect: true })).toBeUndefined();
    expect(toggledAspectLock({ type: 'image' })).toBe(false);
    expect(toggledAspectLock({ type: 'qrcode', lockAspect: false })).toBeUndefined();
  });
});

describe('lockedDeleteTitle', () => {
  it('talks about one element or several', () => {
    expect(lockedDeleteTitle(1)).toBe('Unlock it first — a lock also blocks deleting');
    expect(lockedDeleteTitle(3)).toBe('Unlock these first — a lock also blocks deleting');
  });
});

describe('controlKey', () => {
  it('keys a picker per element so arrowing through options coalesces', () => {
    expect(controlKey('font', 't1')).toBe('font:t1');
    expect(controlKey('font', 't1')).toBe(controlKey('font', 't1'));
    expect(controlKey('font', 't2')).not.toBe(controlKey('font', 't1'));
    expect(controlKey('align', 't1')).not.toBe(controlKey('font', 't1'));
  });

  it('gives a toggle a new key each time it flips', () => {
    expect(controlKey('bold', 't1', true)).toBe('bold:on:t1');
    expect(controlKey('bold', 't1', false)).toBe('bold:off:t1');
    expect(controlKey('bold', 't1', true)).not.toBe(controlKey('italic', 't1', true));
  });
});

describe('drawn effects', () => {
  it('counts an outline only when it has width', () => {
    expect(drawsStroke(undefined)).toBe(false);
    expect(drawsStroke({ color: '#000000', widthMm: 0 })).toBe(false);
    expect(drawsStroke({ color: '#000000', widthMm: Number.NaN })).toBe(false);
    expect(drawsStroke({ color: '#000000', widthMm: 0.05 })).toBe(true);
  });

  it('counts a shadow only when it is offset or blurred', () => {
    const flat = { dxMm: 0, dyMm: 0, blurMm: 0, color: '#000000' };
    expect(drawsShadow(undefined)).toBe(false);
    expect(drawsShadow(flat)).toBe(false);
    expect(drawsShadow({ ...flat, dxMm: -0.2 })).toBe(true);
    expect(drawsShadow({ ...flat, dyMm: 0.2 })).toBe(true);
    expect(drawsShadow({ ...flat, blurMm: 0.4 })).toBe(true);
  });
});

describe('defaultTextBox', () => {
  it('starts light behind dark type and dark behind light type', () => {
    expect(defaultTextBox('#111827')).toEqual({
      fill: '#ffffff',
      radiusMm: 1,
      paddingMm: 1,
    });
    expect(defaultTextBox('#ef4444').fill).toBe('#ffffff');
    expect(defaultTextBox('#ffffff').fill).toBe('#16191d');
    expect(defaultTextBox('#ffe600').fill).toBe('#16191d');
  });
});

describe('positionLimits', () => {
  const box = { xMm: 10, yMm: 5, wMm: 20, hMm: 10 };

  it('allows the 2 mm overhang drags and nudges allow', () => {
    expect(positionLimits(box, 60, 30)).toEqual({
      x: { min: -2, max: 42 },
      y: { min: -2, max: 22 },
    });
    expect(typedPosition(999, { min: -2, max: 42 })).toBe(42);
    expect(typedPosition(-50, { min: -2, max: 42 })).toBe(-2);
    expect(typedPosition(12.34, { min: -2, max: 42 })).toBe(12.3);
  });

  it('never pushes a frame further out than it already sits', () => {
    const outside = { ...box, xMm: 70, yMm: -9 };
    expect(positionLimits(outside, 60, 30)).toEqual({
      x: { min: -2, max: 70 },
      y: { min: -9, max: 22 },
    });
  });

  it('leaves a frame larger than the design and its bleed free', () => {
    const wide = { ...box, wMm: 80 };
    expect(positionLimits(wide, 60, 30).x).toEqual({
      min: undefined,
      max: undefined,
    });
    expect(typedPosition(-40, {})).toBe(-40);
  });

  it('keeps float noise out of the limits', () => {
    const odd = { xMm: 10.3, yMm: 0, wMm: 20.1, hMm: 10 };
    expect(positionLimits(odd, 60, 30).x.max).toBe(41.9);
  });
});

describe('selectionCanMove', () => {
  const stack = ['a', 'b', 'c', 'd'].map((id) => ({ id }) as LabelElement);

  it('matches what stepping and restacking would do', () => {
    expect(selectionCanMove(stack, ['d'], 'up')).toBe(false);
    expect(selectionCanMove(stack, ['d'], 'front')).toBe(false);
    expect(selectionCanMove(stack, ['d'], 'down')).toBe(true);
    expect(selectionCanMove(stack, ['a', 'b'], 'down')).toBe(false);
    expect(selectionCanMove(stack, ['a', 'b'], 'back')).toBe(false);
    expect(selectionCanMove(stack, ['a', 'b'], 'up')).toBe(true);
    expect(selectionCanMove(stack, ['a', 'c'], 'back')).toBe(true);
    expect(selectionCanMove(stack, ['c', 'd'], 'front')).toBe(false);
    expect(selectionCanMove(stack, ['b', 'd'], 'front')).toBe(true);
  });
});
