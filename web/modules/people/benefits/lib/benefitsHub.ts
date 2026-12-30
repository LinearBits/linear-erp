import type { ErpRecord } from '@erp/kit/entity';
import { isoDayOf, localIsoDay } from '@erp/kit/days';

/**
 * Benefit costs as payroll charges them: each active enrollment's monthly
 * employee and employer cost (the enrollment's own amounts, which the server
 * copies from the plan when an enrollment is made; the plan's for an older
 * enrollment that carries none).
 */

export const PLAN_FIELDS = [
  'id',
  'plan_code',
  'name',
  'plan_type',
  'provider_name',
  'employee_cost',
  'employer_cost',
  'pre_tax',
  'status',
] as const;

export const ENROLLMENT_FIELDS = [
  'id',
  'employee_id',
  'benefit_plan_id',
  'enrollment_date',
  'coverage_level',
  'employee_cost',
  'employer_cost',
  'status',
] as const;

export const COVERAGE_LABELS: Readonly<Record<string, string>> = {
  employee: 'Employee only',
  employee_spouse: 'Employee + spouse',
  employee_children: 'Employee + children',
  family: 'Family',
};

export interface Plan {
  readonly id: string;
  readonly code: string;
  readonly name: string;
  readonly type: string;
  readonly provider: string;
  readonly employeeCost: number;
  readonly employerCost: number;
  readonly preTax: boolean;
  readonly status: string;
}

export interface Enrollment {
  readonly id: string;
  readonly employeeId: string;
  readonly planId: string;
  readonly start?: string | undefined;
  readonly coverage: string;
  readonly employeeCost: number | null;
  readonly employerCost: number | null;
  readonly status: string;
}

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

function amount(value: unknown): number | null {
  if (value === null || value === undefined || value === '') return null;
  const n = Number(value);
  return Number.isFinite(n) && n >= 0 ? n : null;
}

export function toPlan(record: ErpRecord): Plan | null {
  const id = text(record.id);
  if (!id) return null;
  return {
    id,
    code: text(record['plan_code']),
    name: text(record['name']) || 'Untitled plan',
    type: text(record['plan_type']),
    provider: text(record['provider_name']),
    employeeCost: amount(record['employee_cost']) ?? 0,
    employerCost: amount(record['employer_cost']) ?? 0,
    preTax: record['pre_tax'] === true,
    status: text(record['status']) || 'draft',
  };
}

export function toEnrollment(record: ErpRecord): Enrollment | null {
  const id = text(record.id);
  if (!id) return null;
  return {
    id,
    employeeId: text(record['employee_id']),
    planId: text(record['benefit_plan_id']),
    start: isoDayOf(record['enrollment_date']) ?? '',
    coverage: text(record['coverage_level']) || 'employee',
    employeeCost: amount(record['employee_cost']),
    employerCost: amount(record['employer_cost']),
    status: text(record['status']),
  };
}

export interface PlanCost {
  readonly plan: Plan;
  readonly enrolled: number;
  /** Monthly totals across the plan's active enrollments. */
  readonly employeeMonthly: number;
  readonly employerMonthly: number;
  readonly totalMonthly: number;
}

export interface BenefitsSummary {
  readonly plans: readonly PlanCost[];
  readonly activeEnrollments: number;
  readonly scheduled: number;
  /** Distinct employees with at least one active enrollment. */
  readonly employees: number;
  readonly employeeMonthly: number;
  readonly employerMonthly: number;
  readonly totalMonthly: number;
  /** Total monthly cost per covered employee; null with nobody covered. */
  readonly costPerEmployee: number | null;
  readonly employerPerEmployee: number | null;
  readonly byType: readonly { readonly key: string; readonly count: number }[];
  readonly byCoverage: readonly { readonly key: string; readonly count: number }[];
}

