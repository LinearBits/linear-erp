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
});
