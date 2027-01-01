import { Suspense, lazy, useEffect, type ReactNode } from 'react';
import { Link, Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { Loader2Icon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import '@erp/platform/rbacAliases';
import { useSiteConfig } from '@/platform/config/siteConfigContext';
import { ERP_LAUNCH_PARAMS, ERP_PATHS } from '@erp/erpPaths';
import { ErpRuntimeUnavailable, useErpRuntimeMounted } from '@erp/shell/erpRuntime';
import { PublicSiteFrame, useErpSignedIn } from '@erp/shell/public/PublicSiteFrame';
import '../styles/erp.css';

const PublicHomePage = lazy(() =>
  import('@erp/shell/public/PublicSitePages').then((m) => ({ default: m.PublicHomePage })),
);
const PublicProductOverviewPage = lazy(() =>
  import('@erp/shell/public/PublicSitePages').then((m) => ({
    default: m.PublicProductOverviewPage,
  })),
);
const PublicModulePage = lazy(() =>
  import('@erp/shell/public/PublicSitePages').then((m) => ({ default: m.PublicModulePage })),
);
const ErpFeatureRedirect = lazy(() =>
  import('@erp/shell/public/PublicSitePages').then((m) => ({ default: m.ErpFeatureRedirect })),
);
const PublicPricingPage = lazy(() =>
  import('@erp/shell/public/PublicSitePages').then((m) => ({ default: m.PublicPricingPage })),
);
const PublicSolutionPage = lazy(() =>
  import('@erp/shell/public/PublicSitePages').then((m) => ({ default: m.PublicSolutionPage })),
);
const PublicLegalPage = lazy(() =>
  import('@erp/shell/public/PublicSitePages').then((m) => ({ default: m.PublicLegalPage })),
);
const InterviewGuestPage = lazy(() =>
  import('@erp/shell/public/GuestFlowsPages').then((m) => ({ default: m.InterviewGuestPage })),
);
const ErpWorkspaceShell = lazy(() =>
  import('@erp/shell/ErpWorkspaceShell').then((m) => ({ default: m.ErpWorkspaceShell })),
);
const WorkflowSharePage = lazy(() =>
  import('@erp/shell/ErpWorkspaceShell').then((m) => ({ default: m.SharedWorkflowRoute })),
);
const PosTerminalPage = lazy(() =>
  import('@erp/shell/ErpWorkspaceShell').then((m) => ({ default: m.PosTerminalRoute })),
);
const PosCustomerScreenPage = lazy(() =>
  import('@erp/shell/ErpWorkspaceShell').then((m) => ({ default: m.PosCustomerScreenRoute })),
);
const BookingGuestPage = lazy(() =>
  import('@erp/shell/public/BookingGuestPage').then((m) => ({ default: m.BookingGuestPage })),
);
const OrderGuestPage = lazy(() =>
  import('@erp/shell/public/OrderGuestPage').then((m) => ({ default: m.OrderGuestPage })),
);
const OrderVisitPage = lazy(() =>
  import('@erp/shell/public/OrderVisitPage').then((m) => ({ default: m.OrderVisitPage })),
);
const StopEmailsPage = lazy(() =>
  import('@erp/shell/public/StopEmailsPage').then((m) => ({ default: m.StopEmailsPage })),
);

const SharedDocumentPage = lazy(() =>
  import('@erp/shell/public/SharedDocumentPage').then((m) => ({ default: m.SharedDocumentPage })),
);
const CustomerOwnPage = lazy(() =>
  import('@erp/shell/public/CustomerOwnPage').then((m) => ({ default: m.CustomerOwnPage })),
);
const BookingVisitPage = lazy(() =>
  import('@erp/shell/public/BookingVisitPage').then((m) => ({ default: m.BookingVisitPage })),
);
const AcceptInvitePage = lazy(() =>
  import('@erp/shell/public/GuestFlowsPages').then((m) => ({ default: m.AcceptInvitePage })),
);
const TenantOnboardingPage = lazy(() =>
  import('@erp/shell/public/GuestFlowsPages').then((m) => ({ default: m.TenantOnboardingPage })),
);
const PublicCustomerSignupPage = lazy(() =>
  import('@erp/shell/public/GuestFlowsPages').then((m) => ({
    default: m.PublicCustomerSignupPage,
  })),
);

function ShellLoading() {
  return (
    <div
      className="flex min-h-dvh flex-1 flex-col items-center justify-center gap-2.5 bg-studio p-8 text-center text-sm text-ink3"
      role="status"
      data-route-skeleton=""
    >
      <Loader2Icon aria-hidden="true" className="size-5 animate-spin text-accent" />
      <span>Loading Linear ERP…</span>
    </div>
  );
}

/** Guest flows call the ERP runtime directly, so they wait for it to be mounted. */
function GuestFlow({
  feature,
  opensOffline = false,
  children,
}: {
  readonly feature: string;
  /** Opens while the server is out of reach: only its own answer says the runtime is off. */
  readonly opensOffline?: boolean;
  readonly children: ReactNode;
}) {
  const runtimeMounted = useErpRuntimeMounted();
  const { configTrusted } = useSiteConfig();
  if (runtimeMounted || (opensOffline && !configTrusted)) return <>{children}</>;
  return (
    <div className="erp-root flex min-h-screen flex-col bg-studio text-ink">
      <ErpRuntimeUnavailable
        feature={feature}
        action={
          <Link
            to={ERP_PATHS.home}
            className={cn(
              chromeText.sm,
              focusRing,
              'text-accent underline-offset-2 hover:underline',
            )}
          >
            Explore Linear ERP
          </Link>
        }
      />
    </div>
  );
}

function ErpIndexRoute() {
  const { search, hash } = useLocation();
  const runtimeMounted = useErpRuntimeMounted();
  const { signedIn, loading } = useErpSignedIn();
  useEffect(() => {
    if (typeof document === 'undefined') return;
    if (!document.title || document.title.startsWith('LinearBits Learn')) {
      document.title = 'Linear ERP · LinearBits';
    }
  }, []);
  const params = new URLSearchParams(search);
  if (params.has(ERP_LAUNCH_PARAMS.tenant) || params.has(ERP_LAUNCH_PARAMS.company)) {
    return <Navigate to={{ pathname: ERP_PATHS.workspace, search, hash }} replace />;
  }
  if (loading) return <ShellLoading />;
  if (runtimeMounted && signedIn) {
    return <Navigate to={{ pathname: ERP_PATHS.workspace, search, hash }} replace />;
  }
  return <PublicHomePage />;
}

/**
 * `/erp/*` route subtree mounted inside the app router.
 * `/erp` and marketing routes render the unified ERP overview;
 * `/erp/workspace` and module paths enter the ERP workspace shell.
 */
export function ErpRouterShell() {
  const { settled } = useSiteConfig();
  if (!settled) return <ShellLoading />;
  return (
    <Suspense fallback={<ShellLoading />}>
      <Routes>
        {/* Unified ERP public overview & marketing routes */}
        <Route path="/erp" element={<ErpIndexRoute />} />
        <Route path="/erp/site" element={<PublicHomePage />} />
        <Route path="/erp/welcome" element={<PublicHomePage />} />
        <Route path="/erp/product" element={<PublicProductOverviewPage />} />
        <Route path="/erp/product/:slug" element={<PublicModulePage />} />
        <Route path="/erp/features" element={<Navigate to={ERP_PATHS.publicProduct} replace />} />
        <Route path="/erp/features/:slug" element={<ErpFeatureRedirect />} />
        <Route path="/erp/pricing" element={<PublicPricingPage />} />
        <Route path="/erp/solutions" element={<Navigate to="/erp/solutions/retail" replace />} />
        <Route path="/erp/solutions/:slug" element={<PublicSolutionPage />} />
        <Route path="/erp/legal/:slug" element={<PublicLegalPage />} />

        {/* Unauthenticated guest & onboarding flows */}
        <Route
          path="/erp/interview/:token"
          element={
            <GuestFlow feature="Interview room">
              <InterviewGuestPage />
            </GuestFlow>
          }
        />
        {['/erp/workflow/shared/:token', '/erp/workflow/share/:token'].map((path) => (
          <Route
            key={path}
            path={path}
            element={
              <GuestFlow feature="Shared workflow">
                <PublicSiteFrame showHeader={false}>
                  <WorkflowSharePage />
                </PublicSiteFrame>
              </GuestFlow>
            }
          />
        ))}
        <Route
          path="/erp/book/manage"
          element={
            <GuestFlow feature="Online booking">
              <BookingVisitPage />
            </GuestFlow>
          }
        />
        <Route
          path="/erp/stop-emails"
          element={
            <GuestFlow feature="Stop these emails">
              <StopEmailsPage />
            </GuestFlow>
          }
        />
        <Route
          path="/erp/book/:link"
          element={
            <GuestFlow feature="Online booking">
              <BookingGuestPage />
            </GuestFlow>
          }
        />
        <Route
          path="/erp/order/status"
          element={
            <GuestFlow feature="Online ordering">
              <OrderVisitPage />
            </GuestFlow>
          }
        />
        <Route
          path="/erp/order/:link"
          element={
            <GuestFlow feature="Online ordering">
              <OrderGuestPage />
            </GuestFlow>
          }
        />
        <Route
          path="/erp/shared"
          element={
            <GuestFlow feature="Documents sent to customers">
              <SharedDocumentPage />
            </GuestFlow>
          }
        />
        <Route
          path="/erp/my/:link"
          element={
            <GuestFlow feature="Customer page">
              <CustomerOwnPage />
            </GuestFlow>
          }
        />
        <Route
          path={ERP_PATHS.acceptInvite}
          element={
            <GuestFlow feature="Workspace invitation">
              <AcceptInvitePage />
            </GuestFlow>
          }
        />
        <Route
          path={ERP_PATHS.onboarding}
          element={
            <GuestFlow feature="Company ERP onboarding">
              <TenantOnboardingPage />
            </GuestFlow>
          }
        />
        <Route
          path={ERP_PATHS.customerSignup}
          element={
            <GuestFlow feature="Customer sign-up">
              <PublicCustomerSignupPage />
            </GuestFlow>
          }
        />
        {['/erp/pos/terminal', '/erp/pos/pair'].map((path) => (
          <Route
            key={path}
            path={path}
            element={
              <GuestFlow feature="POS terminal" opensOffline>
                <PosTerminalPage />
              </GuestFlow>
            }
          />
        ))}

        <Route
          path={ERP_PATHS.posCustomerScreen}
          element={
            <GuestFlow feature="Customer screen" opensOffline>
              <PosCustomerScreenPage />
            </GuestFlow>
          }
        />

        {/* Authenticated workspace & personal modules */}
        <Route path="/erp/*" element={<ErpWorkspaceShell />} />
      </Routes>
    </Suspense>
  );
}
