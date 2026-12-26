import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LabelData, ShapeElement, ShowWhen, TextElement } from '../lib/types';
import { createElement } from '../lib/elementFactory';
import { controlKey } from '../components/inspector/inspectorMath';
import { extractStyle } from '../lib/styleClipboard';
import { formatMoney } from '../lib/pricing';
import { mmToPx } from '../lib/units';
import { emptyDoc, withSampleProducts } from './defaults';
import { docFromState, orderedProducts, stackMoveTarget, useProjectStore } from './projectStore';

function store() {
  return useProjectStore.getState();
}

function addTestLabel(): string {
  return store().addLabel({
    name: 'Test label',
    templateId: 'tpl:blue',
    size: { widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  });
}

beforeEach(() => {
  useProjectStore.getState().loadDoc(emptyDoc('Test project'));
});

describe('projectStore history', () => {
  it('undoes and redoes element insertion', () => {
    const nodeId = addTestLabel();
    const element = createElement('text', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    store().addElement(nodeId, element);
    expect(store().nodes[0]!.data.elements).toHaveLength(1);

    store().undo();
    expect(store().nodes[0]!.data.elements).toHaveLength(0);

    store().redo();
    expect(store().nodes[0]!.data.elements).toHaveLength(1);
  });

  it('adds a compound block as one undoable history entry', () => {
    const nodeId = addTestLabel();
    const text = createElement('text', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    const price = createElement('price', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    const depth = store().past.length;

    store().addElements(nodeId, [text, price]);

    expect(store().nodes[0]!.data.elements.map((element) => element.id)).toEqual([
      text.id,
      price.id,
    ]);
    expect(store().selectedElementIds).toEqual([text.id, price.id]);
    expect(store().past).toHaveLength(depth + 1);

    store().undo();
    expect(store().nodes[0]!.data.elements).toHaveLength(0);
    store().redo();
    expect(store().nodes[0]!.data.elements.map((element) => element.id)).toEqual([
      text.id,
      price.id,
    ]);

    const depthAfterRedo = store().past.length;
    store().addElements(nodeId, []);
    expect(store().past).toHaveLength(depthAfterRedo);
  });

  it('coalesces rapid updates under one history entry', () => {
    const nodeId = addTestLabel();
    const element = createElement('text', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    store().addElement(nodeId, element);
    const depthAfterAdd = store().past.length;

    store().updateElement(nodeId, element.id, { content: 'a' });
    store().updateElement(nodeId, element.id, { content: 'ab' });
    store().updateElement(nodeId, element.id, { content: 'abc' });
    expect(store().past.length).toBe(depthAfterAdd + 1);

    store().undo();
    const el = store().nodes[0]!.data.elements[0];
    expect(el!.type === 'text' && el!.content).not.toBe('abc');
  });

  it('drops redo entries after a new change', () => {
    const nodeId = addTestLabel();
    store().addElement(nodeId, createElement('text', { labelWidthMm: 60, labelHeightMm: 30 }));
    store().undo();
    expect(store().future.length).toBeGreaterThan(0);
    store().addElement(nodeId, createElement('price', { labelWidthMm: 60, labelHeightMm: 30 }));
    expect(store().future).toHaveLength(0);
  });

  it('applyFrames does not create history entries', () => {
    const nodeId = addTestLabel();
    const element = createElement('shape', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    store().addElement(nodeId, element);
    const depth = store().past.length;
    store().applyFrames(nodeId, [{ id: element.id, frame: { ...element.frame, xMm: 5, yMm: 5 } }]);
    expect(store().past.length).toBe(depth);
    expect(store().nodes[0]!.data.elements[0]!.frame.xMm).toBe(5);
  });
});

describe('projectStore elements', () => {
  it('reorders elements through the z-stack', () => {
    const nodeId = addTestLabel();
    const a = createElement('text', { labelWidthMm: 60, labelHeightMm: 30 });
    const b = createElement('shape', { labelWidthMm: 60, labelHeightMm: 30 });
    const c = createElement('line', { labelWidthMm: 60, labelHeightMm: 30 });
    store().addElement(nodeId, a);
    store().addElement(nodeId, b);
    store().addElement(nodeId, c);

    store().reorderElement(nodeId, a.id, 'front');
    expect(store().nodes[0]!.data.elements.map((e) => e.id)).toEqual([b.id, c.id, a.id]);

    store().reorderElement(nodeId, a.id, 'back');
    expect(store().nodes[0]!.data.elements.map((e) => e.id)).toEqual([a.id, b.id, c.id]);
  });

  it('duplicates elements with fresh ids and offset frames', () => {
    const nodeId = addTestLabel();
    const element = createElement('text', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    store().addElement(nodeId, element);
    const [copyId] = store().duplicateElements(nodeId, [element.id]);
    const copy = store().nodes[0]!.data.elements.find((entry) => entry.id === copyId);
    expect(copy).toBeDefined();
    expect(copyId).not.toBe(element.id);
    expect(copy?.frame.xMm).toBeCloseTo(element.frame.xMm + 3);
  });

  it('clones in place for an Alt-drag and undoes clone plus move as one step', () => {
    const nodeId = addTestLabel();
    const dims = { labelWidthMm: 60, labelHeightMm: 30 };
    const [text, shape] = [createElement('text', dims), createElement('shape', dims)];
    store().addElements(nodeId, [text, shape]);
    const depth = store().past.length;
    const elementsBefore = store().nodes[0]!.data.elements;

    const clones = store().duplicateElements(nodeId, [shape.id, text.id], 0);
    const cloned = store().nodes[0]!.data.elements.slice(2);
    expect(cloned.map((element) => element.id)).toEqual(clones);
    expect(cloned.map((element) => element.frame)).toEqual([text.frame, shape.frame]);
    expect(store().selectedElementIds).toEqual(clones);

    store().applyFrames(
      nodeId,
      cloned.map((element) => ({
        id: element.id,
        frame: { ...element.frame, xMm: element.frame.xMm + 7 },
      })),
    );
    expect(store().past).toHaveLength(depth + 1);
    expect(store().nodes[0]!.data.elements.slice(0, 2)).toEqual(elementsBefore);

    store().undo();
    expect(store().nodes[0]!.data.elements).toEqual(elementsBefore);
    store().redo();
    expect(
      store()
        .nodes[0]!.data.elements.slice(2)
        .map((element) => element.frame.xMm),
    ).toEqual([text.frame.xMm + 7, shape.frame.xMm + 7]);
  });

  it('discards an Alt-drag clone that never moved without touching redo', () => {
    const nodeId = addTestLabel();
    const dims = { labelWidthMm: 60, labelHeightMm: 30 };
    const shape = createElement('shape', dims);
    store().addElement(nodeId, shape);
    store().updateElement(nodeId, shape.id, { opacity: 0.5 });
    store().undo();
    const future = store().future;
    const depth = store().past.length;
    const elementsBefore = store().nodes[0]!.data.elements;
    expect(future).toHaveLength(1);

    store().duplicateElements(nodeId, [shape.id], 0);
    expect(store().future).toEqual([]);
    store().discardLastCommit(future);

    expect(store().nodes[0]!.data.elements).toEqual(elementsBefore);
    expect(store().past).toHaveLength(depth);
    expect(store().future).toBe(future);
    expect(store().selectedElementIds).toEqual([]);
    store().redo();
    expect(store().nodes[0]!.data.elements[0]!.opacity).toBe(0.5);
  });

  it('does nothing when there is no step to discard', () => {
    const before = store();
    before.discardLastCommit();
    expect(store()).toBe(before);
  });

  it("keeps an element's aspect lock on its copies", () => {
    const nodeId = addTestLabel();
    const shape = {
      ...createElement('shape', { labelWidthMm: 60, labelHeightMm: 30 }),
      lockAspect: true,
    };
    store().addElement(nodeId, shape);
    const [copyId] = store().duplicateElements(nodeId, [shape.id]);
    expect(
      store().nodes[0]!.data.elements.find((element) => element.id === copyId)?.lockAspect,
    ).toBe(true);
  });

  it('moves a multi-selection to either z-stack edge as one group', () => {
    const nodeId = addTestLabel();
    const elements = ['text', 'shape', 'line', 'price'].map((type) =>
      createElement(type as 'text' | 'shape' | 'line' | 'price', {
        labelWidthMm: 60,
        labelHeightMm: 30,
      }),
    );
    store().addElements(nodeId, elements);
    const [a, b, c, d] = elements;
    const depth = store().past.length;

    store().reorderElements(nodeId, [d!.id, b!.id], 'front');
    expect(store().nodes[0]!.data.elements.map((element) => element.id)).toEqual([
      a!.id,
      c!.id,
      b!.id,
      d!.id,
    ]);
    expect(store().past).toHaveLength(depth + 1);

    const frontDepth = store().past.length;
    store().reorderElements(nodeId, [b!.id, d!.id], 'front');
    expect(store().past).toHaveLength(frontDepth);

    store().reorderElements(nodeId, [d!.id, b!.id], 'back');
    expect(store().nodes[0]!.data.elements.map((element) => element.id)).toEqual([
      b!.id,
      d!.id,
      a!.id,
      c!.id,
    ]);
    store().undo();
    expect(store().nodes[0]!.data.elements.map((element) => element.id)).toEqual([
      a!.id,
      c!.id,
      b!.id,
      d!.id,
    ]);
  });

  it('moves elements to a stack index in their relative order as one undo step', () => {
    const nodeId = addTestLabel();
    const elements = ['text', 'shape', 'line', 'price', 'text'].map((type) =>
      createElement(type as 'text' | 'shape' | 'line' | 'price', {
        labelWidthMm: 60,
        labelHeightMm: 30,
      }),
    );
    store().addElements(nodeId, elements);
    const [a, b, c, d, e] = elements.map((element) => element.id);
    const stackIds = () => store().nodes[0]!.data.elements.map((element) => element.id);
    const depth = store().past.length;

    store().moveElementsToIndex(nodeId, [d!, b!], 3);
    expect(stackIds()).toEqual([a, c, e, b, d]);
    expect(store().past).toHaveLength(depth + 1);

    store().moveElementsToIndex(nodeId, [a!], 99);
    expect(stackIds()).toEqual([c, e, b, d, a]);
    store().moveElementsToIndex(nodeId, [a!], -3);
    expect(stackIds()).toEqual([a, c, e, b, d]);
    expect(store().past).toHaveLength(depth + 3);

    store().moveElementsToIndex(nodeId, [a!], 0);
    store().moveElementsToIndex(nodeId, ['missing'], 2);
    store().moveElementsToIndex('missing', [a!], 2);
    expect(store().past).toHaveLength(depth + 3);

    store().undo();
    expect(stackIds()).toEqual([c, e, b, d, a]);
    store().undo();
    store().undo();
    expect(stackIds()).toEqual([a, b, c, d, e]);
  });

  it('steps elements through the stack one undo step per move', () => {
    const nodeId = addTestLabel();
    const elements = ['text', 'shape', 'line', 'price'].map((type) =>
      createElement(type as 'text' | 'shape' | 'line' | 'price', {
        labelWidthMm: 60,
        labelHeightMm: 30,
      }),
    );
    store().addElements(nodeId, elements);
    const [a, b, c, d] = elements.map((element) => element.id);
    const stackIds = () => store().nodes[0]!.data.elements.map((element) => element.id);
    const depth = store().past.length;

    store().stepElements(nodeId, [a!, c!], 'up');
    expect(stackIds()).toEqual([b, a, d, c]);
    store().stepElements(nodeId, [a!, c!], 'up');
    expect(stackIds()).toEqual([b, d, a, c]);
    expect(store().past).toHaveLength(depth + 2);

    store().stepElements(nodeId, [a!, c!], 'up');
    store().stepElements(nodeId, [b!], 'down');
    expect(store().past).toHaveLength(depth + 2);

    store().stepElements(nodeId, [c!], 'down');
    expect(stackIds()).toEqual([b, d, c, a]);

    store().undo();
    expect(stackIds()).toEqual([b, d, a, c]);
    store().undo();
    expect(stackIds()).toEqual([b, a, d, c]);
    store().redo();
    expect(stackIds()).toEqual([b, d, a, c]);
  });

  it('toggles lock and visibility consistently across mixed selections', () => {
    const nodeId = addTestLabel();
    const a = createElement('text', { labelWidthMm: 60, labelHeightMm: 30 });
    const b = createElement('shape', { labelWidthMm: 60, labelHeightMm: 30 });
    const c = createElement('line', { labelWidthMm: 60, labelHeightMm: 30 });
    a.locked = true;
    a.hidden = true;
    store().addElements(nodeId, [a, b, c]);

    store().toggleElementsLocked(nodeId, [a.id, b.id]);
    expect(
      store()
        .nodes[0]!.data.elements.slice(0, 2)
        .map((element) => element.locked),
    ).toEqual([true, true]);
    store().toggleElementsLocked(nodeId, [a.id, b.id]);
    expect(
      store()
        .nodes[0]!.data.elements.slice(0, 2)
        .map((element) => element.locked),
    ).toEqual([undefined, undefined]);

    const depth = store().past.length;
    store().toggleElementsHidden(nodeId, [a.id, b.id]);
    expect(
      store()
        .nodes[0]!.data.elements.slice(0, 2)
        .map((element) => element.hidden),
    ).toEqual([true, true]);
    expect(store().nodes[0]!.data.elements[2]!.hidden).toBeUndefined();
    expect(store().past).toHaveLength(depth + 1);
    store().undo();
    expect(store().nodes[0]!.data.elements[0]!.hidden).toBe(true);
    expect(store().nodes[0]!.data.elements[1]!.hidden).toBeUndefined();

    const noOpDepth = store().past.length;
    store().toggleElementsHidden(nodeId, ['missing']);
    expect(store().past).toHaveLength(noOpDepth);
  });

  it('pastes a style onto a mixed selection as one undo step', () => {
    const nodeId = addTestLabel();
    const source = createElement('text', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    const price = createElement('price', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    const barcode = createElement('barcode', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    const shape = createElement('shape', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    if (source.type !== 'text' || price.type !== 'price')
      throw new Error('Expected text and price elements');
    source.style = { ...source.style, color: '#e11d48', weight: 700 };
    source.opacity = 0.6;
    source.background = { fill: '#fde047', radiusMm: 1, paddingMm: 1 };
    store().addElements(nodeId, [source, price, barcode, shape]);
    const before = store().nodes[0]!.data.elements;
    const clip = extractStyle(source);

    const depth = store().past.length;
    store().pasteStyle(nodeId, [price.id, barcode.id, shape.id], clip);
    expect(store().past).toHaveLength(depth + 1);
    const [, pastedPrice, pastedBarcode, pastedShape] = store().nodes[0]!.data.elements;
    expect(pastedPrice!.type === 'price' && pastedPrice!.style).toMatchObject({
      color: '#e11d48',
      weight: 700,
      currencyDisplay: price.style.currencyDisplay,
    });
    expect(pastedPrice!.type === 'price' && pastedPrice!.background).toEqual(source.background);
    expect(pastedBarcode!.opacity).toBe(0.6);
    expect(pastedShape).toEqual({ ...shape, opacity: 0.6 });

    store().pasteStyle(nodeId, [price.id, barcode.id, shape.id], clip);
    expect(store().past).toHaveLength(depth + 1);

    store().undo();
    expect(store().nodes[0]!.data.elements).toEqual(before);
  });
});

describe('projectStore products and batch', () => {
  it('undoes and redoes product image updates', () => {
    const productId = store().addProduct({
      name: 'Olive oil',
      price: 1_299,
      imageSrc: 'data:image/jpeg;base64,old',
    });
    const updatedImage = 'data:image/jpeg;base64,new';

    store().updateProduct(productId, { imageSrc: updatedImage });
    expect(store().products[productId]!.imageSrc).toBe(updatedImage);

    store().undo();
    expect(store().products[productId]!.imageSrc).toBe('data:image/jpeg;base64,old');

    store().redo();
    expect(store().products[productId]!.imageSrc).toBe(updatedImage);
  });

  it('sets several product photos as one undo step', () => {
    const riceId = store().addProduct({
      name: 'Rice',
      price: 500,
      sku: 'RC-1',
      imageSrc: 'data:image/jpeg;base64,old',
    });
    const oilId = store().addProduct({ name: 'Oil', price: 900 });
    const untouchedId = store().addProduct({ name: 'Salt', price: 100 });
    const before = store().past.length;

    store().setProductImages([
      { productId: riceId, imageSrc: 'data:image/jpeg;base64,rice' },
      { productId: oilId, imageSrc: 'data:image/jpeg;base64,oil' },
      { productId: 'prod-missing', imageSrc: 'data:image/jpeg;base64,x' },
    ]);

    expect(store().past.length).toBe(before + 1);
    expect(store().products[riceId]).toEqual({
      id: riceId,
      name: 'Rice',
      price: 500,
      sku: 'RC-1',
      imageSrc: 'data:image/jpeg;base64,rice',
    });
    expect(store().products[oilId]!.imageSrc).toBe('data:image/jpeg;base64,oil');
    expect(store().products[untouchedId]!.imageSrc).toBeUndefined();
    expect(store().products).not.toHaveProperty('prod-missing');
    expect(store().productOrder).toEqual([riceId, oilId, untouchedId]);

    store().undo();
    expect(store().products[riceId]!.imageSrc).toBe('data:image/jpeg;base64,old');
    expect(store().products[oilId]!.imageSrc).toBeUndefined();

    store().redo();
    expect(store().products[oilId]!.imageSrc).toBe('data:image/jpeg;base64,oil');
  });

  it('keeps a photo import apart from the product edit that follows it', () => {
    const id = store().addProduct({ name: 'Rice', price: 500 });
    store().updateProduct(id, { price: 600 });
    store().setProductImages([{ productId: id, imageSrc: 'data:image/png;base64,a' }]);
    store().updateProduct(id, { price: 700 });

    store().undo();
    expect(store().products[id]).toMatchObject({
      price: 600,
      imageSrc: 'data:image/png;base64,a',
    });
    store().undo();
    expect(store().products[id]!.imageSrc).toBeUndefined();
    expect(store().products[id]!.price).toBe(600);
  });

  it('adds no history entry when no photo lands on a product', () => {
    const before = store().past.length;
    const dirty = store().dirty;
    store().setProductImages([]);
    store().setProductImages([{ productId: 'nope', imageSrc: 'data:x' }]);
    expect(store().past.length).toBe(before);
    expect(store().dirty).toBe(dirty);
  });

  it('generates one bound label per product', () => {
    const doc = withSampleProducts(emptyDoc('Batch'));
    store().loadDoc(doc);
    const nodeId = addTestLabel();
    const productIds = store().productOrder.slice(0, 4);

    store().generateBatch(nodeId, productIds);
    const bound = store().nodes.filter((node) => node.data.productId !== null);
    expect(bound).toHaveLength(4);
    expect(new Set(bound.map((node) => node.data.productId)).size).toBe(4);
    expect(bound.every((node) => node.data.generatedFrom === nodeId)).toBe(true);
  });

  it('replaces only the tags generated from the base design', () => {
    store().loadDoc(withSampleProducts(emptyDoc('Replace')));
    const [first, second, third] = store().productOrder;
    const baseId = addTestLabel();
    const other = store().addLabel({
      ...store().nodes[0]!.data,
      name: 'Other design',
      templateId: 'tpl:red',
    });
    store().generateBatch(baseId, [first!, second!]);
    store().generateBatch(baseId, [third!], { replace: true });

    expect(
      store().nodes.map((node) => [
        node.id === baseId || node.id === other ? node.id : 'tag',
        node.data.productId,
      ]),
    ).toEqual([
      [baseId, null],
      [other, null],
      ['tag', third],
    ]);
  });

  it('stops editing a tag that a replace removes', () => {
    store().loadDoc(withSampleProducts(emptyDoc('Replace edited')));
    const [first, second] = store().productOrder;
    const baseId = addTestLabel();
    const text = createElement('text', { labelWidthMm: 60, labelHeightMm: 30 });
    store().addElement(baseId, text);
    store().generateBatch(baseId, [first!]);
    const tagId = store().nodes[1]!.id;
    store().setEditingLabel(tagId);
    store().setSelectedElements([text.id]);

    store().generateBatch(baseId, [second!], { replace: true });
    expect(store().nodes.some((node) => node.id === tagId)).toBe(false);
    expect(store().editingLabelId).toBeNull();
    expect(store().selectedElementIds).toEqual([]);

    store().setEditingLabel(baseId);
    store().setSelectedElements([text.id]);
    store().generateBatch(baseId, [first!], { replace: true });
    expect(store().editingLabelId).toBe(baseId);
    expect(store().selectedElementIds).toEqual([text.id]);
  });

  it('keeps an unrelated design made from the same template on replace', () => {
    store().loadDoc(withSampleProducts(emptyDoc('Same template')));
    const [first, second] = store().productOrder;
    const dairyId = addTestLabel();
    const bakeryId = store().addLabel({
      ...store().nodes[0]!.data,
      name: 'Bakery promo (hand edited)',
    });
    expect(store().nodes[1]!.data.templateId).toBe(store().nodes[0]!.data.templateId);
    store().generateBatch(bakeryId, [second!]);
    store().generateBatch(dairyId, [first!]);
    store().generateBatch(dairyId, [first!], { replace: true });

    const summary = store().nodes.map((node) => [
      node.data.generatedFrom ?? node.id,
      node.data.productId,
    ]);
    expect(summary).toEqual([
      [dairyId, null],
      [bakeryId, null],
      [bakeryId, second],
      [dairyId, first],
    ]);
  });

  it('never replaces tags whose source design is unknown', () => {
    store().loadDoc(withSampleProducts(emptyDoc('Legacy tags')));
    const productId = store().productOrder[0];
    const baseId = addTestLabel();
    const legacyTag = store().addLabel({
      ...store().nodes[0]!.data,
      productId: productId!,
    });
    store().generateBatch(baseId, [productId!], { replace: true });

    expect(
      store()
        .nodes.map((node) => node.id)
        .slice(0, 2),
    ).toEqual([baseId, legacyTag]);
    expect(store().nodes).toHaveLength(3);
  });

  it('does not carry the generated marker onto copies of a tag', () => {
    store().loadDoc(withSampleProducts(emptyDoc('Copy tag')));
    const baseId = addTestLabel();
    store().generateBatch(baseId, [store().productOrder[0]!]);
    const tagId = store().nodes[1]!.id;
    const copyId = store().duplicateLabel(tagId)!;
    const copy = store().nodes.find((node) => node.id === copyId)!;
    expect(copy.data.generatedFrom).toBeUndefined();

    store().generateBatch(baseId, [store().productOrder[1]!], { replace: true });
    expect(store().nodes.some((node) => node.id === copyId)).toBe(true);
    expect(store().nodes.some((node) => node.id === tagId)).toBe(false);
  });

  it('never replaces unrelated custom designs that have no template', () => {
    store().loadDoc(withSampleProducts(emptyDoc('Custom replace')));
    const productId = store().productOrder[0];
    const custom = (name: string) =>
      store().addLabel({
        name,
        templateId: null,
        size: { widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' },
        productId: null,
        background: { fill: '#ffffff' },
        elements: [],
      });
    const baseId = custom('Base custom');
    const otherId = custom('Other custom');

    store().generateBatch(baseId, [productId!], { replace: true });

    expect(
      store()
        .nodes.map((node) => node.id)
        .slice(0, 2),
    ).toEqual([baseId, otherId]);
    expect(store().nodes).toHaveLength(3);
    expect(store().nodes[2]!.data.productId).toBe(productId);
  });

  it('clears bindings when a product is removed', () => {
    store().loadDoc(withSampleProducts(emptyDoc('Unbind')));
    const nodeId = addTestLabel();
    const productId = store().productOrder[0];
    store().bindProduct(nodeId, productId!);
    expect(store().nodes[0]!.data.productId).toBe(productId);

    store().removeProducts([productId!]);
    expect(store().nodes[0]!.data.productId).toBeNull();
    expect(orderedProducts(store())).not.toContain(undefined);
  });

  it('round-trips through docFromState without ephemeral fields', () => {
    const nodeId = addTestLabel();
    store().setEditingLabel(nodeId);
    const doc = docFromState(store());
    expect(doc.nodes[0]).not.toHaveProperty('selected');
    expect(doc).not.toHaveProperty('editingLabelId');
    expect(doc.meta.name).toBe('Test project');
  });
});

describe('projectStore resize', () => {
  function addSizedLabel(): string {
    const nodeId = addTestLabel();
    store().addElement(nodeId, {
      id: 'hero',
      type: 'text',
      frame: { xMm: 6, yMm: 3, wMm: 30, hMm: 12, rotationDeg: 8 },
      content: '{name}',
      style: {
        fontToken: 'inter',
        sizePt: 12,
        weight: 700,
        color: '#111111',
        align: 'left',
        valign: 'top',
        lineHeight: 1.2,
      },
    });
    return nodeId;
  }

  it('rescales the design onto the new stock in one history entry', () => {
    const nodeId = addSizedLabel();
    const depth = store().past.length;

    store().resizeLabel(nodeId, {
      widthMm: 120,
      heightMm: 60,
      sizeId: null,
    });

    const data = store().nodes[0]!.data;
    const element = data.elements[0];
    expect(data.size.widthMm).toBe(120);
    expect(element!.frame).toEqual({
      xMm: 12,
      yMm: 6,
      wMm: 60,
      hMm: 24,
      rotationDeg: 8,
    });
    expect(element!.type === 'text' && element!.style.sizePt).toBe(24);
    expect(store().past).toHaveLength(depth + 1);
  });

  it('restores the original geometry on undo', () => {
    const nodeId = addSizedLabel();
    const before = store().nodes[0]!.data.elements[0]!.frame;

    store().resizeLabel(nodeId, { widthMm: 148, heightMm: 210, sizeId: 'A5' });
    store().undo();

    const data = store().nodes[0]!.data;
    expect(data.size).toEqual({
      widthMm: 60,
      heightMm: 30,
      sizeId: 'shelf-60x30',
    });
    expect(data.elements[0]!.frame).toEqual(before);
  });

  it('leaves the elements alone when refit is off', () => {
    const nodeId = addSizedLabel();

    store().resizeLabel(nodeId, { widthMm: 120, heightMm: 60, sizeId: null }, { refit: false });

    const data = store().nodes[0]!.data;
    expect(data.size.heightMm).toBe(60);
    expect(data.elements[0]!.frame.xMm).toBe(6);
  });

  it('ignores a resize to the same stock', () => {
    const nodeId = addSizedLabel();
    const depth = store().past.length;

    store().resizeLabel(nodeId, {
      widthMm: 60,
      heightMm: 30,
      sizeId: 'shelf-60x30',
    });

    expect(store().past).toHaveLength(depth);
  });

  it('copies a resized version beside the original', () => {
    const nodeId = addSizedLabel();
    const source = store().nodes[0];

    const copyId = store().resizeCopy(nodeId, {
      widthMm: 120,
      heightMm: 60,
      sizeId: null,
    });

    expect(copyId).not.toBeNull();
    expect(store().nodes).toHaveLength(2);
    const copy = store().nodes.find((node) => node.id === copyId)!;
    expect(copy.data.size.widthMm).toBe(120);
    expect(copy.data.name).toContain('120×60');
    expect(copy.position.x).toBeGreaterThan(source!.position.x);
    expect(copy.position.y).toBe(source!.position.y);
    expect(copy.data.elements[0]!.frame.wMm).toBe(60);
    expect(source!.data.elements[0]!.frame.wMm).toBe(30);

    store().undo();
    expect(store().nodes).toHaveLength(1);
  });

  it('returns null for a label that no longer exists', () => {
    expect(
      store().resizeCopy('missing', {
        widthMm: 60,
        heightMm: 30,
        sizeId: null,
      }),
    ).toBeNull();
  });

  function addHangTag(): string {
    return store().addLabel({
      name: 'Hang tag',
      templateId: 'hangtag-classic:black',
      size: { widthMm: 50, heightMm: 90, sizeId: 'hangtag-50x90' },
      productId: null,
      background: {
        fill: '#ffffff',
        borderColor: '#d7dce3',
        borderWidthMm: 0.3,
        radiusMm: 2,
      },
      elements: [],
      punchHole: { diameterMm: 5, offsetMm: 7, align: 'center' },
      foldLine: true,
    });
  }

  it('drops the punch hole and fold line on stock without them', () => {
    const nodeId = addHangTag();

    store().resizeLabel(nodeId, {
      widthMm: 60,
      heightMm: 30,
      sizeId: 'shelf-60x30',
    });

    expect(store().nodes[0]!.data.punchHole).toBeUndefined();
    expect(store().nodes[0]!.data.foldLine).toBeUndefined();
    store().undo();
    expect(store().nodes[0]!.data.punchHole).toBeDefined();
    expect(store().nodes[0]!.data.foldLine).toBe(true);
  });

  it('keeps the punch hole on punched stock and custom sizes, refit or not', () => {
    const nodeId = addHangTag();
    const hole = store().nodes[0]!.data.punchHole;

    store().resizeLabel(
      nodeId,
      { widthMm: 70, heightMm: 70, sizeId: 'hangtag-70x70' },
      { refit: false },
    );
    expect(store().nodes[0]!.data.punchHole).toEqual(hole);
    store().resizeLabel(nodeId, { widthMm: 100, heightMm: 180, sizeId: null });
    expect(store().nodes[0]!.data.punchHole).toEqual(hole);
    expect(store().nodes[0]!.data.foldLine).toBeUndefined();
  });

  it('scales the label border and corners with the design', () => {
    const nodeId = addHangTag();

    store().resizeLabel(nodeId, { widthMm: 100, heightMm: 180, sizeId: null });
    expect(store().nodes[0]!.data.background).toEqual({
      fill: '#ffffff',
      borderColor: '#d7dce3',
      borderWidthMm: 0.6,
      radiusMm: 4,
    });

    store().resizeLabel(nodeId, { widthMm: 50, heightMm: 90, sizeId: null }, { refit: false });
    expect(store().nodes[0]!.data.background).toMatchObject({
      borderWidthMm: 0.6,
      radiusMm: 4,
    });
  });
});

describe('addLabelWithProduct', () => {
  it('adds a design and its bound product as one undo step', () => {
    const nodeId = store().addLabelWithProduct(
      {
        name: 'Thursday offer',
        templateId: 'arabic-thursday-offer:thursday-teal',
        size: { widthMm: 210, heightMm: 280, sizeId: 'sign-3x4' },
        productId: null,
        background: { fill: '#a8dcd9' },
        elements: [],
      },
      { name: 'Afia corn oil', price: 7000, oldPrice: 7500 },
    );
    const productId = store().nodes.find((node) => node.id === nodeId)?.data.productId;
    expect(productId).toBeTruthy();
    expect(store().products[productId ?? '']).toMatchObject({
      name: 'Afia corn oil',
      price: 7000,
    });

    store().undo();
    expect(store().nodes).toHaveLength(0);
    expect(store().productOrder).toHaveLength(0);

    store().redo();
    expect(store().nodes[0]!.data.productId).toBe(productId);
    expect(store().productOrder).toEqual([productId]);
  });

  function seededDesign(): LabelData {
    return {
      name: 'Rice offer',
      templateId: 'custom:rice',
      size: { widthMm: 60, heightMm: 40, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [],
    };
  }

  function productOf(nodeId: string): string {
    return store().nodes.find((node) => node.id === nodeId)?.data.productId ?? '';
  }

  it('binds a reused template to the product it already seeded', () => {
    const first = store().addLabelWithProduct(seededDesign(), {
      name: 'Rice',
      price: 1000,
      sku: 'A1',
      barcode: '6221031492105',
      sizes: ['1kg'],
      multiBuy: { qty: 2, price: 1800 },
    });
    const depth = store().past.length;

    const second = store().addLabelWithProduct(seededDesign(), {
      multiBuy: { price: 1800, qty: 2 },
      sizes: ['1kg'],
      barcode: '6221031492105',
      sku: 'A1',
      oldPrice: undefined,
      price: 1000,
      name: 'Rice',
    });

    expect(store().nodes).toHaveLength(2);
    expect(store().productOrder).toEqual([productOf(first)]);
    expect(productOf(second)).toBe(productOf(first));
    expect(store().past).toHaveLength(depth + 1);

    store().undo();
    expect(store().nodes.map((node) => node.id)).toEqual([first]);
    expect(store().productOrder).toEqual([productOf(first)]);
  });

  it('seeds a new product once the earlier one was edited', () => {
    const seed = { name: 'Rice', price: 1000, barcode: '6221031492105' };
    const first = store().addLabelWithProduct(seededDesign(), seed);
    store().updateProduct(productOf(first), { price: 900 });

    const second = store().addLabelWithProduct(seededDesign(), seed);

    expect(store().productOrder).toHaveLength(2);
    expect(productOf(second)).not.toBe(productOf(first));
    expect(store().products[productOf(second)]).toMatchObject(seed);
    expect(store().products[productOf(first)]!.price).toBe(900);
  });
});

describe('design placement', () => {
  const GUTTER = mmToPx(14);

  function design(widthMm: number, heightMm: number): LabelData {
    return {
      name: `${widthMm}×${heightMm}`,
      templateId: null,
      size: { widthMm, heightMm, sizeId: null },
      productId: null,
      background: { fill: '#ffffff' },
      elements: [],
    };
  }

  function nodeAt(id: string) {
    const node = store().nodes.find((entry) => entry.id === id);
    if (!node) throw new Error(`no design ${id}`);
    return node;
  }

  function expectAt(id: string, x: number, y: number) {
    const { position } = nodeAt(id);
    expect(position.x).toBeCloseTo(x, 6);
    expect(position.y).toBeCloseTo(y, 6);
  }

  /** Every pair of designs keeps at least a gutter apart on one axis. */
  function expectNoOverlaps() {
    const boxes = store().nodes.map((node) => ({
      id: node.id,
      left: node.position.x,
      top: node.position.y,
      right: node.position.x + mmToPx(node.data.size.widthMm),
      bottom: node.position.y + mmToPx(node.data.size.heightMm),
    }));
    for (const a of boxes)
      for (const b of boxes) {
        if (a.id >= b.id) continue;
        const apart =
          a.right + GUTTER <= b.left + 1e-6 ||
          b.right + GUTTER <= a.left + 1e-6 ||
          a.bottom + GUTTER <= b.top + 1e-6 ||
          b.bottom + GUTTER <= a.top + 1e-6;
        expect(apart, `${a.id} and ${b.id} overlap`).toBe(true);
      }
  }

  it('adds a smaller design beside a larger one, not on top of it', () => {
    const flyer = store().addLabel(design(210, 297));
    const shelf = store().addLabel(design(60, 30));
    const tag = store().addLabelWithProduct(design(50, 90), {
      name: 'Rice',
      price: 1000,
    });

    expectAt(flyer, 0, 0);
    expectAt(shelf, mmToPx(210) + GUTTER, 0);
    expectAt(tag, mmToPx(210 + 60) + 2 * GUTTER, 0);
    expectNoOverlaps();
  });

  it('starts from the top-left of designs that were moved, and uses a free gap', () => {
    const left = store().addLabel(design(60, 30), { x: 400, y: 300 });
    const right = store().addLabel(design(60, 30), { x: 1400, y: 300 });

    const added = store().addLabel(design(100, 50));

    expectAt(added, 400 + mmToPx(60) + GUTTER, 300);
    expectAt(left, 400, 300);
    expectAt(right, 1400, 300);
    expectNoOverlaps();
  });

  it('keeps a position the caller asked for', () => {
    store().addLabel(design(60, 30));
    const here = store().addLabel(design(60, 30), { x: 10, y: 20 });
    expect(nodeAt(here).position).toEqual({ x: 10, y: 20 });
  });

  it('lays repeated and resized copies out past designs already beside', () => {
    const source = store().addLabel(design(60, 30));
    const neighbour = store().addLabel(design(210, 297));
    expectAt(neighbour, mmToPx(60) + GUTTER, 0);

    const first = store().duplicateLabel(source) ?? '';
    const second = store().duplicateLabel(source) ?? '';
    const resized = store().resizeCopy(source, {
      widthMm: 120,
      heightMm: 60,
      sizeId: null,
    });

    const afterNeighbour = mmToPx(60 + 210) + 2 * GUTTER;
    expectAt(first, afterNeighbour, 0);
    expectAt(second, afterNeighbour + mmToPx(60) + GUTTER, 0);
    expectAt(resized ?? '', afterNeighbour + 2 * (mmToPx(60) + GUTTER), 0);
    expectNoOverlaps();
  });

  it('copies each selected design without landing on the others', () => {
    const a = store().addLabel(design(60, 30));
    const b = store().addLabel(design(60, 30));
    for (const id of [a, b]) store().duplicateLabel(id);

    store().nodes.forEach((node, index) => expectAt(node.id, index * (mmToPx(60) + GUTTER), 0));
    expectNoOverlaps();
  });
});

describe('custom path shapes in history', () => {
  it('keeps the outline through an edit, its undo and redo', () => {
    const nodeId = addTestLabel();
    const vertices = [
      { x: 0, y: 0 },
      { x: 1, y: 0 },
      { x: 0, y: 1 },
    ];
    const wedge: ShapeElement = {
      id: 'wedge',
      type: 'shape',
      shape: 'path',
      fill: '#ff3131',
      frame: { xMm: 2, yMm: 2, wMm: 20, hMm: 10 },
      vertices,
    };
    const current = () =>
      store()
        .nodes.find((node) => node.id === nodeId)
        ?.data.elements.find((element) => element.id === 'wedge');

    store().addElement(nodeId, wedge);
    store().updateElement(nodeId, 'wedge', {
      frame: { ...wedge.frame, xMm: 12, rotationDeg: 15 },
    });
    expect(current()).toMatchObject({
      shape: 'path',
      vertices,
      frame: { xMm: 12, rotationDeg: 15 },
    });

    store().undo();
    expect(current()).toMatchObject({
      shape: 'path',
      vertices,
      frame: { xMm: 2 },
    });
    store().redo();
    expect(current()).toMatchObject({ vertices, frame: { xMm: 12 } });
  });
});

describe('editing mode through undo and redo', () => {
  const textElement = () => createElement('text', { labelWidthMm: 60, labelHeightMm: 30 });

  it('leaves editing mode when undo removes the edited design', () => {
    const nodeId = addTestLabel();
    store().setEditingLabel(nodeId);

    store().undo();
    expect(store().nodes).toHaveLength(0);
    expect(store().editingLabelId).toBeNull();

    const depth = store().past.length;
    store().addElements(nodeId, [textElement()]);
    expect(store().past).toHaveLength(depth);
    expect(store().future).toHaveLength(1);
    expect(store().selectedElementIds).toEqual([]);

    store().redo();
    expect(store().nodes.map((node) => node.id)).toEqual([nodeId]);
  });

  it('stays in editing mode when undo keeps the edited design', () => {
    const nodeId = addTestLabel();
    store().setEditingLabel(nodeId);
    store().addElement(nodeId, textElement());

    store().undo();
    expect(store().nodes[0]!.data.elements).toHaveLength(0);
    expect(store().editingLabelId).toBe(nodeId);

    store().redo();
    expect(store().editingLabelId).toBe(nodeId);
  });

  it('ignores actions aimed at a missing design or element', () => {
    const nodeId = addTestLabel();
    const element = textElement();
    store().addElement(nodeId, element);
    store().undo();
    const before = () => ({
      past: store().past.length,
      future: store().future.length,
      dirty: store().dirty,
    });
    const expected = before();

    const actions = store();
    actions.updateLabel('missing', { name: 'Gone' });
    actions.bindProduct('missing', null);
    actions.addElements('missing', [element]);
    actions.applyFrames('missing', [{ id: element.id, frame: element.frame }]);
    actions.updateElement(nodeId, element.id, { hidden: true });
    actions.updateElementStyle('missing', element.id, { sizePt: 20 });
    actions.moveElements(nodeId, [element.id], 1, 1);
    actions.removeElements(nodeId, [element.id]);
    expect(actions.duplicateElements(nodeId, [element.id])).toEqual([]);
    actions.reorderElement(nodeId, element.id, 'front');
    actions.reorderElements('missing', [element.id], 'front');
    actions.toggleElementsLocked('missing', [element.id]);
    actions.toggleElementsHidden('missing', [element.id]);
    actions.deleteNodes(['missing']);

    expect(before()).toEqual(expected);
    store().redo();
    expect(store().nodes[0]!.data.elements.map((entry) => entry.id)).toEqual([element.id]);
  });
});

describe('project variables', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  const variables = () => store().settings.variables;

  function addTextLabel(content: string): { nodeId: string; textId: string } {
    const nodeId = addTestLabel();
    const text = {
      ...createElement('text', { labelWidthMm: 60, labelHeightMm: 30 }),
      content,
    } as ReturnType<typeof createElement>;
    store().addElement(nodeId, text);
    return { nodeId, textId: text.id };
  }

  const contentOf = (nodeId: string, textId: string) => {
    const element = store()
      .nodes.find((node) => node.id === nodeId)
      ?.data.elements.find((entry) => entry.id === textId);
    return element?.type === 'text' ? element.content : undefined;
  };

  it('adds a variable as one undo step and numbers unnamed ones', () => {
    const depth = store().past.length;
    expect(store().addVariable('campaign', 'Ramadan')).toBe('campaign');
    expect(store().addVariable()).toBe('variable2');
    expect(variables()).toEqual([
      { key: 'campaign', value: 'Ramadan' },
      { key: 'variable2', value: '' },
    ]);
    expect(store().past).toHaveLength(depth + 2);
    store().undo();
    expect(variables()).toEqual([{ key: 'campaign', value: 'Ramadan' }]);
    store().undo();
    expect(variables()).toBeUndefined();
    store().redo();
    expect(variables()).toEqual([{ key: 'campaign', value: 'Ramadan' }]);
  });

  it('refuses invalid, built-in and duplicate names and the 51st variable', () => {
    store().addVariable('campaign');
    const depth = store().past.length;
    expect(store().addVariable('Campaign')).toBeNull();
    expect(store().addVariable('price')).toBeNull();
    expect(store().addVariable('end date')).toBeNull();
    expect(store().past).toHaveLength(depth);
    for (let index = 1; index < 50; index += 1) store().addVariable();
    expect(variables()).toHaveLength(50);
    expect(store().addVariable()).toBeNull();
    expect(variables()).toHaveLength(50);
  });

  it('coalesces value edits to one variable and undoes them together', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    store().addVariable('hotline', '1');
    store().addVariable('branch', 'Maadi');
    const depth = store().past.length;
    store().setVariableValue('hotline', '19');
    vi.advanceTimersByTime(500);
    store().setVariableValue('hotline', '19999');
    expect(store().past).toHaveLength(depth + 1);
    store().setVariableValue('branch', 'Zamalek');
    expect(store().past).toHaveLength(depth + 2);
    store().setVariableValue('branch', 'Zamalek');
    store().setVariableValue('missing', 'x');
    expect(store().past).toHaveLength(depth + 2);

    store().undo();
    expect(variables()?.[1]).toEqual({ key: 'branch', value: 'Maadi' });
    store().undo();
    expect(variables()?.[0]).toEqual({ key: 'hotline', value: '1' });
  });

  it('renames the variable and every use in text as one undo step', () => {
    store().addVariable('campaign', 'Ramadan');
    const first = addTextLabel('{campaign|upper} ends soon');
    const second = addTextLabel('{campaignName} {name}');
    const untouched = store().nodes.find((node) => node.id === second.nodeId);
    const depth = store().past.length;

    expect(store().renameVariable('campaign', 'promo')).toBe(true);
    expect(store().past).toHaveLength(depth + 1);
    expect(variables()).toEqual([{ key: 'promo', value: 'Ramadan' }]);
    expect(contentOf(first.nodeId, first.textId)).toBe('{promo|upper} ends soon');
    expect(store().nodes.find((node) => node.id === second.nodeId)).toBe(untouched);

    store().undo();
    expect(variables()).toEqual([{ key: 'campaign', value: 'Ramadan' }]);
    expect(contentOf(first.nodeId, first.textId)).toBe('{campaign|upper} ends soon');
  });

  it('rejects a rename onto a taken or invalid name but allows new capitals', () => {
    store().addVariable('campaign');
    store().addVariable('hotline');
    const depth = store().past.length;
    expect(store().renameVariable('campaign', 'HOTLINE')).toBe(false);
    expect(store().renameVariable('campaign', 'store')).toBe(false);
    expect(store().renameVariable('campaign', '')).toBe(false);
    expect(store().renameVariable('missing', 'promo')).toBe(false);
    expect(store().renameVariable('campaign', 'campaign')).toBe(true);
    expect(store().past).toHaveLength(depth);
    expect(store().renameVariable('campaign', 'Campaign')).toBe(true);
    expect(variables()?.map((variable) => variable.key)).toEqual(['Campaign', 'hotline']);
  });

  it('removes a variable, keeping text as typed, and undo restores it', () => {
    store().addVariable('campaign', 'Ramadan');
    store().addVariable('hotline', '19999');
    const { nodeId, textId } = addTextLabel('Call {hotline}');
    store().removeVariable('hotline');
    expect(variables()).toEqual([{ key: 'campaign', value: 'Ramadan' }]);
    expect(contentOf(nodeId, textId)).toBe('Call {hotline}');
    store().removeVariable('campaign');
    expect(variables()).toBeUndefined();
    store().undo();
    store().undo();
    expect(variables()).toEqual([
      { key: 'campaign', value: 'Ramadan' },
      { key: 'hotline', value: '19999' },
    ]);
  });

  it('saves variables with the document', () => {
    store().addVariable('campaign', 'Ramadan');
    expect(docFromState(store()).settings.variables).toEqual([
      { key: 'campaign', value: 'Ramadan' },
    ]);
  });
});

describe('setCurrency', () => {
  function addPricedProduct(): string {
    return store().addProduct({
      name: 'Basmati rice',
      price: 8999,
      oldPrice: 10999,
      multiBuy: { qty: 2, price: 15000, label: '2 for 150' },
    });
  }

  it('keeps every amount when the new currency has more decimals', () => {
    const productId = addPricedProduct();

    store().setCurrency('KWD');

    const product = store().products[productId];
    expect(store().settings.currency).toBe('KWD');
    expect(product).toMatchObject({
      price: 89990,
      oldPrice: 109990,
      multiBuy: { qty: 2, price: 150000, label: '2 for 150' },
    });
    expect(formatMoney(product!.price, 'KWD', { locale: 'en-EG' })).toBe('KD 89.990');
  });

  it('round-trips prices through EGP, KWD and JOD', () => {
    const productId = addPricedProduct();

    store().setCurrency('KWD');
    store().setCurrency('JOD');
    expect(store().products[productId]!.price).toBe(89990);
    store().setCurrency('EGP');
    expect(store().products[productId]).toMatchObject({
      price: 8999,
      oldPrice: 10999,
      multiBuy: { price: 15000 },
    });
    store().setCurrency('USD');
    expect(store().products[productId]!.price).toBe(8999);
  });

  it('undoes the currency and the prices as one step', () => {
    const productId = addPricedProduct();
    const depth = store().past.length;

    store().setCurrency('KWD');
    expect(store().past).toHaveLength(depth + 1);

    store().undo();
    expect(store().settings.currency).toBe('EGP');
    expect(store().products[productId]!.price).toBe(8999);

    store().redo();
    expect(store().settings.currency).toBe('KWD');
    expect(store().products[productId]!.price).toBe(89990);

    store().setCurrency('KWD');
    expect(store().past).toHaveLength(depth + 1);
  });

  it('rescales prices when setSettings switches the currency', () => {
    const productId = addPricedProduct();
    const depth = store().past.length;

    store().setSettings({ currency: 'KWD', storeName: 'Souq' });

    expect(store().settings).toMatchObject({
      currency: 'KWD',
      storeName: 'Souq',
    });
    expect(store().products[productId]).toMatchObject({
      price: 89990,
      oldPrice: 109990,
      multiBuy: { price: 150000 },
    });
    expect(store().past).toHaveLength(depth + 1);

    store().undo();
    expect(store().settings.currency).toBe('EGP');
    expect(store().products[productId]!.price).toBe(8999);
  });

  it('keeps the products untouched when setSettings leaves the currency', () => {
    addPricedProduct();
    const products = store().products;

    store().setSettings({ locale: 'en-US' });
    store().setSettings({ currency: 'EGP' });

    expect(store().settings.locale).toBe('en-US');
    expect(store().products).toBe(products);
  });
});

describe('Gulf pricing settings', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('moves prices into the Bahraini dinar and back as single undo steps', () => {
    const productId = store().addProduct({
      name: 'Karak tea',
      price: 8999,
      oldPrice: 10999,
    });
    const depth = store().past.length;

    store().setCurrency('BHD');
    expect(store().products[productId]).toMatchObject({
      price: 89990,
      oldPrice: 109990,
    });
    expect(
      formatMoney(store().products[productId]!.price, 'BHD', {
        locale: 'ar-BH',
      }),
    ).toBe('BD 89.990');

    store().setCurrency('QAR');
    expect(store().products[productId]!.price).toBe(8999);
    expect(store().past).toHaveLength(depth + 2);

    store().undo();
    expect(store().settings.currency).toBe('BHD');
    expect(store().products[productId]!.price).toBe(89990);
    store().undo();
    expect(store().settings.currency).toBe('EGP');
    expect(store().products[productId]!.price).toBe(8999);
  });

  it('undoes and redoes the VAT rate and note without touching products', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    const productId = store().addProduct({ name: 'Dates', price: 11500 });
    const products = store().products;
    const depth = store().past.length;

    store().setSettings({ vatRate: 15 });
    vi.advanceTimersByTime(2000);
    store().setSettings({ taxIncludedNote: 'Prices include VAT' });
    expect(store().past).toHaveLength(depth + 2);
    expect(store().products).toBe(products);
    expect(docFromState(store()).settings).toMatchObject({
      vatRate: 15,
      taxIncludedNote: 'Prices include VAT',
    });

    store().undo();
    expect(store().settings.taxIncludedNote).toBeUndefined();
    expect(store().settings.vatRate).toBe(15);
    store().undo();
    expect(store().settings.vatRate).toBeUndefined();
    expect(store().products[productId]!.price).toBe(11500);

    store().redo();
    expect(store().settings.vatRate).toBe(15);
  });

  it('coalesces a burst of VAT rate edits into one undo step', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    store().setSettings({ vatRate: 5 });
    vi.advanceTimersByTime(2000);
    const depth = store().past.length;

    store().setSettings({ vatRate: 14 });
    vi.advanceTimersByTime(300);
    store().setSettings({ vatRate: 15 });
    vi.advanceTimersByTime(300);
    store().setSettings({ vatRate: undefined });
    expect(store().past).toHaveLength(depth + 1);
    expect(store().settings.vatRate).toBeUndefined();

    store().undo();
    expect(store().settings.vatRate).toBe(5);
    expect(store().past).toHaveLength(depth);
  });
});

describe('history commits', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  function addTwoElements() {
    const nodeId = addTestLabel();
    const dims = { labelWidthMm: 60, labelHeightMm: 30 };
    const text = createElement('text', dims);
    const shape = createElement('shape', dims);
    store().addElements(nodeId, [text, shape]);
    return { nodeId, text, shape, depth: store().past.length };
  }

  const nameOfFirst = () => store().nodes[0]!.data.elements[0]!.name;

  it('coalesces same-key updates only inside the window', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    const { nodeId, text, depth } = addTwoElements();

    store().updateElement(nodeId, text.id, { name: '1' }, 'rename');
    vi.advanceTimersByTime(1000);
    store().updateElement(nodeId, text.id, { name: '2' }, 'rename');
    vi.advanceTimersByTime(1199);
    store().updateElement(nodeId, text.id, { name: '3' }, 'rename');
    expect(store().past).toHaveLength(depth + 1);

    vi.advanceTimersByTime(1200);
    store().updateElement(nodeId, text.id, { name: '4' }, 'rename');
    expect(store().past).toHaveLength(depth + 2);

    store().undo();
    expect(nameOfFirst()).toBe('3');
    store().undo();
    expect(nameOfFirst()).toBe(text.name);
  });

  it('adds an entry whenever the key changes', () => {
    const { nodeId, text, depth } = addTwoElements();

    store().updateElement(nodeId, text.id, { name: '1' });
    store().updateElement(nodeId, text.id, { name: '2' }, `frame:${text.id}`);
    store().updateElement(nodeId, text.id, { name: '3' });

    expect(store().past).toHaveLength(depth + 3);
  });

  it('keys element edits per design the way the canvas and inspector expect', () => {
    const { nodeId, text, shape } = addTwoElements();
    const keyAfter = (run: () => void) => {
      run();
      return store().lastCommitKey;
    };

    expect(keyAfter(() => store().updateElement(nodeId, text.id, { name: 'x' }))).toBe(
      `${nodeId}|el:${text.id}`,
    );
    expect(keyAfter(() => store().updateElementStyle(nodeId, text.id, { sizePt: 20 }))).toBe(
      `${nodeId}|style:${text.id}`,
    );
    expect(keyAfter(() => store().moveElements(nodeId, [text.id, shape.id], 1, 1))).toBe(
      `${nodeId}|move:${text.id},${shape.id}`,
    );
    expect(
      keyAfter(() =>
        store().updateElement(nodeId, text.id, { frame: text.frame }, `frame:${text.id}`),
      ),
    ).toBe(`${nodeId}|frame:${text.id}`);
    expect(
      keyAfter(() => store().updateElementStyle(nodeId, text.id, { sizePt: 21 }, 'slider')),
    ).toBe(`${nodeId}|slider`);
    expect(keyAfter(() => store().moveElements(nodeId, [shape.id], 0, 1, 'nudge'))).toBe(
      `${nodeId}|nudge`,
    );
    expect(keyAfter(() => store().updateLabel(nodeId, { name: 'Renamed' }))).toBeNull();
  });

  it('coalesces keyed design edits such as a dragged background colour', () => {
    const { nodeId, depth } = addTwoElements();
    const fill = (value: string) =>
      store().updateLabel(
        nodeId,
        { background: { ...store().nodes[0]!.data.background, fill: value } },
        `bg-fill:${nodeId}`,
      );

    fill('#111111');
    fill('#222222');
    fill('#333333');

    expect(store().past).toHaveLength(depth + 1);
    expect(store().lastCommitKey).toBe(`${nodeId}|bg-fill:${nodeId}`);
    expect(store().nodes[0]!.data.background.fill).toBe('#333333');
    store().undo();
    expect(store().nodes[0]!.data.background.fill).toBe('#ffffff');
  });

  it('never coalesces unkeyed edits', () => {
    store().loadDoc(withSampleProducts(emptyDoc('Unkeyed')));
    const { nodeId, text, shape, depth } = addTwoElements();

    store().updateLabel(nodeId, { name: 'One' });
    store().updateLabel(nodeId, { name: 'Two' });
    store().bindProduct(nodeId, store().productOrder[0]!);
    store().reorderElement(nodeId, text.id, 'front');
    store().reorderElements(nodeId, [text.id], 'back');
    store().toggleElementsLocked(nodeId, [text.id]);
    store().toggleElementsHidden(nodeId, [shape.id]);
    store().removeElements(nodeId, [shape.id]);

    expect(store().past).toHaveLength(depth + 8);
    expect(store().lastCommitKey).toBeNull();
  });

  it('adds no entry and saves nothing when a write changes nothing', () => {
    const { nodeId, text } = addTwoElements();
    store().setEditingLabel(nodeId);
    store().setSelectedElements([text.id]);
    const before = () => ({
      past: store().past.length,
      dirty: store().dirty,
      updatedAt: store().meta.updatedAt,
      selection: store().selectedElementIds,
    });
    const expected = before();

    if (text.type !== 'text') throw new Error('expected a text element');
    store().updateElement(nodeId, text.id, { opacity: text.opacity });
    store().updateElement(nodeId, text.id, { frame: { ...text.frame } });
    store().updateElementStyle(nodeId, text.id, { ...text.style });
    store().updateLabel(nodeId, { foldLine: undefined });
    store().updateLabel(nodeId, {
      background: { ...store().nodes[0]!.data.background },
    });
    store().bindProduct(nodeId, null);
    store().renameProject(store().meta.name);
    store().setSheet({});
    store().setSheet({ ...store().sheet });

    expect(before()).toEqual(expected);
    expect(store().future).toEqual([]);
  });

  it('still records a real change after an equal write', () => {
    const { nodeId, text, depth } = addTwoElements();

    store().updateElement(nodeId, text.id, { name: text.name });
    store().updateElement(nodeId, text.id, { name: 'Headline' });
    store().renameProject('Test project');
    store().renameProject('Spring offers');
    store().setSheet({ cutLines: store().sheet.cutLines });
    store().setSheet({ cutLines: !store().sheet.cutLines });

    expect(store().past).toHaveLength(depth + 3);
    expect(nameOfFirst()).toBe('Headline');
    expect(store().meta.name).toBe('Spring offers');
  });

  it("gives the inspector's discrete controls an undo step each", () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    const nodeId = addTestLabel();
    const barcode = createElement('barcode', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    if (barcode.type !== 'barcode') throw new Error('expected a barcode');
    store().addElement(nodeId, barcode);
    const depth = store().past.length;
    const current = () => {
      const element = store().nodes[0]!.data.elements[0];
      if (element!.type !== 'barcode') throw new Error('expected a barcode');
      return element;
    };
    const flip = (flag: 'quietZone' | 'showText', control: string) => {
      const next = !current()![flag];
      store().updateElement(
        nodeId,
        barcode.id,
        { [flag]: next },
        controlKey(control, barcode.id, next),
      );
      vi.advanceTimersByTime(300);
    };

    // Two different switches within the 1.2 s window...
    flip('quietZone', 'quiet-zone');
    flip('showText', 'show-digits');
    // ...and one switch flipped straight back.
    flip('quietZone', 'quiet-zone');
    expect(store().past).toHaveLength(depth + 3);

    store().undo();
    expect(current()!.quietZone).toBe(!barcode.quietZone);
    expect(current()!.showText).toBe(!barcode.showText);
    store().undo();
    expect(current()!.showText).toBe(barcode.showText);
    expect(current()!.quietZone).toBe(!barcode.quietZone);
    store().undo();
    expect(current()!.quietZone).toBe(barcode.quietZone);
  });

  it('still coalesces a picker and a continuous field of one element', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    const { nodeId, text, depth } = addTwoElements();
    const style = () => {
      const element = store().nodes[0]!.data.elements[0];
      if (element!.type !== 'text') throw new Error('expected text');
      return element!.style;
    };
    const before = style();
    const font = (fontToken: 'oswald' | 'cairo' | 'archivo') => {
      store().updateElementStyle(nodeId, text.id, { fontToken }, controlKey('font', text.id));
      vi.advanceTimersByTime(200);
    };
    font('oswald');
    font('cairo');
    font('archivo');
    expect(store().past).toHaveLength(depth + 1);

    for (const sizePt of [13, 14, 15]) {
      store().updateElementStyle(nodeId, text.id, { sizePt });
      vi.advanceTimersByTime(200);
    }
    expect(store().past).toHaveLength(depth + 2);
    store().undo();
    expect(style().sizePt).toBe(before.sizePt);
    expect(style().fontToken).toBe('archivo');
    store().undo();
    expect(style().fontToken).toBe(before.fontToken);
  });

  it('lets applyFrames edit without an entry or a new key', () => {
    const { nodeId, text, depth } = addTwoElements();
    store().updateElement(nodeId, text.id, { name: 'a' }, `frame:${text.id}`);
    const dirty = store().dirty;

    store().applyFrames(nodeId, [{ id: text.id, frame: { ...text.frame, xMm: 9 } }]);

    expect(store().past).toHaveLength(depth + 1);
    expect(store().lastCommitKey).toBe(`${nodeId}|frame:${text.id}`);
    expect(store().dirty).toBe(dirty + 1);
    expect(store().nodes[0]!.data.elements[0]!.frame.xMm).toBe(9);
  });

  it('keeps the selection in step with added, copied and removed elements', () => {
    const { nodeId, text, shape } = addTwoElements();
    expect(store().selectedElementIds).toEqual([text.id, shape.id]);

    const copies = store().duplicateElements(nodeId, [text.id]);
    expect(store().selectedElementIds).toEqual(copies);

    store().setSelectedElements([text.id, shape.id, ...copies]);
    store().removeElements(nodeId, [text.id, 'missing']);
    expect(store().selectedElementIds).toEqual([shape.id, ...copies]);
  });

  it('duplicates a design beside the original as one entry', () => {
    const { nodeId, depth } = addTwoElements();
    const source = store().nodes[0];

    const copyId = store().duplicateLabel(nodeId);

    const copy = store().nodes.find((node) => node.id === copyId);
    expect(copy?.data.name).toBe('Test label copy');
    expect(copy?.position).toEqual({
      x: source!.position.x + mmToPx(60 + 14),
      y: source!.position.y,
    });
    expect(copy?.data.elements).toEqual(source!.data.elements);
    expect(copy?.data.elements[0]).not.toBe(source!.data.elements[0]);
    expect(store().past).toHaveLength(depth + 1);
    expect(store().duplicateLabel('missing')).toBeNull();
    expect(store().past).toHaveLength(depth + 1);

    store().undo();
    expect(store().nodes.map((node) => node.id)).toEqual([nodeId]);
  });

  it('gives every copy of a design a name of its own', () => {
    const nodeId = addTestLabel();
    const names = () => store().nodes.map((node) => node.data.name);

    const firstId = store().duplicateLabel(nodeId) ?? '';
    store().duplicateLabel(nodeId);
    expect(names()).toEqual(['Test label', 'Test label copy', 'Test label copy 2']);

    // Copying a copy numbers it too, instead of stacking "copy copy".
    store().duplicateLabel(firstId);
    expect(names()[3]).toBe('Test label copy 3');
  });
});

describe('setElementsShowWhen', () => {
  function labelWithShapes(): { nodeId: string; ids: string[] } {
    const nodeId = addTestLabel();
    const shapes = [0, 1].map(() =>
      createElement('shape', { labelWidthMm: 60, labelHeightMm: 30 }),
    );
    store().addElements(nodeId, shapes);
    return { nodeId, ids: shapes.map((shape) => shape.id) };
  }
  const elements = () => store().nodes[0]!.data.elements;

  it('sets one rule on every chosen element as a single undo step', () => {
    const { nodeId, ids } = labelWithShapes();
    const depth = store().past.length;

    store().setElementsShowWhen(nodeId, ids, { when: 'onSale' });

    expect(elements().map((element) => element.showWhen)).toEqual([
      { when: 'onSale' },
      { when: 'onSale' },
    ]);
    expect(store().past.length).toBe(depth + 1);
    expect(elements()[0]!.showWhen).not.toBe(elements()[1]!.showWhen);

    store().undo();
    expect(elements().every((element) => !element.showWhen)).toBe(true);
    store().redo();
    expect(elements()[1]!.showWhen).toEqual({ when: 'onSale' });
  });

  it('gives each change its own undo step and clears the key with null', () => {
    const { nodeId, ids } = labelWithShapes();
    store().setElementsShowWhen(nodeId, [ids[0]!], {
      when: 'has',
      field: 'barcode',
    });
    store().setElementsShowWhen(nodeId, [ids[0]!], {
      when: 'lacks',
      field: 'barcode',
    });
    store().setElementsShowWhen(nodeId, [ids[0]!], null);

    expect(elements()[0]).not.toHaveProperty('showWhen');
    store().undo();
    expect(elements()[0]!.showWhen).toEqual({ when: 'lacks', field: 'barcode' });
    store().undo();
    expect(elements()[0]!.showWhen).toEqual({ when: 'has', field: 'barcode' });
  });

  it('records nothing when the rule is unchanged or unusable', () => {
    const { nodeId, ids } = labelWithShapes();
    store().setElementsShowWhen(nodeId, ids, { when: 'onSale' });
    const depth = store().past.length;
    const nodes = store().nodes;

    store().setElementsShowWhen(nodeId, ids, { when: 'onSale' });
    store().setElementsShowWhen(nodeId, ids, {
      when: 'has',
    } as unknown as ShowWhen);
    store().setElementsShowWhen(nodeId, ['missing'], null);

    expect(store().past.length).toBe(depth);
    expect(store().nodes).toBe(nodes);
  });

  it('stores a clean copy of the rule', () => {
    const { nodeId, ids } = labelWithShapes();
    store().setElementsShowWhen(nodeId, [ids[0]!], {
      when: 'onSale',
      field: 'sku',
    });
    expect(elements()[0]!.showWhen).toEqual({ when: 'onSale' });
  });

  it("leaves locked elements' rules alone, like their style", () => {
    const { nodeId, ids } = labelWithShapes();
    store().toggleElementsLocked(nodeId, [ids[0]!]);
    const depth = store().past.length;

    store().setElementsShowWhen(nodeId, ids, { when: 'onSale' });
    expect(elements()[0]).not.toHaveProperty('showWhen');
    expect(elements()[1]!.showWhen).toEqual({ when: 'onSale' });
    expect(store().past.length).toBe(depth + 1);

    const nodes = store().nodes;
    store().setElementsShowWhen(nodeId, [ids[0]!], { when: 'onSale' });
    expect(store().nodes).toBe(nodes);
    expect(store().past.length).toBe(depth + 1);
  });

  it('keeps the rule on duplicated elements', () => {
    const { nodeId, ids } = labelWithShapes();
    store().setElementsShowWhen(nodeId, [ids[0]!], {
      when: 'has',
      field: 'validUntil',
    });
    const [copyId] = store().duplicateElements(nodeId, [ids[0]!]);
    const copy = elements().find((element) => element.id === copyId);
    expect(copy?.showWhen).toEqual({ when: 'has', field: 'validUntil' });
  });
});

describe('revealDesign', () => {
  it('selects one design and its elements without touching history', () => {
    const first = addTestLabel();
    const second = addTestLabel();
    const text = createElement('text', { labelWidthMm: 60, labelHeightMm: 30 });
    store().addElement(second, text);
    store().applyNodes(
      store().nodes.map((node) => ({ ...node, selected: node.id === first })),
      false,
    );
    const before = store();

    store().revealDesign(second, [text.id, 'gone']);

    const after = store();
    expect(after.nodes.map((node) => Boolean(node.selected))).toEqual([false, true]);
    expect(after.editingLabelId).toBe(second);
    expect(after.selectedElementIds).toEqual([text.id]);
    expect(after.past).toBe(before.past);
    expect(after.dirty).toBe(before.dirty);
    expect(after.nodes[1]!.data).toBe(before.nodes[1]!.data);
  });

  it('opens a design with nothing selected and ignores missing designs', () => {
    const nodeId = addTestLabel();
    store().setSelectedElements(['stale']);
    store().revealDesign(nodeId);
    expect(store().editingLabelId).toBe(nodeId);
    expect(store().selectedElementIds).toEqual([]);

    const nodes = store().nodes;
    store().revealDesign('missing', ['x']);
    expect(store().nodes).toBe(nodes);
    expect(store().editingLabelId).toBe(nodeId);
  });
});

describe('mirrorLabel', () => {
  function addAsymmetricLabel(): string {
    const nodeId = addTestLabel();
    const text = createElement('text', { labelWidthMm: 60, labelHeightMm: 30 });
    store().addElement(nodeId, {
      ...text,
      frame: { xMm: 2, yMm: 3, wMm: 30, hMm: 8, rotationDeg: 5 },
      style: { ...(text as TextElement).style, align: 'left' },
    } as TextElement);
    return nodeId;
  }

  it('flips a design as one undo step and redoes it', () => {
    const nodeId = addAsymmetricLabel();
    store().setEditingLabel(nodeId);
    const elementId = store().nodes[0]!.data.elements[0]!.id;
    store().setSelectedElements([elementId]);
    const before = store();

    store().mirrorLabel(nodeId);

    const after = store();
    const element = after.nodes[0]!.data.elements[0] as TextElement;
    expect(element.frame).toEqual({
      xMm: 28,
      yMm: 3,
      wMm: 30,
      hMm: 8,
      rotationDeg: -5,
    });
    expect(element.style.align).toBe('right');
    expect(after.past).toHaveLength(before.past.length + 1);
    expect(after.dirty).toBe(before.dirty + 1);
    expect(after.editingLabelId).toBe(nodeId);
    expect(after.selectedElementIds).toEqual([elementId]);

    store().undo();
    expect(store().nodes[0]!.data).toEqual(before.nodes[0]!.data);
    store().redo();
    expect(store().nodes[0]!.data).toEqual(after.nodes[0]!.data);
  });

  it('never coalesces two quick mirrors, and mirroring twice restores the design', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    try {
      const nodeId = addAsymmetricLabel();
      const original = store().nodes[0]!.data;
      const depth = store().past.length;

      store().mirrorLabel(nodeId);
      vi.advanceTimersByTime(100);
      store().mirrorLabel(nodeId);

      expect(store().past).toHaveLength(depth + 2);
      expect(store().nodes[0]!.data).toStrictEqual(original);
      store().undo();
      expect((store().nodes[0]!.data.elements[0] as TextElement).style.align).toBe('right');
    } finally {
      vi.useRealTimers();
    }
  });

  it('mirrors text by the direction its bound product prints it in', () => {
    const addNameLabel = (product: { name: string; nameAr?: string | undefined }) => {
      const nodeId = addTestLabel();
      store().bindProduct(nodeId, store().addProduct({ ...product, price: 1250 }));
      const text = createElement('text', {
        labelWidthMm: 60,
        labelHeightMm: 30,
      });
      store().addElement(nodeId, {
        ...text,
        content: '{nameAr}',
        frame: { xMm: 2, yMm: 3, wMm: 30, hMm: 8 },
        style: { ...(text as TextElement).style, align: 'left' },
      } as TextElement);
      store().mirrorLabel(nodeId);
      const node = store().nodes.find((entry) => entry.id === nodeId);
      return node?.data.elements[0] as TextElement;
    };

    const arabic = addNameLabel({ name: 'Coffee', nameAr: 'قهوة' });
    expect(arabic.frame.xMm).toBe(28);
    expect(arabic.style).toMatchObject({ align: 'left', rtl: true });

    const english = addNameLabel({ name: 'Coffee' });
    expect(english.frame.xMm).toBe(28);
    expect(english.style.align).toBe('right');
    expect(english.style.rtl).toBeUndefined();
  });

  it('ignores missing designs and designs that are already symmetric', () => {
    const nodeId = addTestLabel();
    const centred = createElement('shape', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    store().addElement(nodeId, {
      ...centred,
      frame: { xMm: 20, yMm: 5, wMm: 20, hMm: 20 },
    });
    const before = store();

    store().mirrorLabel('missing');
    store().mirrorLabel(nodeId);

    expect(store().past).toBe(before.past);
    expect(store().nodes).toBe(before.nodes);
    expect(store().dirty).toBe(before.dirty);
  });
});

describe('product print copies history', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('steps copies as one undo entry and undoes back to the default', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    const id = store().addProduct({ name: 'Milk', price: 3850 });
    const depth = store().past.length;

    for (const copies of [2, 3, 4]) {
      store().updateProduct(id, { copies });
      vi.advanceTimersByTime(300);
    }
    expect(store().products[id]!.copies).toBe(4);
    expect(store().past).toHaveLength(depth + 1);

    store().undo();
    expect(store().products[id]!.copies).toBeUndefined();
    store().redo();
    expect(store().products[id]!.copies).toBe(4);
  });

  it('keeps copies through a save and reload of the project', () => {
    const id = store().addProduct({ name: 'Milk', price: 3850, copies: 6 });
    store().updateProduct(id, { copies: undefined });
    store().undo();
    const doc = docFromState(store());
    store().loadDoc(emptyDoc('Other'));
    store().loadDoc(doc);
    expect(store().products[id]!.copies).toBe(6);
  });
});

describe('adjustProductPrices', () => {
  function seed() {
    const rice = store().addProduct({ name: 'Rice', price: 8999 });
    const oil = store().addProduct({
      name: 'Oil',
      price: 4500,
      oldPrice: 5000,
      validUntil: '2026-09-20',
    });
    const free = store().addProduct({ name: 'Sample', price: 0 });
    const other = store().addProduct({ name: 'Tea', price: 1250 });
    return { rice, oil, free, other };
  }

  it('applies a bulk change as one undo step and reports skips', () => {
    const { rice, oil, free, other } = seed();
    const depth = store().past.length;
    const teaBefore = store().products[other];

    const plan = store().adjustProductPrices([rice, oil, free], {
      kind: 'percent',
      direction: 'lower',
      percent: 20,
    });

    expect(plan.updates.map((product) => product.id)).toEqual([rice, oil]);
    expect(plan.skippedBy).toEqual({ 'no-price': 1 });
    expect(store().past.length).toBe(depth + 1);
    expect(store().products[rice]!.price).toBe(7199);
    expect(store().products[oil]!.price).toBe(3600);
    expect(store().products[free]!.price).toBe(0);
    expect(store().products[other]).toBe(teaBefore);

    store().undo();
    expect(store().products[rice]!.price).toBe(8999);
    expect(store().products[oil]!.price).toBe(4500);
    expect(store().past.length).toBe(depth);

    store().redo();
    expect(store().products[rice]!.price).toBe(7199);
    expect(store().products[oil]!.price).toBe(3600);
  });

  it('starts a sale with was-prices and an end date in one step', () => {
    const { rice, other } = seed();
    const depth = store().past.length;

    store().adjustProductPrices([rice, other], {
      kind: 'startSale',
      discount: { by: 'percent', percent: 10 },
      validUntil: '2026-09-30',
    });

    expect(store().past.length).toBe(depth + 1);
    expect(store().products[rice]).toMatchObject({
      price: 8099,
      oldPrice: 8999,
      validUntil: '2026-09-30',
    });
    expect(store().products[other]).toMatchObject({
      price: 1125,
      oldPrice: 1250,
      validUntil: '2026-09-30',
    });

    store().undo();
    expect(store().products[rice]!.oldPrice).toBeUndefined();
    expect(store().products[rice]!.validUntil).toBeUndefined();
  });

  it('stamps offer end dates on a selection without moving prices', () => {
    const { rice, oil } = seed();
    const depth = store().past.length;

    const plan = store().adjustProductPrices([rice, oil], {
      kind: 'setDates',
      validUntil: '2026-10-31',
    });

    expect(plan.updates.map((product) => product.id)).toEqual([rice, oil]);
    expect(store().past.length).toBe(depth + 1);
    expect(store().products[rice]).toMatchObject({
      price: 8999,
      validUntil: '2026-10-31',
    });
    expect(store().products[oil]).toMatchObject({
      price: 4500,
      oldPrice: 5000,
      validUntil: '2026-10-31',
    });

    store().undo();
    expect(store().products[rice]!.validUntil).toBeUndefined();
    expect(store().products[oil]!.validUntil).toBe('2026-09-20');
  });

  it('ends or reverts a sale and undoes it', () => {
    const { oil } = seed();

    store().adjustProductPrices([oil], { kind: 'revert' });
    expect(store().products[oil]).toEqual({
      id: oil,
      name: 'Oil',
      price: 5000,
    });
    store().undo();
    expect(store().products[oil]).toMatchObject({
      price: 4500,
      oldPrice: 5000,
      validUntil: '2026-09-20',
    });

    store().adjustProductPrices([oil], { kind: 'endSale' });
    expect(store().products[oil]).toEqual({
      id: oil,
      name: 'Oil',
      price: 4500,
    });
  });

  it('adds no history entry when nothing changes', () => {
    const { rice, free } = seed();
    const depth = store().past.length;
    const dirty = store().dirty;
    const products = store().products;

    const plan = store().adjustProductPrices([rice, free, 'missing'], {
      kind: 'endSale',
    });

    expect(plan.updates).toEqual([]);
    expect(plan.unchanged).toBe(2);
    expect(store().past.length).toBe(depth);
    expect(store().dirty).toBe(dirty);
    expect(store().products).toBe(products);
  });

  it('does not merge into a recent single-product edit', () => {
    const { rice } = seed();
    store().updateProduct(rice, { price: 9999 });
    store().adjustProductPrices([rice, rice], {
      kind: 'amount',
      direction: 'lower',
      amount: 1000,
    });
    expect(store().products[rice]!.price).toBe(8999);

    store().undo();
    expect(store().products[rice]!.price).toBe(9999);
    store().updateProduct(rice, { name: 'Basmati' });
    store().undo();
    expect(store().products[rice]).toMatchObject({
      name: 'Rice',
      price: 9999,
    });
  });

  it("uses the project's currency and charm ending", () => {
    store().setCurrency('KWD');
    store().setSettings({ charmEnding: '0.99' });
    const dates = store().addProduct({ name: 'Dates', price: 12_990 });

    store().adjustProductPrices(
      [dates],
      { kind: 'percent', direction: 'lower', percent: 10 },
      { charm: true },
    );
    expect(store().products[dates]!.price).toBe(10_990);

    store().undo();
    store().adjustProductPrices([dates], {
      kind: 'percent',
      direction: 'lower',
      percent: 10,
    });
    expect(store().products[dates]!.price).toBe(11_691);
  });
});

describe('sheet alignment settings', () => {
  it('undoes a start slot and nudge change like any sheet edit', () => {
    const before = store().past.length;
    store().setSheet({ startSlot: 5, printOffsetMm: { x: 1, y: -1 } });
    expect(store().past.length).toBe(before + 1);
    expect(store().sheet.startSlot).toBe(5);
    expect(docFromState(store()).sheet.printOffsetMm).toEqual({ x: 1, y: -1 });

    store().undo();
    expect(store().sheet.startSlot).toBe(0);
    expect(store().sheet.printOffsetMm).toEqual({ x: 0, y: 0 });
    store().redo();
    expect(store().sheet.startSlot).toBe(5);
  });

  it('returns to the first label when the label sheet changes', () => {
    store().setSheet({ startSlot: 8 });
    store().setSheet({ cutLines: false });
    expect(store().sheet.startSlot).toBe(8);
    store().setSheet({ presetId: 'a4-3x7-63x38', orientation: 'portrait' });
    expect(store().sheet.startSlot).toBe(0);
    expect(store().sheet.presetId).toBe('a4-3x7-63x38');
  });
});

describe('canvas editing regressions', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  const dims = { labelWidthMm: 60, labelHeightMm: 30 };
  const history = () => ({ past: store().past.length, dirty: store().dirty });
  const elementIds = () => store().nodes[0]!.data.elements.map((element) => element.id);
  const frameOf = (elementId: string) =>
    store().nodes[0]!.data.elements.find((element) => element.id === elementId)?.frame;

  it('edits the design that receives new elements and keeps them selected', () => {
    const nodeId = addTestLabel();
    const otherId = addTestLabel();
    const text = createElement('text', dims);

    store().addElement(nodeId, text);
    store().setEditingLabel(nodeId);
    expect(store().editingLabelId).toBe(nodeId);
    expect(store().selectedElementIds).toEqual([text.id]);

    const price = createElement('price', dims);
    store().addElement(otherId, price);
    expect(store().editingLabelId).toBe(otherId);
    expect(store().selectedElementIds).toEqual([price.id]);
  });

  it('keeps the element and design selection through undo and redo', () => {
    const nodeId = addTestLabel();
    store().setEditingLabel(nodeId);
    const text = createElement('text', dims);
    const shape = createElement('shape', dims);
    store().addElements(nodeId, [text, shape]);
    store().applyNodes(
      store().nodes.map((node) => ({ ...node, selected: true })),
      false,
    );
    store().setSelectedElements([text.id]);

    store().updateElementStyle(nodeId, text.id, { sizePt: 30 });
    store().undo();
    expect(store().selectedElementIds).toEqual([text.id]);
    expect(store().nodes[0]!.selected).toBe(true);
    store().redo();
    expect(store().selectedElementIds).toEqual([text.id]);
    expect(store().nodes[0]!.selected).toBe(true);
    expect(docFromState(store()).nodes[0]).not.toHaveProperty('selected');

    const extra = createElement('line', dims);
    store().addElement(nodeId, extra);
    store().setSelectedElements([text.id, extra.id]);
    store().undo();
    expect(store().selectedElementIds).toEqual([text.id]);
  });

  it('skips stack moves that would not change the visible order', () => {
    const nodeId = addTestLabel();
    const a = createElement('text', dims);
    const hidden = createElement('shape', dims);
    const c = createElement('line', dims);
    hidden.hidden = true;
    store().addElements(nodeId, [a, hidden, c]);
    const before = history();

    store().reorderElement(nodeId, c.id, 'up');
    store().reorderElement(nodeId, c.id, 'front');
    store().reorderElement(nodeId, a.id, 'back');
    store().reorderElement(nodeId, a.id, 'down');
    expect(history()).toEqual(before);
    expect(stackMoveTarget(store().nodes[0]!.data.elements, c.id, 'up')).toBe(null);

    store().reorderElement(nodeId, a.id, 'up');
    expect(elementIds()).toEqual([hidden.id, c.id, a.id]);
    expect(store().past).toHaveLength(before.past + 1);

    store().reorderElement(nodeId, a.id, 'down');
    expect(elementIds()).toEqual([hidden.id, a.id, c.id]);
    const stepped = history();
    store().reorderElement(nodeId, a.id, 'down');
    expect(history()).toEqual(stepped);
  });

  it('steps one element the same way through either store action', () => {
    const nodeId = addTestLabel();
    const layers = (['text', 'shape', 'line', 'price'] as const).map((type) =>
      createElement(type, dims),
    );
    store().addElements(nodeId, layers);
    // Every mix of hidden layers, every element, both directions.
    for (let mask = 0; mask < 16; mask += 1) {
      const elements = layers.map((layer, index) => ({
        ...layer,
        hidden: (mask >> index) & 1 ? true : undefined,
      }));
      for (const { id } of elements)
        for (const direction of ['up', 'down'] as const) {
          store().updateLabel(nodeId, { elements });
          store().reorderElement(nodeId, id, direction);
          const viaReorder = elementIds();
          store().updateLabel(nodeId, { elements });
          store().stepElements(nodeId, [id], direction);
          expect(elementIds(), `${mask} ${id} ${direction}`).toEqual(viaReorder);
        }
    }
  });

  it('stops nudges at the label bleed without pulling overhanging elements in', () => {
    const nodeId = addTestLabel();
    const edge = createElement('shape', dims);
    const overhang = createElement('shape', dims);
    const locked = createElement('text', dims);
    edge.frame = { xMm: 50, yMm: 10, wMm: 10, hMm: 5 };
    overhang.frame = { xMm: -4, yMm: 26, wMm: 10, hMm: 5 };
    locked.frame = { xMm: 0, yMm: 0, wMm: 70, hMm: 5 };
    locked.locked = true;
    store().addElements(nodeId, [edge, overhang, locked]);

    store().moveElements(nodeId, [edge.id, locked.id], 5, 0, 'a');
    expect(frameOf(edge.id)).toMatchObject({ xMm: 52, yMm: 10 });
    const clamped = history();
    store().moveElements(nodeId, [edge.id], 5, 0, 'b');
    expect(history()).toEqual(clamped);

    store().moveElements(nodeId, [overhang.id], -0.5, 0.5, 'c');
    expect(frameOf(overhang.id)).toMatchObject({ xMm: -4, yMm: 26.5 });
    store().moveElements(nodeId, [overhang.id], 0.5, 0, 'd');
    expect(frameOf(overhang.id)).toMatchObject({ xMm: -3.5 });
    expect(frameOf(locked.id)).toEqual(locked.frame);
  });

  it('records nothing for mutations that change nothing', () => {
    const nodeId = addTestLabel();
    const locked = createElement('text', dims);
    const shape = createElement('shape', dims);
    locked.locked = true;
    store().addElements(nodeId, [locked, shape]);
    const before = { ...history(), updatedAt: store().meta.updatedAt };
    const nodes = store().nodes;

    store().moveElements(nodeId, [locked.id], 1, 1, 'nudge');
    store().updateElementStyle(nodeId, shape.id, { color: '#ff0000' });
    store().removeElements(nodeId, [locked.id]);

    expect({ ...history(), updatedAt: store().meta.updatedAt }).toEqual(before);
    expect(store().nodes).toBe(nodes);
  });

  it('leaves locked elements in place when a delete sweeps the selection', () => {
    const nodeId = addTestLabel();
    const locked = createElement('text', dims);
    const shape = createElement('shape', dims);
    const price = createElement('price', dims);
    locked.locked = true;
    store().addElements(nodeId, [locked, shape, price]);
    store().setSelectedElements([locked.id, shape.id, price.id]);
    const depth = store().past.length;

    store().removeElements(nodeId, [locked.id, shape.id, price.id]);

    expect(store().nodes[0]!.data.elements.map((e) => e.id)).toEqual([locked.id]);
    // The lock is not a silent veto of the whole delete: it keeps its own
    // element and nothing else, in the one undo step the delete already made.
    expect(store().past).toHaveLength(depth + 1);
    expect(store().selectedElementIds).toEqual([locked.id]);

    store().undo();
    expect(store().nodes[0]!.data.elements).toHaveLength(3);
  });

  it('deletes an element again once it is unlocked', () => {
    const nodeId = addTestLabel();
    const locked = createElement('text', dims);
    locked.locked = true;
    store().addElements(nodeId, [locked]);

    store().removeElements(nodeId, [locked.id]);
    expect(store().nodes[0]!.data.elements).toHaveLength(1);

    store().toggleElementsLocked(nodeId, [locked.id]);
    store().removeElements(nodeId, [locked.id]);
    expect(store().nodes[0]!.data.elements).toHaveLength(0);
  });

  it('never coalesces same-id element edits in different designs', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    const nodeId = addTestLabel();
    const text = createElement('text', dims);
    store().addElement(nodeId, text);
    const copyId = store().duplicateLabel(nodeId) ?? '';
    const contentOf = (id: string) => {
      const element = store().nodes.find((node) => node.id === id)?.data.elements[0];
      return element?.type === 'text' ? element.content : undefined;
    };
    const original = contentOf(copyId);
    const depth = store().past.length;

    store().updateElement(nodeId, text.id, { content: 'AAA' });
    store().updateElement(copyId, text.id, { content: 'BBB' });
    store().updateElement(nodeId, text.id, { content: 'AAAA' }, `content:${text.id}`);
    store().updateElement(copyId, text.id, { content: 'BBBB' }, `content:${text.id}`);
    expect(store().past).toHaveLength(depth + 4);

    store().undo();
    expect([contentOf(nodeId), contentOf(copyId)]).toEqual(['AAAA', 'BBB']);
    store().undo();
    store().undo();
    expect([contentOf(nodeId), contentOf(copyId)]).toEqual(['AAA', original]);
  });
});

describe('updateElementsStyle', () => {
  const SIZE = { labelWidthMm: 60, labelHeightMm: 30 };

  function addStyledSelection() {
    const nodeId = addTestLabel();
    const text = createElement('text', SIZE);
    const price = createElement('price', SIZE);
    const locked = { ...createElement('text', SIZE), locked: true };
    const shape = createElement('shape', SIZE) as ShapeElement;
    store().addElements(nodeId, [text, price, locked, shape]);
    return {
      nodeId,
      ids: [text.id, price.id, locked.id, shape.id],
      depth: store().past.length,
    };
  }

  const styleOf = (index: number) => {
    const element = store().nodes[0]!.data.elements[index];
    return element!.type === 'text' || element!.type === 'price' ? element!.style : null;
  };

  it('restyles every unlocked text and price element in one undo step', () => {
    const { nodeId, ids, depth } = addStyledSelection();
    const before = store().nodes[0]!.data.elements;

    store().updateElementsStyle(nodeId, ids, {
      text: { fontToken: 'oswald', weight: 700 },
    });

    expect(store().past).toHaveLength(depth + 1);
    expect(styleOf(0)).toMatchObject({ fontToken: 'oswald', weight: 700 });
    expect(styleOf(1)).toMatchObject({ fontToken: 'oswald', weight: 700 });
    expect(store().nodes[0]!.data.elements[2]).toBe(before[2]);
    expect(store().nodes[0]!.data.elements[3]).toBe(before[3]);

    store().undo();
    expect(store().nodes[0]!.data.elements).toEqual(before);
    store().redo();
    expect(styleOf(1)?.fontToken).toBe('oswald');
  });

  it('applies fill to shapes and opacity to every unlocked element together', () => {
    const { nodeId, ids, depth } = addStyledSelection();

    store().updateElementsStyle(nodeId, ids, {
      shape: { fill: '#ff0000' },
      opacity: 0.5,
    });

    const elements = store().nodes[0]!.data.elements;
    expect(store().past).toHaveLength(depth + 1);
    expect(elements.map((element) => element.opacity)).toEqual([0.5, 0.5, undefined, 0.5]);
    expect((elements[3] as ShapeElement).fill).toBe('#ff0000');
  });

  it('coalesces a scrub on one field into a single undo step', () => {
    const { nodeId, ids, depth } = addStyledSelection();
    const sizes = [styleOf(0)?.sizePt, styleOf(1)?.sizePt];

    for (const sizePt of [11, 12, 13, 14])
      store().updateElementsStyle(nodeId, ids, { text: { sizePt } });

    expect(store().past).toHaveLength(depth + 1);
    expect([styleOf(0)?.sizePt, styleOf(1)?.sizePt]).toEqual([14, 14]);
    store().undo();
    expect([styleOf(0)?.sizePt, styleOf(1)?.sizePt]).toEqual(sizes);
  });

  it('gives each discrete toggle its own undo step', () => {
    const { nodeId, ids, depth } = addStyledSelection();

    store().updateElementsStyle(nodeId, ids, { text: { italic: true } });
    store().updateElementsStyle(nodeId, ids, { text: { uppercase: true } });

    expect(store().past).toHaveLength(depth + 2);
    store().undo();
    expect(styleOf(0)).toMatchObject({ italic: true });
    expect(styleOf(0)?.uppercase).not.toBe(true);
  });

  it('adds no history when nothing would change', () => {
    const { nodeId, ids, depth } = addStyledSelection();
    const dirty = store().dirty;

    store().updateElementsStyle(nodeId, ids, {
      text: { italic: false, color: styleOf(0)?.color },
    });
    store().updateElementsStyle(nodeId, [ids[2]!], { text: { sizePt: 40 } });
    store().updateElementsStyle(nodeId, ['missing'], { opacity: 0.1 });
    store().updateElementsStyle('missing', ids, { opacity: 0.1 });

    expect(store().past).toHaveLength(depth);
    expect(store().dirty).toBe(dirty);
  });
});

describe('replaceText', () => {
  const SIZE = { labelWidthMm: 60, labelHeightMm: 30 };
  const find = (query: string, wholeWord = false) => ({
    query,
    matchCase: false,
    wholeWord,
  });

  function addCampaign() {
    const first = addTestLabel();
    const second = addTestLabel();
    const headline = {
      ...createElement('text', SIZE),
      content: 'Ramadan offer',
      locked: true,
    };
    const arabic = { ...createElement('text', SIZE), content: 'عرض رمضان' };
    const qr = {
      ...createElement('qrcode', SIZE),
      literal: 'https://shop.test/ramadan',
    };
    const other = { ...createElement('text', SIZE), content: 'Ramadan nights' };
    store().addElements(first, [headline, arabic, qr]);
    store().addElements(second, [other]);
    return {
      first,
      second,
      ids: { headline: headline.id, qr: qr.id, other: other.id },
      depth: store().past.length,
    };
  }

  const contentOf = (nodeIndex: number, elementIndex: number) => {
    const element = store().nodes[nodeIndex]!.data.elements[elementIndex];
    return element!.type === 'text'
      ? element!.content
      : element!.type === 'qrcode'
        ? element!.literal
        : null;
  };

  it('replaces across every design as one undo step, skipping locked elements', () => {
    const { depth } = addCampaign();
    const before = store().nodes.map((node) => node.data);
    const dirty = store().dirty;

    expect(store().replaceText(find('ramadan'), 'Eid')).toBe(2);

    expect(store().past).toHaveLength(depth + 1);
    expect(store().dirty).toBe(dirty + 1);
    expect(contentOf(0, 0)).toBe('Ramadan offer');
    expect(contentOf(0, 1)).toBe('عرض رمضان');
    expect(contentOf(0, 2)).toBe('https://shop.test/Eid');
    expect(contentOf(1, 0)).toBe('Eid nights');

    store().undo();
    expect(store().nodes.map((node) => node.data)).toEqual(before);
    expect(store().past).toHaveLength(depth);
    store().redo();
    expect(contentOf(1, 0)).toBe('Eid nights');
  });

  it('does not coalesce consecutive replacements', () => {
    const { depth } = addCampaign();
    store().replaceText(find('ramadan'), 'Eid');
    store().replaceText(find('Eid'), 'Diwali');
    expect(store().past).toHaveLength(depth + 2);
    store().undo();
    expect(contentOf(1, 0)).toBe('Eid nights');
  });

  it('replaces Arabic text as whole words', () => {
    addCampaign();
    expect(store().replaceText(find('رمضان', true), 'العيد')).toBe(1);
    expect(contentOf(0, 1)).toBe('عرض العيد');
  });

  it('limits the replacement to the target design or element', () => {
    const { first, ids } = addCampaign();
    expect(store().replaceText(find('ramadan'), 'Eid', { nodeIds: [first] })).toBe(1);
    expect(contentOf(1, 0)).toBe('Ramadan nights');

    expect(
      store().replaceText(find('eid'), 'Ramadan', {
        nodeIds: [first],
        elementIds: [ids.qr],
      }),
    ).toBe(1);
    expect(contentOf(0, 0)).toBe('Ramadan offer');
    expect(contentOf(0, 2)).toBe('https://shop.test/Ramadan');
  });

  it('adds no history when the only matches are locked', () => {
    const { first, ids, depth } = addCampaign();
    const nodes = store().nodes;
    expect(store().replaceText(find('offer'), 'deal', { nodeIds: [first] })).toBe(0);
    expect(
      store().replaceText(find('ramadan'), 'Eid', {
        elementIds: [ids.headline],
      }),
    ).toBe(0);
    expect(store().past).toHaveLength(depth);
    expect(store().nodes).toBe(nodes);
    expect(contentOf(0, 0)).toBe('Ramadan offer');
  });

  it('adds no history when nothing matches or nothing changes', () => {
    const { depth } = addCampaign();
    const nodes = store().nodes;
    const dirty = store().dirty;

    expect(store().replaceText(find('christmas'), 'Eid')).toBe(0);
    expect(store().replaceText(find(''), 'Eid')).toBe(0);
    expect(
      store().replaceText({ query: 'Ramadan', matchCase: true, wholeWord: false }, 'Ramadan'),
    ).toBe(0);

    expect(store().past).toHaveLength(depth);
    expect(store().dirty).toBe(dirty);
    expect(store().nodes).toBe(nodes);
  });
});

describe('selectElementInDesign', () => {
  it('selects the design alone, edits it and selects the element', () => {
    const first = addTestLabel();
    const second = addTestLabel();
    const element = createElement('text', {
      labelWidthMm: 60,
      labelHeightMm: 30,
    });
    store().addElement(second, element);
    store().applyNodes(
      store().nodes.map((node) => ({ ...node, selected: node.id === first })),
      false,
    );
    const depth = store().past.length;

    expect(store().selectElementInDesign(second, element.id)).toBe(true);

    expect(store().nodes.map((node) => [node.id, Boolean(node.selected)])).toEqual([
      [first, false],
      [second, true],
    ]);
    expect(store().editingLabelId).toBe(second);
    expect(store().selectedElementIds).toEqual([element.id]);
    expect(store().past).toHaveLength(depth);
  });

  it('ignores a design or element that no longer exists', () => {
    const nodeId = addTestLabel();
    const nodes = store().nodes;
    expect(store().selectElementInDesign(nodeId, 'missing')).toBe(false);
    expect(store().selectElementInDesign('missing', 'missing')).toBe(false);
    expect(store().nodes).toBe(nodes);
    expect(store().editingLabelId).toBeNull();
  });
});
