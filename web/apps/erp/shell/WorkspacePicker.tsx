import { Suspense, lazy, useEffect, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowRight,
  Award,
  Building2,
  Check,
  Globe,
  Loader2,
  MailOpen,
  Plus,
  ServerCog,
  Sparkles,
  Store,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  Notice,
  TextInput,
} from '@linearbits/sdk/ui';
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
  fetchErpCertifications,
  provisionErpWorkspace,
  type ErpEmployeeCertification,
  type ErpWorkspaceInvitation,
  type ErpWorkspacesResponse,
} from '@erp/platform/bridgeApi';
import { WorkspaceCard } from './WorkspaceCard';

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
    <article className="erp-workspace-card flex flex-col gap-3 rounded-[var(--radius)] border border-dashed border-accent bg-panel p-4">
      <header className="flex items-start gap-3">
        <span
          aria-hidden="true"
          className="grid size-10 shrink-0 place-items-center rounded-[var(--radius)] bg-accentbg text-ink"
        >
          <MailOpen className="size-4" />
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
            <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" />
          ) : (
            <ArrowRight className="size-3.5" />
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
  onCreated,
}: {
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
      className="erp-workspace-card flex flex-col gap-3 rounded-[var(--radius)] border border-dashed border-edge2 bg-panel p-4"
    >
      <header className="flex items-center gap-2">
        <Store aria-hidden="true" className="size-4 text-accent" />
        <h2 className={cn(chromeText.title, 'text-ink')}>New workspace</h2>
      </header>
      <Field label="Business name" dense>
        <TextInput
          value={storeName}
          onChange={(e) => setStoreName(e.target.value)}
          placeholder="Acme Trading"
          required
        />
      </Field>
      <Field label="Workspace address" hint="Lowercase letters, digits, and hyphens." dense>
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
          required
        />
      </Field>
      <Field label="Company country" hint="Used to set up local accounting and tax defaults." dense>
        <TextInput
          autoComplete="country-name"
          value={country}
          onChange={(e) => setCountry(e.target.value)}
          placeholder="Egypt"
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
        />
      </Field>
      <Field label="Company time zone (optional)" hint="Leave blank for the country default." dense>
        <TextInput
          value={timezone}
          onChange={(e) => setTimezone(e.target.value)}
          placeholder="Africa/Cairo"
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
        icon={<Plus className="size-3.5" />}
      >
        {busy ? 'Creating…' : 'Create workspace'}
      </Btn>
    </form>
  );
}

