import { useRef, useState } from 'react';
import {
  ArrowRightIcon,
  Building2Icon,
  CheckIcon,
  ChevronDownIcon,
  Loader2Icon,
  MailOpenIcon,
  PlusIcon,
  ServerCogIcon,
  StoreIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { platformAdminUrl } from '@/lib/adminUrl';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { ERP_PATHS } from '@erp/erpPaths';
import { humanize } from '@erp/kit/entity';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import type { ErpWorkspaceSelection } from '@erp-platform/api/session';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import {
  acceptErpInvitation,
  type ErpWorkspaceInvitation,
  type ErpWorkspacesResponse,
} from '@erp/platform/bridgeApi';
import { CreateWorkspaceSheet } from './CreateWorkspaceSheet';
import { useWorkspaceCreation } from './erpRuntime';
import { NoWorkspacesEmptyState } from './NoWorkspacesEmptyState';

export function InvitationCard({
  invitation,
  onJoined,
}: {
  readonly invitation: ErpWorkspaceInvitation;
  readonly onJoined: (selection: ErpWorkspaceSelection) => void;
}) {
  const [busy, setBusy] = useState(false);
  const acceptingRef = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const expires = new Date(invitation.expiresAt);
  const accept = async () => {
    if (acceptingRef.current) return;
    acceptingRef.current = true;
    setBusy(true);
    setError(null);
    try {
      const joined = await acceptErpInvitation(invitation.invitationId);
      invalidateErpResources('pad:workspaces');
      onJoined({
        tenantId: joined.tenantId,
        ...(joined.companyId ? { companyId: joined.companyId } : {}),
      });
    } catch (err) {
      acceptingRef.current = false;
      setError(err instanceof Error ? err.message : 'Could not accept the invitation.');
      setBusy(false);
    }
  };
  return (
    <article
      data-erp-hue="indigo"
      className="erp-workspace-card flex h-full flex-col gap-2.5 rounded-[var(--erp-card-radius)] border border-dashed border-border-brand bg-surface-100 [background-image:var(--card-sheen,none)] p-3.5 shadow-[var(--card-shadow,none)]"
    >
      <header className="flex items-start gap-2.5">
        <span aria-hidden="true" className="erp-chip size-8 shrink-0">
          <MailOpenIcon className="size-4" strokeWidth={1.6} />
        </span>
        <div className="min-w-0 flex-1">
          <p className={cn(chromeText.xs, 'm-0 font-medium text-ink2')}>Invitation</p>
          <h3 className={cn(chromeText.title, 'm-0 truncate text-ink')}>{invitation.tenantName}</h3>
          <p className={cn(chromeText.xs, 'm-0 truncate text-ink3')}>
            {[invitation.companyName, humanize(invitation.role)].filter(Boolean).join(' · ')}
          </p>
        </div>
      </header>
      <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
        {invitation.invitedBy ? `${invitation.invitedBy} invited you. ` : ''}
        {Number.isNaN(expires.getTime())
          ? ''
          : `The invitation expires ${expires.toLocaleDateString(undefined, { dateStyle: 'medium' })}.`}
      </p>
      {error && <ErpFormError>{error}</ErpFormError>}
      <Btn
        variant="primary"
        size="sm"
        className="mt-auto self-start"
        disabled={busy}
        icon={
          busy ? (
            <Loader2Icon className="size-3.5 animate-spin motion-reduce:animate-none" />
          ) : (
            <ArrowRightIcon className="size-3.5" />
          )
        }
        onClick={() => void accept()}
      >
        {busy ? 'Joining…' : 'Accept and open'}
      </Btn>
    </article>
  );
}

const LAUNCH_HIGHLIGHTS = [
  'Isolated company ledger, chart of accounts, and tax defaults',
  'Dedicated subdomain with role-based staff invitations',
  'Sales, Finance, Inventory, HR, POS, and Automations ready on launch',
] as const;

function WorkspaceLaunchCard({
  ownedCount,
  maxOwned,
  moduleCount,
  onCreateWorkspace,
}: {
  readonly ownedCount?: number | undefined;
  readonly maxOwned?: number | undefined;
  readonly moduleCount?: number | undefined;
  readonly onCreateWorkspace: () => void;
}) {
  return (
    <section
      aria-labelledby="erp-launch-workspace-title"
      data-erp-hue="emerald"
      className="erp-workspace-card flex h-full flex-col justify-between overflow-hidden rounded-[var(--erp-card-radius)] border border-border-default bg-surface-100 [background-image:var(--card-sheen,none)] shadow-[var(--card-shadow,none)]"
    >
      <div className="flex flex-wrap items-start justify-between gap-3.5 p-4 sm:p-5">
        <div className="flex min-w-0 flex-1 items-start gap-3">
          <span aria-hidden="true" className="erp-chip size-9 shrink-0">
            <StoreIcon className="size-4" strokeWidth={1.6} />
          </span>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2
                id="erp-launch-workspace-title"
                className="m-0 text-[15px] leading-snug font-semibold tracking-tight text-foreground"
              >
                Create your company workspace
              </h2>
              {typeof maxOwned === 'number' && maxOwned > 0 && (
                <span
                  className={cn(
                    chromeText.xs,
                    'rounded-full border border-[var(--eh-line)]/70 bg-[var(--eh-soft)]/70 px-2 py-px font-mono text-[var(--eh-ink)] tabular-nums',
                  )}
                >
                  {`${ownedCount ?? 0} / ${maxOwned}`}
                </span>
              )}
            </div>
            <p className={cn(chromeText.sm, 'mt-1 mb-0 max-w-xl text-ink2')}>
              Set up an isolated organization in under a minute. You start as the owner and can
              invite your team anytime.
            </p>
            <ul className="mt-3 m-0 flex list-none flex-col gap-1.5 p-0">
              {LAUNCH_HIGHLIGHTS.map((item) => (
                <li key={item} className={cn(chromeText.xs, 'flex items-center gap-2 text-ink2')}>
                  <span
                    aria-hidden="true"
                    className="grid size-4 shrink-0 place-items-center rounded-full bg-[var(--eh-soft)] text-[var(--eh-ink)]"
                  >
                    <CheckIcon className="size-2.5" strokeWidth={2.5} />
                  </span>
                  <span>
                    {moduleCount && moduleCount > 0 && item.startsWith('Sales,')
                      ? `${moduleCount} ERP modules including Sales, Finance, Inventory, HR, and POS`
                      : item}
                  </span>
                </li>
              ))}
            </ul>
          </div>
        </div>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border-muted bg-surface-75/40 px-4 py-3 sm:px-5">
        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
          Country presets configure currency, time zone, and standard sales tax automatically.
        </p>
        <Btn
          variant="primary"
          size="sm"
          className="shrink-0"
          icon={<PlusIcon className="size-3.5" />}
          onClick={onCreateWorkspace}
        >
          Create workspace
        </Btn>
      </div>
    </section>
  );
}

/**
 * Pending invitations, self-service workspace launch card (opening the creation sheet),
 * and empty-account guidance shared by the WorkspacePicker directory.
 */
export function WorkspaceOnboardingCards({
  response,
  onOpen,
  onCreated,
  onCreateWorkspace,
  onRetry,
  showEmptyState = true,
  className,
}: {
  readonly response: ErpWorkspacesResponse | undefined;
  readonly onOpen: (selection: ErpWorkspaceSelection) => void;
  readonly onCreated: (selection: ErpWorkspaceSelection) => void;
  readonly onCreateWorkspace?: (() => void) | undefined;
  readonly onRetry?: (() => void) | undefined;
  readonly showEmptyState?: boolean | undefined;
  readonly className?: string | undefined;
}) {
  const [sheetOpen, setSheetOpen] = useState(false);
  const workspaces = response?.workspaces ?? [];
  const invitations = response?.invitations ?? [];
  const { canCreate: canCreateWorkspace } = useWorkspaceCreation(response);
  const openCreateSheet = onCreateWorkspace ?? (() => setSheetOpen(true));

  return (
    <>
      {(invitations.length > 0 || canCreateWorkspace) && (
        <div className={cn('flex flex-col gap-4', className)}>
          {invitations.length > 0 && (
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              {invitations.map((invitation) => (
                <InvitationCard
                  key={invitation.invitationId}
                  invitation={invitation}
                  onJoined={onOpen}
                />
              ))}
            </div>
          )}
          {canCreateWorkspace && invitations.length === 0 && (
            <WorkspaceLaunchCard
              ownedCount={response?.ownedWorkspaceCount}
              maxOwned={response?.maxOwnedWorkspaces}
              moduleCount={response?.moduleCount}
              onCreateWorkspace={openCreateSheet}
            />
          )}
          {canCreateWorkspace && invitations.length > 0 && (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--erp-card-radius)] border border-border-muted bg-surface-75/60 px-4 py-3">
              <p className={cn(chromeText.xs, 'm-0 text-ink2')}>
                Accept an invitation above to join your team, or start a separate workspace of your
                own.
              </p>
              <Btn
                variant="quiet"
                size="xs"
                icon={<PlusIcon className="size-3.5" />}
                onClick={openCreateSheet}
              >
                Create workspace
              </Btn>
            </div>
          )}
        </div>
      )}
      {showEmptyState &&
        response &&
        workspaces.length === 0 &&
        invitations.length === 0 &&
        !canCreateWorkspace && <NoWorkspacesEmptyState onRetry={onRetry} />}
      {!onCreateWorkspace && (
        <CreateWorkspaceSheet
          open={sheetOpen && canCreateWorkspace}
          onClose={() => setSheetOpen(false)}
          baseDomain={response?.baseDomain}
          ownedCount={response?.ownedWorkspaceCount}
          maxOwned={response?.maxOwnedWorkspaces}
          onCreated={(selection) => {
            setSheetOpen(false);
            onCreated(selection);
          }}
        />
      )}
    </>
  );
}

