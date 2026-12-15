import { useRef, useState, type FormEvent } from 'react';
import { Megaphone, Play, Trash2 } from 'lucide-react';
import {
  Btn,
  Chip,
  cn,
  Field,
  INPUT_CLS,
  Notice,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import {
  deletePlatformAnnouncement,
  deletePlatformDlqEntry,
  fetchPlatformAnnouncements,
  fetchPlatformDemoRequests,
  fetchPlatformDlq,
  fetchPlatformEnablementMatrix,
  replayPlatformDlqEntry,
  savePlatformAnnouncement,
  setDemoRequestHandled,
  togglePlatformPlugin,
} from './api/platformApi';
import { invalidateErpResources } from './api/useErpResource';
import { PlatformCollection } from './PlatformCollection';
import { usePlatformRead } from './usePlatformRead';
import { ErpPlatformAccessProvider } from './access';
import { ErpPanel, Segments } from './ui';
import { PlatformBillingTab } from './PlatformBillingTab';
import { PlatformDataToolsTab } from './PlatformDataToolsTab';
import { PlatformFeatureFlagsTab } from './PlatformFeatureFlagsTab';
import { PlatformGovernanceTab } from './PlatformGovernanceTab';
import { PlatformHealthTab } from './PlatformHealthTab';
import { PlatformLogsTab } from './PlatformLogsTab';
import { PlatformTemplatesTab } from './PlatformTemplatesTab';
import { PlatformTenantsTab } from './PlatformTenantsTab';
import { PlatformTenantFilter, type TenantFilter } from './PlatformTenantFilter';
import { PlatformUsersTab } from './PlatformUsersTab';

const ERP_PLATFORM_TABS = [
  { value: 'tenants', label: 'Tenants' },
  { value: 'users', label: 'Users' },
  { value: 'billing', label: 'Billing & Plans' },
  { value: 'plugins', label: 'Tenant Modules' },
  { value: 'flags', label: 'Feature Flags' },
  { value: 'logs', label: 'Logs Console' },
  { value: 'governance', label: 'Audit & RBAC' },
  { value: 'templates', label: 'Templates & Config' },
  { value: 'tools', label: 'Data & Packs' },
  { value: 'dlq', label: 'DLQ' },
  { value: 'announcements', label: 'Announcements' },
  { value: 'demos', label: 'Demo requests' },
  { value: 'health', label: 'Health & DB' },
] as const;

export type ErpPlatformTab = (typeof ERP_PLATFORM_TABS)[number]['value'];

type MutationResource =
  'platform:enablement' | 'platform:dlq' | 'platform:announcements' | 'platform:demos';

function mutationKey(resource: MutationResource, id: string | null): string {
  return id === null ? resource : `${resource}:${id}`;
}

export function isErpPlatformTab(value: string | null | undefined): value is ErpPlatformTab {
  return Boolean(value && ERP_PLATFORM_TABS.some((t) => t.value === value));
}

/** Refetches every platform-console read; the host's header Refresh button calls it. */
export function refreshErpPlatformConsole(): void {
  invalidateErpResources('platform:');
}

export function ErpPlatformConsole({
  tab: controlledTab,
  onTabChange,
  canManage = false,
  isOwner = false,
  initialUserQuery,
  onInspectPadAccount,
  onOpenAccessGrants,
}: {
  readonly tab?: ErpPlatformTab | undefined;
  readonly onTabChange?: ((next: ErpPlatformTab) => void) | undefined;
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
  const setTab = (next: ErpPlatformTab) => {
    if (onTabChange) onTabChange(next);
    else setUncontrolledTab(next);
  };

  const inFlight = useRef(new Set<string>());
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set());
  const pendingFor = (resource: MutationResource, id: string | null) =>
    pending.has(mutationKey(resource, id));
  const [announcementTitle, setAnnouncementTitle] = useState('');
  const [announcementMessage, setAnnouncementMessage] = useState('');
  const [announcementActionUrl, setAnnouncementActionUrl] = useState('');
  const [announcementSeverity, setAnnouncementSeverity] = useState<'info' | 'warning' | 'critical'>(
    'info',
  );

  const enablement = usePlatformRead(
    tab === 'plugins' ? 'platform:enablement' : null,
    fetchPlatformEnablementMatrix,
  );
  const dlq = usePlatformRead(tab === 'dlq' ? 'platform:dlq' : null, fetchPlatformDlq);
  const announcements = usePlatformRead(
    tab === 'announcements' ? 'platform:announcements' : null,
    fetchPlatformAnnouncements,
  );
  const demos = usePlatformRead(
    tab === 'demos' ? 'platform:demos' : null,
    fetchPlatformDemoRequests,
  );
  const publishing = pendingFor('platform:announcements', null);

  const runMutation = async ({
    resource,
    id,
    execute,
    success,
    failure,
  }: {
    resource: MutationResource;
    id: string | null;
    execute: () => Promise<unknown>;
    success: string;
    failure: string;
  }) => {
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

  const handleSaveAnnouncement = async (e: FormEvent) => {
    e.preventDefault();
    const title = announcementTitle.trim();
    const message = announcementMessage.trim();
    const actionUrl = announcementActionUrl.trim();
    if (!title || !message) return;
    await runMutation({
      resource: 'platform:announcements',
      id: null,
      execute: async () => {
        await savePlatformAnnouncement({
          title,
          message,
          severity: announcementSeverity,
          ...(actionUrl ? { action_url: actionUrl } : {}),
        });
        setAnnouncementTitle('');
        setAnnouncementMessage('');
        setAnnouncementActionUrl('');
      },
      success: 'Announcement published',
      failure: 'Could not save announcement',
    });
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

        <label className="flex min-w-0 flex-col gap-1.5 text-sm font-medium text-ink2 md:hidden">
          Platform admin sections
          <select
            value={tab}
            onChange={(event) => {
              if (isErpPlatformTab(event.target.value)) setTab(event.target.value);
            }}
            className={cn(INPUT_CLS, 'min-h-11 w-full')}
          >
            {ERP_PLATFORM_TABS.map((item) => (
              <option key={item.value} value={item.value}>
                {item.label}
              </option>
            ))}
          </select>
        </label>
        <div className="hidden min-w-0 items-center md:flex">
          <Segments
            value={tab}
            onChange={setTab}
            options={ERP_PLATFORM_TABS}
            label="Platform admin sections"
          />
        </div>

        {(tab === 'users' || tab === 'plugins' || tab === 'logs') && (
          <PlatformTenantFilter value={tenant} onChange={setTenant} />
        )}
        {tab === 'tenants' && (
          <PlatformTenantsTab
            onInspect={(scope, next) => {
              setTenant(scope);
              setTab(next);
            }}
          />
        )}
        {tab === 'users' && (
          <PlatformUsersTab
            key={tenant?.id}
            tenantId={tenant?.id}
            initialQuery={initialUserQuery}
            onInspectPadAccount={onInspectPadAccount}
            onOpenAccessGrants={onOpenAccessGrants}
          />
        )}
        {tab === 'billing' && <PlatformBillingTab />}
        {tab === 'flags' && <PlatformFeatureFlagsTab />}
        {tab === 'logs' && <PlatformLogsTab key={tenant?.id} tenantId={tenant?.id} />}
        {tab === 'governance' && <PlatformGovernanceTab />}
        {tab === 'templates' && <PlatformTemplatesTab />}
        {tab === 'tools' && <PlatformDataToolsTab />}
        {tab === 'health' && <PlatformHealthTab />}

        {tab === 'plugins' && (
          <div className="space-y-3">
            <p className="text-xs text-ink3">
              Toggle ERP domain modules per tenant below. The global catalog of Core, SDK, course
              pack, and ERP domain modules lives in{' '}
              <a href="/admin/extensions" className="font-medium text-accent hover:underline">
                Admin → Platform → Modules
              </a>
              .
            </p>
            <PlatformCollection
              key={tenant?.id}
              title="Tenant Module Enablement"
              label="tenant modules"
              empty={tenant ? `No modules found for ${tenant.name}` : 'No tenant modules reported'}
              read={enablement}
              rows={enablement.data?.filter((row) => !tenant || row.tenant_id === tenant.id)}
              terms={(row) => [row.module_code, row.tenant_id, tenant?.name]}
              filters={[
                { label: 'Enabled', matches: (row) => row.enabled },
                { label: 'Disabled', matches: (row) => !row.enabled },
              ]}
            >
              {(visible) => (
                <div className="overflow-x-auto">
                  <table
                    aria-label="Tenant modules"
                    className="erp-directory w-full text-left text-xs"
                  >
                    <thead className="border-b border-edge bg-panel2 text-ink3 uppercase">
                      <tr>
                        <th scope="col" className="px-3 py-2">
                          Tenant
                        </th>
                        <th scope="col" className="px-3 py-2">
                          Module
                        </th>
                        <th scope="col" className="px-3 py-2">
                          Enabled
                        </th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-edge">
                      {visible.map((row) => {
                        const id = `${row.tenant_id}:${row.module_code}`;
                        return (
                          <tr key={id}>
                            <td className="px-3 py-1.5 font-mono text-ink2">{row.tenant_id}</td>
                            <td className="px-3 py-1.5 font-medium text-ink">{row.module_code}</td>
                            <td className="px-3 py-1.5">
                              <Btn
                                size="xs"
                                variant={row.enabled ? 'quiet' : 'ghost'}
                                disabled={!canManage || pendingFor('platform:enablement', id)}
                                loading={pendingFor('platform:enablement', id)}
                                aria-pressed={row.enabled}
                                title={`${row.enabled ? 'Disable' : 'Enable'} ${row.module_code} for ${tenant?.name || row.tenant_id}`}
                                onClick={() =>
                                  void runMutation({
                                    resource: 'platform:enablement',
                                    id,
                                    execute: () =>
                                      togglePlatformPlugin(
                                        row.module_code,
                                        !row.enabled,
                                        row.tenant_id,
                                      ),
                                    success: `${row.module_code} ${row.enabled ? 'disabled' : 'enabled'} for tenant.`,
                                    failure: 'Toggle failed.',
                                  })
                                }
                              >
                                <Chip tone={row.enabled ? 'good' : 'muted'}>
                                  {row.enabled ? 'On' : 'Off'}
                                </Chip>
                              </Btn>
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
        )}

        {tab === 'dlq' && (
          <PlatformCollection
            title="Outbox Dead-Letter Queue"
            label="queued events"
            empty="Dead-letter queue is empty"
            read={dlq}
            terms={(row) => [row.topic, row.tenant_id, row.error, row.id]}
          >
            {(visible) => (
              <ul className="divide-y divide-edge [overflow-wrap:anywhere]">
                {visible.map((entry) => (
                  <li
                    key={entry.id}
                    className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="font-medium text-ink">{entry.topic || entry.id}</div>
                      <p className="text-xs text-ink3">
                        {[
                          entry.tenant_id,
                          entry.attempts != null ? `Attempts · ${entry.attempts}` : null,
                          entry.created_at && new Date(entry.created_at).toLocaleString(),
                        ]
                          .filter(Boolean)
                          .join(' · ')}
                      </p>
                      <div className="text-xs text-bad">{entry.error || 'Unknown failure'}</div>
                    </div>
                    <div className="flex items-center gap-2">
                      <Btn
                        size="xs"
                        variant="primary"
                        disabled={!canManage || pendingFor('platform:dlq', entry.id)}
                        icon={<Play className="size-3" />}
                        onClick={() =>
                          void runMutation({
                            resource: 'platform:dlq',
                            id: entry.id,
                            execute: () => replayPlatformDlqEntry(entry.id),
                            success: 'Message queued for replay',
                            failure: 'Replay failed',
                          })
                        }
                      >
                        Replay
                      </Btn>
                      <Btn
                        size="xs"
                        variant="ghost"
                        disabled={!canManage || pendingFor('platform:dlq', entry.id)}
                        icon={<Trash2 className="size-3" />}
                        onClick={() =>
                          void runMutation({
                            resource: 'platform:dlq',
                            id: entry.id,
                            execute: () => deletePlatformDlqEntry(entry.id),
                            success: 'DLQ item removed',
                            failure: 'Delete failed',
                          })
                        }
                      >
                        Delete
                      </Btn>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </PlatformCollection>
        )}

        {tab === 'announcements' && (
          <div className="erp-platform-announcements grid gap-4">
            <ErpPanel title="Publish Announcement">
              <form
                onSubmit={(e) => void handleSaveAnnouncement(e)}
                className="flex flex-col gap-3 p-4"
              >
                <Field label="Title" dense>
                  <TextInput
                    value={announcementTitle}
                    onChange={(e) => setAnnouncementTitle(e.target.value)}
                    disabled={!canManage || publishing}
                    required
                  />
                </Field>
                <Field label="Severity" dense>
                  <select
                    className={cn(INPUT_CLS, 'erp-select')}
                    value={announcementSeverity}
                    disabled={!canManage || publishing}
                    onChange={(e) =>
                      setAnnouncementSeverity(e.target.value as 'info' | 'warning' | 'critical')
                    }
                  >
                    <option value="info">Info</option>
                    <option value="warning">Warning</option>
                    <option value="critical">Critical</option>
                  </select>
                </Field>
                <Field label="Message" dense>
                  <TextArea
                    rows={3}
                    value={announcementMessage}
                    onChange={(e) => setAnnouncementMessage(e.target.value)}
                    disabled={!canManage || publishing}
                    required
                  />
                </Field>
                <Field label="Action URL (optional)" dense>
                  <TextInput
                    type="url"
                    value={announcementActionUrl}
                    onChange={(e) => setAnnouncementActionUrl(e.target.value)}
                    placeholder="https://… or /erp/…"
                    disabled={!canManage || publishing}
                  />
                </Field>
                <Btn
                  type="submit"
                  variant="primary"
                  loading={publishing}
                  disabled={
                    !canManage ||
                    publishing ||
                    !announcementTitle.trim() ||
                    !announcementMessage.trim()
                  }
                  icon={<Megaphone className="size-3.5" />}
                >
                  Publish
                </Btn>
              </form>
            </ErpPanel>
            <PlatformCollection
              title="Existing Announcements"
              label="announcements"
              empty="No announcements yet."
              read={announcements}
              terms={(row) => [row.title, row.message, row.severity]}
            >
              {(visible) => (
                <ul className="divide-y divide-edge [overflow-wrap:anywhere]">
                  {visible.map((item) => (
                    <li
                      key={item.id}
                      className="flex flex-wrap items-start justify-between gap-2 p-3 text-sm"
                    >
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-2 font-medium text-ink">
                          <span>{item.title}</span>
                          {item.severity && (
                            <Chip
                              tone={
                                item.severity === 'critical'
                                  ? 'bad'
                                  : item.severity === 'warning'
                                    ? 'warn'
                                    : 'muted'
                              }
                              icon={null}
                            >
                              {item.severity}
                            </Chip>
                          )}
                        </div>
                        <p className="text-xs text-ink2">{item.message}</p>
                        {item.action_url && (
                          <a
                            href={item.action_url}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="mt-1 inline-block text-xs text-accent hover:underline"
                          >
                            {item.action_url}
                          </a>
                        )}
                      </div>
                      <Btn
                        size="xs"
                        variant="ghost"
                        disabled={!canManage || pendingFor('platform:announcements', item.id)}
                        icon={<Trash2 className="size-3" />}
                        onClick={() =>
                          void runMutation({
                            resource: 'platform:announcements',
                            id: item.id,
                            execute: () => deletePlatformAnnouncement(item.id),
                            success: 'Announcement removed',
                            failure: 'Could not delete announcement',
                          })
                        }
                      >
                        Remove
                      </Btn>
                    </li>
                  ))}
                </ul>
              )}
            </PlatformCollection>
          </div>
        )}

        {tab === 'demos' && (
          <PlatformCollection
            title="Sales Demo Requests"
            label="demo requests"
            empty="No demo requests"
            read={demos}
            terms={(row) => [row.name, row.email, row.company, row.message]}
            filters={[
              { label: 'Open', matches: (row) => !row.handled },
              { label: 'Handled', matches: (row) => !!row.handled },
            ]}
          >
            {(visible) => (
              <ul className="divide-y divide-edge [overflow-wrap:anywhere]">
                {visible.map((item) => (
                  <li
                    key={item.id}
                    className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm"
                  >
                    <div className="min-w-0">
                      <div className="font-medium text-ink">
                        {item.name || item.email} {item.company ? `· ${item.company}` : ''}
                      </div>
                      <div className="text-xs text-ink2">{item.email}</div>
                      {item.created_at && (
                        <time className="text-xs text-ink3" dateTime={item.created_at}>
                          {new Date(item.created_at).toLocaleString()}
                        </time>
                      )}
                      {item.message && <p className="mt-1 text-xs text-ink3">{item.message}</p>}
                    </div>
                    <Btn
                      size="xs"
                      variant={item.handled ? 'ghost' : 'primary'}
                      disabled={!canManage || pendingFor('platform:demos', item.id)}
                      onClick={() =>
                        void runMutation({
                          resource: 'platform:demos',
                          id: item.id,
                          execute: () => setDemoRequestHandled(item.id, !item.handled),
                          success: item.handled
                            ? 'Demo request reopened'
                            : 'Demo request marked handled',
                          failure: 'Could not update demo request',
                        })
                      }
                    >
                      {item.handled ? 'Handled (reopen)' : 'Mark handled'}
                    </Btn>
                  </li>
                ))}
              </ul>
            )}
          </PlatformCollection>
        )}
      </div>
    </ErpPlatformAccessProvider>
  );
}
