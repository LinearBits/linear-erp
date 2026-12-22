import { describe, expect, it } from 'vitest';
import { dayRangeLabel } from '@erp/kit/days';
import {
  boundedCount,
  countBySeverity,
  daysFrom,
  lowStockFindings,
  moneyByCurrency,
  overdueInvoiceFindings,
  payrollFindings,
  sortFindings,
  type AdvisorFinding,
} from './advisors';
import { approvalFindings } from './advisorApprovals';
import { contractFindings, subscriptionFindings } from './advisorRenewals';

const TODAY = '2026-11-28';

describe('advisor helpers', () => {
  it('counts whole days between days or timestamps', () => {
    expect(daysFrom('2026-11-20', TODAY)).toBe(8);
    expect(daysFrom('2026-11-28T23:00:00Z', TODAY)).toBe(0);
    expect(daysFrom(TODAY, '2026-12-05')).toBe(7);
    expect(daysFrom(null, TODAY)).toBeNull();
  });

  it('marks a count read from a partial sample', () => {
    expect(boundedCount(12, 12, 50)).toBe('12');
    expect(boundedCount(40, 300, 200)).toBe('40+');
  });

  it('sorts by severity, then by count', () => {
    const f = (id: string, severity: AdvisorFinding['severity'], count: number) =>
      ({ id, severity, count, title: id }) as AdvisorFinding;
    const sorted = sortFindings([
      f('a', 'info', 9),
      f('b', 'critical', 1),
      f('c', 'warning', 3),
      f('d', 'critical', 5),
    ]);
    expect(sorted.map((x) => x.id)).toEqual(['d', 'b', 'c', 'a']);
    expect(countBySeverity(sorted)).toEqual({ critical: 2, warning: 1, info: 1 });
  });
});

describe('lowStockFindings', () => {
  it('is quiet when nothing is low', () => {
    expect(lowStockFindings({ count: 0, items: [] })).toEqual([]);
    expect(lowStockFindings(null)).toEqual([]);
  });

  it('turns critical when an item has nothing on hand, and links each product', () => {
    const [finding] = lowStockFindings({
      count: 7,
      items: [
        { product_id: 'p1', name: 'Beans', variant_name: '1kg', on_hand: 0, threshold: 5 },
        { product_id: 'p2', name: 'Filters', on_hand: 2, threshold: 10 },
      ],
    });
    expect(finding?.severity).toBe('critical');
    expect(finding?.count).toBe(7);
    expect(finding?.samples[0]).toMatchObject({
      label: 'Beans · 1kg',
      to: '/erp/catalog/products?record=p1',
    });
    expect(finding?.link.to).toBe('/erp/inventory/low-stock');
  });

  it('is a warning while every low item still has stock', () => {
    const [finding] = lowStockFindings({
      count: 1,
      items: [{ product_id: 'p2', name: 'Filters', on_hand: 2, threshold: 10 }],
    });
    expect(finding?.severity).toBe('warning');
  });
});

describe('overdueInvoiceFindings', () => {
  it('counts open invoices past their due day with money owed', () => {
    const [finding] = overdueInvoiceFindings(
      {
        total: 3,
        items: [
          {
            id: 'i1',
            invoice_number: 'INV-1',
            customer_name: 'Acme',
            due_at: '2026-11-01',
            balance_due: 100,
          },
          {
            id: 'i2',
            invoice_number: 'INV-2',
            due_at: '2026-11-27T10:00:00Z',
            balance_due: '50.5',
          },
          { id: 'i3', invoice_number: 'INV-3', due_at: '2026-11-10', balance_due: 0 },
        ],
      },
      TODAY,
      'USD',
    );
    expect(finding?.severity).toBe('critical');
    expect(finding?.count).toBe(2);
    expect(finding?.description).toContain('27 days late');
    expect(finding?.samples[0]?.to).toBe('/erp/sales/invoices?record=i1');
    expect(finding?.link.to).toBe('/erp/sales/invoices?sort=due_at');
  });

  it('reports the server total when the read stopped short', () => {
    const items = Array.from({ length: 50 }, (_, i) => ({
      id: `i${i}`,
      due_at: '2026-10-01',
      balance_due: 10,
    }));
    const [finding] = overdueInvoiceFindings({ total: 120, items }, TODAY, 'USD');
    expect(finding?.count).toBe(120);
    expect(finding?.title).toBe('120 invoices are past due');
    expect(finding?.countLabel).toBe('120');
    expect(finding?.description.startsWith('At least')).toBe(true);
  });

  it('ignores invoices due today', () => {
    expect(
      overdueInvoiceFindings(
        { total: 1, items: [{ id: 'x', due_at: TODAY, balance_due: 10 }] },
        TODAY,
        'USD',
      ),
    ).toEqual([]);
  });
});

