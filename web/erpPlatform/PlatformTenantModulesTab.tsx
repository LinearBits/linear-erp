import { useMemo } from 'react';
import { Btn, Chip } from '@linearbits/sdk/ui';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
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

  const tenantName = (row: PlatformPluginEnablementRow) =>
    tenant?.name || tenantNames.get(row.tenant_id) || row.tenant_id;
  const columns: readonly DataTableColumn<PlatformPluginEnablementRow>[] = [
    { key: 'tenant', header: 'Tenant', wrap: true, render: tenantName },
    {
      key: 'module',
      header: 'Module',
      wrap: true,
      render: (row) => (
        <>
          <span className="font-medium text-ink">{row.title || row.module_code}</span>
          {row.title && row.title !== row.module_code && (
            <div className="font-mono text-ink3">{row.module_code}</div>
          )}
        </>
      ),
    },
    {
      key: 'status',
      header: 'Status',
      render: (row) => (
        <Chip tone={row.enabled ? 'good' : 'muted'}>{row.enabled ? 'Enabled' : 'Disabled'}</Chip>
      ),
    },
    {
      key: 'action',
      header: 'Action',
      headerHidden: true,
      align: 'right',
      render: (row) => {
        if (!tenant) {
          const name = tenantName(row);
          return (
            <Btn
              size="xs"
              variant="ghost"
              aria-label={`Open ${name} module catalog`}
              onClick={() => onSelectTenant({ id: row.tenant_id, name })}
            >
              Open catalog
            </Btn>
          );
        }
        if (row.can_toggle !== true || !row.plugin_id) return null;
        const id = `${row.tenant_id}:${row.module_code}`;
        const action = row.enabled ? 'Disable' : 'Enable';
        return (
          <Btn
            size="xs"
            variant={row.enabled ? 'quiet' : 'ghost'}
            disabled={!canManage || pendingFor(id) || enablement.loading}
            loading={pendingFor(id)}
            aria-label={`${action} ${row.title || row.module_code}`}
            onClick={() => onToggle(id, row)}
          >
            {action}
          </Btn>
        );
      },
    },
  ];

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
        title={tenant ? `${tenant.name} modules` : 'Tenant modules'}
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
          <DataTable
            label="Tenant modules"
            columns={tenant ? columns.slice(1) : columns}
            rows={visible}
            rowKey={(row) => `${row.tenant_id}:${row.plugin_id ?? row.module_code}`}
            empty={{ title: 'No tenant modules reported' }}
          />
        )}
      </PlatformCollection>
    </div>
  );
}
