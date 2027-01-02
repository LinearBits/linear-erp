import { Fragment, Suspense, lazy, useEffect, useRef, type ReactNode } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { BoxesIcon, Building2Icon, ShieldCheckIcon, WorkflowIcon } from 'lucide-react';
import { ProductAuthGate } from '@/shell/auth/ProductAuthGate';
import { ERP_LAUNCH_PARAMS } from '@erp/erpPaths';
import { ErpLoading } from '@erp/components/ErpLoading';
import { useErpSession } from '@erp/hooks/useErpSession';
import { useErpWorkspaces, usePadAccountId } from '@erp/hooks/useErpWorkspaces';
import { currentSessionOwner, resetErpSession } from '@erp-platform/api/session';
import { erpEmailGate, openableSelection } from '@erp/platform/bridgeApi';
import { pickInitialWorkspace } from '@erp/platform/initialWorkspace';

const ErpEmailGateNotice = lazy(() =>
  import('./ErpEmailGateNotice').then((m) => ({ default: m.ErpEmailGateNotice })),
);

function ErpGuestGate() {
  useEffect(() => {
    if (typeof document === 'undefined') return;
    const prev = document.title;
    document.title = 'Linear ERP · LinearBits';
    return () => {
      document.title = prev;
    };
  }, []);
  return (
    <ProductAuthGate
      variant="erp"
      headingLevel="h1"
      icon={<Building2Icon aria-hidden="true" />}
      eyebrow="Linear ERP"
      title="Open your ERP workspace"
      lede="Sign in with your LinearBits account to access sales, inventory, finance, and people in one place."
      features={[
        { icon: <BoxesIcon aria-hidden="true" />, label: 'Connected modules' },
        { icon: <WorkflowIcon aria-hidden="true" />, label: 'Visual workflows' },
        { icon: <ShieldCheckIcon aria-hidden="true" />, label: 'Workspace roles' },
      ]}
    />
  );
}

/**
 * Pad account → ERP session. Guests meet the sign-in gate; members with one
 * workspace (or a remembered one) go straight in; everyone else picks.
 */
export function WorkspaceGate({
  children,
  backgroundDirectory = false,
}: {
  readonly children: ReactNode;
  readonly backgroundDirectory?: boolean;
}) {
  const account = usePadAccountId();
  const session = useErpSession();
  const location = useLocation();
  const linkedTenant = new URLSearchParams(location.search).get(ERP_LAUNCH_PARAMS.tenant);
  const directory = useErpWorkspaces({ background: backgroundDirectory && !linkedTenant });
  const autoOpened = useRef<string | null>(null);
  const navigate = useNavigate();

  // The session belongs to one LinearBits account: another account (signed in
  // without a reload, even while /erp was closed) never inherits it.
  useEffect(() => {
    if (account.loading) return;
    const owner = currentSessionOwner();
    if (owner !== null && owner !== account.id) {
      autoOpened.current = null;
      resetErpSession();
    }
  }, [account.id, account.loading]);

  const { open } = directory;
  const list = directory.data?.workspaces;
  const baseDomain = directory.data?.baseDomain;
  const canOpenAnyTenant = directory.data?.canManagePlatformAdmin === true;
  useEffect(() => {
    if (!account.id || !list || session.status !== 'idle' || autoOpened.current === account.id)
      return;
    autoOpened.current = account.id;
    const params = new URLSearchParams(window.location.search);
    const linked = params.get(ERP_LAUNCH_PARAMS.tenant);
    const linkedCompany = params.get(ERP_LAUNCH_PARAMS.company) ?? undefined;
    const initial = pickInitialWorkspace(
      list,
      account.id,
      window.location.search,
      window.location.hostname,
      baseDomain,
    );
    if (linked && !list.some((w) => w.tenantId === linked) && canOpenAnyTenant) {
      open({ tenantId: linked, ...(linkedCompany ? { companyId: linkedCompany } : {}) });
      return;
    }
    if (initial) open(initial);
  }, [account.id, list, baseDomain, canOpenAnyTenant, session.status, open]);

  // A deep link to another workspace (erp-hub, a new workspace) switches to it
  // even when one is already open; the link is consumed either way.
  useEffect(() => {
    if (!account.id || !list) return;
    // Before the first auto-open, that open reads the link itself.
    if (session.status === 'idle' && autoOpened.current !== account.id) return;
    const params = new URLSearchParams(location.search);
    const tenant = params.get(ERP_LAUNCH_PARAMS.tenant);
    if (!tenant) return;
    const company = params.get(ERP_LAUNCH_PARAMS.company) ?? undefined;
    params.delete(ERP_LAUNCH_PARAMS.tenant);
    params.delete(ERP_LAUNCH_PARAMS.company);
    const rest = params.toString();
    void navigate(
      { pathname: location.pathname, search: rest ? `?${rest}` : '' },
      { replace: true },
    );
    const target = list.find((w) => w.tenantId === tenant);
    const next = target
      ? openableSelection(target, company)
      : canOpenAnyTenant
        ? { tenantId: tenant, ...(company ? { companyId: company } : {}) }
        : null;
    if (!next) return;
    // An open workspace switches company only for one the link names and the account can open.
    const named = company !== undefined && next.companyId === company;
    const current = session.status === 'idle' ? null : session.selection;
    if (current?.tenantId === tenant && (!named || current.companyId === company)) return;
    autoOpened.current = account.id;
    open(next);
  }, [
    account.id,
    list,
    canOpenAnyTenant,
    session,
    location.pathname,
    location.search,
    navigate,
    open,
  ]);

  if (account.loading) return <ErpLoading label="Checking your LinearBits session…" />;
  if (!account.id) return <ErpGuestGate />;
  // A session another account opened is on its way out: render nothing under it.
  if (session.status === 'ready' && currentSessionOwner() !== account.id) {
    return <ErpLoading label="Switching your LinearBits account…" />;
  }
  if (session.status === 'ready') return <Fragment key={account.id}>{children}</Fragment>;
  if (directory.loading && !directory.data) {
    return <ErpLoading label="Loading your workspaces…" />;
  }
  // Signed-in users with no company workspace yet proceed straight into ERP's
  // workspace onboarding and standalone tools (/erp/docs, /erp/dev-tools).
  // An account the bridge refuses for want of a confirmed email learns why.
  const gate = erpEmailGate(directory.error);
  return (
    <Fragment key={account.id}>
      {gate && (
        <Suspense
          fallback={
            <span role="status" className="sr-only">
              Loading account notice…
            </span>
          }
        >
          <ErpEmailGateNotice gate={gate} variant="banner" onRetry={directory.reload} />
        </Suspense>
      )}
      {children}
    </Fragment>
  );
}
