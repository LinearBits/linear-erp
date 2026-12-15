import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import {
  ArrowRight,
  Building2,
  CheckCircle2,
  Code2,
  MailCheck,
  UserPlus,
  Wifi,
  WifiOff,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  INPUT_CLS,
  Notice,
  Skeleton,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { useWorkspaceCreation } from '../erpRuntime';
import { useAuthOptional } from '@/platform/session/authContext';
import { openAuthDialog } from '@/platform/session/authDialogStore';
import { ERP_PATHS } from '@erp/erpPaths';
import { ErpFormError } from '@erp/components/ErpFormError';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpWorkspaces, usePadAccountId } from '@erp/hooks/useErpWorkspaces';
import {
  acceptErpInvitationToken,
  erpEmailGate,
  erpInvitationErrorStatus,
  fetchErpInvitationByToken,
  provisionErpWorkspace,
  type ErpInvitationByToken,
} from '@erp/platform/bridgeApi';
import {
  checkTenantHostAvailability,
  fetchPublicInterviewSession,
  interviewCanvasWsUrl,
  type PublicInterviewSession,
} from '@erp/platform/publicApi';
import { connectErpWorkspace } from '@erp-platform/api/session';
import { ErpEmailGateNotice } from '../ErpEmailGateNotice';
import { PublicSiteFrame } from './PublicSiteFrame';

/* ── 1. Live Interview Canvas Guest (`/interview/:token`) ──────────────── */

