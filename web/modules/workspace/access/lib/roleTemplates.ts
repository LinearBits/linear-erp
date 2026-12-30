import { humanize, type ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { collectPages } from '@erp/kit/collectPages';
import { resourceLabel } from './permissionAreas';
import { roleLabel, summarizePermissions } from './roles';
import { loadBuiltInRoles } from './builtInRoles';
import { grantActions, indexGrants, type GrantIndex } from './permissionMatrix';
import { text } from './roleRecords';

export interface RoleTemplate {
  readonly id: string;
  readonly name: string;
  readonly description: string;
  readonly category: string;
  readonly baseRole: string;
  readonly system: boolean;
  readonly usage: number;
  readonly raw: unknown;
  readonly index: GrantIndex;
}

const TEMPLATE_FIELDS = [
  'id',
  'name',
  'template_code',
  'description',
  'category',
  'base_role_type',
  'is_system_template',
  'is_active',
  'usage_count',
  'permissions',
];

/** The workspace's active role templates, with their grants indexed. */
export async function loadTemplates(signal: AbortSignal): Promise<RoleTemplate[]> {
  const page = await collectPages(
    (page, size) =>
      listEntities('RoleTemplate', {
        page,
        size,
        sort: 'name',
        fields: TEMPLATE_FIELDS,
        signal,
      }),
    { size: 100, maxPages: 10 },
  );
  if (page.truncated)
    throw new Error('The template list is incomplete. Refresh to see all templates.');
  return page.items
    .filter((row: ErpRecord) => row['is_active'] !== false)
    .map((row: ErpRecord) => ({
      id: text(row.id),
      name: text(row['name']) || humanize(text(row['template_code'])) || 'Template',
      description: text(row['description']),
      category: text(row['category']).toLowerCase() || 'general',
      baseRole: text(row['base_role_type']).toLowerCase(),
      system: row['is_system_template'] === true,
      usage: typeof row['usage_count'] === 'number' ? row['usage_count'] : 0,
      raw: row['permissions'],
      index: indexGrants(summarizePermissions(row['permissions'])),
    }))
    .filter((t) => t.id);
}

/** Built-in roles' grants by role code, to compare a template with its base. */
export async function loadBaseRoles(signal: AbortSignal): Promise<Map<string, GrantIndex>> {
  const roles = await loadBuiltInRoles(signal);
  return new Map(roles.map((r) => [r.code, indexGrants(r.lines)]));
}

/** How many areas a grant index names (a whole-workspace `*` is not one). */
export function areaCount(index: GrantIndex): number {
  return [...index.keys()].filter((k) => k !== '*').length;
}

/** Templates in `category` (or any, when empty) whose text holds every word of `query`. */
export function filterTemplates(
  templates: readonly RoleTemplate[],
  query: string,
  category: string,
): RoleTemplate[] {
  const terms = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  return templates.filter((t) => {
    if (category && t.category !== category) return false;
    if (!terms.length) return true;
    const permissions = [...t.index].map(([resource, grant]) =>
      [resource, resourceLabel(resource), ...grantActions(grant)].join(' '),
    );
    const content = [t.name, t.description, t.category, roleLabel(t.baseRole), ...permissions]
      .join(' ')
      .toLowerCase();
    return terms.every((term) => content.includes(term));
  });
}

/** Each category with how many templates it holds, alphabetically. */
export function templateCategories(templates: readonly RoleTemplate[]): [string, number][] {
  const counts = new Map<string, number>();
  for (const t of templates) counts.set(t.category, (counts.get(t.category) ?? 0) + 1);
  return [...counts.entries()].sort((a, b) => a[0].localeCompare(b[0]));
}
