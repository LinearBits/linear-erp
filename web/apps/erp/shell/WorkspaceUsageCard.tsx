import { Building2Icon, MailOpenIcon, PlusIcon } from 'lucide-react';
import { Btn, Chip, SparkBar, cn } from '@linearbits/sdk/ui';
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
  const hasLimit = typeof maxOwned === 'number' && maxOwned > 0;
  const activeWorkspace = workspaces.find((w) => w.tenantId === activeTenantId) ?? workspaces[0];
  const planBadge = activeWorkspace?.subscriptionPlan
    ? humanize(activeWorkspace.subscriptionPlan)
    : undefined;

  const stats: ReadonlyArray<{
    readonly label: string;
    readonly value: string;
    readonly emphasize?: boolean;
  }> = [
    { label: 'Linked workspaces', value: String(workspaces.length) },
    { label: 'Companies', value: String(totalCompanies) },
    ...(moduleCount > 0 ? [{ label: 'ERP modules available', value: String(moduleCount) }] : []),
    ...(invitations.length > 0
      ? [{ label: 'Pending invitations', value: String(invitations.length), emphasize: true }]
      : []),
    ...(deletedCount > 0 ? [{ label: 'Restorable workspaces', value: String(deletedCount) }] : []),
  ];

  return (
    <aside
      aria-label="Account workspaces summary"
      className="rounded-[var(--erp-card-radius)] border border-border-default bg-surface-100 [background-image:var(--card-sheen,none)] p-5 shadow-[var(--card-shadow,none)]"
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="m-0 text-sm font-medium text-foreground">Workspace summary</h2>
            {planBadge ? <Chip tone="muted">{planBadge}</Chip> : null}
          </div>
          <p className="mt-0.5 mb-0 text-[12px] text-foreground-lighter">
            Account limits & directory totals
          </p>
        </div>
        {onNewWorkspace ? (
          <Btn
            variant="quiet"
            size="xs"
            icon={<PlusIcon className="size-3" />}
            onClick={onNewWorkspace}
          >
            New
          </Btn>
        ) : null}
      </div>

      {hasLimit ? (
        <div className="mt-4 border-t border-border-muted pt-4">
          <SparkBar
            value={ownedCount}
            max={maxOwned}
            label="Owned workspaces"
            valueLabel={`${ownedCount} / ${maxOwned}`}
          />
        </div>
      ) : null}

      <dl className="mt-4 divide-y divide-border-muted border-t border-border-muted">
        {stats.map((row) => (
          <div
            key={row.label}
            className="flex items-center justify-between gap-3 py-2.5 text-[12px]"
          >
            <dt className="text-foreground-light">{row.label}</dt>
            <dd
              className={cn(
                'm-0 font-medium tabular-nums',
                row.emphasize ? 'text-accent-text' : 'text-foreground',
              )}
            >
              {row.value}
            </dd>
          </div>
        ))}
      </dl>

      <div className="mt-3 flex items-start gap-2 rounded-[var(--radius)] border border-border-muted bg-surface-75 px-3 py-2.5 text-[12px] text-foreground-lighter">
        {invitations.length > 0 ? (
          <MailOpenIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0 text-accent" />
        ) : (
          <Building2Icon
            aria-hidden="true"
            className="mt-0.5 size-3.5 shrink-0 text-foreground-muted"
          />
        )}
        <p className="m-0 leading-relaxed">
          {invitations.length > 0
            ? `You have ${invitations.length} waiting ${invitations.length === 1 ? 'invitation' : 'invitations'} below.`
            : 'Each workspace isolates companies, ledgers, staff access, and subdomains.'}
        </p>
      </div>
    </aside>
  );
}
