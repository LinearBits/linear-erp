import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';

export type SavedTemplateVisibility = 'private' | 'company';

export interface ServerSavedTemplate {
  readonly id: string;
  readonly tenant_id: string;
  readonly company_id: string;
  readonly surface_key: string;
  readonly title: string;
  readonly description: string;
  readonly category: string;
  readonly payload: Record<string, unknown>;
  readonly visibility: SavedTemplateVisibility;
  readonly version: number;
  readonly created_by_id: string;
  readonly created_by_name: string;
  readonly created_at: string;
  readonly updated_at: string;
}

export interface SaveSavedTemplateInput {
  readonly id?: string;
  readonly surface_key: string;
  readonly title: string;
  readonly description?: string;
  readonly category?: string;
  readonly payload: Record<string, unknown>;
  readonly visibility: SavedTemplateVisibility;
  readonly expected_version?: number;
}

const SAVED_TEMPLATES_PATH = '/api/v1/templates/saved';

export async function listServerSavedTemplates(
  surfaceKey: string,
  signal?: AbortSignal,
): Promise<readonly ServerSavedTemplate[]> {
  const data = unwrapData<ServerSavedTemplate[]>(
    await erpRequest(
      `${SAVED_TEMPLATES_PATH}?surface=${encodeURIComponent(surfaceKey)}`,
      signal ? { signal } : undefined,
    ),
  );
  return Array.isArray(data) ? data : [];
}

export async function saveServerSavedTemplate(
  input: SaveSavedTemplateInput,
): Promise<ServerSavedTemplate> {
  return unwrapData<ServerSavedTemplate>(
    await erpRequest(SAVED_TEMPLATES_PATH, {
      method: 'POST',
      body: input,
    }),
  );
}

export async function deleteServerSavedTemplate(id: string): Promise<void> {
  await erpRequest(`${SAVED_TEMPLATES_PATH}/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export async function importServerSavedTemplates(
  items: readonly SaveSavedTemplateInput[],
): Promise<readonly ServerSavedTemplate[]> {
  const data = unwrapData<{ items?: ServerSavedTemplate[] }>(
    await erpRequest(`${SAVED_TEMPLATES_PATH}/import`, {
      method: 'POST',
      body: { items },
    }),
  );
  return Array.isArray(data?.items) ? data.items : [];
}
