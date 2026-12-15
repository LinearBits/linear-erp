import { describe, expect, it } from 'vitest';
import { PIVOT_ENTITIES } from './pivotCatalog';
import {
  isHubRange,
  pivotPath,
  REPORT_LIBRARY,
  salesReportPath,
  shapeInventoryStats,
  shapePayrollYear,
} from './reportsHub';

describe('reports overview', () => {
  it('links the sales report on the same range', () => {
    expect(salesReportPath('30d')).toBe('/erp/reports/sales');
    expect(salesReportPath('this_month')).toBe('/erp/reports/sales?range=this_month');
    expect(isHubRange('7d')).toBe(true);
    expect(isHubRange('custom')).toBe(false);
  });

  it('opens the pivot builder on an entity it offers', () => {
    expect(pivotPath('sales', 'cashier_name', 'sum:total')).toBe(
      '/erp/reports/pivot?entity=sales&rows=cashier_name&measure=sum%3Atotal',
    );
    expect(pivotPath('invoices', 'status', 'count', 'invoice_date:month')).toContain(
      'cols=invoice_date%3Amonth',
    );
  });

  it('keeps library ids unique', () => {
    expect(new Set(REPORT_LIBRARY.map((r) => r.id)).size).toBe(REPORT_LIBRARY.length);
  });

  it('shapes stock stats and leaves an unvalued stock out', () => {
    expect(
      shapeInventoryStats({
        total_products: 100,
        low_stock_count: 8,
        out_of_stock_count: 2,
        total_value: 5400.5,
        valuation_currency: 'EGP',
      }),
    ).toMatchObject({
      products: 100,
      low: 8,
      out: 2,
      value: 5400.5,
      currency: 'EGP',
      healthyShare: 0.92,
    });
    // Out-of-stock products with a reorder level are in the low count too.
    expect(
      shapeInventoryStats({ total_products: 10, low_stock_count: 3, out_of_stock_count: 3 })
        .healthyShare,
    ).toBeCloseTo(0.7);
    // Without reorder levels nothing is low, but the empty shelves still count.
    expect(
      shapeInventoryStats({ total_products: 10, low_stock_count: 0, out_of_stock_count: 4 })
        .healthyShare,
    ).toBeCloseTo(0.6);
    expect(shapeInventoryStats({ total_value: 9, valuation_incomplete: true }).value).toBeNull();
    expect(shapeInventoryStats(null).healthyShare).toBe(0);
  });

  it('shapes the payroll year', () => {
    const view = shapePayrollYear(
      {
        year: 2026,
        employees: [{}, {}],
        totals: { gross: 1000, net: 800, tax: 150, deductions: 50, employer_contributions: 100 },
      },
      2026,
    );
    expect(view).toMatchObject({
      year: 2026,
      gross: 1000,
      net: 800,
      employees: 2,
      costPerEmployee: 550,
    });
    expect(shapePayrollYear(null, 2026)).toMatchObject({
      year: 2026,
      employees: 0,
      costPerEmployee: 0,
    });
  });
});

describe('overview pivots', () => {
  // The overview deep-links these entity + dimension + measure combinations.
  const links: [string, string, string?][] = [
    ['sales', 'cashier_name', 'total'],
    ['sales', 'payment_method', 'total'],
    ['sales', 'sale_date:month'],
    ['invoices', 'status', 'total'],
    ['invoices', 'customer_name', 'balance_due'],
    ['payments', 'payment_method', 'amount'],
    ['expenses', 'category', 'amount'],
    ['stock-movements', 'movement_type', 'quantity'],
    ['products', 'product_type'],
    ['payroll-runs', 'period_start:month', 'total_net'],
    ['leave', 'status', 'days'],
    ['employees', 'employment_type'],
    // Columns keep apart amounts that do not add up (money in and out, credit notes).
    ['payments', 'direction'],
    ['invoices', 'invoice_type'],
  ];
  it.each(links)('%s by %s exists', (entityId, dimension, measure) => {
    const entity = PIVOT_ENTITIES.find((e) => e.id === entityId);
    expect(entity?.dimensions.map((d) => d.id)).toContain(dimension);
    if (measure) expect(entity?.measures.map((m) => m.field)).toContain(measure);
  });
});
