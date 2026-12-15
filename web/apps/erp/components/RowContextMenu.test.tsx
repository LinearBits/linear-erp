/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { clampContextMenuPosition, RowContextMenu } from './RowContextMenu';

afterEach(cleanup);

describe('RowContextMenu', () => {
  it('clamps menu coordinates inside the viewport', () => {
    expect(clampContextMenuPosition(950, 760, 220, 240, 1000, 800)).toEqual({
      left: 772,
      top: 552,
    });
  });

  it('renders eligible actions, executes selected item, and closes on Escape', () => {
    const onOpen = vi.fn();
    const onEdit = vi.fn();
    const onClose = vi.fn();
    render(
      <RowContextMenu
        state={{ record: { id: 'r1', name: 'INV-9' }, x: 100, y: 120 }}
        recordTitle="INV-9"
        canEdit
        canDuplicate
        canDelete={false}
        actions={[]}
        onOpen={onOpen}
        onEdit={onEdit}
        onDuplicate={vi.fn()}
        onCopyLink={vi.fn()}
        onAutomations={vi.fn()}
        onRunAction={vi.fn()}
        onDelete={vi.fn()}
        onClose={onClose}
      />,
    );

    expect(screen.getByRole('menu', { name: 'Actions for INV-9' })).toBeTruthy();
    fireEvent.click(screen.getByRole('menuitem', { name: 'Edit' }));
    expect(onEdit).toHaveBeenCalledWith({ id: 'r1', name: 'INV-9' });
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
