/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntityField } from '@erp/kit/entity';
import { applyColumnLayout, ColumnMenu } from './ColumnMenu';

afterEach(cleanup);

const FIELDS: readonly ErpEntityField[] = [
  { key: 'name', label: 'Name', type: 'text' },
  { key: 'status', label: 'Status', type: 'enum' },
  { key: 'total', label: 'Total', type: 'money' },
];

describe('ColumnMenu & applyColumnLayout', () => {
  it('applies custom order, hidden columns, and pinned left column priority', () => {
    const { shownFields } = applyColumnLayout(
      FIELDS,
      new Set(['status']),
      ['total', 'name', 'status'],
      'name',
    );
    expect(shownFields.map((f) => f.key)).toEqual(['name', 'total']);
  });

  it('supports reordering via buttons, pinning, and reset', () => {
    const onReorder = vi.fn();
    const onPin = vi.fn();
    const onReset = vi.fn();
    render(
      <ColumnMenu
        columns={FIELDS}
        shownColumns={FIELDS}
        pinnedColumn={undefined}
        hasCustomLayout
        hasHiddenColumns={false}
        onToggle={() => undefined}
        onReorder={onReorder}
        onPin={onPin}
        onShowAll={() => undefined}
        onResetLayout={onReset}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: 'Move Status up' }));
    expect(onReorder).toHaveBeenCalledWith(['status', 'name', 'total']);

    fireEvent.click(screen.getByRole('button', { name: 'Pin Name left' }));
    expect(onPin).toHaveBeenCalledWith('name');

    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
    expect(onReset).toHaveBeenCalledOnce();
  });
});
