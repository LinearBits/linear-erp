/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { afterEach, describe, expect, it } from 'vitest';
import { act, cleanup, renderHook } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router-dom';
import { localIsoDay } from '@erp/kit/days';
import { presetWindow } from '../lib/salesReport';
import { useQueryPatch, useReportRange } from './useReportParams';

afterEach(cleanup);

const FILTER_RESET = { account: null, page: null } as const;
const PAGE_RESET = { page: null } as const;

function renderRange(search: string) {
  const wrapper = ({ children }: { children: ReactNode }) => (
    <MemoryRouter initialEntries={[`/reports/transactions${search}`]}>{children}</MemoryRouter>
  );
  return renderHook(() => useReportRange({ onRange: FILTER_RESET, onApply: PAGE_RESET }), {
    wrapper,
  });
}

describe('useReportRange', () => {
  it('reads a preset from the URL and defaults to the last 30 days', () => {
    const today = localIsoDay();
    expect(renderRange('?range=7d').result.current.reportWindow).toEqual(presetWindow('7d', today));
    const fallback = renderRange('?range=fortnight').result.current;
    expect(fallback.range).toBe('30d');
    expect(fallback.reportWindow).toEqual(presetWindow('30d', today));
  });

  it('runs a custom range only when its days are valid', () => {
    expect(
      renderRange('?range=custom&from=2026-11-01&to=2026-11-30').result.current.reportWindow,
    ).toEqual({ from: '2026-11-01', to: '2026-11-30' });
    expect(
      renderRange('?range=custom&from=2026-11-30&to=2026-11-01').result.current.reportWindow,
    ).toBeNull();
  });

  it('clears the reset params on a new range and drops the default from the URL', () => {
    const { result } = renderRange('?range=7d&account=cash&page=3&q=rent');
    act(() => result.current.pickRange('this_month'));
    expect(result.current.params.toString()).toBe('range=this_month&q=rent');
    act(() => result.current.pickRange('30d'));
    expect(result.current.params.toString()).toBe('q=rent');
  });

  it('applies a valid custom draft, clearing only the apply params', () => {
    const { result } = renderRange(
      '?range=custom&from=2026-11-01&to=2026-11-30&account=cash&page=2',
    );
    act(() => result.current.setDraft({ from: '2026-10-01', to: '2026-10-31' }));
    act(() => result.current.applyDraft());
    expect(result.current.params.get('from')).toBe('2026-10-01');
    expect(result.current.params.get('to')).toBe('2026-10-31');
    expect(result.current.params.get('account')).toBe('cash');
    expect(result.current.params.has('page')).toBe(false);

    act(() => result.current.setDraft({ from: '2026-10-31', to: '2026-10-01' }));
    expect(result.current.draftProblem).not.toBeNull();
    act(() => result.current.applyDraft());
    expect(result.current.params.get('from')).toBe('2026-10-01');
  });

  it('fills the custom days with the ones the address brings, keeping them through a preset', () => {
    const wrapper = ({ children }: { children: ReactNode }) => (
      <MemoryRouter initialEntries={['/reports/sales?range=custom&from=2026-11-01&to=2026-11-30']}>
        {children}
      </MemoryRouter>
    );
    const { result } = renderHook(() => ({ range: useReportRange(), navigate: useNavigate() }), {
      wrapper,
    });
    expect(result.current.range.draft).toEqual({ from: '2026-11-01', to: '2026-11-30' });
    act(
      () =>
        void result.current.navigate('/reports/sales?range=custom&from=2026-10-01&to=2026-10-15'),
    );
    expect(result.current.range.draft).toEqual({ from: '2026-10-01', to: '2026-10-15' });
    expect(result.current.range.reportWindow).toEqual({ from: '2026-10-01', to: '2026-10-15' });
    act(() => result.current.range.pickRange('7d'));
    expect(result.current.range.draft).toEqual({ from: '2026-10-01', to: '2026-10-15' });
  });

  it('keeps the same window while other params change', () => {
    const { result } = renderRange('?range=7d');
    const before = result.current.reportWindow;
    act(() => result.current.update({ q: 'rent' }));
    expect(result.current.reportWindow).toBe(before);
  });
});

describe('useQueryPatch', () => {
  it('replaces the entry by default and adds one when asked to push', () => {
    const wrapper = ({ children }: { children: ReactNode }) => (
      <MemoryRouter initialEntries={['/reports/pivot?entity=sales']}>{children}</MemoryRouter>
    );
    const { result } = renderHook(
      () => ({ patch: useQueryPatch()[1], search: useLocation().search, navigate: useNavigate() }),
      { wrapper },
    );
    act(() => result.current.patch({ rows: 'status' }));
    act(() => result.current.patch({ view: 'chart' }, { push: true }));
    expect(result.current.search).toBe('?entity=sales&rows=status&view=chart');
    act(() => void result.current.navigate(-1));
    expect(result.current.search).toBe('?entity=sales&rows=status');
  });
});
