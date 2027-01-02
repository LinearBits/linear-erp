import { Suspense, lazy, useEffect, useState } from 'react';
import { Building2Icon, Loader2Icon, ServerCogIcon } from 'lucide-react';
import { Btn, Notice, PageContainer, chromeText, cn } from '@linearbits/sdk/ui';
import { platformAdminUrl } from '@/lib/adminUrl';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import type { ErpWorkspaceSelection } from '@erp-platform/api/session';
import { erpEmailGate, type ErpWorkspacesResponse } from '@erp/platform/bridgeApi';
import { CreateWorkspaceSheet } from './CreateWorkspaceSheet';
import { useWorkspaceCreation } from './erpRuntime';
import { DeletedWorkspaces } from './DeletedWorkspaces';
import { WorkspaceDirectory } from './WorkspaceDirectory';
import { InvitationCard, WorkspaceOnboardingCards } from './WorkspaceOnboarding';
import { WorkspaceUsageCard } from './WorkspaceUsageCard';

export { WorkspaceOnboardingCards };

const ErpEmailGateNotice = lazy(() =>
  import('./ErpEmailGateNotice').then((m) => ({
    default: m.ErpEmailGateNotice,
  })),
);

/**
 * Full-page directory of the Linear ERP company workspaces this LinearBits
 * account belongs to, shaped like Supabase Studio's Projects view with
 * an uncluttered toolbar, workspace/usage split, and slide-over create sheet.
 */
