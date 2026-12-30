/** Grouping and lookups for the API reference page, over the mirrored catalog. */

export type ApiRoute = readonly [method: string, path: string];

const AREA_TITLES: Readonly<Record<string, { title: string; description: string }>> = {
  entities: {
    title: 'Records',
    description: 'Create, read, update, list and archive any record by its entity name.',
  },
  functions: {
    title: 'Business functions',
    description:
      'Lifecycle steps and reports: post an invoice, confirm a booking, read a trial balance.',
  },
  auth: { title: 'Account and session', description: 'The signed-in user, sessions and MFA.' },
  bootstrap: { title: 'Workspace context', description: 'Modules, companies and permissions.' },
  companies: { title: 'Companies', description: 'API keys and invitations per company.' },
  workflow: { title: 'Workflows', description: 'Automations, their runs, schedules and logic.' },
  plugins: { title: 'Modules', description: 'Per-module status and module-specific routes.' },
  public: { title: 'Public', description: 'Routes that answer without a token.' },
  export: { title: 'Export', description: 'Download records as files.' },
  files: { title: 'Files', description: 'Upload attachments.' },
  templates: { title: 'Templates', description: 'Document templates: render and preview.' },
};

export interface ApiArea {
  readonly id: string;
  readonly title: string;
  readonly description: string;
  readonly routes: readonly ApiRoute[];
}

/** The `/api/v1/<area>/…` segment. */
function areaOf(path: string): string {
  return path.replace(/^\/api\/v1\//, '').split('/')[0] || 'other';
}

function titleCase(id: string): string {
  const words = id.replace(/[-_]+/g, ' ');
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/** Routes grouped by area (the documented ones first), keeping those matching `filter`. */
export function apiAreas(routes: readonly ApiRoute[], filter: string): ApiArea[] {
  const terms = filter.trim().toLowerCase().split(/\s+/).filter(Boolean);
  const groups = new Map<string, ApiRoute[]>();
  for (const route of routes) {
    const [method, path] = route;
    const endpoint = `${method} ${path}`.toLowerCase();
    if (!terms.every((term) => endpoint.includes(term))) continue;
    const area = areaOf(path);
    const list = groups.get(area);
    if (list) list.push(route);
    else groups.set(area, [route]);
  }
  const known = Object.keys(AREA_TITLES);
  return [...groups.entries()]
    .sort(([a], [b]) => {
      const ia = known.indexOf(a);
      const ib = known.indexOf(b);
      if (ia !== -1 || ib !== -1) return (ia === -1 ? 99 : ia) - (ib === -1 ? 99 : ib);
      return a.localeCompare(b);
    })
    .map(([id, list]) => ({
      id,
      title: AREA_TITLES[id]?.title ?? titleCase(id),
      description: AREA_TITLES[id]?.description ?? '',
      routes: list,
    }));
}

/** The generic record routes with `{entityName}` filled in. */
export function entityEndpoints(
  routes: readonly ApiRoute[],
  entity: string,
  readOnly = false,
): ApiRoute[] {
  const name = encodeURIComponent(entity);
  return routes
    .filter(
      ([method, path]) =>
        path.startsWith('/api/v1/entities/{entityName}/') &&
        (!readOnly ||
          method === 'GET' ||
          (method === 'POST' && /\/(filter|list|search)$/.test(path))),
    )
    .map(([method, path]) => [method, path.replace('{entityName}', name)] as const);
}

export function functionEndpoint(name: string): string {
  return `/api/v1/functions/${encodeURIComponent(name)}`;
}

/** A read-only request with no embedded credential and no write retry key. */
export function listExample(base: string, entity: string): string {
  const endpoint = `${base}/entities/${encodeURIComponent(entity)}/filter`;
  const body = JSON.stringify({
    filters: {},
    page: 1,
    size: 10,
    fields: ['id'],
    response_mode: 'paginated',
  });
  return [
    `curl --request POST '${endpoint.replaceAll("'", "'\\''")}'`,
    '  --header "X-API-Key: ${LINEARBITS_API_KEY:?Set LINEARBITS_API_KEY}"',
    "  --header 'X-API-Version: v1'",
    "  --header 'Content-Type: application/json'",
    `  --data '${body}'`,
  ].join(' \\\n');
}
