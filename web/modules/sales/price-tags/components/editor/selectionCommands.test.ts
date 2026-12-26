import { beforeEach, describe, expect, it } from 'vitest';
import type { LabelElement } from '../../lib/types';
import { createElement } from '../../lib/elementFactory';
import {
  clearStyleClipboard,
  copyStyleToClipboard,
  styleOnClipboard,
} from '../../lib/styleClipboard';
import { emptyDoc } from '../../store/defaults';
import { useProjectStore } from '../../store/projectStore';
import {
  copySelectionStyle,
  copyStyleBlocker,
  editingSelection,
  pasteSelectionStyle,
  pasteStyleBlocker,
  selectSameBlocker,
  selectSameInDesign,
  selectSameSummary,
  selectionTarget,
  stackEnds,
} from './selectionCommands';

const store = () => useProjectStore.getState();
const size = { labelWidthMm: 60, labelHeightMm: 30 };

function editDesign(elements: LabelElement[]): string {
  const nodeId = store().addLabel({
    name: 'Commands',
    templateId: null,
    size: { widthMm: 60, heightMm: 30, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements,
  });
  store().setEditingLabel(nodeId);
  return nodeId;
}

function styled(
  type: 'text' | 'price',
  patch: { fontToken?: 'oswald' | 'inter'; weight?: 400 | 700; color?: string },
): LabelElement {
  const element = createElement(type, size);
  if (element.type !== 'text' && element.type !== 'price')
    throw new Error('Expected a typographic element');
  element.style = { ...element.style, ...patch };
  return element;
}

beforeEach(() => {
  store().loadDoc(emptyDoc('Selection commands'));
  clearStyleClipboard();
});

describe('editingSelection', () => {
  it('is null outside editing and lists the selected elements in document order', () => {
    expect(editingSelection()).toBeNull();
    const a = createElement('text', size);
    const b = createElement('shape', size);
    const nodeId = editDesign([a, b]);
    store().setSelectedElements([b.id, a.id, 'missing']);

    const target = editingSelection();
    expect(target?.nodeId).toBe(nodeId);
    expect(target?.elements.map((element) => element.id)).toEqual([a.id, b.id]);
    expect(target?.selected.map((element) => element.id)).toEqual([a.id, b.id]);
  });
});

describe('copy and paste style commands', () => {
  it('copies only from a single selected element', () => {
    const a = styled('text', { color: '#e11d48' });
    const b = createElement('shape', size);
    const nodeId = editDesign([a, b]);

    const none = selectionTarget(nodeId, [a, b], []);
    const both = selectionTarget(nodeId, [a, b], [a.id, b.id]);
    const one = selectionTarget(nodeId, [a, b], [a.id]);
    expect(copyStyleBlocker(null)).toBe('Select an element to copy its style');
    expect(copyStyleBlocker(none)).toBe('Select an element to copy its style');
    expect(copyStyleBlocker(both)).toBe('Select a single element to copy its style');
    expect(copySelectionStyle(both)).toBe(false);
    expect(styleOnClipboard()).toBeNull();

    expect(copyStyleBlocker(one)).toBeNull();
    expect(copySelectionStyle(one)).toBe(true);
    expect(styleOnClipboard()?.typography?.color).toBe('#e11d48');
  });

  it('pastes onto every selected element once something was copied', () => {
    const source = styled('price', { color: '#0b57d0', weight: 700 });
    const text = createElement('text', size);
    const line = createElement('line', size);
    const nodeId = editDesign([source, text, line]);
    const target = selectionTarget(nodeId, store().nodes[0]!.data.elements, [text.id, line.id]);

    expect(pasteStyleBlocker(target)).toBe('No style has been copied yet');
    expect(pasteSelectionStyle(target)).toBe(false);

    copyStyleToClipboard(source);
    expect(pasteStyleBlocker(selectionTarget(nodeId, [], []))).toBe(
      'Select the elements to paste the style onto',
    );
    expect(pasteStyleBlocker(target)).toBeNull();

    const depth = store().past.length;
    expect(pasteSelectionStyle(target)).toBe(true);
    expect(store().past).toHaveLength(depth + 1);
    const [, pastedText, pastedLine] = store().nodes[0]!.data.elements;
    expect(pastedText!.type === 'text' && pastedText!.style.color).toBe('#0b57d0');
    expect(pastedLine).toEqual(line);
  });
});

describe('select same commands', () => {
  it('replaces the selection with matching elements of the design', () => {
    const headline = styled('text', { fontToken: 'oswald', weight: 700 });
    const body = styled('text', { fontToken: 'inter', weight: 400 });
    const price = styled('price', { fontToken: 'oswald', weight: 700 });
    const badge = createElement('shape', size);
    editDesign([headline, body, price, badge]);

    store().setSelectedElements([headline.id]);
    expect(selectSameInDesign(editingSelection(), 'font')).toBe(true);
    expect(store().selectedElementIds).toEqual([headline.id, price.id]);

    store().setSelectedElements([body.id]);
    expect(selectSameInDesign(editingSelection(), 'type')).toBe(true);
    expect(store().selectedElementIds).toEqual([headline.id, body.id]);
  });

  it('explains when there is nothing to match', () => {
    const badge = createElement('shape', size);
    const nodeId = editDesign([badge]);
    const target = selectionTarget(nodeId, [badge], [badge.id]);

    expect(selectSameBlocker(null, 'type')).toBe('Select an element first');
    expect(selectSameBlocker(null, 'font')).toBe('Select a text or price element first');
    expect(selectSameBlocker(target, 'type')).toBeNull();
    expect(selectSameBlocker(target, 'font')).toBe('Only text and price elements have a font');
    store().setSelectedElements([badge.id]);
    expect(selectSameInDesign(target, 'font')).toBe(false);
    expect(store().selectedElementIds).toEqual([badge.id]);
  });

  it('describes what would be picked', () => {
    const headline = styled('text', { fontToken: 'oswald', weight: 700 });
    const body = styled('text', { fontToken: 'inter', weight: 400 });
    const qr = createElement('qrcode', size);
    const all = [headline, body, qr];
    const pick = (...ids: string[]) => selectionTarget('n', all, ids);

    expect(selectSameSummary(pick(qr.id), 'type')).toBe('Every QR code element in this design');
    expect(selectSameSummary(pick(body.id), 'type')).toBe('Every text element in this design');
    expect(selectSameSummary(pick(qr.id, body.id), 'type')).toBe(
      'Every element of the selected types in this design',
    );
    expect(selectSameSummary(pick(headline.id, qr.id), 'font')).toBe(
      'Every text and price element set in Oswald Bold',
    );
    expect(selectSameSummary(pick(body.id), 'font')).toBe(
      'Every text and price element set in Inter',
    );
    expect(selectSameSummary(pick(headline.id, body.id), 'font')).toBe(
      'Every text and price element in the selected fonts',
    );
  });
});

describe('stackEnds', () => {
  const [a, b, c, d] = (['shape', 'text', 'price', 'line'] as const).map((type) =>
    createElement(type, size),
  );
  const ends = (...ids: string[]) => stackEnds(selectionTarget('n', [a!, b!, c!, d!], ids));

  it('finds a selection gathered at either end of the stack', () => {
    expect(ends(d!.id)).toEqual({ atFront: true, atBack: false });
    expect(ends(c!.id, d!.id)).toEqual({ atFront: true, atBack: false });
    expect(ends(a!.id, b!.id)).toEqual({ atFront: false, atBack: true });
    expect(ends(a!.id, b!.id, c!.id, d!.id)).toEqual({
      atFront: true,
      atBack: true,
    });
  });

  it('treats a split or middle selection as movable both ways', () => {
    expect(ends(b!.id)).toEqual({ atFront: false, atBack: false });
    expect(ends(a!.id, d!.id)).toEqual({ atFront: false, atBack: false });
    expect(ends()).toEqual({ atFront: false, atBack: false });
    expect(stackEnds(null)).toEqual({ atFront: false, atBack: false });
  });
});