describe('payrollFindings', () => {
  it('says when a run has paid only some of its employees', () => {
    const findings = payrollFindings(
      {
        calculated: null,
        approved: null,
        failed: null,
        partlyPaid: { items: [{ id: 'r-9', run_number: 'PR-9', total_net: 500 }], total: 1 },
      },
      TODAY,
      'USD',
    );
    expect(findings.map((f) => [f.id, f.severity])).toEqual([['payroll-part-paid', 'critical']]);
    expect(findings[0]?.link.to).toBe('/erp/payroll/runs?status=partially_paid');
  });

  it('says when staff wait for an answer about an advance', () => {
    const findings = payrollFindings(
      {
        calculated: null,
        approved: null,
        failed: null,
        loanRequests: { items: [{ id: 'l-1', kind: 'advance', principal: 250 }], total: 1 },
      },
      TODAY,
      'USD',
    );
    expect(findings.map((f) => f.id)).toEqual(['payroll-loan-requests']);
    expect(findings[0]?.link.to).toBe('/erp/payroll/loans?status=requested');
    expect(findings[0]?.samples[0]).toMatchObject({ label: 'Salary advance', detail: '$250.00' });
  });

  it('flags failed runs, unpaid approved runs past their pay date, and runs to approve', () => {
    const findings = payrollFindings(
      {
        failed: { total: 1, items: [{ id: 'r0', run_number: 'PR-0' }] },
        approved: {
          total: 1,
          items: [{ id: 'r1', run_number: 'PR-1', pay_date: '2026-11-25', total_net: 900 }],
        },
        calculated: { total: 2, items: [{ id: 'r2', pay_date: '2026-11-30' }, { id: 'r3' }] },
      },
      TODAY,
      'USD',
    );
    expect(findings.map((f) => [f.id, f.severity])).toEqual([
      ['payroll-failed', 'critical'],
      ['payroll-unpaid', 'critical'],
      ['payroll-awaiting-approval', 'warning'],
    ]);
    expect(findings[1]?.samples[0]?.detail).toContain('pay date 3 days ago');
    expect(findings[2]?.link.to).toBe('/erp/payroll/runs?status=calculated');
  });

  it('adds up the net pay of every approved run, and says so when some are unread', () => {
    const items = Array.from({ length: 7 }, (_, i) => ({ id: `r${i}`, total_net: 100 }));
    const unpaid = (total: number) =>
      payrollFindings(
        { failed: null, approved: { total, items }, calculated: null },
        TODAY,
        'USD',
      )[0]?.description;
    expect(unpaid(7)).toMatch(/^\$700\.00 in net pay is approved/);
    expect(unpaid(9)).toMatch(/^At least \$700\.00 in net pay is approved/);
  });

  it('skips reads the viewer could not make and empty statuses', () => {
    expect(
      payrollFindings(
        { failed: null, approved: { total: 0, items: [] }, calculated: null },
        TODAY,
        'USD',
      ),
    ).toEqual([]);
  });
});

describe('contractFindings', () => {
  it('splits lapsed and ending-soon active contracts, nearest first', () => {
    const findings = contractFindings(
      'vendor',
      {
        total: 4,
        items: [
          { id: 'c1', contract_number: 'VC-1', end_date: '2026-11-20' },
          { id: 'c2', contract_number: 'VC-2', end_date: '2026-12-20' },
          { id: 'c3', contract_number: 'VC-3', end_date: '2026-12-01' },
          { id: 'c4', contract_number: 'VC-4', end_date: '2027-06-01' },
          { id: 'c5', contract_number: 'VC-5' },
        ],
      },
      TODAY,
    );
    expect(findings.map((f) => f.id)).toEqual([
      'vendor-contracts-lapsed',
      'vendor-contracts-ending',
    ]);
    expect(findings[0]?.samples[0]?.detail).toBe('Ended 8 days ago');
    expect(findings[1]?.samples.map((s) => s.id)).toEqual(['c3', 'c2']);
    expect(findings[1]?.samples[0]?.to).toBe('/erp/purchasing/contracts?record=c3');
  });

  it('counts the lapsed contracts, not the contracts read', () => {
    const items = [
      { id: 'c1', end_date: '2026-11-20' },
      { id: 'c2', end_date: '2026-11-01' },
      ...Array.from({ length: 198 }, (_, i) => ({ id: `ok${i}`, end_date: '2027-06-01' })),
    ];
    const lapsed = (total: number) => contractFindings('vendor', { total, items }, TODAY)[0];
    expect(lapsed(200)).toMatchObject({ count: 2, countLabel: '2' });
    expect(lapsed(450)).toMatchObject({ count: 2, countLabel: '2+' });
  });

  it('links B2B contracts to their own screen', () => {
    const [finding] = contractFindings(
      'customer',
      { total: 1, items: [{ id: 'b1', end_date: '2026-12-02' }] },
      TODAY,
    );
    expect(finding?.area).toBe('Customers');
    expect(finding?.link.to).toBe('/erp/b2b/contracts?status=active');
  });
});

