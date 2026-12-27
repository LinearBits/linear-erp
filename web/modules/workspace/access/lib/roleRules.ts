import { humanize } from '@erp/kit/entity';
import { FIELD_GROUPS, type FieldAccess, type FieldGroup, type FieldRef } from './fieldGroups';
import { canonicalAction, canonicalArea, actionLabel, resourceLabel } from './permissionAreas';

/** Whose records a role reaches. */
export type RecordScope = 'company' | 'locations' | 'own';

export interface PermissionRow {
  readonly resource: string;
  readonly action: string;
  readonly granted: boolean;
}

export interface FieldRule extends FieldRef {
  readonly access: Exclude<FieldAccess, 'shown'>;
}

/** An action the role never allows; `*` is every area. */
export interface NeverRule {
  readonly resource: string;
  readonly action: string;
}

export interface RoleSettings {
  /** The role's own word on an action; where it has none, `base` decides. */
  readonly permissions: readonly PermissionRow[];
  /** What the built-in role underneath allows, by area. */
  readonly base: Readonly<Record<string, readonly string[]>>;
  readonly scope: RecordScope;
  /** For a role on its own records: the further areas held to them. */
  readonly ownRecords: readonly string[];
  readonly fields: readonly FieldRule[];
  readonly never: readonly NeverRule[];
  /** The version these settings were read at; a save of an older one is refused. */
  readonly updatedAt?: string | undefined;
}

/** Areas a role on its own records can also be held to; the server knows who added each. */
export const OWN_RECORD_AREAS = [
  'customer',
  'payment',
  'salesdelivery',
  'goodsreceipt',
  'stockadjustment',
  'stockcount',
  'stocktransfer',
  'timesheet',
] as const;

export const NEVER_ACTIONS = [
  'delete',
  'edit',
  'create',
  'approve',
  'export',
  'import',
  'void',
  'manage',
  'view',
] as const;

const str = (value: unknown): string => (typeof value === 'string' ? value : '');
const rowsOf = (value: unknown): readonly Record<string, unknown>[] =>
  Array.isArray(value) ? (value as Record<string, unknown>[]).filter(Boolean) : [];

/** Reads `getCustomRolePermissions`. */
export function parseRoleSettings(raw: Record<string, unknown> | null | undefined): RoleSettings {
  const scope = (raw?.['data_scope'] ?? {}) as Record<string, unknown>;
  const type = str(scope['type']);
  const base = raw?.['base_permissions'];
  return {
    permissions: rowsOf(raw?.['permissions'])
      .filter((r) => str(r['resource']) && str(r['action']))
      .map((r) => ({
        resource: canonicalArea(str(r['resource'])),
        action: canonicalAction(str(r['action'])),
        granted: r['granted'] !== false,
      })),
    base: base && typeof base === 'object' ? (base as Record<string, readonly string[]>) : {},
    scope: type === 'locations' || type === 'own' ? type : 'company',
    ownRecords: Array.isArray(scope['records']) ? scope['records'].map(str).filter(Boolean) : [],
    fields: rowsOf(raw?.['field_rules']).map((r) => ({
      resource: str(r['resource']),
      field: str(r['field']),
      access: r['access'] === 'read_only' ? 'read_only' : 'hidden',
    })),
    never: rowsOf(raw?.['restrictions']).map((r) => ({
      resource: str(r['resource']),
      action: str(r['action']),
    })),
    updatedAt: str(raw?.['updated_at']) || undefined,
  };
}

/** The fields of `updateCustomRolePermissions` for these settings. */
export function roleSettingsPayload(settings: RoleSettings): Record<string, unknown> {
  return {
    permissions: settings.permissions.map(({ resource, action, granted }) => ({
      resource,
      action,
      granted,
    })),
    data_scope: {
      type: settings.scope,
      ...(settings.scope === 'own' ? { records: settings.ownRecords } : {}),
    },
    field_rules: settings.fields,
    restrictions: settings.never,
    ...(settings.updatedAt ? { updated_at: settings.updatedAt } : {}),
  };
}

function fingerprint(settings: RoleSettings): string {
  const own = settings.scope === 'own' ? [...settings.ownRecords].sort() : [];
  return JSON.stringify([
    settings.permissions.map((p) => `${p.resource}:${p.action}:${String(p.granted)}`).sort(),
    settings.scope,
    own,
    settings.fields.map((f) => `${f.resource}.${f.field}:${f.access}`).sort(),
    settings.never.map((n) => `${n.resource}:${n.action}`).sort(),
  ]);
}

export function sameSettings(a: RoleSettings, b: RoleSettings): boolean {
  return fingerprint(a) === fingerprint(b);
}

/** What the built-in role underneath says. A row for the area replaces the one for everything. */
export function baseAllows(settings: RoleSettings, area: string, action: string): boolean {
  const row = settings.base[area] ?? settings.base['*'] ?? [];
  return row.includes(action) || row.includes('*') || row.includes('admin');
}

/** Whether the role allows it: its own word, else the built-in role's. */
export function roleAllows(settings: RoleSettings, area: string, action: string): boolean {
  const own = settings.permissions.find((p) => p.resource === area && p.action === action);
  return own ? own.granted : baseAllows(settings, area, action);
}

