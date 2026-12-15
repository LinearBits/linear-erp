import type { DepartmentRow, Person } from './people';

/**
 * The org chart as a forest: reporting lines (each employee under their
 * `manager_id`) or departments (each department under its parent, its staff
 * beneath it). `layoutOrgForest` turns a forest into node positions for the
 * React Flow canvas: subtrees side by side, and a parent's leaf reports
 * stacked in columns so a manager with thirty reports stays readable.
 */

export type OrgMode = 'reporting' | 'departments';

export interface OrgNode {
  /** Employee id, or `dept:<id>` for a department. */
  readonly id: string;
  readonly kind: 'person' | 'department';
  readonly person?: Person | undefined;
  readonly department?: DepartmentRow | undefined;
  /** Staff directly in this department (department nodes only). */
  readonly headcount?: number | undefined;
  readonly children: readonly OrgNode[];
}

export const NO_DEPARTMENT_ID = 'dept:none';

const byName = (a: Person, b: Person) => a.name.localeCompare(b.name);

function subtreeSize(node: OrgNode): number {
  return 1 + node.children.reduce((sum, child) => sum + subtreeSize(child), 0);
}

/**
 * Builds trees from `parentOf`. Items whose parent is missing, themselves, or
 * part of a loop become roots, so every item appears exactly once.
 */
function buildForest<T extends { readonly id: string }>(
  items: readonly T[],
  parentOf: (item: T) => string,
  makeNode: (item: T, children: OrgNode[]) => OrgNode,
  compare: (a: T, b: T) => number,
): OrgNode[] {
  const byId = new Map(items.map((item) => [item.id, item]));
  const childrenOf = new Map<string, T[]>();
  const roots: T[] = [];
  for (const item of items) {
    const parent = parentOf(item);
    if (parent && parent !== item.id && byId.has(parent)) {
      const list = childrenOf.get(parent) ?? [];
      list.push(item);
      childrenOf.set(parent, list);
    } else {
      roots.push(item);
    }
  }
  const visited = new Set<string>();
  const build = (item: T): OrgNode => {
    visited.add(item.id);
    const kids = (childrenOf.get(item.id) ?? [])
      .filter((child) => !visited.has(child.id))
      .sort(compare)
      .map(build);
    return makeNode(item, kids);
  };
  const forest = roots.sort(compare).map(build);
  // Anything left sits on a reporting loop: break it at its first member.
  for (const item of [...items].sort(compare)) {
    if (!visited.has(item.id)) forest.push(build(item));
  }
  return forest;
}

/** Reporting lines: people with reports first (biggest teams leading), then everyone else. */
export function reportingForest(people: readonly Person[]): OrgNode[] {
  const forest = buildForest(
    people,
    (p) => p.managerId,
    (person, children): OrgNode => ({ id: person.id, kind: 'person', person, children }),
    byName,
  );
  return forest.sort((a, b) => {
    const teamA = a.children.length > 0 ? 1 : 0;
    const teamB = b.children.length > 0 ? 1 : 0;
    if (teamA !== teamB) return teamB - teamA;
    return (
      subtreeSize(b) - subtreeSize(a) || (a.person?.name ?? '').localeCompare(b.person?.name ?? '')
    );
  });
}

/** Departments under their parents, each with its staff as leaves (the manager first). */
export function departmentForest(
  people: readonly Person[],
  departments: readonly DepartmentRow[],
): OrgNode[] {
  const known = new Set(departments.map((d) => d.id));
  const staffOf = new Map<string, Person[]>();
  for (const person of people) {
    const key = known.has(person.departmentId) ? person.departmentId : '';
    const list = staffOf.get(key) ?? [];
    list.push(person);
    staffOf.set(key, list);
  }
  const shown = departments.filter((d) => d.active || (staffOf.get(d.id)?.length ?? 0) > 0);
  const staffNodes = (deptId: string, managerId: string): OrgNode[] =>
    (staffOf.get(deptId) ?? [])
      .sort((a, b) => Number(b.id === managerId) - Number(a.id === managerId) || byName(a, b))
      .map((person) => ({ id: person.id, kind: 'person', person, children: [] }));
  const forest = buildForest(
    shown,
    (d) => d.parentId,
    (department, subDepartments): OrgNode => ({
      id: `dept:${department.id}`,
      kind: 'department',
      department,
      headcount: staffOf.get(department.id)?.length ?? 0,
      children: [...staffNodes(department.id, department.managerId), ...subDepartments],
    }),
    (a, b) => a.name.localeCompare(b.name),
  );
  const unassigned = staffOf.get('') ?? [];
  if (unassigned.length > 0) {
    forest.push({
      id: NO_DEPARTMENT_ID,
      kind: 'department',
      department: { id: '', name: 'No department', parentId: '', managerId: '', active: true },
      headcount: unassigned.length,
      children: staffNodes('', ''),
    });
  }
  return forest;
}

/** Each node's id and the ids of everything above it, for search and focus. */
export function flattenForest(forest: readonly OrgNode[]): OrgNode[] {
  const out: OrgNode[] = [];
  const walk = (node: OrgNode) => {
    out.push(node);
    node.children.forEach(walk);
  };
  forest.forEach(walk);
  return out;
}

/* ── Layout ──────────────────────────────────────────────────────────────── */

export const ORG_LAYOUT = {
  width: 208,
  height: 64,
  gapX: 28,
  gapY: 52,
  stackGapY: 10,
  /** How far a stacked column sits right of its block's edge (room for the connector). */
  indent: 32,
  maxStackRows: 8,
} as const;

interface PlacedNode {
  readonly id: string;
  readonly node: OrgNode;
  readonly x: number;
  readonly y: number;
}

