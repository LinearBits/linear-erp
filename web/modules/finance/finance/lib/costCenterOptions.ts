/** The company's cost centers as the finance forms offer them. */

export interface CostCenterRef {
  readonly id: string;
  readonly code: string;
  readonly name: string;
  readonly kind: string;
  readonly active: boolean;
}

/** What a cost center can be. */
export const COST_CENTER_KINDS = [
  { value: 'branch', label: 'Branch' },
  { value: 'department', label: 'Department' },
  { value: 'project', label: 'Project' },
] as const;

const GROUPS: Readonly<Record<string, string>> = {
  branch: 'Branches',
  department: 'Departments',
  project: 'Projects',
};

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

export function costCenterRefs(
  items: readonly Readonly<Record<string, unknown>>[],
): CostCenterRef[] {
  return items
    .filter((c) => typeof c['id'] === 'string')
    .map((c) => ({
      id: String(c['id']),
      code: text(c['code']),
      name: text(c['name']) || text(c['code']) || 'Unnamed cost center',
      kind: text(c['kind']) || 'department',
      active: text(c['status']).toLowerCase() !== 'inactive',
    }));
}

/** The cost centers that can be chosen, grouped by what they are. */
export function costCenterGroups(
  centers: readonly CostCenterRef[],
): { readonly label: string; readonly centers: readonly CostCenterRef[] }[] {
  return COST_CENTER_KINDS.map(({ value }) => ({
    label: GROUPS[value] ?? value,
    centers: centers.filter((c) => c.active && c.kind === value),
  })).filter((group) => group.centers.length > 0);
}
