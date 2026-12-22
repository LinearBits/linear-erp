import { erpModulePath } from '@erp/erpPaths';
import type { ErpTone } from '@erp/kit/entity';
import { heldRoleLabel } from '../roles';

/**
 * Role assignments as `listRoleAssignments` returns them (one directory row
 * per person, role and company, merging duplicate source rows), the state
 * each is in, and the people × roles grid the assignments page draws.
 */

export interface AssignmentRow {
  /** Stable key: the first assignment id. */
  readonly key: string;
  /** Every source assignment the row merges; revoke and update act on all of them. */
  readonly ids: readonly string[];
  readonly userId: string;
  readonly name: string;
  readonly email: string;
  readonly roleType: string;
  readonly roleId: string;
  readonly roleName: string;
  readonly companyId: string;
  readonly companyName: string;
  readonly status: string;
  readonly isActive: boolean;
  /** The server's verdict: the assignment grants access right now. */
  readonly effective: boolean;
  readonly validFrom: string;
  readonly expiresAt: string;
  readonly note: string;
  /** The locations the role is limited to; empty covers the whole company. */
  readonly warehouseIds: readonly string[];
}

export interface AssignmentDirectory {
  readonly rows: readonly AssignmentRow[];
  readonly total: number;
  readonly matched: number;
  readonly active: number;
  readonly pending: number;
}

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');
const num = (value: unknown) => (typeof value === 'number' && Number.isFinite(value) ? value : 0);

function record(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

export function readAssignmentDirectory(payload: unknown): AssignmentDirectory {
  const data = record(payload);
  const items = Array.isArray(data['items']) ? (data['items'] as unknown[]) : [];
  const rows: AssignmentRow[] = [];
  for (const raw of items) {
    const item = record(raw);
    const a = record(item['assignment']);
    const ids = Array.isArray(item['assignment_ids'])
      ? (item['assignment_ids'] as unknown[]).filter((v): v is string => typeof v === 'string')
      : [];
    const id = text(a['id']);
    const allIds = ids.length ? ids : id ? [id] : [];
    if (allIds.length === 0) continue;
    const roleType = text(a['role_type']).toLowerCase();
    rows.push({
      key: allIds[0]!,
      ids: allIds,
      userId: text(a['auth_user_id']),
      name: text(item['display_name']),
      email: text(item['email']),
      roleType,
      roleId: text(a['role_id']),
      roleName: text(item['role_name']),
      companyId: text(a['company_id']),
      companyName: text(item['company_name']),
      status: text(a['status']).toLowerCase() || 'active',
      isActive: a['is_active'] !== false,
      effective: item['effective'] === true,
      validFrom: text(a['valid_from']),
      expiresAt: text(a['expires_at']),
      note: text(a['approval_note']),
      warehouseIds: Array.isArray(a['warehouse_ids'])
        ? (a['warehouse_ids'] as unknown[]).filter((v): v is string => typeof v === 'string')
        : [],
    });
  }
  return {
    rows,
    total: num(data['total']),
    matched: typeof data['matched'] === 'number' ? num(data['matched']) : num(data['total']),
    active: num(data['active']),
    pending: num(data['pending']),
  };
}

/** The person page: everything about one member (`/erp/access/person/<id>`). */
export function personPath(userId: string): string {
  return erpModulePath('access', `person/${encodeURIComponent(userId)}`);
}

export function personLabel(row: Pick<AssignmentRow, 'name' | 'email'>): string {
  return row.name || row.email.split('@')[0] || 'Someone';
}

/** The role as people read it: the custom role's name, else the built-in role's label. */
export function assignmentRoleLabel(row: Pick<AssignmentRow, 'roleName' | 'roleType'>): string {
  return heldRoleLabel(row.roleType, row.roleName) || 'No role';
}

/** "3 branches", or empty when the role covers every one. */
export function branchCount(count: number): string {
  return count === 0 ? '' : count === 1 ? '1 branch' : `${count} branches`;
}

export type AssignmentState = 'active' | 'pending' | 'scheduled' | 'expired' | 'inactive';

export const ASSIGNMENT_STATES: Readonly<
  Record<AssignmentState, { readonly label: string; readonly tone: ErpTone }>
> = {
  active: { label: 'Active', tone: 'good' },
  pending: { label: 'Waiting for approval', tone: 'warn' },
  scheduled: { label: 'Starts later', tone: 'accent' },
  expired: { label: 'Expired', tone: 'bad' },
  inactive: { label: 'Turned off', tone: 'neutral' },
};

function time(value: string): number {
  const t = value ? new Date(value).getTime() : Number.NaN;
  return Number.isNaN(t) ? Number.NaN : t;
}

export function assignmentState(row: AssignmentRow, now: Date): AssignmentState {
  if (row.status === 'pending') return 'pending';
  if (!row.isActive || row.status === 'inactive' || row.status === 'revoked') return 'inactive';
  const expires = time(row.expiresAt);
  if (!Number.isNaN(expires) && expires <= now.getTime()) return 'expired';
  const from = time(row.validFrom);
  if (!Number.isNaN(from) && from > now.getTime()) return 'scheduled';
  return 'active';
}

/* ── People × roles ─────────────────────────────────────────────────── */

interface GridRole {
  readonly key: string;
  readonly label: string;
}

interface GridPerson {
  readonly userId: string;
  readonly name: string;
  readonly email: string;
}

export interface PeopleGrid {
  readonly people: readonly GridPerson[];
  readonly roles: readonly GridRole[];
  /** `${userId}|${roleKey}` → the assignments joining them. */
  readonly cells: ReadonlyMap<string, readonly AssignmentRow[]>;
}

export function gridRoleKey(row: Pick<AssignmentRow, 'roleId' | 'roleType'>): string {
  return row.roleId ? `id:${row.roleId}` : `type:${row.roleType}`;
}

export function cellKey(userId: string, roleKey: string): string {
  return `${userId}|${roleKey}`;
}

/** People down, roles across (most-held first), assignments in the cells. */
export function buildPeopleGrid(rows: readonly AssignmentRow[]): PeopleGrid {
  const people = new Map<string, GridPerson>();
  const roles = new Map<string, { label: string; count: number }>();
  const cells = new Map<string, AssignmentRow[]>();
  for (const row of rows) {
    const userId = row.userId || row.email;
    if (!userId) continue;
    if (!people.has(userId))
      people.set(userId, { userId, name: personLabel(row), email: row.email });
    const key = gridRoleKey(row);
    const role = roles.get(key);
    if (role) role.count += 1;
    else roles.set(key, { label: assignmentRoleLabel(row), count: 1 });
    const at = cellKey(userId, key);
    const list = cells.get(at);
    if (list) list.push(row);
    else cells.set(at, [row]);
  }
  return {
    people: [...people.values()].sort((a, b) => a.name.localeCompare(b.name)),
    roles: [...roles.entries()]
      .sort((a, b) => b[1].count - a[1].count || a[1].label.localeCompare(b[1].label))
      .map(([key, r]) => ({ key, label: r.label })),
    cells,
  };
}
