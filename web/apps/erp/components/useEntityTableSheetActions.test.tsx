/**
 * @vitest-environment happy-dom
 */
import type { ReactNode } from 'react';
import { act, cleanup, render, renderHook, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { defineEntitySurface } from '@linearbits/sdk';
import { ErpApiError } from '@erp-platform/api/http';
import { createEntity, updateEntity } from '@erp-platform/api/client';
import { ErpUndoProvider } from '@erp/hooks/useErpUndo';
import { useEntityTableSheetActions } from './useEntityTableSheetActions';

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  createEntity: vi.fn(),
  updateEntity: vi.fn(),
}));

const surface = defineEntitySurface({
  id: 'orders',
  entity: 'SalesOrder',
  title: 'Orders',
  noun: 'Order',
  resource: 'sales_orders',
  allowCreate: true,
  fields: [{ key: 'name', label: 'Name', type: 'text' }],
});

function setup() {
  const wrapper = ({ children }: { children: ReactNode }) => (
    <MemoryRouter>
      <ErpUndoProvider>{children}</ErpUndoProvider>
    </MemoryRouter>
  );
  const { result } = renderHook(
    () =>
      useEntityTableSheetActions({
        surface,
        prefix: 'entity:SalesOrder:',
        screenModuleId: undefined,
        linkedRecord: null,
        wantsNew: false,
        mayCreate: true,
        setRecordParam: () => undefined,
        clearNewParam: () => undefined,
        invalidateAfterWrite: () => undefined,
      }),
    { wrapper },
  );
  act(() => result.current.openCreate());
  return result;
}

const keysSent = () => vi.mocked(createEntity).mock.calls.map((call) => call[2]);

afterEach(() => {
  cleanup();
  vi.mocked(createEntity).mockReset();
  vi.mocked(updateEntity).mockReset();
});

describe('useEntityTableSheetActions create retries', () => {
  it('resends a create whose answer was lost under the same Idempotency-Key', async () => {
    vi.mocked(createEntity)
      .mockRejectedValueOnce(new ErpApiError('Network error', 0))
      .mockResolvedValueOnce({ id: 'o1', name: 'A' });
    const result = setup();
    await act(() => result.current.save({ name: 'A' }));
    expect(result.current.formError).toBe('Network error');
    await act(() => result.current.save({ name: 'A' }));
    const [first, second] = keysSent();
    expect(first).toEqual(expect.any(String));
    expect(second).toBe(first);
  });

  it('uses a fresh key once the server answered for good or the values changed', async () => {
    vi.mocked(createEntity)
      .mockRejectedValueOnce(new ErpApiError('Name is taken', 422))
      .mockRejectedValueOnce(new ErpApiError('Network error', 0))
      .mockResolvedValue({ id: 'o1' });
    const result = setup();
    await act(() => result.current.save({ name: 'A' }));
    await act(() => result.current.save({ name: 'A' }));
    await act(() => result.current.save({ name: 'B' }));
    const [first, second, third] = keysSent();
    expect(second).not.toBe(first);
    expect(third).not.toBe(second);
  });

  it('starts the next identical record under a new key after a success', async () => {
    vi.mocked(createEntity).mockResolvedValue({ id: 'o1' });
    const result = setup();
    await act(() => result.current.save({ name: 'A' }));
    act(() => result.current.openCreate());
    await act(() => result.current.save({ name: 'A' }));
    const [first, second] = keysSent();
    expect(second).not.toBe(first);
  });
});

describe('useEntityTableSheetActions actions', () => {
  const order = { id: 'o1', name: 'Order 1' };
  const cancel = { id: 'cancel', label: 'Cancel order', reason: true } as const;

  it('previews immediate actions and submits at most once while a request is pending', async () => {
    const result = setup();
    let finish!: () => void;
    const run = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve;
        }),
    );
    const action = { id: 'approve', label: 'Approve', run };
    act(() => result.current.startAction(order, action, true));
    expect(result.current.sheet).toMatchObject({ kind: 'action', action });
    expect(run).not.toHaveBeenCalled();
    await act(async () => {
      const first = result.current.runAction(order, action, {});
      await result.current.runAction(order, action, {});
      expect(run).toHaveBeenCalledTimes(1);
      finish();
      await first;
    });
    expect(result.current.sheet.kind).toBe('closed');
  });

  it('asks before Back drops a typed reason, and starts the next action without it', () => {
    const result = setup();
    act(() => result.current.startAction(order, cancel as never));
    act(() => result.current.setReason('Ordered twice'));
    act(() => result.current.backToRecord(order));
    expect(result.current.sheet).toMatchObject({ kind: 'action' });
    render(<>{result.current.unsaved.prompt}</>);
    expect(screen.getByRole('alertdialog')).toBeTruthy();

    act(() => result.current.startAction(order, cancel as never));
    expect(result.current.reason).toBe('');
    act(() => result.current.backToRecord(order));
    expect(result.current.sheet).toMatchObject({ kind: 'detail' });
  });
});

describe('useEntityTableSheetActions undo', () => {
  const press = (name: string) => act(async () => screen.getByRole('button', { name }).click());

  it('takes back only the version it saved, and says so when someone changed the record since', async () => {
    vi.mocked(updateEntity)
      .mockResolvedValueOnce({ id: 'o1', name: 'B', updated_at: 'v2' })
      .mockResolvedValueOnce({ id: 'o1', name: 'A', updated_at: 'v3' })
      .mockRejectedValueOnce(new ErpApiError('conflict', 412));
    const result = setup();
    act(() =>
      result.current.setSheet({ kind: 'form', record: { id: 'o1', name: 'A', updated_at: 'v1' } }),
    );
    await act(() => result.current.save({ name: 'B' }));
    await press('Undo');
    await press('Redo');
    expect(vi.mocked(updateEntity).mock.calls.map((call) => call.slice(2))).toEqual([
      [{ name: 'B' }, 'v1'],
      [{ name: 'A' }, 'v2'],
      [{ name: 'B' }, 'v3'],
    ]);
    expect(screen.getByRole('alert').textContent).toContain('Someone changed this since');
  });

  it('takes back two edits of the same record one after the other', async () => {
    vi.mocked(updateEntity)
      .mockResolvedValueOnce({ id: 'o2', updated_at: 'w2' })
      .mockResolvedValueOnce({ id: 'o2', updated_at: 'w3' })
      .mockResolvedValueOnce({ id: 'o2', updated_at: 'w4' })
      .mockResolvedValueOnce({ id: 'o2', updated_at: 'w5' });
    const result = setup();
    act(() =>
      result.current.setSheet({ kind: 'form', record: { id: 'o2', name: 'A', updated_at: 'w1' } }),
    );
    await act(() => result.current.save({ name: 'B' }));
    act(() =>
      result.current.setSheet({ kind: 'form', record: { id: 'o2', name: 'B', updated_at: 'w2' } }),
    );
    await act(() => result.current.save({ name: 'C' }));
    for (let i = 0; i < 2; i++) {
      await act(async () => {
        window.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true }));
      });
    }
    expect(
      vi
        .mocked(updateEntity)
        .mock.calls.slice(2)
        .map((call) => call.slice(2)),
    ).toEqual([
      [{ name: 'B' }, 'w3'],
      [{ name: 'A' }, 'w4'],
    ]);
  });
});
