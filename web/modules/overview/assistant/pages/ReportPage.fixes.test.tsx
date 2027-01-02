// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ReportAccess, ReportAnswer, ReportResult, ReportSpec } from '../lib/report';

const state = vi.hoisted(() => ({
  epoch: 1,
  access: {
    datasets: [
      {
        key: 'sales',
        title: 'Sales',
        fields: [{ name: 'sale_date', title: 'Sale date' }],
      },
    ],
  } as ReportAccess,
  ask: vi.fn<(path: string, opts: { signal?: AbortSignal }) => Promise<unknown>>(),
  call: vi.fn<(name: string, payload: unknown, signal?: AbortSignal) => Promise<unknown>>(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({ data: state.access, loading: false, error: null, reload: vi.fn() }),
}));
vi.mock('@erp-platform/api/client', () => ({
  erpRequest: (path: string, opts: { signal?: AbortSignal }) => state.ask(path, opts),
  callErpFunction: (name: string, payload: unknown, signal?: AbortSignal) =>
    state.call(name, payload, signal),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCurrency: () => 'USD',
  useErpSession: () => ({ status: 'ready', epoch: state.epoch }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
  ErpPanel: ({ title, children }: { readonly title?: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));
vi.mock('@erp/components/charts/TrendChart', () => ({
  TrendChart: () => null,
}));

import ReportPage from './ReportPage';

const makeResult = (title: string): ReportResult => ({
  dataset: 'sales',
  title,
  columns: [{ key: 'sum_total', title: 'Total', kind: 'money', role: 'measure' }],
  rows: [{ sum_total: 100 }],
  totals: { sum_total: 100 },
  truncated: false,
  notes: [],
  time_zone: 'UTC',
  spec: {
    dataset: 'sales',
    columns: [],
    measures: [{ agg: 'sum', field: 'total' }],
    filters: [],
    limit: 100,
  },
});

const makeAnswer = (title: string): ReportAnswer => ({
  title,
  summary: `${title} summary`,
  report: makeResult(title),
  model: 'claude-opus-5-5',
});

afterEach(() => {
  cleanup();
  state.epoch = 1;
  state.ask.mockReset();
  state.call.mockReset();
});

describe('ReportPage session isolation and refresh abort', () => {
  it('resets state across session.epoch switches and aborts in-flight refresh on new ask', async () => {
    let resolveRefresh!: (val: ReportResult) => void;
    let refreshSignal: AbortSignal | undefined;
    state.ask.mockResolvedValueOnce(makeAnswer('Co A Report'));
    state.call.mockImplementationOnce((_name, _payload, signal) => {
      refreshSignal = signal;
      return new Promise<ReportResult>((resolve) => {
        resolveRefresh = resolve;
      });
    });

    const view = render(<ReportPage />);
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'Sales' } });
    fireEvent.click(screen.getByRole('button', { name: 'Make report' }));
    expect(await screen.findByText('Co A Report')).toBeTruthy();

    // Start refresh, then ask for a new report before refresh settles.
    fireEvent.click(screen.getByRole('button', { name: 'Refresh figures' }));
    await waitFor(() => expect(state.call).toHaveBeenCalledTimes(1));

    state.ask.mockResolvedValueOnce(makeAnswer('Second Report'));
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'Other question' } });
    fireEvent.click(screen.getByRole('button', { name: 'New report' }));
    expect(refreshSignal?.aborted).toBe(true);
    expect(await screen.findByText('Second Report')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Refreshing…' })).toBeNull();

    await act(async () => {
      resolveRefresh(makeResult('Stale Refresh'));
    });
    expect(screen.queryByText('Stale Refresh')).toBeNull();
    expect(screen.getByText('Second Report')).toBeTruthy();

    // Switching workspace epoch clears the current report immediately.
    state.epoch = 2;
    view.rerender(<ReportPage />);
    expect(screen.queryByText('Second Report')).toBeNull();
  });
});
