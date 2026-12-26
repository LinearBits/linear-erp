import { Suspense, lazy, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowRightIcon,
  Building2Icon,
  GlobeIcon,
  Loader2Icon,
  MailOpenIcon,
  PlusIcon,
  ServerCogIcon,
  StoreIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Field, Notice, TextInput } from '@linearbits/sdk/ui';
import { platformAdminUrl } from '@/lib/adminUrl';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { useWorkspaceCreation } from './erpRuntime';
import { ERP_PATHS } from '@erp/erpPaths';
import { humanize } from '@erp/kit/entity';
import { ErpPage } from '@erp/components/ErpPage';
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
  const [error, setError] = useState<string | null>(null);
  const expires = new Date(invitation.expiresAt);
  const accept = async () => {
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
      setError(err instanceof Error ? err.message : 'Could not accept the invitation.');
      setBusy(false);
    }
  };
  return (
    <article className="erp-workspace-card flex flex-col gap-3 rounded-[var(--radius)] border border-dashed border-border-brand bg-surface-100 p-4">
      <header className="flex items-start gap-3">
        <span
          aria-hidden="true"
          className="grid size-10 shrink-0 place-items-center rounded-[var(--radius)] bg-accentbg text-ink"
        >
          <MailOpenIcon className="size-4" />
        </span>
        <div className="min-w-0 flex-1">
          <p className={cn(chromeText.xs, 'font-medium text-ink2')}>Invitation</p>
          <h2 className={cn(chromeText.title, 'truncate text-ink')}>{invitation.tenantName}</h2>
          <p className={cn(chromeText.xs, 'truncate text-ink3')}>
            {[invitation.companyName, humanize(invitation.role)].filter(Boolean).join(' · ')}
          </p>
        </div>
      </header>
      <p className={cn(chromeText.xs, 'text-ink3')}>
        {invitation.invitedBy ? `${invitation.invitedBy} invited you. ` : ''}
        {Number.isNaN(expires.getTime())
          ? ''
          : `The invitation expires ${expires.toLocaleDateString(undefined, { dateStyle: 'medium' })}.`}
      </p>
      {error && <ErpFormError>{error}</ErpFormError>}
      <Btn
        variant="primary"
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
  onCreated,
}: {
  readonly baseDomain?: string | undefined;
  readonly ownedCount?: number | undefined;
  readonly maxOwned?: number | undefined;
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
      className="erp-workspace-card flex flex-col gap-3 rounded-[var(--radius)] border border-dashed border-border-control bg-surface-100 p-4"
    >
      <header className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <StoreIcon aria-hidden="true" className="size-4 text-accent" />
          <h2 className={cn(chromeText.title, 'text-ink')}>New workspace</h2>
        </div>
        {typeof maxOwned === 'number' && maxOwned > 0 && (
          <span className={cn(chromeText.xs, 'tabular-nums text-ink3')}>
            {`${ownedCount ?? 0} / ${maxOwned}`}
          </span>
        )}
      </header>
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
      <Field
        label="Book currency (optional)"
        hint="Use the three-letter code. Leave blank for the country default."
        dense
      >
        <TextInput
          value={currency}
          maxLength={3}
          pattern="[A-Za-z]{3}"
          onChange={(e) => setCurrency(e.target.value.toUpperCase())}
          placeholder="EGP"
          className="border-border-control bg-field hover:border-border-control-hover"
        />
      </Field>
      <Field label="Company time zone (optional)" hint="Leave blank for the country default." dense>
        <TextInput
          value={timezone}
          onChange={(e) => setTimezone(e.target.value)}
          placeholder="Africa/Cairo"
          className="border-border-control bg-field hover:border-border-control-hover"
        />
      </Field>
      <p className={cn(chromeText.xs, 'text-ink3')}>
        Where no country default is available, the workspace starts with USD and UTC. You become the
        owner.
      </p>
      {error && (
        <p role="alert" className={cn(chromeText.xs, 'text-bad')}>
          {error}
        </p>
      )}
      <Btn
        variant="good"
        type="submit"
        className="self-start"
        disabled={busy || !canSubmit}
        icon={<PlusIcon className="size-3.5" />}
      >
        {busy ? 'Creating…' : 'Create workspace'}
      </Btn>
    </form>
  );
}

/** The unified workspace launcher: LinearBits account → ERP workspaces it can open. */
/**
 * Pending invitations, self-service workspace creation, and empty-account guidance
 * shared by the WorkspacePicker directory and tenantless ERP Home onboarding.
 */
export function WorkspaceOnboardingCards({
  response,
  onOpen,
  onCreated,
  showEmptyState = true,
  className,
}: {
  readonly response: ErpWorkspacesResponse | undefined;
  readonly onOpen: (selection: ErpWorkspaceSelection) => void;
  readonly onCreated: (selection: ErpWorkspaceSelection) => void;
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
            'grid grid-cols-[repeat(auto-fill,minmax(min(100%,17rem),1fr))] items-start gap-3',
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
        !canCreateWorkspace && (
          <EmptyState
            className="mt-6"
            icon={<Building2Icon />}
            title="No ERP workspace is linked to this account"
            hint="Ask a workspace owner to invite the email you sign in to LinearBits with."
          />
        )}
    </>
  );
}

/**
 * Full-page directory of the Linear ERP company workspaces this LinearBits
 * account belongs to, with invitation acceptance and self-service workspace creation.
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
  const workspaces = response?.workspaces ?? [];
  const gate = erpEmailGate(error);
  const adminUrl = platformAdminUrl();
  return (
    <ErpPage
      size="default"
      icon={Building2Icon}
      eyebrow="Linear ERP"
      title="Workspaces"
      description="Choose a workspace and company to open its records, apps and team."
      actions={
        <div className="flex flex-wrap items-center gap-2">
          <Link
            to={ERP_PATHS.home}
            className="inline-flex h-8 items-center gap-1.5 rounded-[var(--radius)] border border-border-control bg-control px-3 text-xs font-medium text-ink2 transition-colors hover:border-border-control-hover hover:bg-surface-100 hover:text-ink"
          >
            <GlobeIcon aria-hidden="true" className="size-3.5" />
            Product site
          </Link>
          {response?.canLaunchPlatformAdmin && (
            <a
              href={adminUrl}
              onClick={(e) => {
                if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
                e.preventDefault();
                navigateToAppUrl(adminUrl);
              }}
              className="inline-flex h-8 items-center gap-1.5 rounded-[var(--radius)] border border-border-control bg-control px-3 text-xs font-medium text-ink transition-colors hover:border-border-control-hover hover:bg-surface-100"
            >
              <ServerCogIcon aria-hidden="true" className="size-3.5" />
              Platform Admin
            </a>
          )}
        </div>
      }
    >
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
      ) : (
        <>
          {workspaces.length > 0 && (
            <WorkspaceDirectory
              workspaces={workspaces}
              activeTenantId={activeTenantId}
              activeCompanyId={activeCompanyId}
              baseDomain={response?.baseDomain}
              onOpen={onOpen}
            />
          )}
          <WorkspaceOnboardingCards
            response={response}
            onOpen={onOpen}
            onCreated={onCreated}
            showEmptyState
            className={workspaces.length > 0 ? 'mt-6 border-t border-border-muted pt-5' : undefined}
          />
          <DeletedWorkspaces workspaces={response?.deletedWorkspaces ?? []} />
        </>
      )}
    </ErpPage>
  );
}