export function InterviewGuestPage() {
  const { token = '' } = useParams();
  const [session, setSession] = useState<PublicInterviewSession | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [guestName, setGuestName] = useState('');
  const [joined, setJoined] = useState(false);
  const [code, setCode] = useState('');
  const [wsState, setWsState] = useState<'disconnected' | 'connecting' | 'connected'>(
    'disconnected',
  );
  const wsRef = useRef<WebSocket | null>(null);

  useEffect(() => {
    if (!token) {
      setError('Missing interview link token.');
      setLoading(false);
      return;
    }
    const ctrl = new AbortController();
    setLoading(true);
    setError(null);
    void fetchPublicInterviewSession(token, ctrl.signal)
      .then((res) => {
        setSession(res);
        setCode(res.initial_code ?? '');
        if (res.candidate_name) setGuestName(res.candidate_name);
      })
      .catch((err) => {
        if (!ctrl.signal.aborted) {
          setError(err instanceof Error ? err.message : 'Interview session not found or expired.');
        }
      })
      .finally(() => {
        if (!ctrl.signal.aborted) setLoading(false);
      });
    return () => ctrl.abort();
  }, [token]);

  useEffect(() => {
    if (!joined || !token || typeof WebSocket === 'undefined') return;
    setWsState('connecting');
    const ws = new WebSocket(interviewCanvasWsUrl(token));
    wsRef.current = ws;

    ws.onopen = () => {
      setWsState('connected');
      ws.send(JSON.stringify({ type: 'join', name: guestName.trim() || 'Candidate' }));
    };
    ws.onmessage = (evt) => {
      try {
        const msg = JSON.parse(String(evt.data)) as {
          type?: string;
          op?: { kind?: string; content?: string };
          state?: { content?: string };
        };
        if (msg.type === 'room_state' && typeof msg.state?.content === 'string') {
          setCode(msg.state.content);
        } else if (msg.op?.kind === 'code_update' && typeof msg.op.content === 'string') {
          setCode(msg.op.content);
        }
      } catch {
        // ignore non-JSON frames
      }
    };
    ws.onclose = () => setWsState('disconnected');
    ws.onerror = () => setWsState('disconnected');

    return () => {
      ws.close();
      wsRef.current = null;
    };
  }, [joined, token, guestName]);

  const handleCodeChange = (next: string) => {
    setCode(next);
    if (wsRef.current?.readyState === WebSocket.OPEN) {
      wsRef.current.send(
        JSON.stringify({ type: 'op', op: { kind: 'code_update', content: next } }),
      );
    }
  };

  return (
    <PublicSiteFrame showHeader={false}>
      <div className="mx-auto max-w-6xl space-y-6 px-4 py-10 sm:px-6">
        {loading ? (
          <div className="space-y-3">
            <Skeleton className="h-10 w-64" />
            <Skeleton className="h-96 w-full" />
          </div>
        ) : error || !session ? (
          <EmptyState
            icon={<Code2 />}
            title="Interview link unavailable"
            hint={error ?? 'This interview session may have ended or rotated its link.'}
          />
        ) : !joined ? (
          <section className="mx-auto max-w-lg rounded-[var(--radius)] border border-edge bg-panel p-6">
            <Chip tone="accent">Live Technical Interview</Chip>
            <h1 className="mt-3 text-2xl font-bold text-ink">
              {session.title || 'Collaborative Interview Canvas'}
            </h1>
            {session.company_name && (
              <p className={cn(chromeText.sm, 'mt-1 text-ink2')}>
                Hosted by {session.company_name}
              </p>
            )}
            <form
              onSubmit={(e) => {
                e.preventDefault();
                setJoined(true);
              }}
              className="mt-5 space-y-4"
            >
              <Field label="Your display name">
                <TextInput
                  value={guestName}
                  onChange={(e) => setGuestName(e.target.value)}
                  placeholder="Enter your name"
                  required
                />
              </Field>
              <Btn type="submit" variant="primary" icon={<ArrowRight className="size-3.5" />}>
                Join interview room
              </Btn>
            </form>
          </section>
        ) : (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--radius)] border border-edge bg-panel px-4 py-3">
              <div>
                <h1 className="text-lg font-bold text-ink">
                  {session.title || 'Interview Canvas'}
                </h1>
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  Participant: {guestName || 'Candidate'} · Language:{' '}
                  {session.language || 'plaintext'}
                </p>
              </div>
              <Chip
                tone={wsState === 'connected' ? 'good' : 'warn'}
                icon={
                  wsState === 'connected' ? (
                    <Wifi className="size-3" />
                  ) : (
                    <WifiOff className="size-3" />
                  )
                }
              >
                {wsState === 'connected'
                  ? 'Live synced'
                  : wsState === 'connecting'
                    ? 'Connecting…'
                    : 'Offline'}
              </Chip>
            </div>
            <div className="grid gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
              <section className="rounded-[var(--radius)] border border-edge bg-panel p-4">
                <h2 className={cn(chromeText.xs, 'font-semibold text-ink3 uppercase')}>
                  Problem statement
                </h2>
                <div className="mt-3 whitespace-pre-wrap text-sm leading-relaxed text-ink2">
                  {session.prompt || 'Follow your interviewer’s instructions on the live canvas.'}
                </div>
              </section>
              <section className="flex flex-col rounded-[var(--radius)] border border-edge bg-panel p-4">
                <h2 className={cn(chromeText.xs, 'mb-2 font-semibold text-ink3 uppercase')}>
                  Shared workspace editor
                </h2>
                <TextArea
                  rows={18}
                  value={code}
                  onChange={(e) => handleCodeChange(e.target.value)}
                  className="font-mono text-xs"
                  placeholder="Start typing your solution…"
                />
              </section>
            </div>
          </div>
        )}
      </div>
    </PublicSiteFrame>
  );
}

/* ── 3. Accept Team Invitation (`/accept-invite?token=...`) ────────────── */

const ENDED_INVITATIONS: Readonly<Record<string, { title: string; hint: string }>> = {
  accepted: {
    title: 'This invitation was already accepted',
    hint: 'The workspace is waiting in your list of workspaces.',
  },
  expired: {
    title: 'This invitation has expired',
    hint: 'Ask the workspace administrator to send you a new one.',
  },
  revoked: {
    title: 'This invitation was withdrawn',
    hint: 'Ask the workspace administrator if you still need access.',
  },
};

const MISSING_INVITATION = {
  title: 'We could not find this invitation',
  hint: 'The link may be incomplete. Your workspaces page lists every invitation waiting for your LinearBits account.',
};

