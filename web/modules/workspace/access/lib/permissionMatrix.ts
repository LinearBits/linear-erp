import { RBAC_ACTION_ALIASES, RBAC_RESOURCE_ALIASES } from '@linearbits/sdk';
import { humanize } from '@erp/kit/entity';
import { resourceLabel, summarizePermissions, type PermissionLine } from '../roles';

/**
 * Roles × resources, read-only. Every role's grants are reduced to canonical
 * resource and action names (the ERP's RBAC aliases: `customers` →
 * `customer`, `update` → `edit`), so a built-in role, a custom role and a
 * role template line up on the same rows.
 */

export const MATRIX_ACTIONS = ['view', 'create', 'edit', 'delete'] as const;
export type MatrixAction = (typeof MATRIX_ACTIONS)[number];

export const MATRIX_ACTION_LABELS: Readonly<Record<MatrixAction, string>> = {
  view: 'View',
  create: 'Create',
  edit: 'Edit',
  delete: 'Delete',
};

function canonicalResource(resource: string): string {
  const key = resource.trim().toLowerCase();
  return RBAC_RESOURCE_ALIASES[key] ?? key;
}

function canonicalAction(action: string): string {
  const key = action.trim().toLowerCase();
  return RBAC_ACTION_ALIASES[key] ?? key;
}

/** One resource's grants on one role: every action, or a set of canonical ones. */
export interface Grant {
  readonly all: boolean;
  readonly actions: ReadonlySet<string>;
}

const NONE: Grant = { all: false, actions: new Set() };
const ALL: Grant = { all: true, actions: new Set() };

/** Canonical resource → grant; `*` (every resource) is kept under its own key. */
export type GrantIndex = ReadonlyMap<string, Grant>;

export function indexGrants(lines: readonly PermissionLine[]): GrantIndex {
  const index = new Map<string, { all: boolean; actions: Set<string> }>();
  for (const line of lines) {
    const resource = line.resource === '*' ? '*' : canonicalResource(line.resource);
    if (!resource) continue;
    let grant = index.get(resource);
    if (!grant) index.set(resource, (grant = { all: false, actions: new Set() }));
    for (const action of line.actions) {
      if (action === 'all' || action === '*' || action === 'admin') grant.all = true;
      else grant.actions.add(canonicalAction(action));
    }
  }
  return index;
}

/** The grant a role has on `resource`, falling back to its `*` row like the ERP does. */
export function grantFor(index: GrantIndex, resource: string): Grant {
  const own = index.get(resource);
  const star = index.get('*');
  if (own?.all || star?.all) return ALL;
  if (!own && !star) return NONE;
  return { all: false, actions: new Set([...(star?.actions ?? []), ...(own?.actions ?? [])]) };
}

export function grants(grant: Grant, action: string): boolean {
  return grant.all || grant.actions.has(action);
}

/** Actions outside view/create/edit/delete (approve, export, manage…). */
export function extraActions(grant: Grant): string[] {
  if (grant.all) return [];
  return [...grant.actions]
    .filter((a) => !(MATRIX_ACTIONS as readonly string[]).includes(a))
    .sort();
}

function signature(grant: Grant): string {
  return grant.all ? '*' : [...grant.actions].sort().join(',');
}

export interface MatrixRole {
  readonly id: string;
  readonly name: string;
  readonly index: GrantIndex;
}

export interface MatrixRow {
  readonly resource: string;
  readonly label: string;
  /** One grant per role, in the roles' order. */
  readonly cells: readonly Grant[];
  /** The roles do not all grant the same here. */
  readonly differs: boolean;
}

export interface MatrixOptions {
  readonly query?: string | undefined;
  /** Only rows where the roles disagree. */
  readonly differencesOnly?: boolean | undefined;
  /** Hide rows no role grants anything on (only reachable through `*`). */
  readonly grantedOnly?: boolean | undefined;
}

