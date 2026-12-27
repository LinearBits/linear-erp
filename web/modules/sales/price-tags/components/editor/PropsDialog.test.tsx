// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { createElement as createLabelElement } from '../../lib/elementFactory';
import { emptyDoc } from '../../store/defaults';
import { useProjectStore } from '../../store/projectStore';
import { PropsDialog } from './PropsDialog';

const store = () => useProjectStore.getState();

function openOnRotatedElement() {
  const nodeId = store().addLabel({
    name: 'Test label',
    templateId: null,
    size: { widthMm: 60, heightMm: 30, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements: [],
  });
  const element = {
    ...createLabelElement('shape', { labelWidthMm: 60, labelHeightMm: 30 }),
    name: 'header-shape',
  };
  element.frame = { xMm: 12.3456, yMm: 4, wMm: 20, hMm: 10, rotationDeg: 30 };
  store().addElements(nodeId, [element]);
  store().setSelectedElements([element.id]);
  render(<PropsDialog open onClose={() => undefined} />);
  const current = () =>
    store()
      .nodes.find((node) => node.id === nodeId)!
      .data.elements.find((entry) => entry.id === element.id)!;
  return { current };
}

beforeEach(() => {
  store().loadDoc(emptyDoc('Props dialog test'));
});

afterEach(cleanup);

describe('PropsDialog', () => {
  it('leaves the element alone when a field is only passed through', () => {
    const { current } = openOnRotatedElement();
    const before = current();
    const depth = store().past.length;

    fireEvent.blur(screen.getByLabelText('X (mm)'));
    fireEvent.blur(screen.getByLabelText('Name'));

    expect(current()).toBe(before);
    expect(store().past).toHaveLength(depth);
  });

  it('keeps the rotation and the other exact values when one field is typed', () => {
    const { current } = openOnRotatedElement();
    const width = screen.getByLabelText('Width (mm)');
    fireEvent.change(width, { target: { value: '25' } });
    fireEvent.blur(width);

    expect(current().frame).toEqual({ xMm: 12.3456, yMm: 4, wMm: 25, hMm: 10, rotationDeg: 30 });
  });

  it('keeps the field being typed in when Escape closes the dialog', () => {
    const { current } = openOnRotatedElement();
    const width = screen.getByLabelText('Width (mm)');
    act(() => width.focus());
    fireEvent.change(width, { target: { value: '25' } });
    fireEvent.keyDown(width, { key: 'Escape' });

    expect(current().frame.wMm).toBe(25);
  });

  it('does not move or resize a locked element', () => {
    const { current } = openOnRotatedElement();
    cleanup();
    const locked = current();
    store().toggleElementsLocked(store().editingLabelId!, [locked.id]);
    render(<PropsDialog open onClose={() => undefined} />);
    const x = screen.getByLabelText<HTMLInputElement>('X (mm)');
    expect(x.disabled).toBe(true);
    fireEvent.change(x, { target: { value: '1' } });
    fireEvent.blur(x);

    expect(current().frame).toEqual(locked.frame);
  });

  it('reads a comma decimal as the inspector does', () => {
    const { current } = openOnRotatedElement();
    const x = screen.getByLabelText('X (mm)');
    fireEvent.change(x, { target: { value: '12,5' } });
    fireEvent.blur(x);

    expect(current().frame.xMm).toBe(12.5);
    expect(current().frame.rotationDeg).toBe(30);
  });
});
