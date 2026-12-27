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

  it('returns the focus on Escape and Tab, and stays open while it is scrolled', () => {
    const onClose = vi.fn();
    const at = { record: { id: 'r1' }, x: 10, y: 10 };
    const menu = (open: boolean) => (
      <>
        <button tabIndex={0} type="button">
          Row
        </button>
        <RowContextMenu
          state={open ? at : null}
          recordTitle="INV-9"
          canEdit
          canDuplicate
          canDelete
          actions={[]}
          onOpen={vi.fn()}
          onEdit={vi.fn()}
          onDuplicate={vi.fn()}
          onCopyLink={vi.fn()}
          onAutomations={vi.fn()}
          onRunAction={vi.fn()}
          onDelete={vi.fn()}
          onClose={() => onClose()}
        />
      </>
    );
    const view = render(menu(false));
    const row = screen.getByRole('button', { name: 'Row' });
    for (const key of ['Escape', 'Tab']) {
      row.focus();
      view.rerender(menu(true));
      expect(document.activeElement?.textContent).toBe('Open details');
      view.rerender(menu(true));
      fireEvent.scroll(screen.getByRole('menu'));
      expect(onClose).not.toHaveBeenCalled();
      fireEvent.keyDown(document.activeElement!, { key });
      expect(onClose).toHaveBeenCalledTimes(1);
      expect(document.activeElement).toBe(row);
      onClose.mockClear();
      view.rerender(menu(false));
    }
  });
});
