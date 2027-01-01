import { Suspense, lazy, useEffect, useRef, useState, type FormEvent } from 'react';
import {
  ArrowRightIcon,
  Building2Icon,
  Loader2Icon,
  MailOpenIcon,
  PlusIcon,
  ServerCogIcon,
  StoreIcon,
} from 'lucide-react';
import {
  Btn,
  DialogHeader,
  DialogSection,
  Field,
  Notice,
  PageContainer,
  SectionedDialog,
  TextInput,
  chromeText,
  cn,
} from '@linearbits/sdk/ui';
import { NoWorkspacesEmptyState } from './NoWorkspacesEmptyState';
import { platformAdminUrl } from '@/lib/adminUrl';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { useWorkspaceCreation } from './erpRuntime';
import { ERP_PATHS } from '@erp/erpPaths';
import { humanize } from '@erp/kit/entity';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import type { ErpWorkspaceSelection } from '@erp-platform/api/session';
import { ErpFormError } from '@erp/components/ErpFormError';
import {
  acceptErpInvitation,
  erpEmailGate,
  provisionErpWorkspace,
  type ErpWorkspaceInvitation,
  type ErpWorkspacesResponse,
} from '@erp/platform/bridgeApi';
import { buildWorkspaceSubdomainUrl } from '@erp/platform/workspaceSubdomain';
import { DeletedWorkspaces } from './DeletedWorkspaces';
import { WorkspaceDirectory } from './WorkspaceDirectory';
import { WorkspaceUsageCard } from './WorkspaceUsageCard';

const ErpEmailGateNotice = lazy(() =>
  import('./ErpEmailGateNotice').then((m) => ({
    default: m.ErpEmailGateNotice,
  })),
);

function slugify(name: string): string {
  return name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 48);
}

