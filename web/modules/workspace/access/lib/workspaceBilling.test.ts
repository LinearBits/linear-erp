import { describe, expect, it, vi } from 'vitest';
import { listInvoices } from './workspace';

const request = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ erpRequest: request }));

describe('workspace billing invoices', () => {
  it('reads every page, uses the provider balance, and preserves unknown amounts', async () => {
    request.mockReset();
    request.mockResolvedValueOnce({
      data: [
        { id: 'first', currency: 'eur', amount_due: 200, amount_paid: 20, amount_remaining: 15 },
        { id: 'second', currency: 'usd', amount_due: 200, amount_paid: 20 },
      ],
      meta: { total: 3 },
    });
    request.mockResolvedValueOnce({ data: [{ id: 'third', currency: 'usd' }], meta: { total: 3 } });
    const signal = new AbortController().signal;
    const result = await listInvoices(signal);
    expect(result.truncated).toBe(false);
    expect(result.items.map((item) => item.amountRemaining)).toEqual([15, 180, null]);
    expect(result.items[0]?.currency).toBe('EUR');
    expect(request).toHaveBeenLastCalledWith('/api/v1/billing/invoices', {
      query: { page: '2', size: '2' },
      signal,
    });
  });

  it('marks repeated invoices across a changing page as incomplete', async () => {
    request.mockReset();
    request.mockResolvedValue({ data: [{ id: 'one' }], meta: { total: 2 } });
    const result = await listInvoices(new AbortController().signal);
    expect(result.items).toHaveLength(1);
    expect(result.truncated).toBe(true);
  });
});