describe('subscriptionFindings', () => {
  it('flags overdue subscriptions and lists renewals within the week', () => {
    const findings = subscriptionFindings(
      {
        overdue: { total: 2, items: [{ id: 's1', subscription_number: 'SUB-1', amount: 20 }] },
        active: {
          total: 3,
          items: [
            { id: 's2', next_billing_date: '2026-12-01', amount: 10 },
            { id: 's3', next_billing_date: '2026-12-30', amount: 10 },
            { id: 's4', next_billing_date: TODAY, amount: 5 },
          ],
        },
      },
      TODAY,
      'USD',
    );
    expect(findings.map((f) => [f.id, f.severity, f.count])).toEqual([
      ['subscriptions-overdue', 'critical', 2],
      ['subscriptions-renewing', 'info', 2],
    ]);
    expect(findings[1]?.samples.map((s) => s.detail)).toEqual(['Bills today', 'Bills in 3 days']);
  });
});

describe('approvalFindings', () => {
  it('is a suggestion while fresh and a warning once the oldest waits too long', () => {
    const fresh = approvalFindings(
      'purchase-orders',
      {
        total: 1,
        items: [{ id: 'po1', order_number: 'PO-1', created_at: '2026-11-27T09:00:00Z', total: 40 }],
      },
      TODAY,
      'USD',
    );
    expect(fresh[0]?.severity).toBe('info');
    expect(fresh[0]?.link.to).toBe('/erp/purchasing/orders?status=submitted');
    const stale = approvalFindings(
      'leave',
      {
        total: 3,
        items: [
          {
            id: 'l1',
            start_date: '2026-12-01',
            end_date: '2026-12-03',
            days: 3,
            created_at: '2026-11-01',
          },
        ],
      },
      TODAY,
      'USD',
    );
    expect(stale[0]?.severity).toBe('warning');
    expect(stale[0]?.samples[0]?.label).toBe(
      `${dayRangeLabel('2026-12-01', '2026-12-03', { year: 'auto' })} · 3 days`,
    );
    expect(stale[0]?.samples[0]?.to).toBe('/erp/hr/leave-requests?record=l1');
    expect(approvalFindings('timesheets', { total: 0, items: [] }, TODAY, 'USD')).toEqual([]);
  });
});

describe('advisor money across currencies', () => {
  it('adds amounts per currency, the workspace currency first', () => {
    const rows = [
      { balance_due: 100, currency: 'EUR' },
      { balance_due: 50 },
      { balance_due: 25, currency: 'usd' },
    ];
    const text = moneyByCurrency(rows, 'balance_due', 'USD');
    const [usd, eur] = text.split(' + ');
    expect(text.split(' + ')).toHaveLength(2);
    expect(usd).toMatch(/75\.00/);
    expect(eur).toMatch(/100\.00/);
    expect(eur).toMatch(/€|EUR/);
  });

  it('never adds a foreign invoice into the workspace currency total', () => {
    const [finding] = overdueInvoiceFindings(
      {
        total: 2,
        items: [
          { id: 'i1', due_at: '2026-11-01', balance_due: 100, currency: 'USD' },
          { id: 'i2', due_at: '2026-11-02', balance_due: 9000, currency: 'JPY' },
        ],
      },
      TODAY,
      'USD',
    );
    expect(finding?.description).not.toMatch(/9,100/);
    expect(finding?.description).toMatch(/100\.00 \+ /);
  });

  it('keeps payroll and subscription totals per currency', () => {
    const [unpaid] = payrollFindings(
      {
        calculated: null,
        failed: null,
        approved: {
          total: 2,
          items: [
            { id: 'r1', total_net: 1000, currency: 'GBP', pay_date: '2026-12-10' },
            { id: 'r2', total_net: 500, currency: 'USD', pay_date: '2026-12-10' },
          ],
        },
      },
      TODAY,
      'USD',
    );
    expect(unpaid?.description).not.toMatch(/1,500/);
    const [renewing] = subscriptionFindings(
      {
        overdue: null,
        active: {
          total: 2,
          items: [
            { id: 's1', amount: 10, currency: 'EUR', next_billing_date: '2026-11-30' },
            { id: 's2', amount: 20, next_billing_date: '2026-12-01' },
          ],
        },
      },
      TODAY,
      'USD',
    );
    expect(renewing?.description).not.toMatch(/30\.00/);
    expect(renewing?.description).toMatch(/20\.00 \+ /);
  });
});
