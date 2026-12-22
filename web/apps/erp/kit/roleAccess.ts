import { canAccessPermission, type PermissionMap, type PlatformModule } from '@linearbits/sdk';

/** Core CRUD actions evaluated for every resource in the Role & Access inspector. */
export const ROLE_ACCESS_CORE_ACTIONS = ['view', 'create', 'update', 'delete'] as const;

const ROLE_ACCESS_EXTRA_ACTIONS = new Set([
  'edit',
  'export',
  'import',
  'approve',
  'manage',
  'configure',
  'receive',
  'assign',
  'archive',
  'post',
  'void',
  'refund',
]);

export type RoleAccessMode = 'all' | 'allowed' | 'denied';

export interface RoleAccessResource {
  readonly key: string;
  readonly label: string;
  readonly category: string;
  readonly allowed: readonly string[];
  readonly denied: readonly string[];
}

export interface RoleAccessGroup {
  readonly category: string;
  readonly items: readonly RoleAccessResource[];
}

export interface RoleAccessSummary {
  readonly totalAreas: number;
  readonly allowedAreas: number;
  readonly partialAreas: number;
  readonly blockedAreas: number;
  readonly unrestricted: boolean;
}

export function formatRoleToken(token: string): string {
  return token
    .trim()
    .replace(/[_-]+/g, ' ')
    .replace(/\s+/g, ' ')
    .split(' ')
    .filter(Boolean)
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
    .join(' ');
}

/**
 * A role somebody holds, as people read it: a custom role by its own name, a
 * built-in one from its code. `limit` is how many locations it is held to.
 */
export function heldRoleName(
  roleType: string,
  name: string,
  limit = 0,
  labelOf: (role: string) => string = formatRoleToken,
): string {
  const builtIn = name.trim().toLowerCase().replace(/\s+/g, '_') === roleType;
  const label = name && !builtIn ? name : roleType ? labelOf(roleType) : name;
  return label && limit > 0 ? `${label}, ${limit === 1 ? '1 branch' : `${limit} branches`}` : label;
}

/** The names of the roles a session acts under: a custom role by its own name. */
export function sessionRoleNames(
  roles: readonly { readonly role: string; readonly name: string }[] | undefined,
  strongest: string | undefined,
): readonly string[] {
  const held = roles?.length ? roles : strongest ? [{ role: strongest, name: '' }] : [];
  return [...new Set(held.map((r) => r.name || formatRoleToken(r.role)))];
}

/**
 * Builds the resource access matrix from registered ERP module surfaces plus
 * any additional keys present in the server's `effectivePermissions` map.
 */
export function buildRoleAccessResources(
  modules: readonly PlatformModule[],
  permissions: PermissionMap | null,
): readonly RoleAccessResource[] {
  const catalog = new Map<string, { label: string; category: string; actions: Set<string> }>();

  const ensure = (key: string, label: string, category: string) => {
    const existing = catalog.get(key);
    if (existing) return existing;
    const entry = {
      label,
      category,
      actions: new Set<string>(ROLE_ACCESS_CORE_ACTIONS),
    };
    catalog.set(key, entry);
    return entry;
  };

  for (const mod of modules) {
    const category = mod.category || 'Workspace';
    for (const surface of mod.entities ?? []) {
      const resource = surface.resource.trim();
      if (!resource) continue;
      ensure(resource, surface.title || formatRoleToken(resource), category);
    }
    for (const page of mod.pages ?? []) {
      const perm = page.permission?.trim();
      if (!perm || !perm.includes(':')) continue;
      const [resource = '', action = ''] = perm.split(':');
      if (!resource) continue;
      const entry = ensure(resource, page.title || formatRoleToken(resource), category);
      if (action && ROLE_ACCESS_EXTRA_ACTIONS.has(action)) {
        entry.actions.add(action);
      }
    }
  }

  if (permissions) {
    for (const [key, value] of Object.entries(permissions)) {
      if (!key || key === '*') continue;
      const existing = catalog.get(key);
      const entry = existing ?? ensure(key, formatRoleToken(key), 'Other');
      if (value && typeof value === 'object' && !Array.isArray(value)) {
        for (const action of Object.keys(value)) {
          if (ROLE_ACCESS_EXTRA_ACTIONS.has(action)) entry.actions.add(action);
        }
      }
    }
  }

  const out: RoleAccessResource[] = [];
  for (const [key, meta] of catalog) {
    const allowed: string[] = [];
    const denied: string[] = [];
    for (const action of meta.actions) {
      const granted = permissions === null || canAccessPermission(permissions, `${key}:${action}`);
      if (granted) allowed.push(action);
      else denied.push(action);
    }
    out.push({
      key,
      label: meta.label,
      category: meta.category,
      allowed,
      denied,
    });
  }

  return out.sort((a, b) => a.label.localeCompare(b.label));
}

export function summarizeRoleAccess(resources: readonly RoleAccessResource[]): RoleAccessSummary {
  let allowedAreas = 0;
  let partialAreas = 0;
  let blockedAreas = 0;
  for (const item of resources) {
    if (item.allowed.length === 0) {
      blockedAreas += 1;
    } else {
      allowedAreas += 1;
      if (item.denied.length > 0) partialAreas += 1;
    }
  }
  return {
    totalAreas: resources.length,
    allowedAreas,
    partialAreas,
    blockedAreas,
    unrestricted: resources.length > 0 && blockedAreas === 0 && partialAreas === 0,
  };
}

export function filterRoleAccess(
  resources: readonly RoleAccessResource[],
  mode: RoleAccessMode,
  query: string,
): readonly RoleAccessResource[] {
  const words = query.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean);
  return resources.filter((item) => {
    if (mode === 'allowed' && item.allowed.length === 0) return false;
    if (mode === 'denied' && item.denied.length === 0) return false;
    if (words.length === 0) return true;
    const actions =
      mode === 'allowed'
        ? item.allowed
        : mode === 'denied'
          ? item.denied
          : [...item.allowed, ...item.denied];
    const haystack =
      `${item.label} ${item.key} ${item.category} ${actions.join(' ')}`.toLocaleLowerCase();
    return words.every((word) => haystack.includes(word));
  });
}

export function groupRoleAccess(
  resources: readonly RoleAccessResource[],
): readonly RoleAccessGroup[] {
  const groups = new Map<string, RoleAccessResource[]>();
  for (const item of resources) {
    const list = groups.get(item.category) ?? [];
    list.push(item);
    groups.set(item.category, list);
  }
  return [...groups.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([category, items]) => ({ category, items }));
}
