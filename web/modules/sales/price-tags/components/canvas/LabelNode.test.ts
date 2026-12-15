import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createElement } from '../../lib/elementFactory';
import { emptyDoc } from '../../store/defaults';
import { useProjectStore } from '../../store/projectStore';
import { handleLabelNodeKeyDown } from './LabelNode';

const store = () => useProjectStore.getState();

function keyDown(key: string) {
  return {
    key,
    preventDefault: vi.fn(),
    stopPropagation: vi.fn(),
    currentTarget: { focus: vi.fn() },
  };
}

function editDesignWithSelection(): string {
  const nodeId = store().addLabel({
    name: 'Test label',
    templateId: 'tpl:blue',
    size: { widthMm: 60, heightMm: 30, sizeId: 'shelf-60x30' },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  });
  const element = createElement('text', {
    labelWidthMm: 60,
    labelHeightMm: 30,
  });
  store().addElements(nodeId, [element]);
  store().setEditingLabel(nodeId);
  store().setSelectedElements([element.id]);
  return nodeId;
}

beforeEach(() => {
  store().loadDoc(emptyDoc('Label node test'));
});

describe('handleLabelNodeKeyDown', () => {
  it('clears the element selection on the first Escape and keeps editing', () => {
    const nodeId = editDesignWithSelection();
    const event = keyDown('Escape');

    handleLabelNodeKeyDown(event, nodeId);

    expect(store().selectedElementIds).toEqual([]);
    expect(store().editingLabelId).toBe(nodeId);
    expect(event.preventDefault).toHaveBeenCalled();
    expect(event.stopPropagation).toHaveBeenCalled();
    expect(event.currentTarget.focus).toHaveBeenCalledWith({
      preventScroll: true,
    });
  });

  it('leaves editing on the next Escape', () => {
    const nodeId = editDesignWithSelection();

    handleLabelNodeKeyDown(keyDown('Escape'), nodeId);
    handleLabelNodeKeyDown(keyDown('Escape'), nodeId);

    expect(store().editingLabelId).toBeNull();
  });

  it('lets Escape bubble when the design is not being edited', () => {
    const nodeId = editDesignWithSelection();
    store().setEditingLabel(null);
    const event = keyDown('Escape');

    handleLabelNodeKeyDown(event, nodeId);

    expect(event.stopPropagation).not.toHaveBeenCalled();
    expect(event.currentTarget.focus).not.toHaveBeenCalled();
  });

  it('starts editing on Enter', () => {
    const nodeId = editDesignWithSelection();
    store().setEditingLabel(null);
    const event = keyDown('Enter');

    handleLabelNodeKeyDown(event, nodeId);

    expect(store().editingLabelId).toBe(nodeId);
    expect(event.stopPropagation).toHaveBeenCalled();
  });
});
