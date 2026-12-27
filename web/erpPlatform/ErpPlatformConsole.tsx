import { useCallback, useRef, useState, type FormEvent } from 'react';
import { MegaphoneIcon, PlayIcon, Trash2Icon } from 'lucide-react';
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
import { Timestamp } from '@erp/components/Timestamp';
import { humanize } from '@erp/kit/entity';
import { formatDateTime } from '@erp/kit/format';
import { requestConfirm, type ConfirmOptions } from '@/lib/chrome/confirmDialogStore';
import {
  deletePlatformAnnouncement,
  deletePlatformDlqEntry,
  fetchPlatformAnnouncements,
  fetchPlatformDemoRequests,
  fetchPlatformDlq,
  replayPlatformDlqEntry,
  savePlatformAnnouncement,
  setDemoRequestHandled,
  setPlatformTenantModuleEnabled,
} from './api/platformApi';
import { invalidateErpResources } from './api/useErpResource';
import { PlatformCollection } from './PlatformCollection';
import { usePlatformRead } from './usePlatformRead';
import { ErpPlatformAccessProvider } from './access';
import { ErpPanel } from './ui';
import { PlatformBillingTab } from './PlatformBillingTab';
import { PlatformDataToolsTab } from './PlatformDataToolsTab';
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

type MutationResource =
  | 'platform:enablement'
  | 'platform:dlq'
  | 'platform:announcements'
  | 'platform:demos';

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
  const [announcementTitle, setAnnouncementTitle] = useState('');
  const [announcementMessage, setAnnouncementMessage] = useState('');
  const [announcementActionUrl, setAnnouncementActionUrl] = useState('');
  const [announcementSeverity, setAnnouncementSeverity] = useState<'info' | 'warning' | 'critical'>(
    'info',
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
                          entry.created_at && formatDateTime(entry.created_at),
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
                        icon={<PlayIcon className="size-3" />}
                        onClick={() =>
                          void runMutation({
                            resource: 'platform:dlq',
                            id: entry.id,
                            execute: () => replayPlatformDlqEntry(entry.id),
                            success: 'Message queued for replay',
                            failure: 'Could not replay the event',
                          })
                        }
                      >
                        Replay
                      </Btn>
                      <Btn
                        size="xs"
                        variant="ghost"
                        disabled={!canManage || pendingFor('platform:dlq', entry.id)}
                        icon={<Trash2Icon className="size-3" />}
                        onClick={() =>
                          void confirmRemoval(
                            {
                              title: `Delete ${entry.topic || 'this event'}?`,
                              body: 'It leaves the queue and can never be replayed.',
                              confirmLabel: 'Delete event',
                            },
                            {
                              resource: 'platform:dlq',
                              id: entry.id,
                              execute: () => deletePlatformDlqEntry(entry.id),
                              success: 'Event deleted',
                              failure: 'Could not delete the event',
                            },
                          )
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
            <ErpPanel title="Publish announcement">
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
                  icon={<MegaphoneIcon className="size-3.5" />}
                >
                  Publish
                </Btn>
              </form>
            </ErpPanel>
            <PlatformCollection
              title="Announcements"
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
                              {humanize(item.severity)}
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
                        icon={<Trash2Icon className="size-3" />}
                        onClick={() =>
                          void confirmRemoval(
                            {
                              title: `Remove ${item.title || 'this announcement'}?`,
                              body: 'Every workspace stops showing it at once.',
                              confirmLabel: 'Remove announcement',
                            },
                            {
                              resource: 'platform:announcements',
                              id: item.id,
                              execute: () => deletePlatformAnnouncement(item.id),
                              success: 'Announcement removed',
                              failure: 'Could not delete announcement',
                            },
                          )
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
            title="Demo requests"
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
                        <Timestamp value={item.created_at} className="text-xs text-ink3" />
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
