/**
 * The profit and loss split by cost center (`getProfitLossByCostCenter`): the
 * cost centers as a tree with what each earned and cost, and the statement
 * with a column for each. What names no cost center is in a column of its own,
 * so every line adds up to the company's profit and loss.
 */
import { PROFIT_LOSS_ORDER, profitLossLines, type StatementLine } from './statementLines';
import { num, type ProfitLoss } from './statements';

export interface CostCenterColumn {
  readonly cost_center_id: string;
  readonly code: string;
  readonly name: string;
  readonly kind: string;
  readonly parent_id?: string | undefined;
  readonly active: boolean;
  readonly statement: ProfitLoss;
}

export interface ProfitLossByCostCenter {
  readonly columns: readonly CostCenterColumn[] | null;
  readonly unassigned: ProfitLoss;
  readonly total: ProfitLoss;
  readonly date_from: string;
  readonly date_to: string;
}

type Row = Readonly<Record<string, unknown>>;

/** What a cost center earned and cost. */
export interface CostCenterFigures {
  readonly revenue: number;
  readonly costOfSales: number;
  readonly expenses: number;
  readonly profit: number;
}

export interface CostCenterLine {
  readonly id: string;
  readonly code: string;
  readonly name: string;
  readonly kind: string;
  readonly depth: number;
  readonly active: boolean;
  /** Booked to this cost center itself. */
  readonly own: CostCenterFigures;
  /** Including the cost centers under it. */
  readonly total: CostCenterFigures;
  /** The annual budgets of its departments, and of those under it. */
  readonly budget: number;
  readonly ownBudget: number;
  readonly hasParts: boolean;
}

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');
const NOTHING: CostCenterFigures = { revenue: 0, costOfSales: 0, expenses: 0, profit: 0 };

export function figuresOf(statement: ProfitLoss): CostCenterFigures {
  return {
    revenue: num(statement.total_revenue),
    costOfSales: num(statement.total_cogs),
    expenses: num(statement.total_expenses),
    profit: num(statement.net_profit),
  };
}

const add = (a: CostCenterFigures, b: CostCenterFigures): CostCenterFigures => ({
  revenue: a.revenue + b.revenue,
  costOfSales: a.costOfSales + b.costOfSales,
  expenses: a.expenses + b.expenses,
  profit: a.profit + b.profit,
});

const moves = (f: CostCenterFigures, decimals: number) => {
  const halfUnit = 0.5 / 10 ** decimals;
  return [f.revenue, f.costOfSales, f.expenses, f.profit].some(
    (value) => Math.abs(value) >= halfUnit,
  );
};

/** Annual department budgets by cost center: a department names its own by code or name. */
function departmentBudgets(
  columns: readonly CostCenterColumn[],
  departments: readonly Row[],
): { readonly budgets: ReadonlyMap<string, number>; readonly unmapped: readonly string[] } {
  const byKey = new Map<string, string>();
  for (const c of columns) if (c.code) byKey.set(c.code.toLowerCase(), c.cost_center_id);
  for (const c of columns) {
    const name = c.name.toLowerCase();
    if (name && !byKey.has(name)) byKey.set(name, c.cost_center_id);
  }
  const budgets = new Map<string, number>();
  const unmapped: string[] = [];
  for (const d of departments) {
    const key = text(d['cost_center']).toLowerCase();
    if (!key) continue;
    const id = byKey.get(key);
    if (id) budgets.set(id, (budgets.get(id) ?? 0) + num(d['budget']));
    else unmapped.push(text(d['name']) || text(d['id']));
  }
  return { budgets, unmapped };
}

