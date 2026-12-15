import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';

const api = vi.hoisted(() => ({
  status: vi.fn<(path: string, options: unknown) => Promise<unknown>>(),
  call: vi.fn<(name: string, payload: unknown, signal?: AbortSignal) => Promise<unknown>>(),
}));

vi.mock('@erp-platform/api/client', () => ({
  erpRequest: (path: string, options: unknown) => api.status(path, options),
  callErpFunction: (name: string, payload: unknown, signal?: AbortSignal) =>
    api.call(name, payload, signal),
}));

import { askForReport, fetchReportAccess, rerunReport } from './report';

const sales = { key: 'sales', title: 'Sales', fields: [] };

beforeEach(() => {
  api.status.mockReset().mockResolvedValue({ available: true, topics: [] });
  api.call.mockReset().mockResolvedValue({ datasets: [sales] });
});

describe('fetchReportAccess', () => {
  const signal = () => new AbortController().signal;

  it('reads the status out of the envelope the ERP answers in', async () => {
    api.status.mockResolvedValue({
      data: { available: false, reason: 'not_configured', topics: [] },
    });
    await expect(fetchReportAccess(signal())).resolves.toEqual({
      reason: 'not_configured',
      datasets: [],
    });
  });

  it('lists what the person may report on', async () => {
    await expect(fetchReportAccess(signal())).resolves.toEqual({ datasets: [sales] });
    expect(api.status.mock.calls[0]?.[0]).toBe('/api/v1/ai/assistant');
    expect(api.call.mock.calls[0]?.slice(0, 2)).toEqual(['listReportDatasets', {}]);
  });

  it('says the server has no Claude key without asking for datasets', async () => {
    api.status.mockResolvedValue({ available: false, reason: 'not_configured', topics: [] });
    await expect(fetchReportAccess(signal())).resolves.toEqual({
      reason: 'not_configured',
      datasets: [],
    });
    expect(api.call).not.toHaveBeenCalled();
  });

  it('treats no access to the assistant topics as no bar to reports', async () => {
    api.status.mockResolvedValue({ available: false, reason: 'no_access', topics: [] });
    await expect(fetchReportAccess(signal())).resolves.toEqual({ datasets: [sales] });
  });

  it('reads a refusal, or an empty list, as nothing to report on', async () => {
    api.call.mockRejectedValue(new ErpApiError('forbidden', 403));
    await expect(fetchReportAccess(signal())).resolves.toEqual({
      reason: 'no_access',
      datasets: [],
    });
    api.call.mockResolvedValue({ datasets: [] });
    await expect(fetchReportAccess(signal())).resolves.toEqual({
      reason: 'no_access',
      datasets: [],
    });
  });

  it('fails when the list could not be read at all', async () => {
    api.call.mockRejectedValue(new ErpApiError('down', 503));
    await expect(fetchReportAccess(signal())).rejects.toThrow('down');
  });
});

describe('asking and rerunning', () => {
  it('sends the report on screen only with a change', async () => {
    api.status.mockResolvedValue({ summary: 'ok', report: null, model: 'm' });
    await askForReport('sales by month', undefined);
    await askForReport('by quarter', { dataset: 'sales' });
    expect(api.status.mock.calls.map((call) => call[1])).toMatchObject([
      { method: 'POST', read: true, timeoutMs: 130_000, body: { question: 'sales by month' } },
      {
        method: 'POST',
        read: true,
        body: { question: 'by quarter', current: { dataset: 'sales' } },
      },
    ]);
    expect(api.status.mock.calls[0]?.[0]).toBe('/api/v1/ai/report');
  });

  it('reads the report out of the envelope the ERP answers in', async () => {
    api.status.mockResolvedValue({ data: { summary: 'ok', report: null, model: 'm' } });
    await expect(askForReport('sales by month', undefined)).resolves.toEqual({
      summary: 'ok',
      report: null,
      model: 'm',
    });
  });

  it('reruns a specification through the ERP function, without the model', async () => {
    api.call.mockResolvedValue({ rows: [] });
    await rerunReport({ dataset: 'sales', limit: 5 });
    expect(api.call.mock.calls[0]?.slice(0, 2)).toEqual([
      'runReport',
      { dataset: 'sales', limit: 5 },
    ]);
    expect(api.status).not.toHaveBeenCalled();
  });
});
