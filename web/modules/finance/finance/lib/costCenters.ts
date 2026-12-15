/**
 * Spend by cost center. Postings carry no cost center, so spend is attributed
 * through the organisation: a department names its cost center (by code or
 * name), and an approved or paid expense counts toward the department of the
 * employee who paid it. Department budgets add up the same way; a center's
 * totals include the centers under it.
 */

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');
const num = (value: unknown): number => {
  const n = typeof value === 'number' ? value : Number(value);
  return Number.isFinite(n) ? n : 0;
};

type Row = Readonly<Record<string, unknown>>;

interface CostCenterLine {
  readonly id: string;
  readonly code: string;
  readonly name: string;
  readonly depth: number;
  readonly active: boolean;
  readonly departments: number;
  readonly headcount: number;
  /** This center's own departments. */
  readonly spend: number;
  readonly budget: number;
  /** Including the centers under it. */
  readonly totalSpend: number;
  readonly totalBudget: number;
  readonly expenses: number;
}

interface CostCenterReport {
  readonly lines: readonly CostCenterLine[];
  /** Spend that reached no cost center (no payer, no department, or an unmapped department). */
  readonly unassigned: number;
  readonly unassignedCount: number;
  readonly total: number;
  /** Departments whose cost center matches none. */
  readonly unmappedDepartments: readonly string[];
}

export function costCenterReport(input: {
  readonly centers: readonly Row[];
  readonly departments: readonly Row[];
  readonly employees: readonly Row[];
  readonly expenses: readonly Row[];
  readonly from: string;
  readonly to: string;
}): CostCenterReport {
  const centers = input.centers
    .filter((c) => typeof c['id'] === 'string')
    .map((c) => ({
      id: String(c['id']),
      code: text(c['code']),
      name: text(c['name']) || text(c['code']) || 'Unnamed center',
      parentId: text(c['parent_id']),
      active: text(c['status']).toLowerCase() !== 'inactive',
    }));
  const byKey = new Map<string, string>();
  for (const c of centers) {
    if (c.code) byKey.set(c.code.toLowerCase(), c.id);
  }
  for (const c of centers) {
    if (!byKey.has(c.name.toLowerCase())) byKey.set(c.name.toLowerCase(), c.id);
  }

  const deptCenter = new Map<string, string>();
  const own = new Map<
    string,
    { departments: number; headcount: number; spend: number; budget: number; expenses: number }
  >();
  const bucket = (id: string) => {
    let b = own.get(id);
    if (!b) own.set(id, (b = { departments: 0, headcount: 0, spend: 0, budget: 0, expenses: 0 }));
    return b;
  };
  const unmapped: string[] = [];
  for (const d of input.departments) {
    if (typeof d['id'] !== 'string') continue;
    const key = text(d['cost_center']).toLowerCase();
    const centerId = key ? byKey.get(key) : undefined;
    if (!centerId) {
      if (key) unmapped.push(text(d['name']) || String(d['id']));
      continue;
    }
    deptCenter.set(String(d['id']), centerId);
    const b = bucket(centerId);
    b.departments += 1;
    b.budget += num(d['budget']);
  }

  const employeeCenter = new Map<string, string>();
  for (const e of input.employees) {
    if (typeof e['id'] !== 'string') continue;
    const centerId = deptCenter.get(text(e['department_id']));
    if (!centerId) continue;
    employeeCenter.set(String(e['id']), centerId);
    bucket(centerId).headcount += 1;
  }

  let unassigned = 0;
  let unassignedCount = 0;
  let total = 0;
  for (const x of input.expenses) {
    const status = text(x['status']).toLowerCase();
    if (status !== 'approved' && status !== 'paid') continue;
    const day = text(x['expense_date']).slice(0, 10);
    if (!day || day < input.from || day > input.to) continue;
    const amount = num(x['amount']);
    total += amount;
    const centerId = employeeCenter.get(text(x['paid_by']));
    if (!centerId) {
      unassigned += amount;
      unassignedCount += 1;
      continue;
    }
    const b = bucket(centerId);
    b.spend += amount;
    b.expenses += 1;
  }

  const ids = new Set(centers.map((c) => c.id));
  const children = new Map<string, typeof centers>();
  for (const c of centers) {
    const parent = c.parentId && ids.has(c.parentId) && c.parentId !== c.id ? c.parentId : '';
    children.set(parent, [...(children.get(parent) ?? []), c]);
  }
  const lines: CostCenterLine[] = [];
  const seen = new Set<string>();
  const walk = (c: (typeof centers)[number], depth: number): { spend: number; budget: number } => {
    seen.add(c.id);
    const b = own.get(c.id) ?? { departments: 0, headcount: 0, spend: 0, budget: 0, expenses: 0 };
    const index = lines.length;
    lines.push({
      id: c.id,
      code: c.code,
      name: c.name,
      depth,
      active: c.active,
      departments: b.departments,
      headcount: b.headcount,
      spend: b.spend,
      budget: b.budget,
      totalSpend: b.spend,
      totalBudget: b.budget,
      expenses: b.expenses,
    });
    let spend = b.spend;
    let budget = b.budget;
    const kids = (children.get(c.id) ?? []).sort((a, z) =>
      (a.code || a.name).localeCompare(z.code || z.name, undefined, { numeric: true }),
    );
    for (const kid of kids) {
      if (seen.has(kid.id)) continue;
      const sub = walk(kid, depth + 1);
      spend += sub.spend;
      budget += sub.budget;
    }
    lines[index] = { ...(lines[index] as CostCenterLine), totalSpend: spend, totalBudget: budget };
    return { spend, budget };
  };
  const roots = (children.get('') ?? []).sort((a, z) =>
    (a.code || a.name).localeCompare(z.code || z.name, undefined, { numeric: true }),
  );
  for (const root of roots) walk(root, 0);
  // Centers caught in a parent loop are listed at the top level.
  for (const c of centers) if (!seen.has(c.id)) walk(c, 0);

  return { lines, unassigned, unassignedCount, total, unmappedDepartments: unmapped };
}

/**
 * The lines with spend or a budget of their own or below them (lines are in
 * tree order), so every kept line's parents are kept too and the tree stays
 * whole, even where refunds net a parent's total to zero.
 */
export function linesWithActivity(lines: readonly CostCenterLine[]): readonly CostCenterLine[] {
  const busy = (line: CostCenterLine) => line.spend !== 0 || line.budget !== 0;
  return lines.filter((line, i) => {
    for (let j = i; j < lines.length; j += 1) {
      const next = lines[j] as CostCenterLine;
      if (j > i && next.depth <= line.depth) break;
      if (busy(next)) return true;
    }
    return false;
  });
}
