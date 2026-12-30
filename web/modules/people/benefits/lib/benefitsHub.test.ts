import { describe, expect, it } from 'vitest';
import { sortRowsBy } from '@erp/kit/sort';
import {
  DEFAULT_PLAN_COST_SORT,
  PLAN_COST_READERS,
  PLAN_COST_SORTS,
  summarizeBenefits,
  toEnrollment,
  toPlan,
  type Enrollment,
  type Plan,
} from './benefitsHub';

function plan(id: string, extra: Partial<Plan> = {}): Plan {
  return {
    id,
    code: id.toUpperCase(),
    name: id,
    type: 'medical',
    provider: '',
    employeeCost: 50,
    employerCost: 150,
    preTax: false,
    status: 'active',
    ...extra,
  };
}

function enrollment(id: string, extra: Partial<Enrollment> = {}): Enrollment {
  return {
    id,
    employeeId: 'e1',
    planId: 'med',
    coverage: 'employee',
    employeeCost: null,
    employerCost: null,
    status: 'active',
    ...extra,
  };
}

describe('benefits hub', () => {
  it('counts upcoming starts separately until their coverage date', () => {
    const future = toEnrollment({
      id: 'n1',
      employee_id: 'e1',
      benefit_plan_id: 'med',
      status: 'active',
      enrollment_date: '2027-01-01T00:00:00Z',
    })!;
    const now = summarizeBenefits([plan('med')], [future], '2026-12-31');
    expect(now).toMatchObject({ activeEnrollments: 0, scheduled: 1, totalMonthly: 0 });
    expect(summarizeBenefits([plan('med')], [future], '2027-01-01')).toMatchObject({
      activeEnrollments: 1,
      scheduled: 0,
      totalMonthly: 200,
    });
  });

  it('reads plans and enrollments, keeping a blank enrollment cost blank', () => {
    expect(toPlan({ id: 'p', employee_cost: '12.5', pre_tax: true })).toMatchObject({
      employeeCost: 12.5,
      employerCost: 0,
      preTax: true,
      status: 'draft',
    });
    expect(toEnrollment({ id: 'x', employee_cost: null, employer_cost: 0 })).toMatchObject({
      employeeCost: null,
      employerCost: 0,
      coverage: 'employee',
    });
    expect(toPlan({})).toBeNull();
  });

  it('totals monthly cost per plan from enrollments, falling back to the plan', () => {
    const summary = summarizeBenefits(
      [
        plan('med'),
        plan('dental', { type: 'dental', employeeCost: 10, employerCost: 20 }),
        plan('old', { status: 'retired' }),
        plan('new', { status: 'draft' }),
      ],
      [
        enrollment('1', { employeeCost: 40, employerCost: 160 }),
        enrollment('2', { employeeId: 'e2', coverage: 'family' }),
        enrollment('3', { planId: 'dental' }),
        enrollment('4', { employeeId: 'e3', status: 'terminated' }),
      ],
    );
    expect(summary.activeEnrollments).toBe(3);
    expect(summary.employees).toBe(2);
    expect(summary.employeeMonthly).toBe(100);
    expect(summary.employerMonthly).toBe(330);
    expect(summary.totalMonthly).toBe(430);
    expect(summary.costPerEmployee).toBe(215);
    expect(summary.employerPerEmployee).toBe(165);
    expect(summary.plans.map((p) => p.plan.id)).toEqual(['med', 'dental', 'new']);
    expect(summary.plans[0]).toMatchObject({
      enrolled: 2,
      employeeMonthly: 90,
      employerMonthly: 310,
      totalMonthly: 400,
    });
    expect(summary.byType).toEqual([
      { key: 'medical', count: 2 },
      { key: 'dental', count: 1 },
    ]);
    expect(summary.byCoverage).toEqual([
      { key: 'employee', count: 2 },
      { key: 'family', count: 1 },
    ]);
  });

  it('has no per-employee cost with nobody covered', () => {
    const summary = summarizeBenefits([plan('med')], []);
    expect(summary.costPerEmployee).toBeNull();
    expect(summary.plans).toHaveLength(1);
  });

  it('sorts plan rows by a column, blanks last, keeping the summary order on ties', () => {
    const summary = summarizeBenefits(
      [
        plan('dental', { type: 'dental', employeeCost: 10, employerCost: 10 }),
        plan('med'),
        plan('gym', { type: '', employeeCost: 0, employerCost: 0 }),
      ],
      [
        enrollment('a', { planId: 'med' }),
        enrollment('b', { planId: 'dental', employeeId: 'e2' }),
        enrollment('c', { planId: 'dental', employeeId: 'e3' }),
      ],
    );
    const ids = (sort: string) =>
      sortRowsBy(summary.plans, sort, PLAN_COST_READERS).map((row) => row.plan.id);
    expect(PLAN_COST_SORTS).toContain(DEFAULT_PLAN_COST_SORT);
    expect(ids(DEFAULT_PLAN_COST_SORT)).toEqual(summary.plans.map((row) => row.plan.id));
    expect(ids('plan')).toEqual(['dental', 'gym', 'med']);
    expect(ids('-enrolled')).toEqual(['dental', 'med', 'gym']);
    expect(ids('per')).toEqual(['dental', 'med', 'gym']);
    expect(ids('-per')).toEqual(['med', 'dental', 'gym']);
    expect(ids('-type')).toEqual(['med', 'dental', 'gym']);
    expect(ids('unknown')).toEqual(summary.plans.map((row) => row.plan.id));
  });
});
