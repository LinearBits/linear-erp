import { describe, expect, it } from 'vitest';
import { shapeReceivables } from './insightsMetrics';

describe('shapeReceivables', () => {
  it('shapes receivables and clamps the collection rate', () => {
    const view = shapeReceivables({
      totalInvoiced: 1000,
      unpaidAmount: 400,
      unpaidCount: 4,
      overdueAmount: 100,
      overdueCount: 1,
      totalPayments: 600,
      collectionRate: 140,
      currency: 'EGP',
    });
    expect(view).toMatchObject({ unpaid: 400, overdue: 100, collectionRate: 100, currency: 'EGP' });
    expect(view.overdueShare).toBeCloseTo(0.25);
    expect(shapeReceivables(null)).toMatchObject({
      unpaid: 0,
      overdueShare: 0,
      currency: undefined,
    });
  });
});
