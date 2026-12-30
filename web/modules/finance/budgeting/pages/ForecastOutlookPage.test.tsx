// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { ForecastOutlook } from '../lib/forecastOutlook';

const metrics = { forecasts: 6, mae: 3, rmse: 4, bias: -1, wape: 12, mase: 0.7 };

const trained: ForecastOutlook = {
  model: {
    id: 'm1',
    name: 'Rice demand',
    status: 'trained',
    model_type: 'auto',
    selected_model_type: 'holt_linear',
    period: 'month',
    product_id: 'p1',
    fit_summary: {
      method: 'holt_linear',
      parameters: { alpha: 0.3, beta: 0.1, phi: 0.98 },
      coverage_percent: 80,
      sigma: 4,
      in_sample: metrics,
      replay: metrics,
      profile: { class: 'smooth', adi: 1, cv2: 0.1, zero_share: 0 },
      candidates: [
        { method: 'holt_linear', parameters: {}, replay: metrics, selected: true },
        {
          method: 'exponential_smoothing',
          parameters: {},
          replay: { ...metrics, rmse: 9 },
          selected: false,
        },
      ],
      history: [
        { period_start: '2026-06-01', label: '2026-06', demand: 10, fitted: null },
        { period_start: '2026-07-01', label: '2026-07', demand: 20, fitted: 12 },
        { period_start: '2026-08-01', label: '2026-08', demand: 30, fitted: 24 },
      ],
    },
  },
  periods: [
    {
      period_start: '2026-09-01',
      period_end: '2026-09-30',
      label: '2026-09',
      predicted: 40,
      lower: 30,
      upper: 50,
      actual: 12,
      closed: false,
    },
    {
      period_start: '2026-10-01',
      period_end: '2026-10-31',
      label: '2026-10',
      predicted: 50,
      lower: 35,
      upper: 65,
      actual: null,
      closed: false,
    },
  ],
  tracking: null,
};

const state = vi.hoisted(() => ({
  outlook: null as unknown,
  mayEdit: true,
  call: vi.fn(),
  invalidate: vi.fn(),
  toast: vi.fn(),
  saveBlob: vi.fn<(blob: Blob, name: string) => void>(),
  lastError: null as string | null,
  lastErrorStatus: undefined as number | undefined,
}));