function InvitationCard({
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
    <article className="erp-workspace-card flex flex-col gap-3 rounded-[var(--erp-card-radius)] border border-dashed border-border-brand bg-surface-100 [background-image:var(--card-sheen,none)] p-4 shadow-[var(--card-shadow,none)]">
      <header className="flex items-start gap-3">
        <span
          aria-hidden="true"
          className="erp-chip size-9 border-border-brand bg-accentbg text-ink"
        >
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

function CreateWorkspaceForm({
  baseDomain,
  ownedCount,
  maxOwned,
  embedded = false,
  onCancel,
  onCreated,
}: {
  readonly baseDomain?: string | undefined;
  readonly ownedCount?: number | undefined;
  readonly maxOwned?: number | undefined;
  readonly embedded?: boolean | undefined;
  readonly onCancel?: (() => void) | undefined;
  readonly onCreated: (selection: ErpWorkspaceSelection) => void;
}) {
  const [storeName, setStoreName] = useState('');
  const [host, setHost] = useState<string | null>(null);
  const slug = host ?? slugify(storeName);
  const [country, setCountry] = useState('');
  const [currency, setCurrency] = useState('');
  const [timezone, setTimezone] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const submitting = useRef(false);
  const address = slug.replace(/^-+|-+$/g, '');
  const previewUrl =
    address.length >= 3
      ? buildWorkspaceSubdomainUrl(address, ERP_PATHS.home, { baseDomain })
      : null;
  const canSubmit = storeName.trim() && address.length >= 3 && country.trim();

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!canSubmit || submitting.current) return;
    submitting.current = true;
    setBusy(true);
    setError(null);
    try {
      const created = await provisionErpWorkspace({
        storeName: storeName.trim(),
        host: address,
        country: country.trim(),
        ...(currency.trim() ? { currency: currency.trim() } : {}),
        ...(timezone.trim() ? { timezone: timezone.trim() } : {}),
      });
      if (!created?.tenantId) throw new Error('The workspace was not created.');
      invalidateErpResources('pad:workspaces');
      onCreated({
        tenantId: created.tenantId,
        ...(created.companyId ? { companyId: created.companyId } : {}),
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not create the workspace.');
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };

  return (
    <form
      onSubmit={(e) => void submit(e)}
      className={cn(
        'flex flex-col gap-3',
        !embedded &&
          'erp-workspace-card rounded-[var(--radius)] border border-border-default bg-surface-100 p-5',
      )}
    >
      {!embedded && (
        <header className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <StoreIcon aria-hidden="true" className="size-4 text-accent" />
            <h2 className={cn(chromeText.title, 'm-0 text-ink')}>New workspace</h2>
          </div>
          {typeof maxOwned === 'number' && maxOwned > 0 && (
            <span className={cn(chromeText.xs, 'tabular-nums text-ink3')}>
              {`${ownedCount ?? 0} / ${maxOwned}`}
            </span>
          )}
        </header>
      )}
      <Field label="Business name" dense>
        <TextInput
          value={storeName}
          onChange={(e) => setStoreName(e.target.value)}
          placeholder="Acme Trading"
          className="border-border-control bg-field hover:border-border-control-hover"
          required
        />
      </Field>
      <Field
        label="Workspace subdomain"
        hint={
          previewUrl
            ? `URL: ${previewUrl.replace(/^https?:\/\//, '')}`
            : 'Lowercase letters, digits, and hyphens.'
        }
        dense
      >
        <TextInput
          value={slug}
          onChange={(e) =>
            setHost(
              e.target.value
                .toLowerCase()
                .replace(/[^a-z0-9-]/g, '-')
                .slice(0, 63),
            )
          }
          placeholder="acme-trading"
          className="border-border-control bg-field hover:border-border-control-hover"
          required
        />
      </Field>
      <Field label="Company country" hint="Used to set up local accounting and tax defaults." dense>
        <TextInput
          autoComplete="country-name"
          value={country}
          onChange={(e) => setCountry(e.target.value)}
          placeholder="Egypt"
          className="border-border-control bg-field hover:border-border-control-hover"
          required
        />
      </Field>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <Field label="Book currency (optional)" hint="Three-letter ISO code." dense>
          <TextInput
            value={currency}
            maxLength={3}
            pattern="[A-Za-z]{3}"
            onChange={(e) => setCurrency(e.target.value.toUpperCase())}
            placeholder="EGP"
            className="border-border-control bg-field hover:border-border-control-hover"
          />
        </Field>
        <Field label="Company time zone (optional)" hint="Blank uses country default." dense>
          <TextInput
            value={timezone}
            onChange={(e) => setTimezone(e.target.value)}
            placeholder="Africa/Cairo"
            className="border-border-control bg-field hover:border-border-control-hover"
          />
        </Field>
      </div>
      <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
        Where no country default is available, the workspace starts with USD and UTC. You become the
        owner.
      </p>
      {error && (
        <p role="alert" className={cn(chromeText.xs, 'm-0 text-bad')}>
          {error}
        </p>
      )}
      <div
        className={cn(
          'flex items-center gap-2',
          embedded ? 'justify-end border-t border-border-muted pt-3' : 'justify-start pt-1',
        )}
      >
        {embedded && onCancel ? (
          <Btn variant="quiet" size="sm" type="button" onClick={onCancel} disabled={busy}>
            Cancel
          </Btn>
        ) : null}
        <Btn
          variant="primary"
          size="sm"
          type="submit"
          disabled={busy || !canSubmit}
          icon={<PlusIcon className="size-3.5" />}
        >
          {busy ? 'Creating…' : 'Create workspace'}
        </Btn>
      </div>
    </form>
  );
}

/**
 * Pending invitations, self-service workspace creation, and empty-account guidance
 * shared by the WorkspacePicker directory and tenantless ERP Home onboarding.
 */
export function WorkspaceOnboardingCards({
  response,
  onOpen,
  onCreated,
  onRetry,
  showEmptyState = true,
  className,
}: {
  readonly response: ErpWorkspacesResponse | undefined;
  readonly onOpen: (selection: ErpWorkspaceSelection) => void;
  readonly onCreated: (selection: ErpWorkspaceSelection) => void;
  readonly onRetry?: (() => void) | undefined;
  readonly showEmptyState?: boolean | undefined;
  readonly className?: string | undefined;
}) {
  const workspaces = response?.workspaces ?? [];
  const invitations = response?.invitations ?? [];
  const { canCreate: canCreateWorkspace } = useWorkspaceCreation(response);

  return (
    <>
      {(invitations.length > 0 || canCreateWorkspace) && (
        <div
          className={cn(
            'grid grid-cols-[repeat(auto-fill,minmax(min(100%,18rem),1fr))] items-start gap-3',
            className,
          )}
        >
          {invitations.map((invitation) => (
            <InvitationCard
              key={invitation.invitationId}
              invitation={invitation}
              onJoined={onOpen}
            />
          ))}
          {canCreateWorkspace && (
            <CreateWorkspaceForm
              baseDomain={response?.baseDomain}
              ownedCount={response?.ownedWorkspaceCount}
              maxOwned={response?.maxOwnedWorkspaces}
              onCreated={onCreated}
            />
          )}
        </div>
      )}
      {showEmptyState &&
        response &&
        workspaces.length === 0 &&
        invitations.length === 0 &&
        !canCreateWorkspace && <NoWorkspacesEmptyState onRetry={onRetry} />}
    </>
  );
}

/**
 * Full-page directory of the Linear ERP company workspaces this LinearBits
 * account belongs to, shaped like Supabase Studio's Projects view with
 * an uncluttered toolbar, workspace/usage split, and on-demand create modal.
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
        <Suspense fallback={null}>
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
              ? 'grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1fr)_19rem] xl:grid-cols-[minmax(0,1fr)_20.5rem]'
              : 'min-w-0',
          )}
        >
          <div className="min-w-0">
            <WorkspaceOnboardingCards
              response={response}
              onOpen={onOpen}
              onCreated={onCreated}
              onRetry={onRetry}
              showEmptyState
            />
            <DeletedWorkspaces workspaces={response?.deletedWorkspaces ?? []} />
          </div>
          {response && (invitations.length > 0 || canCreateWorkspace) ? (
            <WorkspaceUsageCard response={response} activeTenantId={activeTenantId} />
          ) : null}
        </div>
      )}

      <SectionedDialog
        open={createOpen && canCreateWorkspace}
        onClose={() => setCreateOpen(false)}
        size="medium"
        labelledBy="erp-new-workspace-title"
        describedBy="erp-new-workspace-description"
      >
        <DialogHeader
          id="erp-new-workspace-title"
          descriptionId="erp-new-workspace-description"
          leading={
            <span
              aria-hidden="true"
              className="grid size-8 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-100 text-accent"
            >
              <StoreIcon className="size-4" />
            </span>
          }
          title="New workspace"
          description={
            typeof response?.maxOwnedWorkspaces === 'number' && response.maxOwnedWorkspaces > 0
              ? `Create an isolated organization (${response.ownedWorkspaceCount ?? 0} of ${response.maxOwnedWorkspaces} used).`
              : 'Create an isolated organization with its first company and subdomain.'
          }
          onClose={() => setCreateOpen(false)}
        />
        <DialogSection>
          <CreateWorkspaceForm
            embedded
            baseDomain={response?.baseDomain}
            ownedCount={response?.ownedWorkspaceCount}
            maxOwned={response?.maxOwnedWorkspaces}
            onCancel={() => setCreateOpen(false)}
            onCreated={(selection) => {
              setCreateOpen(false);
              onCreated(selection);
            }}
          />
        </DialogSection>
      </SectionedDialog>
    </PageContainer>
  );
}