const LINK_BUTTON_CLS =
  'inline-flex items-center gap-2 rounded-[var(--radius)] bg-accent px-4 py-2 text-sm font-semibold text-accent-ink';

function WorkspacesLink() {
  return (
    <Link to={ERP_PATHS.workspaces} className={LINK_BUTTON_CLS}>
      Open your workspaces <ArrowRight className="size-4" />
    </Link>
  );
}

function invitationPlace(invite: ErpInvitationByToken): string {
  const { companyName, tenantName } = invite;
  if (companyName && tenantName && companyName !== tenantName) {
    return `${companyName} (${tenantName})`;
  }
  return companyName || tenantName || 'the workspace';
}

/** Signed out: one LinearBits sign-in, then this page accepts the invitation. */
function InviteSignIn() {
  const asked = useRef(false);
  useEffect(() => {
    if (asked.current) return;
    asked.current = true;
    openAuthDialog({ tab: 'login', source: 'erp-accept-invite' });
  }, []);
  return (
    <div className="mt-4 space-y-4">
      <p className={cn(chromeText.sm, 'text-ink2')}>
        Sign in to LinearBits with the email address this invitation was sent to. You come straight
        back here to accept it, with no separate workspace password.
      </p>
      <div className="flex flex-wrap gap-2">
        <Btn
          variant="primary"
          onClick={() => openAuthDialog({ tab: 'login', source: 'erp-accept-invite' })}
        >
          Sign in to accept
        </Btn>
        <Btn
          variant="quiet"
          onClick={() => openAuthDialog({ tab: 'signup', source: 'erp-accept-invite' })}
        >
          Create a LinearBits account
        </Btn>
      </div>
    </div>
  );
}

type InviteLookup =
  | { readonly kind: 'loading' }
  | { readonly kind: 'ready'; readonly invite: ErpInvitationByToken }
  | { readonly kind: 'failed'; readonly error: unknown };

