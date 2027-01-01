import { Building2Icon, MailOpenIcon, PlusIcon } from 'lucide-react';
import { Btn, Chip, ProgressRingSvg, cn } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import type { ErpWorkspacesResponse } from '@erp/platform/bridgeApi';

/**
 * Supabase-style right-hand summary panel showing real ERP account quotas,
 * active company count, enabled modules, and pending invitations.
 */
export function WorkspaceUsageCard({
  response,
  activeTenantId,
  onNewWorkspace,
}: {
  readonly response: ErpWorkspacesResponse;
  readonly activeTenantId: string | null;
  readonly onNewWorkspace?: (() => void) | undefined;
}) {
  const { workspaces, invitations, moduleCount } = response;
  const deletedCount = response.deletedWorkspaces?.length ?? 0;
  const totalCompanies = workspaces.reduce((sum, w) => sum + w.companies.length, 0);
  const ownedCount = response.ownedWorkspaceCount ?? 0;
  const maxOwned = response.maxOwnedWorkspaces;
  const isInvitedMemberOnly =
    (workspaces.length > 0 || invitations.length > 0) &&
    ownedCount === 0 &&
    !response.canLaunchPlatformAdmin;
  const activeWorkspace = workspaces.find((w) => w.tenantId === activeTenantId) ?? workspaces[0];
  const isSystemWorkspace = activeWorkspace?.tenantType === 'system';
  const hasLimit =
    typeof maxOwned === 'number' &&
    maxOwned > 0 &&
    !isInvitedMemberOnly &&
    !(isSystemWorkspace && ownedCount === 0);
  const activeRole = (activeWorkspace?.role ?? '').trim().toLowerCase();
  const ownsActiveWorkspace =
    activeRole === 'tenant_admin' ||
    activeRole === 'owner' ||
    activeRole === 'admin' ||
    activeRole === 'platform_admin';
  const planBadge = isSystemWorkspace
    ? 'Full access'
    : ownsActiveWorkspace && activeWorkspace?.subscriptionPlan
      ? humanize(activeWorkspace.subscriptionPlan)
      : undefined;

  const metrics: ReadonlyArray<{
    readonly label: string;
    readonly value: string;
    readonly current: number;
    readonly max: number;
    readonly tone?: 'accent' | 'good' | 'warn';
    readonly emphasize?: boolean;
  }> = [
    ...(hasLimit
      ? [
          {
            label: 'Owned workspaces',
            value: `${ownedCount} / ${maxOwned}`,
            current: ownedCount,
            max: maxOwned,
            tone: 'accent' as const,
          },
        ]
      : []),
    {
      label: 'Linked workspaces',
      value: String(workspaces.length),
      current: workspaces.length,
      max: Math.max(workspaces.length, 1),
      tone: 'accent',
    },
    {
      label: 'Companies',
      value: String(totalCompanies),
      current: totalCompanies,
      max: Math.max(totalCompanies, 1),
      tone: 'good',
    },
    ...(moduleCount > 0
      ? [
          {
            label: 'ERP modules available',
            value: String(moduleCount),
            current: moduleCount,
            max: moduleCount,
            tone: 'accent' as const,
          },
        ]
      : []),
    ...(invitations.length > 0
      ? [
          {
            label: 'Pending invitations',
            value: String(invitations.length),
            current: invitations.length,
            max: invitations.length,
            tone: 'warn' as const,
            emphasize: true,
          },
        ]
      : []),
    ...(deletedCount > 0
      ? [
          {
            label: 'Restorable workspaces',
            value: String(deletedCount),
            current: deletedCount,
            max: Math.max(deletedCount, 1),
          },
        ]
      : []),
  ];

  return (
    <aside
      aria-label="Account workspaces summary"
      className="flex h-full flex-col rounded-[var(--erp-card-radius)] border border-border-default bg-surface-100 [background-image:var(--card-sheen,none)] p-4 shadow-[var(--card-shadow,none)]"
    >
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="m-0 text-sm font-medium text-foreground">Workspace summary</h2>
            {planBadge ? <Chip tone="muted">{planBadge}</Chip> : null}
          </div>
          <p className="mt-0.5 mb-0 text-[12px] text-foreground-lighter">
            Account limits &amp; active session
          </p>
        </div>
        {onNewWorkspace && !isInvitedMemberOnly ? (
          <Btn
            variant="quiet"
            size="xs"
            className="shrink-0"
            icon={<PlusIcon className="size-3" />}
            onClick={onNewWorkspace}
          >
            New
          </Btn>
        ) : null}
      </div>

      <dl className="mt-3 divide-y divide-border-muted/70 border-t border-border-muted/70">
        {metrics.map((row) => (
          <div key={row.label} className="flex items-center justify-between gap-3 py-2 text-[12px]">
            <dt className="flex min-w-0 items-center gap-2 text-foreground-light">
              <ProgressRingSvg
                value={row.current}
                max={row.max}
                size={15}
                strokeWidth={2}
                tone={row.tone ?? 'accent'}
              />
              <span className="truncate">{row.label}</span>
            </dt>
            <dd
              className={cn(
                'm-0 shrink-0 font-medium tabular-nums',
                row.emphasize ? 'text-accent-text' : 'text-foreground',
              )}
            >
              {row.value}
            </dd>
          </div>
        ))}
      </dl>

      {invitations.length > 0 ? (
        <div className="mt-auto pt-3">
          <div className="flex items-start gap-2 rounded-[var(--radius)] border border-border-muted bg-surface-75 px-3 py-2 text-[12px] text-foreground-lighter">
            <MailOpenIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0 text-accent" />
            <p className="m-0 leading-relaxed">
              You have {invitations.length} waiting{' '}
              {invitations.length === 1 ? 'invitation' : 'invitations'} below.
            </p>
          </div>
        </div>
      ) : (
        <p className="mt-auto mb-0 flex items-center gap-1.5 pt-3 text-[12px] text-foreground-lighter">
          <Building2Icon aria-hidden="true" className="size-3.5 shrink-0 text-foreground-muted" />
          Isolated ledgers, staff access, and subdomains per workspace.
        </p>
      )}
    </aside>
  );
}