/** The unified workspace launcher: LinearBits account → ERP workspaces it can open. */
export function WorkspacePicker({
  response,
  error,
  loading,
  activeTenantId,
  activeCompanyId,
  onOpen,
  onCreated,
  onEnterPersonal,
  onRetry,
}: {
  readonly response: ErpWorkspacesResponse | undefined;
  readonly error: string | null;
  readonly loading: boolean;
  readonly activeTenantId: string | null;
  readonly activeCompanyId?: string | undefined;
  readonly onOpen: (selection: ErpWorkspaceSelection) => void;
  readonly onCreated: (selection: ErpWorkspaceSelection) => void;
  readonly onEnterPersonal?: (() => void) | undefined;
  readonly onRetry: () => void;
}) {
  const workspaces = response?.workspaces ?? [];
  const invitations = response?.invitations ?? [];
  const [query, setQuery] = useState('');
  const needle = query.trim().toLocaleLowerCase();
  const matchesQuery = (name: string) => name.toLocaleLowerCase().includes(needle);
  const shownWorkspaces = workspaces
    .flatMap((workspace) => {
      const companyMatches = needle
        ? workspace.companies.filter((company) => matchesQuery(company.name))
        : [];
      const workspaceMatches = matchesQuery(workspace.tenantName);
      if (!workspaceMatches && companyMatches.length === 0) return [];
      return [
        {
          workspace,
          matchedCompanyId:
            !workspaceMatches && companyMatches.length === 1 ? companyMatches[0]?.id : undefined,
        },
      ];
    })
    .sort(
      (left, right) =>
        Number(right.workspace.tenantId === activeTenantId) -
        Number(left.workspace.tenantId === activeTenantId),
    );
  const [certifications, setCertifications] = useState<readonly ErpEmployeeCertification[]>([]);

  useEffect(() => {
    if (!response || workspaces.length === 0) {
      setCertifications([]);
      return;
    }
    const controller = new AbortController();
    void fetchErpCertifications({}, controller.signal)
      .then((rows) => {
        if (!controller.signal.aborted) setCertifications(rows);
      })
      .catch(() => {
        if (!controller.signal.aborted) setCertifications([]);
      });
    return () => controller.abort();
  }, [response, workspaces.length]);
  const { canCreate: canCreateWorkspace } = useWorkspaceCreation(response);
  const gate = erpEmailGate(error);
  const adminUrl = platformAdminUrl();
  return (
    <ErpPage
      icon={Building2}
      eyebrow="Linear ERP"
      title="Workspaces"
      description="Each workspace is one business: its companies, modules, and people. Your LinearBits account opens them directly."
      actions={
        <div className="flex flex-wrap items-center gap-2">
          <Link
            to={ERP_PATHS.publicSite}
            className="inline-flex h-8 items-center gap-1.5 rounded-[var(--radius)] border border-edge bg-panel px-3 text-xs font-medium text-ink2 hover:bg-panel2 hover:text-ink"
          >
            <Globe aria-hidden="true" className="size-3.5" />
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
              className="inline-flex h-8 items-center gap-1.5 rounded-[var(--radius)] border border-edge bg-panel px-3 text-xs font-medium text-ink hover:bg-panel2"
            >
              <ServerCog aria-hidden="true" className="size-3.5" />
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
      {(workspaces.length > 3 ||
        workspaces.some((workspace) => workspace.companies.length > 1) ||
        needle) && (
        <TextInput
          type="search"
          className="mb-3 max-w-sm"
          aria-label="Find a workspace or company"
          placeholder="Find a workspace or company"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
        />
      )}
      {loading && !response ? (
        <p className={cn(chromeText.sm, 'flex items-center gap-2 text-ink3')}>
          <Loader2 aria-hidden="true" className="size-4 animate-spin motion-reduce:animate-none" />{' '}
          Looking up your workspaces…
        </p>
      ) : (
        <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,17rem),1fr))] gap-3">
          {onEnterPersonal && (
            <div className="erp-card flex flex-col justify-between gap-3 rounded-[var(--radius)] border p-4">
              <div className="flex items-start gap-2.5">
                <span
                  aria-hidden="true"
                  className="erp-chip erp-chip--solid size-9"
                  data-erp-hue="cyan"
                >
                  <Sparkles className="size-4" />
                </span>
                <div className="min-w-0 flex-1">
                  <h2 className={cn(chromeText.sm, 'font-semibold text-ink')}>
                    Personal & Learning Mode
                  </h2>
                  <p className={cn(chromeText.xs, 'mt-0.5 text-ink3')}>
                    Learn Studio, Practice & Dojo, Memory House, Big O City, Jobs, Docs, and Tools —
                    no company tenant required.
                  </p>
                </div>
              </div>
              <div className="flex items-center justify-between gap-2">
                {activeTenantId === null && (
                  <Chip tone="accent" icon={<Check className="size-3" />}>
                    Active
                  </Chip>
                )}
                <Btn variant="quiet" onClick={onEnterPersonal} className="ml-auto">
                  Open Personal Mode
                </Btn>
              </div>
            </div>
          )}
          {invitations.map((invitation) => (
            <InvitationCard
              key={invitation.invitationId}
              invitation={invitation}
              onJoined={onOpen}
            />
          ))}
          {shownWorkspaces.map(({ workspace, matchedCompanyId }) => (
            <WorkspaceCard
              key={workspace.tenantId}
              workspace={workspace}
              active={workspace.tenantId === activeTenantId}
              activeCompanyId={activeCompanyId}
              matchedCompanyId={matchedCompanyId}
              onOpen={onOpen}
            />
          ))}
          {workspaces.length > 0 && shownWorkspaces.length === 0 && (
            <p className={cn(chromeText.sm, 'col-span-full text-ink3')} role="status">
              No workspaces or companies match.
            </p>
          )}
          {canCreateWorkspace && <CreateWorkspaceForm onCreated={onCreated} />}
        </div>
      )}
      {certifications.length > 0 && (
        <section
          aria-label="Synced Learn certifications"
          className="mt-6 rounded-[var(--radius)] border border-edge bg-panel p-4"
        >
          <header className="mb-3 flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Award aria-hidden="true" className="size-4 text-accent" />
              <h2 className={cn(chromeText.title, 'text-ink')}>Synced Learn & HR Certifications</h2>
            </div>
            <Chip tone="good">{certifications.length} synced</Chip>
          </header>
          <ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,16rem),1fr))] gap-2.5">
            {certifications.map((cert) => (
              <li
                key={cert.id}
                className="flex flex-col gap-1 rounded-[var(--radius)] border border-edge/80 bg-panel2/40 p-3"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className={cn(chromeText.sm, 'truncate font-semibold text-ink')}>
                    {cert.title}
                  </span>
                  <Chip tone={cert.status === 'active' ? 'good' : 'warn'}>{cert.status}</Chip>
                </div>
                <span className={cn(chromeText.xs, 'truncate text-ink3')}>
                  {[cert.tenantName, cert.companyName, cert.issuer].filter(Boolean).join(' · ')}
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}
      {response && workspaces.length === 0 && invitations.length === 0 && !canCreateWorkspace && (
        <EmptyState
          className="mt-6"
          icon={<Building2 />}
          title="No ERP workspace is linked to this account"
          hint="Ask a workspace owner to invite the email you sign in to LinearBits with."
        />
      )}
    </ErpPage>
  );
}