function ranked(counts: Map<string, number>) {
  return [...counts.entries()]
    .map(([key, count]) => ({ key, count }))
    .sort((a, b) => b.count - a.count || a.key.localeCompare(b.key));
}

/**
 * Per plan and overall: active enrollments and what they cost each month.
 * Plans with no active enrollment still get a row (unless retired), dearest first.
 */
export function summarizeBenefits(
  plans: readonly Plan[],
  enrollments: readonly Enrollment[],
  today = localIsoDay(),
  includeScheduled = false,
): BenefitsSummary {
  const planById = new Map(plans.map((p) => [p.id, p]));
  const perPlan = new Map<string, { enrolled: number; employee: number; employer: number }>();
  const employees = new Set<string>();
  const byType = new Map<string, number>();
  const byCoverage = new Map<string, number>();
  let employeeMonthly = 0;
  let employerMonthly = 0;
  let activeEnrollments = 0;
  let scheduled = 0;
  for (const e of enrollments) {
    if (e.status !== 'active') continue;
    if (e.start && e.start > today) {
      scheduled += 1;
      if (!includeScheduled) continue;
    }
    const plan = planById.get(e.planId);
    const employee = e.employeeCost ?? plan?.employeeCost ?? 0;
    const employer = e.employerCost ?? plan?.employerCost ?? 0;
    const row = perPlan.get(e.planId) ?? { enrolled: 0, employee: 0, employer: 0 };
    row.enrolled += 1;
    row.employee += employee;
    row.employer += employer;
    perPlan.set(e.planId, row);
    activeEnrollments += 1;
    employeeMonthly += employee;
    employerMonthly += employer;
    if (e.employeeId) employees.add(e.employeeId);
    const type = plan?.type || 'other';
    byType.set(type, (byType.get(type) ?? 0) + 1);
    byCoverage.set(e.coverage, (byCoverage.get(e.coverage) ?? 0) + 1);
  }
  const rows: PlanCost[] = plans
    .filter((plan) => plan.status !== 'retired' || perPlan.has(plan.id))
    .map((plan) => {
      const row = perPlan.get(plan.id) ?? { enrolled: 0, employee: 0, employer: 0 };
      return {
        plan,
        enrolled: row.enrolled,
        employeeMonthly: row.employee,
        employerMonthly: row.employer,
        totalMonthly: row.employee + row.employer,
      };
    })
    .sort(
      (a, b) =>
        b.totalMonthly - a.totalMonthly ||
        b.enrolled - a.enrolled ||
        a.plan.name.localeCompare(b.plan.name),
    );
  const covered = employees.size;
  const total = employeeMonthly + employerMonthly;
  return {
    plans: rows,
    activeEnrollments,
    scheduled,
    employees: covered,
    employeeMonthly,
    employerMonthly,
    totalMonthly: total,
    costPerEmployee: covered > 0 ? total / covered : null,
    employerPerEmployee: covered > 0 ? employerMonthly / covered : null,
    byType: ranked(byType),
    byCoverage: ranked(byCoverage),
  };
}

/** How the cost table reads each sortable column; blanks (no type, nobody enrolled) sort last. */
export const PLAN_COST_READERS: Readonly<
  Record<string, (row: PlanCost) => number | string | null>
> = {
  plan: (row) => row.plan.name,
  type: (row) => row.plan.type || null,
  enrolled: (row) => row.enrolled,
  employee: (row) => row.employeeMonthly,
  employer: (row) => row.employerMonthly,
  total: (row) => row.totalMonthly,
  per: (row) => (row.enrolled > 0 ? row.totalMonthly / row.enrolled : null),
};

/** The cost table's sort choices: a column key, `-` first for descending. */
export const PLAN_COST_SORTS: readonly string[] = Object.keys(PLAN_COST_READERS).flatMap((key) => [
  key,
  `-${key}`,
]);

/** Dearest first: the order `summarizeBenefits` already gives. */
export const DEFAULT_PLAN_COST_SORT = '-total';
