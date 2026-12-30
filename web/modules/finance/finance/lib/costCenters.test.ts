import { describe, expect, it } from 'vitest';
import {
  busyColumns,
  costCenterTree,
  linesWithActivity,
  splitStatement,
  type CostCenterColumn,
  type ProfitLossByCostCenter,
} from './costCenters';
import type { ProfitLoss } from './statements';

function statement(sales: number, cogs: number, rent: number, other = 0): ProfitLoss {
  return {
    revenue: { sales, service_income: 0, other_income: 0 },
    expenses: { salaries: 0, rent, utilities: 0, marketing: 0, depreciation: 0, other },
    total_revenue: sales,
    total_cogs: cogs,
    gross_profit: sales - cogs,
    total_expenses: rent + other,
    net_profit: sales - cogs - rent - other,
    gross_margin: 0,
    net_margin: 0,
    accounts: [],
    date_from: '2026-11-01',
    date_to: '2026-11-30',
  };
}

const column = (
  id: string,
  name: string,
  figures: ProfitLoss,
  more: Partial<CostCenterColumn> = {},
): CostCenterColumn => ({
  cost_center_id: id,
  code: id.toUpperCase(),
  name,
  kind: 'branch',
  active: true,
  statement: figures,
  ...more,
});

const COLUMNS = [
  column('city', 'City', statement(100, 40, 10)),
  column('kiosk', 'Kiosk', statement(50, 20, 0, 5), { parent_id: 'city' }),
  column('idle', 'Idle', statement(0, 0, 0)),
  column('x', 'Loop X', statement(0, 0, 0), { parent_id: 'y' }),
  column('y', 'Loop Y', statement(0, 0, 0), { parent_id: 'x' }),
];
const REPORT: ProfitLossByCostCenter = {
  columns: COLUMNS,
  unassigned: statement(7, 0, 3, -5),
  total: statement(157, 60, 13, 0),
  date_from: '2026-11-01',
  date_to: '2026-11-30',
};

describe('cost center tree', () => {
  const { lines, unmappedDepartments } = costCenterTree(COLUMNS, [
    { id: 'd1', name: 'Counter', cost_center: 'city', budget: 1000 },
    { id: 'd2', name: 'Kiosk team', cost_center: 'Kiosk', budget: '500' },
    { id: 'd3', name: 'Legal', cost_center: 'CC-LEGAL' },
    { id: 'd4', name: 'Finance', cost_center: '' },
  ]);

  it('puts each cost center under its parent and adds the ones below to it', () => {
    expect(lines.map((l) => `${l.depth}:${l.id}`)).toEqual([
      '0:city',
      '1:kiosk',
      '0:idle',
      '0:x',
      '1:y',
    ]);
    expect(lines[0]).toMatchObject({
      own: { revenue: 100, costOfSales: 40, expenses: 10, profit: 50 },
      total: { revenue: 150, costOfSales: 60, expenses: 15, profit: 75 },
      budget: 1500,
      hasParts: true,
    });
    expect(lines[1]).toMatchObject({ budget: 500, hasParts: false });
    expect(unmappedDepartments).toEqual(['Legal']);
  });

  it('keeps activity in currencies with three minor digits', () => {
    const columns = [column('tiny', 'Tiny', statement(0.001, 0, 0))];
    expect(linesWithActivity(costCenterTree(columns, []).lines, 3)).toHaveLength(1);
    expect(busyColumns({ ...REPORT, columns }, 3)).toHaveLength(1);
  });

  it('drops idle cost centers but keeps the parents of busy ones', () => {
    expect(linesWithActivity(lines).map((l) => l.id)).toEqual(['city', 'kiosk']);
  });
});

describe('statement by cost center', () => {
  const busy = busyColumns(REPORT);
  const rows = splitStatement(REPORT, busy);
  const row = (key: string) => rows.find((r) => r.key === key);

  it('adds up to the company on every line', () => {
    expect(busy.map((c) => c.cost_center_id)).toEqual(['city', 'kiosk']);
    expect(row('sales')?.amounts).toEqual([100, 50, 7, 157]);
    expect(row('net-profit')?.amounts).toEqual([50, 25, 9, 84]);
    for (const r of rows) {
      if (r.kind === 'heading') continue;
      const amounts = r.amounts.map((a) => a ?? 0);
      const parts = amounts.slice(0, -1).reduce((sum, a) => sum + a, 0);
      expect(parts, r.key).toBeCloseTo(amounts.at(-1) ?? 0, 6);
    }
  });

  it('shows a line that nets to zero for the company, in its place', () => {
    expect(row('other-expenses')?.amounts).toEqual([0, 5, -5, 0]);
    const keys = rows.map((r) => r.key);
    expect(keys.indexOf('other-expenses')).toBeGreaterThan(keys.indexOf('rent'));
    expect(keys.indexOf('other-expenses')).toBeLessThan(keys.indexOf('total-expenses'));
  });
});
