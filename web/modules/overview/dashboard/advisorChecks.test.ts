import { beforeEach, describe, expect, it, vi } from 'vitest';

const erp = vi.hoisted(() => ({ callErpFunction: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp-platform/api/client', () => erp);

import { ADVISOR_CHECKS, type AdvisorContext } from './advisorChecks';

const ctx: AdvisorContext = {
  today: '2026-11-28',
  currency: 'USD',
  signal: new AbortController().signal,
};

type Params = { filter?: Record<string, unknown>; page?: number; size?: number };

/** A list endpoint over `rows`, answering the page asked for. */
function serve(rowsFor: (entity: string, params: Params) => readonly Record<string, unknown>[]) {
  erp.listEntities.mockImplementation((entity: string, params: Params) => {
    const rows = rowsFor(entity, params);
    const size = params.size ?? 50;
    const start = ((params.page ?? 1) - 1) * size;
    return Promise.resolve({ items: rows.slice(start, start + size), total: rows.length });
  });
}

const run = (id: string) => ADVISOR_CHECKS.find((check) => check.id === id)!.run(ctx);

describe('advisor checks', () => {
  beforeEach(() => {
    erp.listEntities.mockReset();
  });

  it('adds up every approved payroll run, not the first page', async () => {
    const approved = Array.from({ length: 230 }, (_, i) => ({ id: `r${i}`, total_net: 100 }));
    serve((_, params) => (params.filter?.['status'] === 'approved' ? approved : []));
    const findings = await run('payroll');
    expect(findings).toHaveLength(1);
    expect(findings[0]?.title).toBe('230 approved payroll runs are not paid yet');
    expect(findings[0]?.description).toMatch(/^\$23,000\.00 in net pay is approved/);
  });

  it('counts and totals every overdue invoice', async () => {
    const overdue = Array.from({ length: 320 }, (_, i) => ({
      id: `i${i}`,
      due_at: '2026-10-01',
      balance_due: 10,
    }));
    serve(() => overdue);
    const [finding] = await run('overdue-invoices');
    expect(finding).toMatchObject({ count: 320, countLabel: '320' });
    expect(finding?.title).toBe('320 invoices are past due');
    expect(finding?.description).toMatch(/^\$3,200\.00 is still owed/);
    expect(erp.listEntities).toHaveBeenCalledTimes(2);
  });

  it('finds a lapsed contract beyond the first page of active ones', async () => {
    const contracts = [
      ...Array.from({ length: 260 }, (_, i) => ({ id: `ok${i}`, end_date: '2027-06-01' })),
      { id: 'late', contract_number: 'VC-9', end_date: '2026-11-01' },
    ];
    serve(() => contracts);
    const [finding] = await run('vendor-contracts');
    expect(finding).toMatchObject({ id: 'vendor-contracts-lapsed', count: 1, countLabel: '1' });
  });

  it('asks the server only for contracts that have lapsed or end inside the window', async () => {
    serve(() => []);
    await run('vendor-contracts');
    await run('b2b-contracts');
    for (const entity of ['VendorContract', 'B2bContract']) {
      expect(erp.listEntities).toHaveBeenCalledWith(
        entity,
        expect.objectContaining({
          // Today is 28 Nov: the 30-day window ends on 28 Dec, whole day included.
          filter: { status: 'active', end_date: { $lt: '2026-12-29' } },
          sort: 'end_date',
        }),
      );
    }
  });
});