/** Records the role's word on an action, only where it differs from the built-in role's. */
export function setAllowed(
  settings: RoleSettings,
  area: string,
  action: string,
  allowed: boolean,
): RoleSettings {
  const others = settings.permissions.filter((p) => p.resource !== area || p.action !== action);
  return {
    ...settings,
    permissions:
      baseAllows(settings, area, action) === allowed
        ? others
        : [...others, { resource: area, action, granted: allowed }],
  };
}

export function clearArea(settings: RoleSettings, area: string): RoleSettings {
  return { ...settings, permissions: settings.permissions.filter((p) => p.resource !== area) };
}

export interface AreaChange {
  readonly resource: string;
  readonly label: string;
  readonly allows: readonly string[];
  readonly refuses: readonly string[];
}

/** The areas the role has its own word on, by name. */
export function areaChanges(settings: RoleSettings): readonly AreaChange[] {
  const areas = [...new Set(settings.permissions.map((p) => p.resource))];
  return areas
    .map((resource) => {
      const rows = settings.permissions.filter((p) => p.resource === resource);
      const actions = (granted: boolean) =>
        rows
          .filter((p) => p.granted === granted)
          .map((p) => p.action)
          .sort();
      return {
        resource,
        label: resourceLabel(resource),
        allows: actions(true),
        refuses: actions(false),
      };
    })
    .sort((a, b) => a.label.localeCompare(b.label));
}

const isField = (a: FieldRef, b: FieldRef) => a.resource === b.resource && a.field === b.field;

export function fieldAccess(rules: readonly FieldRule[], ref: FieldRef): FieldAccess {
  return rules.find((r) => isField(r, ref))?.access ?? 'shown';
}

/** One answer for the whole group, or `mixed` when its fields differ. */
export function groupAccess(rules: readonly FieldRule[], group: FieldGroup): FieldAccess | 'mixed' {
  const [first, ...rest] = group.fields.map((f) => fieldAccess(rules, f));
  return rest.every((a) => a === first) ? (first ?? 'shown') : 'mixed';
}

export function setFieldAccess(
  rules: readonly FieldRule[],
  refs: readonly FieldRef[],
  access: FieldAccess,
): readonly FieldRule[] {
  const others = rules.filter((r) => !refs.some((f) => isField(r, f)));
  if (access === 'shown') return others;
  return [...others, ...refs.map(({ resource, field }) => ({ resource, field, access }))];
}

/** The rules no whole group accounts for. */
export function looseFieldRules(rules: readonly FieldRule[]): readonly FieldRule[] {
  const whole = FIELD_GROUPS.filter((g) => groupAccess(rules, g) !== 'mixed');
  return rules.filter((r) => !whole.some((g) => g.fields.some((f) => isField(f, r))));
}

export function fieldRuleLabel(rule: FieldRef): string {
  return `${humanize(rule.field.replace(/_id$/, ''))} on ${resourceLabel(rule.resource).toLowerCase()}`;
}

export function neverLabel(rule: NeverRule): string {
  const area = rule.resource === '*' ? 'anything' : resourceLabel(rule.resource).toLowerCase();
  return `${actionLabel(rule.action)} ${area}`;
}

const list = (parts: readonly string[]) =>
  parts.length < 2 ? parts.join('') : `${parts.slice(0, -1).join(', ')} and ${parts.at(-1)}`;

export function recordsSentence(settings: RoleSettings): string {
  if (settings.scope === 'locations') {
    return 'Only the branches chosen for each person who holds it.';
  }
  if (settings.scope === 'own') {
    const also = settings.ownRecords.map((r) => resourceLabel(r).toLowerCase());
    return `Only their own records: ${list(['their employee record', 'sales orders', 'invoices', ...also])}.`;
  }
  return 'Everything in the company.';
}

/** The fields kept from the role in words, by how they are kept. */
export function fieldsSentence(settings: RoleSettings): string {
  const named = (access: FieldRule['access']) => [
    ...FIELD_GROUPS.filter((g) => groupAccess(settings.fields, g) === access).map((g) =>
      g.label.replace(/^\w/, (c) => c.toLowerCase()),
    ),
    ...looseFieldRules(settings.fields)
      .filter((r) => r.access === access)
      .map((r) => fieldRuleLabel(r).toLowerCase()),
  ];
  const hidden = named('hidden');
  const locked = named('read_only');
  return [
    hidden.length > 0 ? `Hides ${list(hidden)}.` : '',
    locked.length > 0 ? `Shows but does not let change ${list(locked)}.` : '',
  ]
    .filter(Boolean)
    .join(' ');
}

/** Whether a stored role asks for a branch on each person who holds it. */
export function needsBranches(dataScope: unknown): boolean {
  let scope = dataScope;
  if (typeof scope === 'string' && scope.trim()) {
    try {
      scope = JSON.parse(scope) as unknown;
    } catch {
      return false;
    }
  }
  return (
    !!scope &&
    typeof scope === 'object' &&
    (scope as Record<string, unknown>)['type'] === 'locations'
  );
}
