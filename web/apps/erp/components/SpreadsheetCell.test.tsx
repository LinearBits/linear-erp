// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { SpreadsheetCell } from './SpreadsheetCell';

const mocks = vi.hoisted(() => ({
  updateEntity: vi.fn(),
  pushToast: vi.fn(),
  pushUndo: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({
  updateEntity: mocks.updateEntity,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.pushToast }),
}));
vi.mock('@erp/hooks/useErpUndo', () => ({
  useErpUndo: () => ({ pushUndo: mocks.pushUndo, versions: new Map() }),
  useErpUndoActions: () => ({ pushUndo: mocks.pushUndo, versions: new Map() }),
}));

const surface: ErpEntitySurface = {
  id: 'products',
  title: 'Products',
  noun: 'Product',
  entity: 'Product',
  resource: 'products',
  titleField: 'name',
  fields: [{ key: 'name', label: 'Name', type: 'text', required: true }],
};

beforeEach(() => {
  mocks.updateEntity.mockReset();
  mocks.pushToast.mockReset();
  mocks.pushUndo.mockReset();
});

afterEach(cleanup);

describe('SpreadsheetCell', () => {
  it('saves inline edit on Enter with expected updated_at and pushes Undo', async () => {
    mocks.updateEntity.mockResolvedValue({
      id: 'p1',
      name: 'Renamed',
      updated_at: '2026-12-29T02:00:00Z',
    });
    const onSaved = vi.fn();
    render(
      <SpreadsheetCell
        surface={surface}
        field={surface.fields[0]!}
        record={{ id: 'p1', name: 'Old', updated_at: '2026-12-29T01:00:00Z' }}
        mayEdit
        rowsHeld={false}
        onSaved={onSaved}
      >
        <span>Old</span>
      </SpreadsheetCell>,
    );

    fireEvent.doubleClick(screen.getByText('Old'));
    const input = screen.getByRole('textbox', { name: 'Edit Name' });
    fireEvent.change(input, { target: { value: 'Renamed' } });
    fireEvent.keyDown(input, { key: 'Enter' });

    await waitFor(() => expect(mocks.updateEntity).toHaveBeenCalledTimes(1));
    expect(mocks.updateEntity).toHaveBeenCalledWith(
      'Product',
      'p1',
      { name: 'Renamed' },
      '2026-12-29T01:00:00Z',
    );
    expect(onSaved).toHaveBeenCalledTimes(1);
    expect(mocks.pushUndo).toHaveBeenCalledTimes(1);
  });

  it('surfaces 412 conflict toast cleanly', async () => {
    mocks.updateEntity.mockRejectedValue(Object.assign(new Error('stale'), { status: 412 }));
    render(
      <SpreadsheetCell
        surface={surface}
        field={surface.fields[0]!}
        record={{ id: 'p1', name: 'Old', updated_at: '2026-12-29T01:00:00Z' }}
        mayEdit
        rowsHeld={false}
        onSaved={vi.fn()}
      >
        <span>Old</span>
      </SpreadsheetCell>,
    );

    fireEvent.doubleClick(screen.getByText('Old'));
    const input = screen.getByRole('textbox', { name: 'Edit Name' });
    fireEvent.change(input, { target: { value: 'Conflict' } });
    fireEvent.keyDown(input, { key: 'Enter' });

    await waitFor(() =>
      expect(mocks.pushToast).toHaveBeenCalledWith(
        'This record changed elsewhere. Reload and try again.',
        'error',
      ),
    );
  });

  it('renders boolean fields as 1-click toggle switches that persist and push Undo', async () => {
    mocks.updateEntity.mockResolvedValue({
      id: 'p1',
      is_active: false,
      updated_at: '2026-12-29T03:00:00Z',
    });
    const onSaved = vi.fn();
    const boolField = { key: 'is_active', label: 'Active', type: 'boolean' as const };
    render(
      <SpreadsheetCell
        surface={{ ...surface, fields: [boolField] }}
        field={boolField}
        record={{ id: 'p1', is_active: true, updated_at: '2026-12-29T01:00:00Z' }}
        mayEdit
        rowsHeld={false}
        onSaved={onSaved}
      >
        <span>Yes</span>
      </SpreadsheetCell>,
    );

    const toggle = screen.getByRole('switch', { name: 'Toggle Active' });
    expect(toggle.getAttribute('aria-checked')).toBe('true');
    fireEvent.click(toggle);

    await waitFor(() => expect(mocks.updateEntity).toHaveBeenCalledTimes(1));
    expect(mocks.updateEntity).toHaveBeenCalledWith(
      'Product',
      'p1',
      { is_active: false },
      '2026-12-29T01:00:00Z',
    );
    expect(onSaved).toHaveBeenCalledTimes(1);
    expect(mocks.pushUndo).toHaveBeenCalledTimes(1);
  });

  it('follows a saved switch through refresh, undo and redo', async () => {
    const field = { key: 'enabled', label: 'Enabled', type: 'boolean' as const };
    const renderCell = (enabled: boolean, updatedAt?: string) => (
      <SpreadsheetCell
        surface={surface}
        field={field}
        record={{ id: 'p1', name: 'Lamp', enabled, updated_at: updatedAt }}
        mayEdit
        rowsHeld={false}
        onSaved={vi.fn()}
      >
        {enabled ? 'Yes' : 'No'}
      </SpreadsheetCell>
    );
    mocks.updateEntity.mockResolvedValue({ id: 'p1', enabled: true, updated_at: 'v2' });
    const view = render(renderCell(false, 'v1'));
    const toggle = screen.getByRole('switch');
    fireEvent.click(toggle);
    await waitFor(() => expect(mocks.pushUndo).toHaveBeenCalledTimes(1));
    expect(toggle.getAttribute('aria-checked')).toBe('true');
    view.rerender(renderCell(true, 'v2'));
    view.rerender(renderCell(false, 'v3'));
    expect(toggle.getAttribute('aria-checked')).toBe('false');
    view.rerender(renderCell(true, 'v4'));
    expect(toggle.getAttribute('aria-checked')).toBe('true');
  });

  it('isolates switch activation but lets workspace shortcuts through', () => {
    const keyDown = vi.fn();
    render(
      <div onKeyDown={keyDown}>
        <SpreadsheetCell
          surface={surface}
          field={{ key: 'enabled', label: 'Enabled', type: 'boolean' }}
          record={{ id: 'p1', enabled: true }}
          mayEdit
          rowsHeld={false}
          onSaved={vi.fn()}
        >
          Yes
        </SpreadsheetCell>
      </div>,
    );
    const toggle = screen.getByRole('switch');
    fireEvent.keyDown(toggle, { key: 'Enter' });
    fireEvent.keyDown(toggle, { key: ' ' });
    expect(keyDown).not.toHaveBeenCalled();
    fireEvent.keyDown(toggle, { key: 'z', metaKey: true });
    fireEvent.keyDown(toggle, { key: 'z', ctrlKey: true, shiftKey: true });
    expect(keyDown).toHaveBeenCalledTimes(2);
  });

  it('keeps a read-only switch inert without opening the row', () => {
    const open = vi.fn();
    render(
      <div onClick={open}>
        <SpreadsheetCell
          surface={surface}
          field={{ key: 'enabled', label: 'Enabled', type: 'boolean' }}
          record={{ id: 'p1', enabled: true }}
          mayEdit={false}
          rowsHeld={false}
          onSaved={vi.fn()}
        >
          Yes
        </SpreadsheetCell>
      </div>,
    );
    const toggle = screen.getByRole('switch', { checked: true });
    expect(toggle.getAttribute('aria-disabled')).toBe('true');
    fireEvent.click(toggle);
    expect(open).not.toHaveBeenCalled();
    expect(mocks.updateEntity).not.toHaveBeenCalled();
  });

  it('prevents duplicate saves and restores the previous switch state after a failed save', async () => {
    mocks.updateEntity.mockRejectedValue(new Error('Failed'));
    render(
      <SpreadsheetCell
        surface={surface}
        field={{ key: 'enabled', label: 'Enabled', type: 'boolean' }}
        record={{ id: 'p1', enabled: false }}
        mayEdit
        rowsHeld={false}
        onSaved={vi.fn()}
      >
        No
      </SpreadsheetCell>,
    );
    const toggle = screen.getByRole('switch', { checked: false });
    fireEvent.click(toggle);
    expect(toggle.getAttribute('aria-checked')).toBe('true');
    expect(toggle.getAttribute('aria-busy')).toBe('true');
    fireEvent.click(toggle);
    await waitFor(() => expect(toggle.getAttribute('aria-checked')).toBe('false'));
    expect(mocks.updateEntity).toHaveBeenCalledTimes(1);
    expect(mocks.pushUndo).not.toHaveBeenCalled();
  });
});
