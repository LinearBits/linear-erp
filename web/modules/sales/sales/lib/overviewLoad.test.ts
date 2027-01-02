import { afterEach, describe, expect, it, vi } from 'vitest';
import { setCompanyTimeZone } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { sumOf } from './overview';
import { loadBilled, loadPreviousInvoices, loadQuotations } from './overviewLoad';

vi.mock('@erp-platform/api/client', () => ({ listEntities: vi.fn() }));

const read = vi.mocked(listEntities);

/** Answers the paged read with `rows`, the paid count with `paid`, and the latest list with none. */
function serve(rows: readonly ErpRecord[], paid: number) {
  read.mockImplementation(async (_entity, params) => {
    const page = { page: 1, size: params?.size ?? 0, hasMore: false };
    if (params?.size === 1) return { ...page, items: [], total: paid };
    if (params?.page === undefined) return { ...page, items: [], total: 0 };
    return { ...page, items: rows, total: rows.length };
  });
}

const boundOf = () => {
  const paged = read.mock.calls.find(([, params]) => params?.page !== undefined);
  return paged?.[1]?.filter?.['invoice_date'];
};

afterEach(() => {
  setCompanyTimeZone(undefined);
  read.mockReset();
});

describe('loadBilled', () => {
  const signal = new AbortController().signal;

  it('bounds prior-period invoice reads separately and requests currency', async () => {
    setCompanyTimeZone('America/Bogota');
    serve([{ id: 'p1', currency: 'EUR', invoice_date: '2026-11-01', total: 25 }], 0);
    const previous = await loadPreviousInvoices('2026-11-01', '2026-11-30', signal);
    expect(boundOf()).toEqual({
      $gte: '2026-11-01T00:00:00.000Z',
      $lt: '2026-12-01T05:00:00.000Z',
    });
    expect(read.mock.calls[0]?.[1]?.fields).toContain('currency');
    expect(previous.rows).toHaveLength(1);
    expect(read).toHaveBeenCalledTimes(1);
  });

  it("reads from the company's midnight east of UTC, so the first day's early till sales count", async () => {
    setCompanyTimeZone('Europe/Istanbul');
    serve(
      [
        { id: 'typed', invoice_date: '2026-12-01T00:00:00Z', total: 10, status: 'sent' },
        { id: 'till', invoice_date: '2026-11-30T22:30:00Z', total: 20, status: 'paid' },
      ],
      1,
    );
    const billed = await loadBilled('2026-12-01', signal, '2026-12-07');
    expect(boundOf()).toEqual({ $gte: '2026-11-30T21:00:00.000Z' });
    expect(billed.rows.map((row) => row.id)).toEqual(['typed', 'till']);
    expect(billed).toMatchObject({ total: 2, paid: 1, capped: false });
    expect(sumOf(billed.rows)).toBe(30);
  });

  it('reads from UTC midnight west of UTC, and drops the till sales of the evening before', async () => {
    setCompanyTimeZone('America/Bogota');
    serve(
      [
        { id: 'tonight', invoice_date: '2026-12-08T01:00:00Z', total: 50, status: 'paid' },
        { id: 'typed', invoice_date: '2026-12-01T00:00:00Z', total: 10, status: 'sent' },
        { id: 'bare', invoice_date: '2026-12-01', total: 5, status: 'sent' },
        { id: 'before', invoice_date: '2026-12-01T01:00:00Z', total: 99, status: 'paid' },
      ],
      2,
    );
    const billed = await loadBilled('2026-12-01', signal, '2026-12-07');
    expect(boundOf()).toEqual({ $gte: '2026-12-01T00:00:00.000Z' });
    expect(billed.rows.map((row) => row.id)).toEqual(['tonight', 'typed', 'bare']);
    expect(billed).toMatchObject({ total: 3, paid: 1, capped: false });
    expect(sumOf(billed.rows)).toBe(65);
  });

  it('leaves out an invoice dated after the window, as the trend does', async () => {
    setCompanyTimeZone('Europe/Istanbul');
    serve(
      [
        { id: 'later', invoice_date: '2026-12-09T00:00:00Z', total: 7, status: 'sent' },
        { id: 'today', invoice_date: '2026-12-07', total: 3, status: 'sent' },
      ],
      0,
    );
    const billed = await loadBilled('2026-12-01', signal, '2026-12-07');
    expect(billed.rows.map((row) => row.id)).toEqual(['today']);
    expect(billed.total).toBe(1);
  });
});

it('counts quoted, won and lost quotations together without including drafts', async () => {
  const signal = new AbortController().signal;
  read.mockImplementation(async (_entity, params) => ({
    page: 1,
    size: params?.size ?? 0,
    items: [],
    hasMore: false,
    total: params?.groupBy ? 20 : 0,
    groupCounts: params?.groupBy
      ? { sent: 3, converted: 4, accepted: 1, rejected: 2, expired: 1, draft: 9 }
      : undefined,
  }));
  expect(await loadQuotations('2026-12-01', signal)).toMatchObject({ quoted: 11, won: 5, lost: 3 });
  expect(read).toHaveBeenCalledTimes(3);
  expect(read).toHaveBeenCalledWith(
    'Quotation',
    expect.objectContaining({
      groupBy: 'status',
      filter: { created_at: { $gte: expect.any(String) } },
      signal,
    }),
  );
});
