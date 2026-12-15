// @vitest-environment happy-dom
import { act, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { buildBudgetGrid, yearMonths, type GridRow } from './budgetGrid';
import { usePlanWriter, YEAR_KEY } from './usePlanWriter';

const client = vi.hoisted(() => ({
  createEntity: vi.fn<(entity: string, body: unknown) => Promise<unknown>>(),
  updateEntity: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock('@erp-platform/api/client', () => client);
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));

const reload = vi.fn();
const MONTHS = yearMonths(2026);
const JAN = MONTHS[0]!;
const ROW: GridRow = buildBudgetGrid([], 'b1', 2026, ['rent']).rows[0]!;

function render(reloading = false) {
  return renderHook(
    ({ loading, failed = false }: { loading: boolean; failed?: boolean }) =>
      usePlanWriter({
        budgetId: 'b1',
        year: 2026,
        months: MONTHS,
        accountLabel: () => '6100 Rent',
        money: (value) => String(value),
        reloading: loading,
        readFailed: failed,
        reload,
      }),
    { initialProps: { loading: reloading } as { loading: boolean; failed?: boolean } },
  );
}

const settle = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

afterEach(() => {
  client.createEntity.mockReset();
  client.updateEntity.mockReset();
  reload.mockReset();
});

describe('usePlanWriter', () => {
  it('keeps a saved cell busy until the budget lines are read again', async () => {
    client.createEntity.mockResolvedValue({});
    const { result, rerender } = render();

    await act(async () => {
      result.current.writeCell(ROW, JAN, 100);
      await settle();
    });
    expect(client.createEntity).toHaveBeenCalledTimes(1);
    expect(reload).toHaveBeenCalledOnce();
    expect(result.current.isSaving('rent', JAN.key)).toBe(true);

    rerender({ loading: true });
    expect(result.current.isSaving('rent', JAN.key)).toBe(true);
    rerender({ loading: false });
    expect(result.current.isSaving('rent', JAN.key)).toBe(false);
  });

  it('keeps a saved cell busy while the read after it fails, until a read succeeds', async () => {
    client.createEntity.mockResolvedValue({});
    const { result, rerender } = render();

    await act(async () => {
      result.current.writeCell(ROW, JAN, 100);
      await settle();
    });
    rerender({ loading: true });
    rerender({ loading: false, failed: true });
    expect(result.current.isSaving('rent', JAN.key)).toBe(true);

    rerender({ loading: true, failed: true });
    rerender({ loading: false, failed: true });
    expect(result.current.isSaving('rent', JAN.key)).toBe(true);

    rerender({ loading: true });
    rerender({ loading: false });
    expect(result.current.isSaving('rent', JAN.key)).toBe(false);
  });

  it('frees a cell at once when its save fails, so it can be tried again', async () => {
    client.createEntity.mockRejectedValue(new Error('Over the limit'));
    const { result } = render();

    await act(async () => {
      result.current.writeCell(ROW, JAN, 100);
      await settle();
    });
    expect(result.current.isSaving('rent', JAN.key)).toBe(false);
    expect(result.current.error).toBe('Over the limit');
    expect(reload).not.toHaveBeenCalled();
  });

  it('restarts a read already under way, and stays busy until that read ends', async () => {
    client.createEntity.mockResolvedValue({});
    const { result, rerender } = render(true);

    await act(async () => {
      result.current.writeCell(ROW, JAN, 100);
      await settle();
    });
    expect(reload).toHaveBeenCalledOnce();
    expect(result.current.isSaving('rent', JAN.key)).toBe(true);

    rerender({ loading: false });
    expect(result.current.isSaving('rent', JAN.key)).toBe(false);
  });

  it('keeps the yearly total busy while its spread is saved and read back', async () => {
    let finish: () => void = () => undefined;
    client.createEntity.mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = () => resolve({});
        }),
    );
    const { result, rerender } = render();

    act(() => result.current.spreadRow(ROW, 1200));
    expect(result.current.isSaving('rent', YEAR_KEY)).toBe(true);

    client.createEntity.mockResolvedValue({});
    await act(async () => {
      finish();
      await settle();
    });
    expect(client.createEntity).toHaveBeenCalledTimes(12);
    expect(result.current.isSaving('rent', YEAR_KEY)).toBe(true);

    rerender({ loading: true });
    rerender({ loading: false });
    expect(result.current.isSaving('rent', YEAR_KEY)).toBe(false);
  });
});
