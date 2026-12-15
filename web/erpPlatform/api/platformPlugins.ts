import { erpPlatformRequest } from './client';

export interface PlatformPluginEnablementRow {
  readonly tenant_id: string;
  readonly module_code: string;
  readonly enabled: boolean;
  readonly plugin_id?: string;
  readonly title?: string;
  readonly can_toggle?: boolean;
}

export async function fetchPlatformEnablementMatrix(
  signal?: AbortSignal,
  tenantId?: string,
): Promise<readonly PlatformPluginEnablementRow[]> {
  const res = await erpPlatformRequest<unknown>('/api/v1/platform/plugins/enablement', {
    signal,
    ...(tenantId ? { query: { tenant_id: tenantId } } : {}),
  });
  if (Array.isArray(res)) return res as PlatformPluginEnablementRow[];
  const envelope = res as { data?: unknown } | null;
  return Array.isArray(envelope?.data) ? (envelope.data as PlatformPluginEnablementRow[]) : [];
}

export async function togglePlatformPlugin(
  pluginId: string,
  enabled: boolean,
  tenantId?: string,
): Promise<unknown> {
  return erpPlatformRequest(`/api/v1/plugins/toggle/${encodeURIComponent(pluginId)}`, {
    method: 'POST',
    body: { enabled },
    ...(tenantId ? { tenantId } : {}),
  });
}

export async function setPlatformTenantModuleEnabled(
  row: PlatformPluginEnablementRow,
  enabled: boolean,
): Promise<unknown> {
  if (!row.plugin_id || row.can_toggle !== true) {
    throw new Error(`${row.title || row.module_code} cannot be changed for this tenant.`);
  }
  return togglePlatformPlugin(row.plugin_id, enabled, row.tenant_id);
}
