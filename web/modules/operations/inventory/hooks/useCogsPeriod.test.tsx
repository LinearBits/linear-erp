// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, renderHook } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { localIsoDay } from '@erp/kit/days';
import { useCogsPeriod } from './useCogsPeriod';

afterEach(cleanup);

function periodAt(url: string) {
  return renderHook(() => ({ ...useCogsPeriod(), search: useLocation().search }), {
    wrapper: ({ children }: { readonly children: ReactNode }) => (
      <MemoryRouter initialEntries={[url]}>{children}</MemoryRouter>
    ),
  });
}

describe('the cost of goods sold period', () => {
  it('keeps a cleared To date cleared after Apply', async () => {
    const { result } = periodAt('/cogs?range=custom&from=2026-11-01&to=2026-11-30');
    const apply = () => act(async () => result.current.setRange('custom'));
    act(() => result.current.setDraft((d) => ({ ...d, to: '' })));
    await apply();
    expect(result.current.search).toBe('?range=custom&from=2026-11-01');
    expect(result.current.period).toEqual({ from: '2026-11-01', to: '' });
    expect(result.current.draft).toEqual({ from: '2026-11-01', to: '' });
    await apply();
    expect(result.current.search).toBe('?range=custom&from=2026-11-01');
  });

  it('opens a custom period on the dates of the address, an open end included', () => {
    const { result } = periodAt('/cogs?range=custom&from=2026-11-01');
    expect(result.current.draft).toEqual({ from: '2026-11-01', to: '' });
  });

  it('starts the first custom period on the preset window, up to today', async () => {
    const today = localIsoDay();
    const { result } = periodAt('/cogs');
    const window = result.current.period;
    expect(result.current.draft).toEqual({ from: window.from, to: today });
    await act(async () => result.current.setRange('custom'));
    expect(result.current.search).toBe(`?range=custom&from=${window.from}&to=${today}`);
    expect(result.current.draft).toEqual({ from: window.from, to: today });
  });
});
