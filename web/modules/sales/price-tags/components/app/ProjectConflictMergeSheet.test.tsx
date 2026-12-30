// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { LabelNodeShape, Product, ProjectDoc } from '../../lib/types';
import { emptyDoc } from '../../store/defaults';
import { ProjectConflictMergeSheet } from './ProjectConflictMergeSheet';

function makeNode(id: string, name: string): LabelNodeShape {
  return {
    id,
    type: 'label',
    position: { x: 0, y: 0 },
    data: {
      name,
      templateId: null,
      size: { widthMm: 50, heightMm: 30, sizeId: null },
      productId: null,
      background: { kind: 'solid', color: '#ffffff' },
      elements: [],
    },
  };
}

function makeProduct(id: string, name: string, price: number): Product {
  return {
    id,
    name,
    sku: `SKU-${id}`,
    barcode: '',
    price,
  };
}

afterEach(cleanup);

describe('ProjectConflictMergeSheet', () => {
  it('lets the user merge modified labels and products per item', () => {
    const base = emptyDoc();
    const local: ProjectDoc = {
      ...base,
      nodes: [makeNode('n1', 'My label')],
      products: { p1: makeProduct('p1', 'Tea', 450) },
      productOrder: ['p1'],
    };
    const remote: ProjectDoc = {
      ...base,
      nodes: [makeNode('n1', 'Server label')],
      products: { p1: makeProduct('p1', 'Tea', 500) },
      productOrder: ['p1'],
    };
    const onApply = vi.fn();
    const onKeepCopy = vi.fn();
    const onClose = vi.fn();

    render(
      <ProjectConflictMergeSheet
        local={local}
        remote={remote}
        onApply={onApply}
        onKeepCopy={onKeepCopy}
        onClose={onClose}
      />,
    );

    expect(screen.getByRole('dialog', { name: /compare & merge/i })).toBeTruthy();
    const labelGroup = screen.getByRole('group', { name: 'Resolution for My label' });
    fireEvent.click(labelGroup.querySelectorAll('button')[2]!); // Keep both
    const prodGroup = screen.getByRole('group', { name: 'Resolution for Tea' });
    fireEvent.click(prodGroup.querySelectorAll('button')[0]!); // Keep mine

    fireEvent.change(screen.getByRole('searchbox', { name: 'Find changes' }), {
      target: { value: 'tea' },
    });
    expect(screen.queryByRole('group', { name: 'Resolution for My label' })).toBeNull();
    expect(screen.getByText('1 of 2 changes')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: /apply merge/i }));
    expect(onApply).toHaveBeenCalledTimes(1);
    const merged = onApply.mock.calls[0]![0] as ProjectDoc;
    expect(merged.nodes.map((n) => n.data.name)).toEqual(['Server label', 'My label (mine)']);
    expect(merged.products.p1?.price).toBe(450);
    fireEvent.click(screen.getByRole('button', { name: 'Reset choices' }));
    expect(prodGroup.querySelectorAll('button')[1]?.getAttribute('aria-pressed')).toBe('true');

    fireEvent.click(screen.getByRole('button', { name: /save as copy instead/i }));
    expect(onKeepCopy).toHaveBeenCalledTimes(1);
  });
});