/** Signed in: the invitation as this account sees it, and a one-click join. */
function InviteForAccount({
  token,
  accountId,
}: {
  readonly token: string;
  readonly accountId: string;
}) {
  const navigate = useNavigate();
  const toast = useToast();
  const auth = useAuthOptional();
  const email = auth?.profile?.email?.trim() ?? '';
  const [attempt, setAttempt] = useState(0);
  const [lookup, setLookup] = useState<InviteLookup>({ kind: 'loading' });
  const [joining, setJoining] = useState(false);
  const [joinError, setJoinError] = useState<string | null>(null);

  useEffect(() => {
    const ctrl = new AbortController();
    setLookup({ kind: 'loading' });
    fetchErpInvitationByToken(token, ctrl.signal).then(
      (invite) => {
        if (ctrl.signal.aborted) return;
        // A server without token lookups still lists the invitation in-app.
        if (invite) setLookup({ kind: 'ready', invite });
        else void navigate(ERP_PATHS.workspaces, { replace: true });
      },
      (error: unknown) => {
        if (!ctrl.signal.aborted) setLookup({ kind: 'failed', error });
      },
    );
    return () => ctrl.abort();
  }, [token, attempt, navigate]);

  const retry = () => setAttempt((n) => n + 1);

  if (lookup.kind === 'loading') return <Skeleton className="mt-4 h-32 w-full" />;

  if (lookup.kind === 'failed') {
    const gate = erpEmailGate(lookup.error);
    if (gate) return <ErpEmailGateNotice gate={gate} onRetry={retry} />;
    return (
      <Notice
        className="mt-4"
        badge="Unavailable"
        badgeTone="warning"
        title="This invitation could not be opened"
        description={
          lookup.error instanceof Error && lookup.error.message
            ? lookup.error.message
            : 'Try again in a moment.'
        }
        actions={
          <>
            <Btn variant="ghost" onClick={retry}>
              Try again
            </Btn>
            <WorkspacesLink />
          </>
        }
      />
    );
  }

  const { invite } = lookup;
  const place = invitationPlace(invite);

  if (invite.status !== 'pending') {
    const ended = Object.hasOwn(ENDED_INVITATIONS, invite.status)
      ? (ENDED_INVITATIONS[invite.status] ?? MISSING_INVITATION)
      : MISSING_INVITATION;
    return (
      <div className="mt-4 space-y-4">
        <Notice
          badge="Not available"
          badgeTone="warning"
          title={ended.title}
          description={ended.hint}
        />
        <WorkspacesLink />
      </div>
    );
  }

  if (!invite.emailMatches) {
    const invited = invite.invitedEmail || 'another email address';
    return (
      <div className="mt-4 space-y-4">
        <Notice
          badge="Different account"
          badgeTone="warning"
          title={`This invitation is for ${invited}`}
          description={`You are signed in to LinearBits as ${email || 'another account'}. Sign in as ${invited} to accept it, or ask ${place} to invite ${email || 'this account'} instead.`}
          actions={
            <Btn
              variant="primary"
              onClick={() => {
                void auth?.signOut().then((res) => {
                  if (res.error) toast.push(res.error, 'error');
                });
              }}
            >
              Switch account
            </Btn>
          }
        />
        <WorkspacesLink />
      </div>
    );
  }

  const join = async () => {
    setJoining(true);
    setJoinError(null);
    try {
      const joined = await acceptErpInvitationToken(token);
      invalidateErpResources('pad:workspaces');
      connectErpWorkspace(
        {
          tenantId: joined.tenantId,
          ...(joined.companyId ? { companyId: joined.companyId } : {}),
        },
        accountId,
      );
      toast.push(`You joined ${place}.`, 'success');
      void navigate(ERP_PATHS.workspace);
    } catch (err) {
      setJoining(false);
      // The invitation changed since the page loaded: show its new state.
      const status = erpInvitationErrorStatus(err);
      if (status === 'email_mismatch') {
        setLookup({ kind: 'ready', invite: { ...invite, emailMatches: false } });
      } else if (status) {
        setLookup({ kind: 'ready', invite: { ...invite, status } });
      } else {
        setJoinError(err instanceof Error ? err.message : 'Could not accept the invitation.');
      }
    }
  };

  return (
    <div className="mt-4 space-y-4">
      <p className={cn(chromeText.sm, 'text-ink2')}>
        You have been invited to join <strong className="text-ink">{place}</strong>.
      </p>
      <p className={cn(chromeText.xs, 'text-ink3')}>
        You join as <span className="font-mono text-ink2">{email || invite.invitedEmail}</span>,
        your LinearBits account. There is no separate workspace password.
      </p>
      {joinError && <ErpFormError>{joinError}</ErpFormError>}
      <Btn
        variant="primary"
        disabled={joining}
        icon={<ArrowRight className="size-3.5" />}
        onClick={() => void join()}
      >
        {joining
          ? 'Joining…'
          : `Join ${invite.companyName || invite.tenantName || 'the workspace'}`}
      </Btn>
    </div>
  );
}

export function AcceptInvitePage() {
  const [params] = useSearchParams();
  const token = params.get('token')?.trim() ?? '';
  const account = usePadAccountId();

  return (
    <PublicSiteFrame showHeader={false}>
      <div className="mx-auto max-w-lg px-4 py-14 sm:px-6">
        <section className="rounded-[var(--radius)] border border-edge bg-panel p-6">
          <Chip tone="accent" icon={<MailCheck className="size-3" />}>
            Workspace invitation
          </Chip>
          <h1 className="mt-3 text-2xl font-bold text-ink">Accept your invitation</h1>
          {!token ? (
            <Notice
              className="mt-4"
              badge="Missing token"
              badgeTone="warning"
              title="No invitation token found in this link"
              description="Open the exact invitation link from your email, or find the invitation in your workspaces."
              actions={<WorkspacesLink />}
            />
          ) : account.loading ? (
            <Skeleton className="mt-4 h-32 w-full" />
          ) : !account.id ? (
            <InviteSignIn />
          ) : (
            <InviteForAccount key={`${account.id}:${token}`} token={token} accountId={account.id} />
          )}
        </section>
      </div>
    </PublicSiteFrame>
  );
}

