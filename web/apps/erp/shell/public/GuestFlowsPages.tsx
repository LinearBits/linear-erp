import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowRight, MailCheck, UserPlus } from 'lucide-react';
import { Btn, Chip, chromeText, cn, Notice, Skeleton, useToast } from '@linearbits/sdk/ui';
import { useAuthOptional } from '@/platform/session/authContext';
import { openAuthDialog } from '@/platform/session/authDialogStore';
import { ERP_PATHS } from '@erp/erpPaths';
import { ErpFormError } from '@erp/components/ErpFormError';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { usePadAccountId } from '@erp/hooks/useErpWorkspaces';
import {
  acceptErpInvitationToken,
  erpEmailGate,
  erpInvitationErrorStatus,
  fetchErpInvitationByToken,
  type ErpInvitationByToken,
} from '@erp/platform/bridgeApi';
import { connectErpWorkspace } from '@erp-platform/api/session';
import { ErpEmailGateNotice } from '../ErpEmailGateNotice';
import { PublicSiteFrame } from './PublicSiteFrame';

export { InterviewGuestPage } from './InterviewGuestPage';
export { TenantOnboardingPage } from './TenantOnboardingPage';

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