/** The cost centers in tree order, each with its own figures and those of the ones under it. */
export function costCenterTree(
  columns: readonly CostCenterColumn[],
  departments: readonly Row[],
): { readonly lines: readonly CostCenterLine[]; readonly unmappedDepartments: readonly string[] } {
  const { budgets, unmapped } = departmentBudgets(columns, departments);
  const ids = new Set(columns.map((c) => c.cost_center_id));
  const children = new Map<string, CostCenterColumn[]>();
  for (const c of columns) {
    const parent = c.parent_id && ids.has(c.parent_id) && c.parent_id !== c.cost_center_id;
    const key = parent ? (c.parent_id ?? '') : '';
    children.set(key, [...(children.get(key) ?? []), c]);
  }
  const ordered = (list: readonly CostCenterColumn[]) =>
    [...list].sort((a, z) =>
      (a.code || a.name).localeCompare(z.code || z.name, undefined, { numeric: true }),
    );
  const lines: CostCenterLine[] = [];
  const seen = new Set<string>();
  const walk = (c: CostCenterColumn, depth: number): { f: CostCenterFigures; budget: number } => {
    seen.add(c.cost_center_id);
    const own = figuresOf(c.statement);
    let total = add(NOTHING, own);
    let budget = budgets.get(c.cost_center_id) ?? 0;
    const at = lines.length;
    lines.push({
      id: c.cost_center_id,
      code: c.code,
      name: c.name || c.code || 'Unnamed cost center',
      kind: c.kind,
      depth,
      active: c.active,
      own,
      total,
      budget,
      ownBudget: budget,
      hasParts: false,
    });
    for (const part of ordered(children.get(c.cost_center_id) ?? [])) {
      if (seen.has(part.cost_center_id)) continue;
      const below = walk(part, depth + 1);
      total = add(total, below.f);
      budget += below.budget;
    }
    lines[at] = {
      ...(lines[at] as CostCenterLine),
      total,
      budget,
      hasParts: lines.length > at + 1,
    };
    return { f: total, budget };
  };
  for (const root of ordered(children.get('') ?? [])) walk(root, 0);
  // Cost centers caught in a parent loop are listed at the top level.
  for (const c of columns) if (!seen.has(c.cost_center_id)) walk(c, 0);
  return { lines, unmappedDepartments: unmapped };
}

/**
 * The lines with postings or a budget of their own or below them (lines are in
 * tree order), so every kept line's parents are kept too, even where refunds
 * net a parent's figures to zero.
 */
export function linesWithActivity(
  lines: readonly CostCenterLine[],
  decimals = 2,
): readonly CostCenterLine[] {
  return filterCenterLines(lines, (line) => moves(line.own, decimals) || line.ownBudget !== 0);
}

/** Retain ancestors of matches without adding their values to the matching entries. */
export function filterCenterLines(
  lines: readonly CostCenterLine[],
  matches: (line: CostCenterLine) => boolean,
) {
  const included = new Set<string>();
  const parents: CostCenterLine[] = [];
  for (const line of lines) {
    parents.length = line.depth;
    if (matches(line)) {
      included.add(line.id);
      for (const parent of parents) included.add(parent.id);
    }
    parents.push(line);
  }
  return lines.filter((line) => included.has(line.id));
}

export interface SplitLine {
  readonly key: string;
  readonly label: string;
  readonly kind: StatementLine['kind'];
  /** One amount per column, in the order of the statements. */
  readonly amounts: readonly (number | null)[];
}

/** The statement's lines with the amount of every column, the unassigned and the company. */
export function splitStatement(
  report: ProfitLossByCostCenter,
  columns: readonly CostCenterColumn[],
): SplitLine[] {
  return sideBySide([...columns.map((c) => c.statement), report.unassigned, report.total]);
}

/** Several profit and loss statements as one set of lines, an amount for each. */
export function sideBySide(statements: readonly ProfitLoss[]): SplitLine[] {
  const amounts = new Map<string, Map<number, StatementLine>>();
  statements.forEach((statement, i) => {
    for (const line of profitLossLines(statement)) {
      const cells = amounts.get(line.key) ?? new Map<number, StatementLine>();
      cells.set(i, line);
      amounts.set(line.key, cells);
    }
  });
  // Every line any column has: one that nets to zero in the total still shows
  // what each column had on it.
  return PROFIT_LOSS_ORDER.filter((key) => amounts.has(key)).map((key) => {
    const cells = amounts.get(key) ?? new Map<number, StatementLine>();
    const first = [...cells.values()][0] as StatementLine;
    return {
      key,
      label: first.label,
      kind: first.kind,
      amounts: statements.map((_, i) =>
        first.kind === 'heading' ? null : (cells.get(i)?.current ?? 0),
      ),
    };
  });
}

/** The columns with income or costs in the period, by code. */
export function busyColumns(
  report: ProfitLossByCostCenter,
  decimals = 2,
): readonly CostCenterColumn[] {
  return (report.columns ?? []).filter((c) => moves(figuresOf(c.statement), decimals));
}
