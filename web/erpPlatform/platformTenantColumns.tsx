import type { MouseEvent } from 'react';
import { ExternalLinkIcon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { DataTableColumn } from '@erp/components/DataTable';
import { humanize } from '@erp/kit/entity';
import { formatDate } from '@erp/kit/format';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import type { PlatformTenantSummary } from './api/platformApi';
import { DirectoryTrigger } from './ui';

export function isTenantActive(t: PlatformTenantSummary): boolean {
  if (typeof t.is_active === 'boolean') return t.is_active;
  return (t.status ?? 'active') === 'active';
}

export const workspaceUrl = (tenant: PlatformTenantSummary) =>
  `/erp?tenant=${encodeURIComponent(tenant.id)}`;

export const plainClick = (e: MouseEvent) => !(e.metaKey || e.ctrlKey || e.shiftKey || e.altKey);

export const tenantColumns = (
  open: (tenant: PlatformTenantSummary) => void,
  isOwner = false,
): readonly DataTableColumn<PlatformTenantSummary>[] => [
  {
    key: 'workspace',
    header: 'Workspace',
    wrap: true,
    render: (tenant) => (
      <>
        <div className="flex items-center gap-1.5 font-medium text-ink">
          <DirectoryTrigger label={`Inspect ${tenant.name}`} onOpen={() => open(tenant)}>
            {tenant.name}
          </DirectoryTrigger>
          {tenant.tenant_type ? (
            <Chip
              tone={
                tenant.tenant_type === 'personal'
                  ? 'accent'
                  : tenant.tenant_type === 'system'
                    ? 'muted'
                    : 'good'
              }
            >
              {humanize(tenant.tenant_type)}
            </Chip>
          ) : null}
        </div>
        <div className="font-mono text-[12px] text-ink3">
          {tenant.host || tenant.slug || tenant.code || tenant.id}
        </div>
      </>
    ),
  },
  {
    key: 'owner',
    header: 'Owner',
    wrap: true,
    render: (tenant) => (
      <>
        <div>{tenant.owner_name || '—'}</div>
        <div className="text-ink3">{tenant.owner_email || ''}</div>
      </>
    ),
  },
  {
    key: 'status',
    header: 'Status',
    render: (tenant) => (
      <Chip tone={isTenantActive(tenant) ? 'good' : 'warn'}>
        {isTenantActive(tenant) ? 'Active' : 'Suspended'}
      </Chip>
    ),
  },
  { key: 'plan', header: 'Plan', render: (tenant) => tenant.subscription_plan || '—' },
  {
    key: 'companies',
    header: 'Companies',
    align: 'right',
    render: (tenant) => tenant.company_count ?? '—',
  },
  { key: 'users', header: 'Users', align: 'right', render: (tenant) => tenant.user_count ?? '—' },
  {
    key: 'modules',
    header: 'Modules',
    align: 'right',
    render: (tenant) => tenant.module_count ?? '—',
  },
  { key: 'created', header: 'Created', render: (tenant) => formatDate(tenant.created_at) || '—' },
  {
    key: 'actions',
    header: 'Actions',
    headerHidden: true,
    align: 'right',
    render: (tenant) =>
      isOwner || (tenant.tenant_type ?? '').toLowerCase() === 'system' ? (
        <a
          href={workspaceUrl(tenant)}
          aria-label={`Open ${tenant.name}`}
          onClick={(e) => {
            if (!plainClick(e)) return;
            e.preventDefault();
            navigateToAppUrl(workspaceUrl(tenant));
          }}
          className={cn(
            chromeText.xs,
            focusRing,
            'inline-flex items-center gap-1 rounded px-2 py-1 font-medium text-accent hover:bg-panel2',
          )}
        >
          Open <ExternalLinkIcon aria-hidden="true" className="size-3" />
        </a>
      ) : null,
  },
];
