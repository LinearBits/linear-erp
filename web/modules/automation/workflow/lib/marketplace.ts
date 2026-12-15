import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import type { WorkflowTemplate } from './templates';
import { objects, record, text } from './value';
import { tenantPath } from './workflowApi';

/**
 * The LinearBits library as a marketplace (linear-erp
 * WorkflowTemplateMarketplace): platform templates (`platform-wf:<id>`) can
 * be installed into the workspace's own gallery
 * (`POST /workflow/templates/{id}/fork-tenant`), where every company of the
 * workspace sees them. Installing is for workspace admins; the server checks.
 */

const PLATFORM_PREFIX = 'platform-wf:';

/** Workspace admins install; the server also asks for logic edit rights. */
const ADMIN_ROLES = new Set(['tenant_admin', 'owner', 'admin', 'platform_admin']);

export function mayInstallTemplates(role: string | undefined): boolean {
  return ADMIN_ROLES.has(String(role ?? '').toLowerCase());
}

export function platformTemplateId(template: Pick<WorkflowTemplate, 'id' | 'source'>): string {
  return template.source === 'platform' && template.id.startsWith(PLATFORM_PREFIX)
    ? template.id.slice(PLATFORM_PREFIX.length)
    : '';
}

/** The platform templates the workspace already holds a copy of. */
export function parseInstalled(payload: unknown): ReadonlySet<string> {
  const rows = Array.isArray(payload) ? payload : objects<unknown>(record(payload)['data']);
  const ids = new Set<string>();
  for (const row of objects<Record<string, unknown>>(rows)) {
    const source = text(row['sourcePlatformTemplateId']).trim();
    if (source) ids.add(source);
  }
  return ids;
}

export function isInstalled(template: WorkflowTemplate, installed: ReadonlySet<string>): boolean {
  const id = platformTemplateId(template);
  return id !== '' && installed.has(id);
}

export const INSTALLED_KEY = 'workflow:templates:installed';

export async function listInstalled(signal?: AbortSignal): Promise<ReadonlySet<string>> {
  return parseInstalled(
    unwrapData(await erpRequest(tenantPath('/workflow/tenant-templates'), { signal })),
  );
}

export async function installTemplate(template: WorkflowTemplate): Promise<void> {
  const id = platformTemplateId(template);
  if (!id) throw new Error('Only LinearBits library templates can be installed.');
  await erpRequest(
    tenantPath(`/workflow/templates/${PLATFORM_PREFIX}${encodeURIComponent(id)}/fork-tenant`),
    { method: 'POST', body: {} },
  );
}
