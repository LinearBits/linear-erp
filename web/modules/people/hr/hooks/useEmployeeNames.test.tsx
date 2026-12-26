// @vitest-environment happy-dom
import { act, cleanup, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  invalidateErpResources,
  resetErpResourcesForTests,
} from '@erp-platform/api/useErpResource';
import { loadEmployeeNames } from '../lib/data';
import { useEmployeeNames } from './useEmployeeNames';

vi.mock('../lib/data', () => ({ loadEmployeeNames: vi.fn() }));

const loadNames = vi.mocked(loadEmployeeNames);

beforeEach(() => {
  resetErpResourcesForTests();
  loadNames.mockReset();
});

afterEach(cleanup);

describe('HR employee names', () => {
  it('keeps current staff names while looking up former staff and missing records', async () => {
    loadNames.mockResolvedValue(new Map([['former', 'Former colleague']]));
    const { result } = renderHook(() =>
      useEmployeeNames(
        [{ id: 'current', name: 'Current colleague' }],
        ['former', 'current', '', 'missing', 'former'],
      ),
    );
    expect(result.current.nameOf('current')).toBe('Current colleague');
    expect(result.current.nameOf('former')).toBe('Former employee');
    await waitFor(() => expect(result.current.nameOf('former')).toBe('Former colleague'));
    expect(loadNames).toHaveBeenCalledOnce();
    expect(loadNames).toHaveBeenCalledWith(['former', 'missing'], expect.any(AbortSignal));
    expect(result.current.nameOf('missing')).toBe('Former employee');
    expect(result.current.missingIds).toEqual(['former', 'missing']);
  });

  it('shares reads across HR screens and refreshes names after an Employee save', async () => {
    loadNames.mockResolvedValue(new Map([['former', 'Original name']]));
    const first = renderHook(() => useEmployeeNames([], ['former', 'former']));
    const second = renderHook(() => useEmployeeNames([], ['former']));
    await waitFor(() => expect(first.result.current.nameOf('former')).toBe('Original name'));
    expect(second.result.current.nameOf('former')).toBe('Original name');
    expect(loadNames).toHaveBeenCalledOnce();
    loadNames.mockResolvedValue(new Map([['former', 'Updated name']]));
    act(() => invalidateErpResources('entity:Employee:'));
    await waitFor(() => expect(first.result.current.nameOf('former')).toBe('Updated name'));
    expect(second.result.current.nameOf('former')).toBe('Updated name');
    expect(loadNames).toHaveBeenCalledTimes(2);
  });

  it('waits for an enabled lookup and favors staff data that arrives later', async () => {
    loadNames.mockResolvedValue(new Map([['employee', 'Older name']]));
    const initialProps: { enabled: boolean; people: { id: string; name: string }[] } = {
      enabled: false,
      people: [],
    };
    const { result, rerender } = renderHook(
      ({ enabled, people }) => useEmployeeNames(people, ['employee'], enabled),
      { initialProps },
    );
    expect(loadNames).not.toHaveBeenCalled();
    rerender({ enabled: true, people: [] });
    await waitFor(() => expect(result.current.nameOf('employee')).toBe('Older name'));
    rerender({ enabled: true, people: [{ id: 'employee', name: 'Current name' }] });
    expect(result.current.nameOf('employee')).toBe('Current name');
    expect(result.current.missingIds).toEqual([]);
    expect(loadNames).toHaveBeenCalledOnce();
  });

  it('keeps known staff usable when former employee lookup fails', async () => {
    loadNames.mockRejectedValue(new Error('Unavailable'));
    const { result } = renderHook(() =>
      useEmployeeNames([{ id: 'current', name: 'Current colleague' }], ['former']),
    );
    await waitFor(() => expect(loadNames).toHaveBeenCalledOnce());
    expect(result.current.nameOf('current')).toBe('Current colleague');
    expect(result.current.nameOf('former')).toBe('Former employee');
  });
});
