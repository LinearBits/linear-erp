import { useMemo } from 'react';
import { Btn, Chip } from '@linearbits/sdk/ui';
import { fetchPlatformEnablementMatrix, fetchPlatformTenantSummaries } from './api/platformApi';
import type { PlatformPluginEnablementRow } from './api/platformPlugins';
import { PlatformCollection } from './PlatformCollection';
import type { TenantFilter } from './PlatformTenantFilter';
import { usePlatformRead } from './usePlatformRead';

export function PlatformTenantModulesTab({
  tenant,
  canManage,
  onSelectTenant,
  pendingFor,
  onToggle,
}: {
  readonly tenant: TenantFilter | null;
  readonly canManage: boolean;
  readonly onSelectTenant: (tenant: TenantFilter) => void;
  readonly pendingFor: (id: string) => boolean;
  readonly onToggle: (id: string, row: PlatformPluginEnablementRow) => void;
}) {
  const enablement = usePlatformRead(
    tenant ? `platform:enablement:${tenant.id}` : 'platform:enablement',
    (signal) => fetchPlatformEnablementMatrix(signal, tenant?.id),
  );
  const tenantDirectory = usePlatformRead(
    tenant ? null : 'platform:tenants',
    fetchPlatformTenantSummaries,
  );
  const tenantNames = useMemo(
    () => new Map(tenantDirectory.data?.map(({ id, name }) => [id, name])),
    [tenantDirectory.data],
  );

  return (
    <div className="space-y-3">
      <p className="text-xs text-ink3">
        {tenant
          ? `Manage tenant-wide module access for ${tenant.name}. `
          : 'Showing recorded overrides grouped by tenant. Open a catalog to manage tenant-wide modules. '}
        Open{' '}
        <a href="/admin/extensions" className="font-medium text-accent hover:underline">
          Admin → Platform → Modules
        </a>{' '}
        for the global catalog.
      </p>
      <PlatformCollection
        key={tenant?.id}
        title={tenant ? `${tenant.name} modules` : 'Tenant Module Enablement'}
        label="tenant modules"
        empty={tenant ? `No modules found for ${tenant.name}` : 'No tenant modules reported'}
        read={enablement}
        rows={enablement.data?.filter((row) => !tenant || row.tenant_id === tenant.id)}
        terms={(row) => [
          row.title,
          row.module_code,
          row.plugin_id,
          row.tenant_id,
          tenant?.name || tenantNames.get(row.tenant_id),
        ]}
        filters={[
          { label: 'Enabled', matches: (row) => row.enabled },
          { label: 'Disabled', matches: (row) => !row.enabled },
        ]}
      >
        {(visible) => (
          <div className="overflow-x-auto">
            <table aria-label="Tenant modules" className="erp-directory w-full text-left text-xs">
              <thead className="border-b border-edge bg-panel2 text-ink3 uppercase">
                <tr>
                  {(tenant
                    ? ['Module', 'Status', 'Action']
                    : ['Tenant', 'Module', 'Status', 'Action']
                  ).map((column) => (
                    <th key={column} scope="col" className="px-3 py-2">
                      {column}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-edge">
                {visible.map((row) => {
                  const id = `${row.tenant_id}:${row.module_code}`;
                  const title = row.title || row.module_code;
                  const tenantName =
                    tenant?.name || tenantNames.get(row.tenant_id) || row.tenant_id;
                  const action = row.enabled ? 'Disable' : 'Enable';
                  const toggling = pendingFor(id);
                  return (
                    <tr key={row.plugin_id ? `${row.tenant_id}:${row.plugin_id}` : id}>
                      {!tenant && <td className="px-3 py-1.5 text-ink2">{tenantName}</td>}
                      <td className="px-3 py-1.5 font-medium text-ink">
                        {title}
                        {title !== row.module_code && (
                          <div className="font-mono font-normal text-ink3">{row.module_code}</div>
                        )}
                      </td>
                      <td className="px-3 py-1.5">
                        <Chip tone={row.enabled ? 'good' : 'muted'}>
                          {row.enabled ? 'Enabled' : 'Disabled'}
                        </Chip>
                      </td>
                      <td className="px-3 py-1.5">
                        {!tenant ? (
                          <Btn
                            size="xs"
                            variant="ghost"
                            aria-label={`Open ${tenantName} module catalog`}
                            onClick={() => onSelectTenant({ id: row.tenant_id, name: tenantName })}
                          >
                            Open catalog
                          </Btn>
                        ) : row.can_toggle === true && row.plugin_id ? (
                          <Btn
                            size="xs"
                            variant={row.enabled ? 'quiet' : 'ghost'}
                            disabled={!canManage || toggling || enablement.loading}
                            loading={toggling}
                            aria-label={`${action} ${title}`}
                            onClick={() => onToggle(id, row)}
                          >
                            {action}
                          </Btn>
                        ) : null}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </PlatformCollection>
    </div>
  );
}
