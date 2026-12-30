import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ list: vi.fn() }));

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  erpRequest: vi.fn(),
  listEntities: mocks.list,
}));

import { fetchActivity, fetchLifetimeValue } from './customerApi';

type Query = { readonly filter: Record<string, unknown> };
const page = (items: Record<string, unknown>[]) => ({ items, total: items.length });

afterEach(() => {
  vi.clearAllMocks();
});

it('keeps every loaded activity row when the merged sources exceed 60', async () => {
  mocks.list.mockImplementation((entity: string) =>
    Promise.resolve(
      page(
        Array.from({ length: 15 }, (_, index) => ({
          id: `${entity}-${index}`,
          order_date: '2026-11-01',
        })),
      ),
    ),
  );
  const sources = Array.from({ length: 5 }, (_, index) => ({
    kind: 'order' as const,
    entity: `Order${index}`,
    fields: ['id', 'order_date'],
    sort: '-order_date',
    filter: { customer_id: 'c1' },
  }));
  const activity = await fetchActivity('c1', sources);
  expect(activity.events).toHaveLength(75);
});

describe('fetchLifetimeValue', () => {
  it('counts every issued credit note, part applied or overdue too', async () => {
    mocks.list.mockImplementation((entity: string, query: Query) => {
      if (entity !== 'Invoice') return Promise.resolve(page([]));
      return Promise.resolve(
        query.filter['invoice_type'] === 'credit_note'
          ? page([{ id: 'cn1', total: 40, status: 'partially_paid' }])
          : page([{ id: 'i1', total: 100, invoice_date: '2026-11-01' }]),
      );
    });
    const value = await fetchLifetimeValue('c1', {
      invoices: true,
      sales: false,
      returns: false,
      currency: 'USD',
    });
    const creditNotes = mocks.list.mock.calls.find(
      ([, query]) => (query as Query).filter['invoice_type'] === 'credit_note',
    )?.[1] as Query;
    expect(creditNotes.filter['status']).toEqual({
      $in: ['sent', 'partially_paid', 'paid', 'overdue'],
    });
    expect(value).toMatchObject({ gross: 100, refunds: 40, net: 60, sampled: false });
  });

  it('reads what converts each invoice to the company currency', async () => {
    mocks.list.mockResolvedValue(
      page([{ id: 'i1', total: 1000, currency: 'USD', exchange_rate: 0.307 }]),
    );
    const value = await fetchLifetimeValue('c1', {
      invoices: true,
      sales: false,
      returns: false,
      currency: 'KWD',
    });
    for (const [, query] of mocks.list.mock.calls) {
      expect((query as { fields: string[] }).fields).toEqual(
        expect.arrayContaining(['currency', 'exchange_rate']),
      );
    }
    // The same row read back as a credit note nets the invoice to nothing.
    expect(value).toMatchObject({ gross: 307, refunds: 307, net: 0, unconverted: [] });
  });
});
