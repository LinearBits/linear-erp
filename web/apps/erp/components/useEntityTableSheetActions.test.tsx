/**
 * @vitest-environment happy-dom
 */
import type { ReactNode } from 'react';
import { act, cleanup, render, renderHook, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { defineEntitySurface } from '@linearbits/sdk';
import { ErpApiError } from '@erp-platform/api/http';
import { createEntity } from '@erp-platform/api/client';
import { useEntityTableSheetActions } from './useEntityTableSheetActions';

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  createEntity: vi.fn(),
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
    <MemoryRouter>{children}</MemoryRouter>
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
