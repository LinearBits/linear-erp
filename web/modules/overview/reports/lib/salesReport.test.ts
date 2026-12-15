import { describe, expect, it } from 'vitest';
import {
  customWindowProblem,
  fillDaily,
  isReportRange,
  presetWindow,
  shapeSalesReport,
} from './salesReport';

describe('report windows', () => {
  const today = '2026-03-15';

  it('counts presets from today', () => {
    expect(presetWindow('today', today)).toEqual({ from: today, to: today });
    expect(presetWindow('7d', today)).toEqual({ from: '2026-03-09', to: today });
    expect(presetWindow('30d', today)).toEqual({ from: '2026-02-14', to: today });
    expect(presetWindow('this_month', today)).toEqual({ from: '2026-03-01', to: today });
    expect(presetWindow('last_month', today)).toEqual({ from: '2026-02-01', to: '2026-02-28' });
    expect(presetWindow('last_month', '2026-01-10')).toEqual({
      from: '2025-12-01',
      to: '2025-12-31',
    });
    expect(presetWindow('this_year', today)).toEqual({ from: '2026-01-01', to: today });
  });

  it('rejects custom windows the server would refuse', () => {
    expect(customWindowProblem('2026-03-01', '2026-03-15')).toBeNull();
    expect(customWindowProblem('', '2026-03-15')).toMatch(/start/);
    expect(customWindowProblem('2026-03-16', '2026-03-15')).toMatch(/after/);
    expect(customWindowProblem('2025-01-01', '2026-03-15')).toMatch(/366/);
    expect(customWindowProblem('2025-03-15', '2026-03-15')).toBeNull();
    expect(isReportRange('custom')).toBe(true);
    expect(isReportRange('1y')).toBe(false);
  });
});

describe('shapeSalesReport', () => {
  it('fills quiet days and ranks the breakdowns', () => {
    expect(
      fillDaily([{ date: '2026-03-02', net: 5, transactions: 1 }], '2026-03-01', '2026-03-03').map(
        (p) => p.value,
      ),
    ).toEqual([0, 5, 0]);
    const view = shapeSalesReport(
      {
        date_from: '2026-03-01',
        date_to: '2026-03-02',
        timezone: 'Africa/Cairo',
        sales: 100,
        returns: 10,
        net: 90,
        transactions: 4,
        average_sale: 25,
        daily: [{ date: '2026-03-01', net: 90, transactions: 4 }],
        by_cashier: [
          { cashier_id: 'a', cashier_name: 'Ana', net: 20, transactions: 1 },
          { cashier_id: 'b', cashier_name: '', net: 70, transactions: 3 },
        ],
        by_category: [{ category_id: 'c', name: '', revenue: 90, quantity: 6 }],
        by_product: [{ product_id: 'p', name: 'Mug', revenue: 90, quantity: 6 }],
        by_tender: [{ method: 'card', net: 90 }],
      },
      { from: '2026-02-01', to: '2026-03-02' },
    );
    expect(view).toMatchObject({
      from: '2026-03-01',
      to: '2026-03-02',
      days: 2,
      net: 90,
      active: true,
      timezone: 'Africa/Cairo',
    });
    expect(view.cashiers.map((c) => c.name)).toEqual(['Unknown cashier', 'Ana']);
    expect(view.categories[0]?.name).toBe('Uncategorised');
    expect(view.tenders).toEqual([{ method: 'card', label: 'Card', net: 90 }]);
  });

  it('treats an empty answer as an inactive window', () => {
    const view = shapeSalesReport({}, { from: '2026-03-01', to: '2026-03-07' });
    expect(view).toMatchObject({ days: 7, net: 0, active: false });
  });
});