export function WorkspacePicker({
  response,
  error,
  loading,
  activeTenantId,
  activeCompanyId,
  onOpen,
  onCreated,
  onRetry,
}: {
  readonly response: ErpWorkspacesResponse | undefined;
  readonly error: string | null;
  readonly loading: boolean;
  readonly activeTenantId: string | null;
  readonly activeCompanyId?: string | undefined;
  readonly onOpen: (selection: ErpWorkspaceSelection) => void;
  readonly onCreated: (selection: ErpWorkspaceSelection) => void;
  readonly onRetry: () => void;
}) {
  const [createOpen, setCreateOpen] = useState(false);
  const workspaces = response?.workspaces ?? [];
  const invitations = response?.invitations ?? [];
  const { canCreate: canCreateWorkspace } = useWorkspaceCreation(response);
  const gate = erpEmailGate(error);
  const adminUrl = platformAdminUrl();

  useEffect(() => {
    const previous = document.title;
    document.title = 'Workspaces · LinearBits';
    return () => {
      document.title = previous;
    };
  }, []);

  return (
    <PageContainer size="default" className="py-6 sm:py-8">
      <header className="mb-5 flex flex-wrap items-center justify-between gap-3 border-b border-border-default pb-4">
        <div className="flex min-w-0 items-center gap-3">
          <span
            aria-hidden="true"
            className="grid size-10 shrink-0 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-75 text-foreground-light"
          >
            <Building2Icon className="size-4.5" strokeWidth={1.6} />
          </span>
          <div className="min-w-0">
            <p className="heading-meta m-0 text-foreground-lighter">Linear ERP</p>
            <h1 className="m-0 text-[22px] leading-tight font-medium tracking-tight text-foreground">
              Workspaces
            </h1>
            {workspaces.length === 0 ? (
              <p className="mt-0.5 mb-0 text-[13px] text-foreground-lighter">
                Choose a workspace or accept an invitation to open its apps and team.
              </p>
            ) : null}
          </div>
        </div>
        {response?.canLaunchPlatformAdmin && (
          <a
            href={adminUrl}
            onClick={(e) => {
              if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
              e.preventDefault();
              navigateToAppUrl(adminUrl);
            }}
            className="inline-flex h-8 items-center gap-1.5 rounded-[var(--radius)] border border-border-control bg-control px-3 text-[12px] font-medium text-foreground transition-colors hover:border-border-control-hover hover:bg-surface-100"
          >
            <ServerCogIcon aria-hidden="true" className="size-3.5" />
            Platform Admin
          </a>
        )}
      </header>

      {gate ? (
        <Suspense
          fallback={
            <span role="status" className="sr-only">
              Loading account notice…
            </span>
          }
        >
          <ErpEmailGateNotice gate={gate} onRetry={onRetry} />
        </Suspense>
      ) : error ? (
        <Notice
          className="mb-4"
          badge="Unavailable"
          badgeTone="warning"
          title="Could not list your ERP workspaces"
          description={error}
          actions={
            <Btn variant="ghost" onClick={onRetry}>
              Try again
            </Btn>
          }
        />
      ) : null}

      {loading && !response ? (
        <p className={cn(chromeText.sm, 'flex items-center gap-2 text-ink3')}>
          <Loader2Icon
            aria-hidden="true"
            className="size-4 animate-spin motion-reduce:animate-none"
          />{' '}
          Looking up your workspaces…
        </p>
      ) : workspaces.length > 0 ? (
        <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1fr)_19rem] xl:grid-cols-[minmax(0,1fr)_20.5rem]">
          <div className="min-w-0 space-y-6">
            <WorkspaceDirectory
              workspaces={workspaces}
              activeTenantId={activeTenantId}
              activeCompanyId={activeCompanyId}
              baseDomain={response?.baseDomain}
              canCreateWorkspace={canCreateWorkspace}
              onNewWorkspace={() => setCreateOpen(true)}
              onOpen={onOpen}
            />
            {invitations.length > 0 && (
              <section
                aria-labelledby="erp-pending-invitations"
                className="space-y-3 border-t border-border-muted pt-5"
              >
                <h2
                  id="erp-pending-invitations"
                  className={cn(chromeText.title, 'm-0 text-foreground')}
                >
                  Pending invitations
                </h2>
                <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,18rem),1fr))] gap-3">
                  {invitations.map((invitation) => (
                    <InvitationCard
                      key={invitation.invitationId}
                      invitation={invitation}
                      onJoined={onOpen}
                    />
                  ))}
                </div>
              </section>
            )}
            <DeletedWorkspaces workspaces={response?.deletedWorkspaces ?? []} />
          </div>
          {response ? (
            <WorkspaceUsageCard
              response={response}
              activeTenantId={activeTenantId}
              onNewWorkspace={canCreateWorkspace ? () => setCreateOpen(true) : undefined}
            />
          ) : null}
        </div>
      ) : (
        <div
          className={cn(
            response && (invitations.length > 0 || canCreateWorkspace)
              ? 'grid grid-cols-1 items-start gap-5 lg:grid-cols-[minmax(0,1fr)_19rem] lg:items-stretch xl:grid-cols-[minmax(0,1fr)_20.5rem]'
              : 'min-w-0',
          )}
        >
          <div className="flex min-w-0 flex-col gap-5">
            <WorkspaceOnboardingCards
              response={response}
              onOpen={onOpen}
              onCreated={onCreated}
              onCreateWorkspace={canCreateWorkspace ? () => setCreateOpen(true) : undefined}
              onRetry={onRetry}
              showEmptyState
              className="flex-1"
            />
            <DeletedWorkspaces workspaces={response?.deletedWorkspaces ?? []} />
          </div>
          {response && (invitations.length > 0 || canCreateWorkspace) ? (
            <WorkspaceUsageCard
              response={response}
              activeTenantId={activeTenantId}
              onNewWorkspace={canCreateWorkspace ? () => setCreateOpen(true) : undefined}
            />
          ) : null}
        </div>
      )}

      <CreateWorkspaceSheet
        open={createOpen && canCreateWorkspace}
        onClose={() => setCreateOpen(false)}
        baseDomain={response?.baseDomain}
        ownedCount={response?.ownedWorkspaceCount}
        maxOwned={response?.maxOwnedWorkspaces}
        onCreated={(selection) => {
          setCreateOpen(false);
          onCreated(selection);
        }}
      />
    </PageContainer>
  );
}
