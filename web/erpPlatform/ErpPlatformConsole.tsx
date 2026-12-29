import { useCallback, useRef, useState } from 'react';
import { Notice, useToast } from '@linearbits/sdk/ui';
import { requestConfirm, type ConfirmOptions } from '@/lib/chrome/confirmDialogStore';
import { setPlatformTenantModuleEnabled } from './api/platformApi';
import { invalidateErpResources } from './api/useErpResource';
import { ErpPlatformAccessProvider } from './access';
import { PlatformAnnouncementsTab } from './PlatformAnnouncementsTab';
import { PlatformBillingTab } from './PlatformBillingTab';
import { PlatformDataToolsTab } from './PlatformDataToolsTab';
import { PlatformDemosTab } from './PlatformDemosTab';
import { PlatformDlqTab, type PlatformMutationSpec } from './PlatformDlqTab';
import { PlatformFeatureFlagsTab } from './PlatformFeatureFlagsTab';
import { PlatformGovernanceTab } from './PlatformGovernanceTab';
import { PlatformHealthTab } from './PlatformHealthTab';
import { PlatformLogsTab } from './PlatformLogsTab';
import { PlatformSections, type ErpPlatformTab } from './PlatformSections';
import { PlatformTemplatesTab } from './PlatformTemplatesTab';
import { PlatformTenantModulesTab } from './PlatformTenantModulesTab';
import { PlatformTenantsTab } from './PlatformTenantsTab';
import { PlatformTenantFilter, type TenantFilter } from './PlatformTenantFilter';
import { PlatformUsersTab } from './PlatformUsersTab';
import type { PlatformDraftGuard } from './usePlatformDraft';

export { isErpPlatformTab, type ErpPlatformTab } from './PlatformSections';

type MutationResource = 'platform:enablement' | PlatformMutationSpec['resource'];

interface Mutation {
  readonly resource: MutationResource;
  readonly id: string | null;
  readonly execute: () => Promise<unknown>;
  readonly success: string;
  readonly failure: string;
}

function mutationKey(resource: MutationResource, id: string | null): string {
  return id === null ? resource : `${resource}:${id}`;
}

/** Refetches every platform-console read; the host's header Refresh button calls it. */
export function refreshErpPlatformConsole(): void {
  invalidateErpResources('platform:');
}