export function buildMatrix(
  roles: readonly MatrixRole[],
  options: MatrixOptions = {},
): MatrixRow[] {
  const resources = new Set<string>();
  for (const role of roles)
    for (const key of role.index.keys()) if (key !== '*') resources.add(key);
  const terms = (options.query ?? '').trim().toLowerCase().split(/\s+/).filter(Boolean);
  const rows: MatrixRow[] = [];
  for (const resource of resources) {
    const label = resourceLabel(resource);
    const haystack = `${resource} ${label}`.toLowerCase();
    if (terms.some((t) => !haystack.includes(t))) continue;
    const cells = roles.map((role) => grantFor(role.index, resource));
    const signatures = new Set(cells.map(signature));
    const differs = signatures.size > 1;
    if (options.differencesOnly && !differs) continue;
    if (options.grantedOnly && cells.every((c) => !c.all && c.actions.size === 0)) continue;
    rows.push({ resource, label, cells, differs });
  }
  return rows.sort((a, b) => a.label.localeCompare(b.label));
}

/** How many resources a role reaches, and whether it holds every resource (`*`). */
export function roleReach(role: MatrixRole): {
  readonly resources: number;
  readonly everything: boolean;
} {
  const star = role.index.get('*');
  return {
    resources: [...role.index.keys()].filter((k) => k !== '*').length,
    everything: star?.all === true,
  };
}

/* ── Role templates ─────────────────────────────────────────────────── */

export interface GrantChange {
  readonly resource: string;
  readonly label: string;
  readonly actions: readonly string[];
}

export interface GrantDiff {
  /** Granted by `next` but not by `base`. */
  readonly added: readonly GrantChange[];
  /** Granted by `base` but not by `next`. */
  readonly removed: readonly GrantChange[];
}

/** "view, edit" or "every action": what one grant allows, in words. */
export function grantSummary(grant: Grant): string {
  if (grant.all) return 'every action';
  const actions = [...grant.actions].sort();
  return actions.length ? actions.map((a) => humanize(a).toLowerCase()).join(', ') : 'nothing';
}

/** A grant's actions for display: `['all']`, or the sorted action names. */
export function grantActions(grant: Grant): string[] {
  return grant.all ? ['all'] : [...grant.actions].sort();
}

function minus(a: Grant, b: Grant): string[] {
  if (b.all) return [];
  if (a.all) return ['all'];
  return [...a.actions].filter((x) => !b.actions.has(x)).sort();
}

/** What `next` (a template) grants beyond `base` (its base role), and what it leaves out. */
export function diffGrants(base: GrantIndex, next: GrantIndex): GrantDiff {
  const keys = new Set([...base.keys(), ...next.keys()].filter((k) => k !== '*'));
  const added: GrantChange[] = [];
  const removed: GrantChange[] = [];
  for (const resource of keys) {
    const b = grantFor(base, resource);
    const n = grantFor(next, resource);
    const plus = minus(n, b);
    const less = minus(b, n);
    const label = resourceLabel(resource);
    if (plus.length) added.push({ resource, label, actions: plus });
    if (less.length) removed.push({ resource, label, actions: less });
  }
  const byLabel = (x: GrantChange, y: GrantChange) => x.label.localeCompare(y.label);
  return { added: added.sort(byLabel), removed: removed.sort(byLabel) };
}

export interface PermissionEntry {
  readonly resource: string;
  readonly action: string;
  readonly granted: true;
}

/**
 * A template's grants as `createCustomRole` permission rows. `holds` says
 * whether the caller holds `resource:action`: the server refuses a role that
 * grants more than its creator holds, so those rows are split out.
 */
export function templateEntries(
  raw: unknown,
  holds: (permission: string) => boolean,
): { readonly entries: PermissionEntry[]; readonly withheld: PermissionEntry[] } {
  const entries: PermissionEntry[] = [];
  const withheld: PermissionEntry[] = [];
  const seen = new Set<string>();
  for (const line of summarizePermissions(raw)) {
    if (line.resource === '*') continue;
    const resource = canonicalResource(line.resource);
    for (const action of line.actions) {
      if (action === 'all') continue;
      const canonical = canonicalAction(action);
      const key = `${resource}:${canonical}`;
      if (seen.has(key)) continue;
      seen.add(key);
      const entry: PermissionEntry = { resource, action: canonical, granted: true };
      (holds(key) ? entries : withheld).push(entry);
    }
  }
  return { entries, withheld };
}