vi.mock('@erp-platform/api/attachments', () => ({ saveBlob: state.saveBlob }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: state.invalidate,
  useErpResource: (key: string | null) => ({
    data: key ? state.outlook : null,
    loading: false,
    error: null,
    lastError: state.lastError,
    lastErrorStatus: state.lastErrorStatus,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: state.call }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => state.mayEdit || !permission.endsWith(':update'),
}));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () => new Map([['p1', 'Basmati rice 5kg']]),
}));
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: state.toast }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    description,
    actions,
    children,
  }: {
    readonly title: string;
    readonly description?: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <p data-testid="scope">{description}</p>
      <div>{actions}</div>
      {children}
    </section>
  ),
  ErpPanel: ({ title, children }: { readonly title?: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import ForecastOutlookPage from './ForecastOutlookPage';

const show = (search = '?id=m1') =>
  render(
    <MemoryRouter initialEntries={[`/erp/budgeting/forecast${search}`]}>
      <ForecastOutlookPage />
    </MemoryRouter>,
  );

beforeEach(() => {
  state.outlook = trained;
  state.mayEdit = true;
  state.call.mockReset().mockResolvedValue({});
  state.invalidate.mockReset();
  state.toast.mockReset();
  state.saveBlob.mockReset();
  state.lastError = null;
  state.lastErrorStatus = undefined;
});

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('ForecastOutlookPage', () => {
  it('shows the forecast, its range, what has sold, and how the method was chosen', () => {
    show();
    expect(screen.getByRole('region', { name: 'Rice demand' })).toBeTruthy();
    expect(screen.getByTestId('scope').textContent).toBe(
      'Basmati rice 5kg · All warehouses · Monthly',
    );
    expect(screen.getByText('Forecast for 2026-09')).toBeTruthy();
    expect(screen.getByText('Likely between 30 and 50')).toBeTruthy();
    expect(screen.getByText('Chosen by replaying the history')).toBeTruthy();
    expect(screen.getByText('12% of demand, on periods held back')).toBeTruthy();
    expect(screen.getByText('Steady')).toBeTruthy();
    expect(screen.getByText('Too early')).toBeTruthy();

    // Every value of the chart is also in a table for screen readers.
    const chart = screen.getByRole('table', { name: 'Demand and forecast per period' });
    expect(within(chart).getAllByRole('row')).toHaveLength(6);
    expect(within(chart).getByRole('row', { name: /2026-10/ }).textContent).toContain('35 to 65');

    const periods = screen.getByRole('region', { name: 'Predicted periods' });
    expect(within(periods).getByText('In progress')).toBeTruthy();
    expect(within(periods).getByText('Ahead')).toBeTruthy();

    const methods = screen.getByRole('region', { name: 'How the method was chosen' });
    expect(within(methods).getByText('Trend')).toBeTruthy();
    expect(within(methods).getByText('Used')).toBeTruthy();
    expect(within(methods).getByText('Exponential smoothing')).toBeTruthy();
  });

  it('retrains, refreshes every forecast read, and reports a refusal', async () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Retrain' }));
    expect(state.call).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Retrain model' }));
    await waitFor(() => expect(state.toast).toHaveBeenCalledWith('Model trained', 'success'));
    expect(state.call).toHaveBeenCalledWith('trainForecastModel', { id: 'm1' });
    expect(state.invalidate).toHaveBeenCalledWith('entity:ForecastModel');
    expect(state.invalidate).toHaveBeenCalledWith('entity:ForecastPrediction');

    state.call.mockRejectedValueOnce(new Error('only trained forecast models can be published'));
    fireEvent.click(screen.getByRole('button', { name: 'Publish' }));
    expect(await screen.findByText('only trained forecast models can be published')).toBeTruthy();
    expect(state.call).toHaveBeenLastCalledWith('publishForecast', { id: 'm1' });
  });

  it('filters closed misses and exports only those periods with their signed errors', async () => {
    state.outlook = {
      ...trained,
      periods: [{ ...trained.periods[0], closed: true, actual: 60 }, trained.periods[1]],
    };
    show();
    const table = within(screen.getByRole('table', { name: 'Predicted periods' }));
    expect(table.getByText('Under by 20')).toBeTruthy();
    expect(table.getByText('Above the range')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Outside range' }));
    expect(table.queryByText('2026-10')).toBeNull();
    fireEvent.click(
      screen.getByRole('button', { name: 'Download visible forecast periods as CSV' }),
    );
    const csv = await state.saveBlob.mock.calls[0]![0].text();
    expect(csv).toContain('2026-09-01,2026-09-30,40,30,50,60,-20,Above the range');
    expect(csv).not.toContain('2026-10-01');
  });

  it('labels the expired horizon and warns before replacing published predictions', () => {
    state.outlook = {
      ...trained,
      model: { ...trained.model, status: 'published' },
      periods: [{ ...trained.periods[0], closed: true }],
    };
    show();
    expect(screen.getByText('Forecast horizon ended')).toBeTruthy();
    expect(screen.queryByText('Forecast for 2026-09')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Retrain' }));
    expect(screen.getByText(/removes this model from replenishment plans/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Keep forecast' }));
    expect(state.call).not.toHaveBeenCalled();
  });

  it('disables stale writes and drops the forecast after access is denied', () => {
    state.lastError = 'Offline';
    const view = show();
    expect(screen.getByRole('button', { name: 'Publish' })).toHaveProperty('disabled', true);
    expect(screen.getByRole('button', { name: 'Retrain' })).toHaveProperty('disabled', true);
    state.lastError = 'Access denied';
    state.lastErrorStatus = 403;
    view.rerender(
      <MemoryRouter initialEntries={['/erp/budgeting/forecast?id=m1']}>
        <ForecastOutlookPage />
      </MemoryRouter>,
    );
    expect(screen.queryByText('Forecast for 2026-09')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Publish' })).toBeNull();
    expect(state.call).not.toHaveBeenCalled();
  });

  it('offers training for a draft and hides the write actions from a viewer', () => {
    state.outlook = {
      model: { id: 'm1', name: 'Rice demand', status: 'draft' },
      periods: [],
      tracking: null,
    };
    const first = show();
    expect(screen.getByText('Not trained yet')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Train' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Publish' })).toBeNull();
    first.unmount();

    state.mayEdit = false;
    show();
    expect(screen.queryByRole('button', { name: 'Train' })).toBeNull();
    expect(screen.getByRole('link', { name: 'Details' }).getAttribute('href')).toBe(
      '/erp/budgeting/forecast-models?record=m1',
    );
  });

  it('asks for a model when the link carries none', () => {
    show('');
    expect(screen.getByText('No forecast model chosen')).toBeTruthy();
    expect(state.call).not.toHaveBeenCalled();
  });
});
