import { describe, expect, it } from 'vitest';
import { costCenterReport, linesWithActivity } from './costCenters';

const CENTERS = [
  { id: 'ops', code: 'CC-OPS', name: 'Operations' },
  { id: 'store', code: 'CC-ST', name: 'Stores', parent_id: 'ops' },
  { id: 'mkt', code: 'CC-MKT', name: 'Marketing', status: 'inactive' },
  { id: 'x', code: 'X', name: 'Loop X', parent_id: 'y' },
  { id: 'y', code: 'Y', name: 'Loop Y', parent_id: 'x' },
];
const DEPARTMENTS = [
  { id: 'd-ops', name: 'Ops team', cost_center: 'cc-ops', budget: 1000 },
  { id: 'd-store', name: 'Store team', cost_center: 'Stores', budget: 500 },
  { id: 'd-mkt', name: 'Brand', cost_center: 'CC-MKT', budget: '200' },
  { id: 'd-none', name: 'Finance', cost_center: '' },
  { id: 'd-bad', name: 'Legal', cost_center: 'CC-LEGAL' },
];
const EMPLOYEES = [
  { id: 'e1', department_id: 'd-ops' },
  { id: 'e2', department_id: 'd-store' },
  { id: 'e3', department_id: 'd-store' },
  { id: 'e4', department_id: 'd-mkt' },
  { id: 'e5', department_id: 'd-none' },
];
const EXPENSES = [
  { paid_by: 'e1', amount: 100, expense_date: '2026-11-02', status: 'paid' },
  { paid_by: 'e2', amount: 40, expense_date: '2026-11-03', status: 'approved' },
  { paid_by: 'e3', amount: 60, expense_date: '2026-11-04', status: 'paid' },
  { paid_by: 'e4', amount: 25, expense_date: '2026-11-05', status: 'paid' },
  { paid_by: 'e5', amount: 9, expense_date: '2026-11-05', status: 'paid' },
  { paid_by: '', amount: 1, expense_date: '2026-11-05', status: 'paid' },
  { paid_by: 'e1', amount: 999, expense_date: '2026-11-06', status: 'pending' },
  { paid_by: 'e1', amount: 999, expense_date: '2026-10-31', status: 'paid' },
];

describe('cost center spend', () => {
  const report = costCenterReport({
    centers: CENTERS,
    departments: DEPARTMENTS,
    employees: EMPLOYEES,
    expenses: EXPENSES,
    from: '2026-11-01',
    to: '2026-11-30',
  });

  it('attributes expenses through the payer’s department and rolls children up', () => {
    expect(report.lines.map((l) => `${l.depth}:${l.id}`)).toEqual([
      '0:mkt',
      '0:ops',
      '1:store',
      '0:x',
      '1:y',
    ]);
    const ops = report.lines.find((l) => l.id === 'ops')!;
    expect(ops).toMatchObject({
      spend: 100,
      totalSpend: 200,
      budget: 1000,
      totalBudget: 1500,
      headcount: 1,
      departments: 1,
    });
    const store = report.lines.find((l) => l.id === 'store')!;
    expect(store).toMatchObject({ spend: 100, headcount: 2, expenses: 2 });
    expect(report.lines.find((l) => l.id === 'mkt')).toMatchObject({
      spend: 25,
      budget: 200,
      active: false,
    });
  });

  it('reports what reached no center and departments pointing nowhere', () => {
    expect(report.total).toBe(235);
    expect(report.unassigned).toBe(10);
    expect(report.unassignedCount).toBe(2);
    expect(report.unmappedDepartments).toEqual(['Legal']);
  });

  it('drops idle centers but keeps the parents of busy ones', () => {
    const quiet = costCenterReport({
      centers: [...CENTERS, { id: 'idle', code: 'CC-IDLE', name: 'Idle', parent_id: 'ops' }],
      departments: DEPARTMENTS,
      employees: EMPLOYEES,
      expenses: EXPENSES,
      from: '2026-11-01',
      to: '2026-11-30',
    });
    expect(linesWithActivity(quiet.lines).map((l) => l.id)).toEqual(['mkt', 'ops', 'store']);
  });

  it('keeps a parent whose children net to zero', () => {
    const line = (id: string, depth: number, spend: number) => ({
      id,
      code: id,
      name: id,
      depth,
      active: true,
      departments: 0,
      headcount: 0,
      spend,
      budget: 0,
      totalSpend: spend,
      totalBudget: 0,
      expenses: 0,
    });
    const lines = [
      { ...line('parent', 0, 0), totalSpend: 0 },
      line('refund', 1, -50),
      line('spend', 1, 50),
      line('idle', 0, 0),
    ];
    expect(linesWithActivity(lines).map((l) => l.id)).toEqual(['parent', 'refund', 'spend']);
  });
});
