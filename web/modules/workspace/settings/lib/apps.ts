/**
 * The tenant's app catalogue (`GET /api/v1/plugins?surface=tenant`), as the
 * Apps page shows it. Essential apps are always on, providers are built-in
 * services the page never lists, and an optional app the plan leaves out
 * (`can_enable: false`) cannot be turned back on once off.
 */

import { countOf, formatList } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';

type AppRole = 'essential' | 'provider' | 'optional';

export interface TenantApp {
  readonly id: string;
  readonly title: string;
  readonly description: string;
  readonly enabled: boolean;
  readonly role: AppRole;
  readonly canEnable: boolean;
  readonly beta: boolean;
}

const HIDDEN_STATUSES = new Set(['planned', 'deprecated']);

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

function roleOf(entry: Record<string, unknown>): AppRole {
  const role = text(entry['shopRole']).toLowerCase();
  if (role === 'essential' || role === 'provider' || role === 'optional') return role;
  return entry['core'] === true ? 'essential' : 'optional';
}

export function readAppCatalogue(payload: unknown): TenantApp[] {
  const plugins =
    payload && typeof payload === 'object' ? (payload as Record<string, unknown>)['plugins'] : null;
  if (!Array.isArray(plugins)) return [];
  const apps: TenantApp[] = [];
  for (const raw of plugins as unknown[]) {
    if (!raw || typeof raw !== 'object') continue;
    const entry = raw as Record<string, unknown>;
    const id = text(entry['id']);
    if (!id) continue;
    const enabled = entry['enabled'] !== false;
    const status = text(entry['catalogStatus']).toLowerCase();
    if (HIDDEN_STATUSES.has(status) && !enabled) continue;
    const title = text(entry['title']) || id;
    const description = text(entry['description']).replace(/\s+Plugin\b/g, '');
    apps.push({
      id,
      title,
      description: description.toLowerCase() === title.toLowerCase() ? '' : description,
      enabled,
      role: roleOf(entry),
      canEnable: entry['can_enable'] !== false,
      beta: status === 'beta',
    });
  }
  return apps.sort((a, b) => a.title.localeCompare(b.title));
}

export interface AppGroups {
  readonly switchable: readonly TenantApp[];
  readonly notInPlan: readonly TenantApp[];
  readonly alwaysOn: readonly TenantApp[];
}

/** Splits the catalogue into what the page can switch, what the plan leaves out, and the essentials. */
export function groupApps(apps: readonly TenantApp[], search = ''): AppGroups {
  const matches = matchTerms(search);
  const shown = apps.filter(
    (app) => app.role !== 'provider' && matches(app.title, app.id, app.description),
  );
  const optional = shown.filter((app) => app.role === 'optional');
  return {
    switchable: optional.filter((app) => app.enabled || app.canEnable),
    notInPlan: optional.filter((app) => !app.enabled && !app.canEnable),
    alwaysOn: shown.filter((app) => app.role === 'essential'),
  };
}

/** Apps running now (switched on or always on) and apps that could still be switched on. */
export function countApps(groups: AppGroups): { readonly on: number; readonly available: number } {
  const switchedOn = groups.switchable.filter((app) => app.enabled).length;
  return {
    on: switchedOn + groups.alwaysOn.length,
    available: groups.switchable.length - switchedOn,
  };
}

const NAMED = 5;

/** What turning an app off does to the workflows that use it: the ones that are on, by name. */
export function stoppedWorkflows(
  workflows: readonly { readonly name: string; readonly enabled: boolean }[],
): string {
  const on = workflows.filter((workflow) => workflow.enabled).map(({ name }) => `“${name}”`);
  const off = workflows.length - on.length;
  const unnamed = on.length - NAMED;
  const names = unnamed > 0 ? [...on.slice(0, NAMED), `${unnamed} more`] : on;
  const said: string[] = [];
  if (on.length === 1)
    said.push(`The workflow ${on[0]} uses it and stops working while it is off.`);
  if (on.length > 1) {
    said.push(
      `${on.length} workflows use it and stop working while it is off: ${formatList(names)}.`,
    );
  }
  if (off > 0) {
    const others = on.length > 0 ? `${off} more` : countOf(off, 'workflow');
    said.push(
      `${others} that ${off === 1 ? 'is off uses' : 'are off use'} it${on.length > 0 ? ' too' : ''}.`,
    );
  }
  return said.join(' ');
}