interface PlacedEdge {
  readonly id: string;
  readonly source: string;
  readonly target: string;
  /** Stacked leaves hang off a connector on the left; subtrees off the parent's bottom. */
  readonly stacked: boolean;
}

export interface OrgLayout {
  readonly nodes: readonly PlacedNode[];
  readonly edges: readonly PlacedEdge[];
  readonly width: number;
  readonly height: number;
}

interface Split {
  readonly stack: readonly OrgNode[];
  readonly row: readonly OrgNode[];
}

/** Two or more childless children stack in columns; the rest form a row of subtrees. */
function split(node: OrgNode): Split {
  const leaves = node.children.filter((c) => c.children.length === 0);
  if (leaves.length < 2) return { stack: [], row: node.children };
  return { stack: leaves, row: node.children.filter((c) => c.children.length > 0) };
}

function stackWidth(count: number): number {
  if (count === 0) return 0;
  const { width, gapX, indent, maxStackRows } = ORG_LAYOUT;
  const cols = Math.ceil(count / maxStackRows);
  return indent + cols * width + (cols - 1) * gapX;
}

function stackHeight(count: number): number {
  const { height, stackGapY, maxStackRows } = ORG_LAYOUT;
  const rows = Math.min(count, maxStackRows);
  return rows * height + Math.max(0, rows - 1) * stackGapY;
}

export function layoutOrgForest(forest: readonly OrgNode[]): OrgLayout {
  const { width: W, height: H, gapX, gapY, stackGapY, indent, maxStackRows } = ORG_LAYOUT;
  const widths = new Map<OrgNode, number>();

  const slotsOf = (node: OrgNode): number[] => {
    const { stack, row } = split(node);
    return [...(stack.length ? [stackWidth(stack.length)] : []), ...row.map(measure)];
  };
  const measure = (node: OrgNode): number => {
    const cached = widths.get(node);
    if (cached !== undefined) return cached;
    const slots = slotsOf(node);
    const row = slots.reduce((s, w) => s + w, 0) + gapX * Math.max(0, slots.length - 1);
    const width = Math.max(W, row);
    widths.set(node, width);
    return width;
  };

  const nodes: PlacedNode[] = [];
  const edges: PlacedEdge[] = [];
  let bottom = 0;

  const placeStack = (
    items: readonly OrgNode[],
    left: number,
    top: number,
    parentId: string | null,
  ) => {
    items.forEach((item, i) => {
      const col = Math.floor(i / maxStackRows);
      const row = i % maxStackRows;
      const x = left + indent + col * (W + gapX);
      const y = top + row * (H + stackGapY);
      nodes.push({ id: item.id, node: item, x, y });
      if (parentId) {
        edges.push({
          id: `${parentId}->${item.id}`,
          source: parentId,
          target: item.id,
          stacked: true,
        });
      }
    });
    bottom = Math.max(bottom, top + stackHeight(items.length));
  };

  const place = (node: OrgNode, left: number, top: number) => {
    const width = measure(node);
    const { stack, row } = split(node);
    const stackOnly = stack.length > 0 && row.length === 0;
    nodes.push({ id: node.id, node, x: stackOnly ? left : left + (width - W) / 2, y: top });
    bottom = Math.max(bottom, top + H);
    const childTop = top + H + gapY;
    const slots = slotsOf(node);
    const rowWidth = slots.reduce((s, w) => s + w, 0) + gapX * Math.max(0, slots.length - 1);
    let x = stackOnly ? left : left + (width - rowWidth) / 2;
    if (stack.length > 0) {
      placeStack(stack, x, childTop, node.id);
      x += stackWidth(stack.length) + gapX;
    }
    for (const child of row) {
      edges.push({
        id: `${node.id}->${child.id}`,
        source: node.id,
        target: child.id,
        stacked: false,
      });
      place(child, x, childTop);
      x += measure(child) + gapX;
    }
  };

  const trees = forest.filter((n) => n.children.length > 0);
  const loners = forest.filter((n) => n.children.length === 0);
  let x = 0;
  for (const tree of trees) {
    place(tree, x, 0);
    x += measure(tree) + gapX * 2;
  }
  if (loners.length > 0) {
    // People with no reporting line, packed in columns after the trees.
    placeStack(loners, x - (trees.length ? 0 : indent), 0, null);
    x += stackWidth(loners.length) - (trees.length ? 0 : indent);
  } else if (trees.length > 0) {
    x -= gapX * 2;
  }
  return { nodes, edges, width: Math.max(0, x), height: bottom };
}

/** The chain of node ids from a root down to `id` (inclusive), or [] when absent. */
export function pathTo(forest: readonly OrgNode[], id: string): string[] {
  const walk = (node: OrgNode, trail: string[]): string[] | null => {
    const next = [...trail, node.id];
    if (node.id === id) return next;
    for (const child of node.children) {
      const found = walk(child, next);
      if (found) return found;
    }
    return null;
  };
  for (const root of forest) {
    const found = walk(root, []);
    if (found) return found;
  }
  return [];
}

/** What a node is called on the chart: the person's or the department's name. */
export function orgNodeLabel(node: OrgNode): string {
  return node.person?.name ?? node.department?.name ?? '';
}

/** The lower-case text a chart search matches: a person's name, title and email, or a department's name. */
export function orgSearchText(node: OrgNode): string {
  if (node.person)
    return `${node.person.name} ${node.person.title} ${node.person.email}`.toLowerCase();
  return (node.department?.name ?? '').toLowerCase();
}

/** Nodes whose search text holds `query` (any case); nothing for a blank query. */
export function searchOrg(nodes: readonly OrgNode[], query: string): OrgNode[] {
  const needle = query.trim().toLowerCase();
  return needle ? nodes.filter((node) => orgSearchText(node).includes(needle)) : [];
}