/* ── 4. Guided Tenant Onboarding Wizard (`/onboarding`) ────────────────── */

export function TenantOnboardingPage() {
  const toast = useToast();
  const account = usePadAccountId();
  const directory = useErpWorkspaces();
  const [storeName, setStoreName] = useState('');
  const [host, setHost] = useState('');
  const [industry, setIndustry] = useState('retail');
  const [country, setCountry] = useState('Egypt');
  const [currency, setCurrency] = useState('EGP');
  const [phone, setPhone] = useState('');
  const [taxRate, setTaxRate] = useState('14');
  const [hostStatus, setHostStatus] = useState<{
    checked: string;
    available: boolean;
    reason?: string | undefined;
  } | null>(null);
  const [checking, setChecking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [createdTenantId, setCreatedTenantId] = useState<string | null>(null);

  const handleCheckHost = async () => {
    const clean = host
      .trim()
      .toLowerCase()
      .replace(/[^a-z0-9-]/g, '');
    if (!clean) return;
    setHost(clean);
    setChecking(true);
    try {
      const res = await checkTenantHostAvailability(clean);
      setHostStatus({ checked: clean, available: Boolean(res.available), reason: res.reason });
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Host check failed.', 'error');
    } finally {
      setChecking(false);
    }
  };

  const handleProvision = async (e: FormEvent) => {
    e.preventDefault();
    if (!storeName.trim() || !host.trim()) return;
    setBusy(true);
    try {
      const parsedTax = taxRate.trim() !== '' ? Number(taxRate) : undefined;
      const res = await provisionErpWorkspace({
        storeName: storeName.trim(),
        host: host.trim().toLowerCase(),
        industry,
        country: country.trim() || undefined,
        currency: currency.trim().toUpperCase() || undefined,
        phone: phone.trim() || undefined,
        salesTaxRate: parsedTax !== undefined && Number.isFinite(parsedTax) ? parsedTax : undefined,
      });
      directory.reload();
      setCreatedTenantId(res?.tenantId || 'ready');
      toast.push('Your workspace has been provisioned!', 'success');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not provision workspace.', 'error');
    } finally {
      setBusy(false);
    }
  };

  const { canCreate, selfServe } = useWorkspaceCreation(directory.data);
  const selfServeBlocked = account.id ? !canCreate : !selfServe;

  return (
    <PublicSiteFrame showHeader={false}>
      <div className="mx-auto max-w-2xl px-4 py-12 sm:px-6">
        <section className="rounded-[var(--radius)] border border-edge bg-panel p-6">
          <Chip tone="accent" icon={<Building2 className="size-3" />}>
            Workspace Setup
          </Chip>
          <h1 className="mt-3 text-2xl font-bold text-ink">
            {selfServeBlocked ? 'Access Linear ERP' : 'Launch your Linear ERP workspace'}
          </h1>

          {account.loading || (account.id && directory.loading && !directory.data) ? (
            <p role="status" className="mt-6 text-ink2">
              Checking workspace access…
            </p>
          ) : !account.id && selfServe ? (
            <div className="mt-6 space-y-4">
              <Notice
                badge="LinearBits Account"
                title="Sign in to create an ERP workspace"
                description="Your LinearBits account owns your ERP workspaces so you can switch across sales, finance, HR, and inventory with one session."
              />
              <div className="flex flex-wrap gap-2">
                <Btn
                  type="button"
                  variant="primary"
                  onClick={() => openAuthDialog({ tab: 'signup', source: 'erp-onboarding' })}
                >
                  Create LinearBits account
                </Btn>
                <Btn
                  type="button"
                  variant="quiet"
                  onClick={() => openAuthDialog({ tab: 'login', source: 'erp-onboarding' })}
                >
                  Sign in
                </Btn>
              </div>
            </div>
          ) : selfServeBlocked && !createdTenantId ? (
            <div className="mt-6 space-y-4">
              <Notice
                badge="Restricted"
                badgeTone="warning"
                title="Self-service workspace provisioning is currently disabled"
                description="Ask a workspace owner for an invitation, open an existing workspace, or request a demo."
              />
              <div className="flex flex-wrap gap-2">
                <Link
                  to={ERP_PATHS.workspaces}
                  className="inline-flex items-center gap-2 rounded-[var(--radius)] bg-accent px-4 py-2 text-sm font-semibold text-accent-ink"
                >
                  Open workspaces <ArrowRight className="size-4" />
                </Link>
                <Link
                  to={`${ERP_PATHS.home}#demo`}
                  className="inline-flex items-center gap-2 rounded-[var(--radius)] border border-edge px-4 py-2 text-sm font-medium text-ink"
                >
                  Request a demo
                </Link>
              </div>
            </div>
          ) : createdTenantId ? (
            <div className="mt-6 space-y-4">
              <div className="flex items-center gap-2 rounded-[var(--radius)] border border-good/40 bg-goodbg px-4 py-3 text-sm text-good">
                <CheckCircle2 className="size-4 shrink-0" />
                Workspace "{storeName}" is live!
              </div>
              <Link
                to={
                  createdTenantId !== 'ready'
                    ? `${ERP_PATHS.workspace}?tenant=${encodeURIComponent(createdTenantId)}`
                    : ERP_PATHS.workspace
                }
                className="inline-flex items-center gap-2 rounded-[var(--radius)] bg-accent px-5 py-2.5 text-sm font-semibold text-accent-ink"
              >
                Enter workspace <ArrowRight className="size-4" />
              </Link>
            </div>
          ) : (
            <form onSubmit={(e) => void handleProvision(e)} className="mt-6 space-y-4">
              <Field label="Business / store name">
                <TextInput
                  value={storeName}
                  onChange={(e) => setStoreName(e.target.value)}
                  placeholder="e.g. Noor Retail Market"
                  required
                />
              </Field>
              <Field label="Workspace subdomain" hint="Lowercase letters, digits, and hyphens.">
                <div className="flex gap-2">
                  <TextInput
                    value={host}
                    onChange={(e) => {
                      setHost(e.target.value);
                      setHostStatus(null);
                    }}
                    placeholder="noor-market"
                    className="flex-1 font-mono"
                    required
                  />
                  <Btn
                    type="button"
                    variant="quiet"
                    disabled={checking || !host.trim()}
                    onClick={() => void handleCheckHost()}
                  >
                    {checking ? 'Checking…' : 'Check availability'}
                  </Btn>
                </div>
                {hostStatus && (
                  <div className="mt-1.5">
                    <Chip tone={hostStatus.available ? 'good' : 'bad'}>
                      {hostStatus.available
                        ? `${hostStatus.checked} is available`
                        : hostStatus.reason || `${hostStatus.checked} is unavailable`}
                    </Chip>
                  </div>
                )}
              </Field>
              <div className="grid gap-3 sm:grid-cols-2">
                <Field label="Industry">
                  <select
                    className={INPUT_CLS}
                    value={industry}
                    onChange={(e) => setIndustry(e.target.value)}
                  >
                    <option value="retail">Retail</option>
                    <option value="restaurant">Restaurant / Cafe</option>
                    <option value="clothing">Apparel & Fashion</option>
                    <option value="wholesale">Wholesale & B2B</option>
                    <option value="services">Services & Operations</option>
                  </select>
                </Field>
                <Field label="Base currency">
                  <TextInput value={currency} onChange={(e) => setCurrency(e.target.value)} />
                </Field>
              </div>
              <div className="grid gap-3 sm:grid-cols-3">
                <Field label="Country">
                  <TextInput value={country} onChange={(e) => setCountry(e.target.value)} />
                </Field>
                <Field label="Sales tax (%)">
                  <TextInput
                    type="number"
                    min="0"
                    max="100"
                    step="0.5"
                    value={taxRate}
                    onChange={(e) => setTaxRate(e.target.value)}
                  />
                </Field>
                <Field label="Phone">
                  <TextInput value={phone} onChange={(e) => setPhone(e.target.value)} />
                </Field>
              </div>
              <div className="pt-2">
                <Btn
                  type="submit"
                  variant="primary"
                  disabled={busy || !storeName.trim() || !host.trim()}
                >
                  {busy ? 'Creating workspace…' : 'Create workspace'}
                </Btn>
              </div>
            </form>
          )}
        </section>
      </div>
    </PublicSiteFrame>
  );
}

/* ── 5. Customer / Workspace Sign-up (`/customer-signup`) ──────────────── */

/**
 * One LinearBits sign-up instead of a separate ERP password account. Without
 * `?company=` a signed-in visitor goes on to set up a workspace; with it, the
 * page explains that the business grants customer-portal access to the email.
 */
export function PublicCustomerSignupPage() {
  const [params] = useSearchParams();
  const company = params.get('company')?.trim() ?? '';
  const account = usePadAccountId();
  const auth = useAuthOptional();
  const email = auth?.profile?.email?.trim() ?? '';
  const navigate = useNavigate();
  const asked = useRef(false);

  useEffect(() => {
    if (account.loading || account.id || asked.current) return;
    asked.current = true;
    openAuthDialog({ tab: 'signup', source: 'erp-customer-signup' });
  }, [account.loading, account.id]);

  useEffect(() => {
    if (account.id && !company) void navigate(ERP_PATHS.onboarding, { replace: true });
  }, [account.id, company, navigate]);

  return (
    <PublicSiteFrame showHeader={false}>
      <div className="mx-auto max-w-lg px-4 py-14 sm:px-6">
        <section className="rounded-[var(--radius)] border border-edge bg-panel p-6">
          <Chip tone="accent" icon={<UserPlus className="size-3" />}>
            {company ? 'Customer account' : 'Get started'}
          </Chip>
          <h1 className="mt-3 text-2xl font-bold text-ink">
            {company ? 'Create your customer account' : 'Create your LinearBits account'}
          </h1>
          <p className={cn(chromeText.sm, 'mt-1 text-ink2')}>
            {company
              ? 'One LinearBits account shows your invoices, order history, loyalty balance, and support tickets with this business.'
              : 'One LinearBits account runs your business workspace, Learn, and Jobs with a single sign-in.'}
          </p>
          {account.loading ? (
            <Skeleton className="mt-5 h-10 w-full" />
          ) : !account.id ? (
            <div className="mt-5 flex flex-wrap gap-2">
              <Btn
                variant="primary"
                onClick={() => openAuthDialog({ tab: 'signup', source: 'erp-customer-signup' })}
              >
                Create LinearBits account
              </Btn>
              <Btn
                variant="quiet"
                onClick={() => openAuthDialog({ tab: 'login', source: 'erp-customer-signup' })}
              >
                I already have an account
              </Btn>
            </div>
          ) : company ? (
            <div className="mt-5 space-y-4">
              <Notice
                badge="Signed in"
                title={email ? `You are signed in as ${email}` : 'You are signed in to LinearBits'}
                description="The business gives customers access to its portal. Ask them to add this email as a customer, and the portal appears under your workspaces."
              />
              <div className="flex flex-wrap gap-2">
                <Link to={ERP_PATHS.workspaces} className={LINK_BUTTON_CLS}>
                  Open your workspaces <ArrowRight className="size-4" />
                </Link>
                <Link
                  to={ERP_PATHS.onboarding}
                  className="inline-flex items-center gap-2 rounded-[var(--radius)] border border-edge px-4 py-2 text-sm font-medium text-ink"
                >
                  Set up your own business
                </Link>
              </div>
            </div>
          ) : (
            <Skeleton className="mt-5 h-10 w-full" />
          )}
        </section>
      </div>
    </PublicSiteFrame>
  );
}