/**
 * Calm personal-mode workspace status banner on ERP Home.
 * Clicking "Create company workspace" opens `CreateWorkspaceSheet` directly over Home.
 */
export function ErpPersonalWorkspaceBanner({
  response,
  canCreate,
  companyLockedCount,
  bannerOpen,
  onToggleBanner,
  onOpen,
  onCreated,
}: {
  readonly response: ErpWorkspacesResponse | undefined;
  readonly canCreate: boolean;
  readonly companyLockedCount: number;
  readonly bannerOpen: boolean;
  readonly onToggleBanner: () => void;
  readonly onOpen: (selection: ErpWorkspaceSelection) => void;
  readonly onCreated: (selection: ErpWorkspaceSelection) => void;
}) {
  const [createOpen, setCreateOpen] = useState(false);
  const invitations = response?.invitations ?? [];
  const pendingInvites = invitations.length;
  const savedWorkspaces = response?.workspaces.length ?? 0;
  const maxOwned = response?.maxOwnedWorkspaces;
  const ownedCount = response?.ownedWorkspaceCount ?? 0;
  const primaryCreatesWorkspace = savedWorkspaces === 0 && pendingInvites === 0 && canCreate;

  return (
    <>
      <section
        aria-label="Company ERP workspace status"
        className="overflow-hidden rounded-[var(--erp-card-radius)] border border-border-default bg-surface-100 [background-image:var(--card-sheen,none)] shadow-[var(--card-shadow,none)]"
      >
        <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
          <div className="flex min-w-0 items-center gap-3">
            <span className="erp-chip size-8 shrink-0" data-erp-hue="indigo">
              <Building2Icon className="size-4" />
            </span>
            <div className="min-w-0">
              <p className={cn(chromeText.sm, 'font-semibold text-ink')}>
                {savedWorkspaces > 0
                  ? `You belong to ${savedWorkspaces} company ERP ${savedWorkspaces === 1 ? 'workspace' : 'workspaces'}`
                  : pendingInvites > 0
                    ? `You have ${pendingInvites} pending company ${pendingInvites === 1 ? 'invitation' : 'invitations'}`
                    : response?.canLaunchPlatformAdmin
                      ? 'Platform staff ERP access is ready'
                      : canCreate
                        ? 'Create a company workspace to get started'
                        : 'Join a company workspace to unlock all ERP modules'}
              </p>
              {bannerOpen && (
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  {savedWorkspaces > 0
                    ? 'Switch to a company workspace'
                    : pendingInvites > 0
                      ? 'Accept an invitation'
                      : response?.canLaunchPlatformAdmin
                        ? 'Open Platform Admin or create a workspace'
                        : canCreate
                          ? 'Create a company workspace'
                          : 'Ask a workspace owner for an invitation'}{' '}
                  to access Sales, Finance, Inventory, HR, and Automations ({companyLockedCount}{' '}
                  business {companyLockedCount === 1 ? 'module' : 'modules'}).
                </p>
              )}
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            {primaryCreatesWorkspace && typeof maxOwned === 'number' && maxOwned > 0 && (
              <span
                className={cn(
                  chromeText.xs,
                  'rounded-full border border-border-muted bg-surface-75 px-2.5 py-0.5 font-mono text-ink2 tabular-nums',
                )}
              >
                {`${ownedCount} / ${maxOwned}`}
              </span>
            )}
            {primaryCreatesWorkspace ? (
              <Btn
                variant="primary"
                size="sm"
                icon={<PlusIcon className="size-3.5" />}
                onClick={() => setCreateOpen(true)}
              >
                Create company workspace
              </Btn>
            ) : (
              <>
                <ButtonLink to={ERP_PATHS.workspaces} variant="primary">
                  {savedWorkspaces > 0
                    ? 'Switch workspace'
                    : pendingInvites > 0
                      ? 'Review invitations'
                      : 'Workspaces'}
                </ButtonLink>
                {canCreate && savedWorkspaces === 0 && pendingInvites === 0 && (
                  <Btn
                    variant="quiet"
                    size="sm"
                    icon={<PlusIcon className="size-3.5" />}
                    onClick={() => setCreateOpen(true)}
                  >
                    Create workspace
                  </Btn>
                )}
              </>
            )}
            {response?.canLaunchPlatformAdmin && (
              <Btn
                variant="quiet"
                icon={<ServerCogIcon className="size-3.5" />}
                onClick={() => navigateToAppUrl(platformAdminUrl())}
              >
                Platform Admin
              </Btn>
            )}
            <button
              tabIndex={0}
              type="button"
              onClick={onToggleBanner}
              aria-expanded={bannerOpen}
              aria-label={bannerOpen ? 'Collapse workspace details' : 'Expand workspace details'}
              className={cn(
                focusRing,
                'grid size-7 place-items-center rounded-md text-ink3 hover:bg-surface-200 hover:text-ink pointer-coarse:size-11',
              )}
            >
              <ChevronDownIcon
                aria-hidden="true"
                className={cn(
                  'size-3.5 transition-transform motion-reduce:transition-none',
                  !bannerOpen && '-rotate-90',
                )}
              />
            </button>
          </div>
        </div>
        {bannerOpen && pendingInvites > 0 && (
          <div className="grid grid-cols-1 gap-3 border-t border-border-muted px-4 py-3 sm:grid-cols-2">
            {invitations.map((invitation) => (
              <InvitationCard
                key={invitation.invitationId}
                invitation={invitation}
                onJoined={onOpen}
              />
            ))}
          </div>
        )}
      </section>

      <CreateWorkspaceSheet
        open={createOpen && canCreate}
        onClose={() => setCreateOpen(false)}
        baseDomain={response?.baseDomain}
        ownedCount={response?.ownedWorkspaceCount}
        maxOwned={response?.maxOwnedWorkspaces}
        onCreated={(selection) => {
          setCreateOpen(false);
          onCreated(selection);
        }}
      />
    </>
  );
}