export function ErpPlatformConsole({
  tab: controlledTab,
  onTabChange,
  onDirtyChange,
  canManage = false,
  isOwner = false,
  initialUserQuery,
  onInspectPadAccount,
  onOpenAccessGrants,
}: {
  readonly tab?: ErpPlatformTab | undefined;
  readonly onTabChange?: ((next: ErpPlatformTab) => void) | undefined;
  readonly onDirtyChange?: ((dirty: boolean) => void) | undefined;
  readonly canManage?: boolean | undefined;
  /** The LinearBits platform owner; delegates cannot change plans, delete or read across workspaces. */
  readonly isOwner?: boolean | undefined;
  readonly initialUserQuery?: string | undefined;
  readonly onInspectPadAccount?: ((identifier: string) => void) | undefined;
  /** Opens the console's Access module in place; without it the link leaves for `/admin/access`. */
  readonly onOpenAccessGrants?: (() => void) | undefined;
} = {}) {
  const toast = useToast();
  const [uncontrolledTab, setUncontrolledTab] = useState<ErpPlatformTab>('tenants');
  const tab = controlledTab ?? uncontrolledTab;
  const [tenant, setTenant] = useState<TenantFilter | null>(null);
  const draftGuard = useRef<PlatformDraftGuard | null>(null);
  const onDraftGuard = useCallback(
    (guard: PlatformDraftGuard | null) => {
      draftGuard.current = guard;
      onDirtyChange?.(guard !== null);
    },
    [onDirtyChange],
  );
  const setTab = (next: ErpPlatformTab, scope?: TenantFilter) => {
    if (next === tab) return;
    const leave = () => {
      if (scope) setTenant(scope);
      if (onTabChange) onTabChange(next);
      else setUncontrolledTab(next);
    };
    if (draftGuard.current) draftGuard.current(leave);
    else leave();
  };

  const inFlight = useRef(new Set<string>());
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const pendingFor = (resource: MutationResource, id: string | null) =>
    pending.has(mutationKey(resource, id));

  const runMutation = async ({ resource, id, execute, success, failure }: Mutation) => {
    const key = mutationKey(resource, id);
    if (!canManage || inFlight.current.has(key)) return;
    inFlight.current.add(key);
    setPending(new Set(inFlight.current));
    try {
      await execute();
      toast.push(success, 'success');
      invalidateErpResources(resource);
    } catch (err) {
      toast.push(err instanceof Error ? err.message : failure, 'error');
    } finally {
      inFlight.current.delete(key);
      setPending(new Set(inFlight.current));
    }
  };

  const confirmRemoval = async (question: ConfirmOptions, mutation: Mutation) => {
    if (await requestConfirm(question)) await runMutation(mutation);
  };

  return (
    <ErpPlatformAccessProvider canManage={canManage} isOwner={isOwner}>
      <div className="erp-platform min-w-0 space-y-4">
        {!canManage && (
          <Notice
            badge="View only"
            badgeTone="default"
            title="Read-only ERP Platform access (erp-platform: view)"
            description="You can inspect all tenants, ERP users, billing plans, audit logs, governance, templates, and health telemetry. Grant erp-platform: manage in Admin Access to perform mutations."
          />
        )}

        <PlatformSections value={tab} onChange={setTab} />

        {(tab === 'users' || tab === 'plugins' || tab === 'logs') && (
          <PlatformTenantFilter value={tenant} onChange={setTenant} />
        )}
        {tab === 'tenants' && (
          <PlatformTenantsTab
            onDraftGuard={onDraftGuard}
            onInspect={(scope, next) => setTab(next, scope)}
          />
        )}
        {tab === 'users' && (
          <PlatformUsersTab
            key={tenant?.id}
            tenantId={tenant?.id}
            initialQuery={initialUserQuery}
            onDraftGuard={onDraftGuard}
            onInspectPadAccount={onInspectPadAccount}
            onOpenAccessGrants={onOpenAccessGrants}
          />
        )}
        {tab === 'billing' && <PlatformBillingTab onDraftGuard={onDraftGuard} />}
        {tab === 'flags' && <PlatformFeatureFlagsTab onDraftGuard={onDraftGuard} />}
        {tab === 'logs' && <PlatformLogsTab key={tenant?.id} tenantId={tenant?.id} />}
        {tab === 'governance' && <PlatformGovernanceTab />}
        {tab === 'templates' && <PlatformTemplatesTab onDraftGuard={onDraftGuard} />}
        {tab === 'tools' && <PlatformDataToolsTab />}
        {tab === 'health' && <PlatformHealthTab />}

        {tab === 'plugins' && (
          <PlatformTenantModulesTab
            tenant={tenant}
            canManage={canManage}
            onSelectTenant={setTenant}
            pendingFor={(id) => pendingFor('platform:enablement', id)}
            onToggle={(id, row) =>
              void runMutation({
                resource: 'platform:enablement',
                id,
                execute: () => setPlatformTenantModuleEnabled(row, !row.enabled),
                success: `${row.title || row.module_code} ${row.enabled ? 'disabled' : 'enabled'} for ${tenant?.name || row.tenant_id}.`,
                failure: 'Could not change the module.',
              })
            }
          />
        )}

        {tab === 'dlq' && (
          <PlatformDlqTab
            canManage={canManage}
            pendingFor={pendingFor}
            onMutate={runMutation}
            onConfirmRemoval={confirmRemoval}
          />
        )}

        {tab === 'announcements' && (
          <PlatformAnnouncementsTab
            canManage={canManage}
            pendingFor={pendingFor}
            onMutate={runMutation}
            onConfirmRemoval={confirmRemoval}
          />
        )}

        {tab === 'demos' && (
          <PlatformDemosTab
            canManage={canManage}
            pendingFor={pendingFor}
            onMutate={runMutation}
          />
        )}
      </div>
    </ErpPlatformAccessProvider>
  );
}
