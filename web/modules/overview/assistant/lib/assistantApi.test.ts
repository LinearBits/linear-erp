import { beforeEach, describe, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({
  request: vi.fn<(path: string, options: unknown) => Promise<unknown>>(),
}));

vi.mock('@erp-platform/api/client', () => ({
  erpRequest: (path: string, options: unknown) => api.request(path, options),
}));

import { askAssistant, fetchAssistantStatus } from './assistant';

beforeEach(() => {
  api.request.mockReset();
});

// The ERP answers in a `{ data }` envelope, and `erpRequest` returns it whole.
describe('the assistant routes', () => {
  it('reads the status out of the envelope', async () => {
    const status = { available: true, topics: [{ name: 'low_stock', title: 'Low stock' }] };
    api.request.mockResolvedValue({ data: status });
    await expect(fetchAssistantStatus()).resolves.toEqual(status);
    expect(api.request.mock.calls[0]?.[0]).toBe('/api/v1/ai/assistant');
  });

  it('reads the answer out of the envelope', async () => {
    const answer = {
      text: 'Customers owe 1,250.50.',
      model: 'm',
      provider: 'anthropic',
      steps: [],
    };
    api.request.mockResolvedValue({ data: answer });
    await expect(
      askAssistant([{ role: 'user', content: 'How much are we owed?' }]),
    ).resolves.toEqual(answer);
    expect(api.request.mock.calls[0]?.[1]).toMatchObject({
      method: 'POST',
      read: true,
      body: { messages: [{ role: 'user', content: 'How much are we owed?' }] },
      // The server works on an answer far longer than a request's default wait.
      timeoutMs: 130_000,
    });
  });
});
