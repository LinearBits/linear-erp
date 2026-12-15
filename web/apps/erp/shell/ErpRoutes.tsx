import { Suspense, useEffect, useMemo, type ReactElement, type ReactNode } from 'react';
import { Link, Route, Routes, useLocation, useNavigate } from 'react-router-dom';
import { Building2, Lock, PlugZap, SearchX } from 'lucide-react';
import {
  hueForCategory,
  isPersonalReady,
  type ModulePage,
  type PlatformModule,
} from '@linearbits/sdk';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  ModuleScreenScope,
  type ModuleScreenInfo,
} from '@linearbits/sdk/ui';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { ErrorBoundary } from '@/shell/ErrorBoundary';
import { ERP_PATHS, erpModulePath, erpRelativePath } from '@erp/erpPaths';
import { erpPrefsScopeKey, updateErpPrefs, withRecent } from '@erp/hooks/useErpPrefs';
import { ScreenLayoutKeyProvider } from '@erp/hooks/useScreenPref';
import { EntityTablePage } from '@erp/components/EntityTablePage';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpLoading } from '@erp/components/ErpLoading';
import { PanelResetContext } from '@erp/components/panelReset';
import './pageKitFrame';
import {
  useCompanyTimeZone,
  useErpBootstrap,
  useErpCan,
  useErpSession,
} from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { useErpWorkspaces, usePadAccountId } from '@erp/hooks/useErpWorkspaces';
import { enterPersonalWorkspace } from '@erp-platform/api/session';
import { ErpRuntimeUnavailable, useErpRuntimeMounted } from './erpRuntime';
import {
  areBackendCodesEnabled,
  ERP_MODULES,
  isErpModuleEnabled,
  moduleNeedsErpRuntime,
} from './moduleRegistry';
import { AppsPage } from './AppsPage';
import { lazyPage } from './lazyPage';
import { ErpHome } from './ErpHome';
import { ModuleHub } from './ModuleHub';
import { SettingsWorkspace } from './SettingsWorkspace';
import { WorkspacePicker } from './WorkspacePicker';

function NotFound() {
  return (
    <div className="flex flex-1 items-center justify-center p-8">
      <EmptyState
        icon={<SearchX />}
        title="This ERP page does not exist"
        action={
          <Link
            to={ERP_PATHS.home}
            className={cn(
              chromeText.sm,
              focusRing,
              'text-accent underline-offset-2 hover:underline',
            )}
          >
            Back to modules
          </Link>
        }
      />
    </div>
  );
}

function BackHomeLink() {
  return (
    <Link
      to={ERP_PATHS.home}
      className={cn(chromeText.sm, focusRing, 'text-accent underline-offset-2 hover:underline')}
    >
      Back to home
    </Link>
  );
}

interface GuardProps {
  readonly module: PlatformModule;
  readonly page?: ModulePage | undefined;
  readonly permission?: string | undefined;
  readonly backendModules?: readonly string[] | undefined;
  readonly children: ReactNode;
}

/**
 * Screens that need company workspaces fail closed while the ERP runtime is
 * not mounted, before any session or `/api/v1` read starts.
 */
function Guard(props: GuardProps) {
  const runtimeMounted = useErpRuntimeMounted();
  const needsRuntime =
    moduleNeedsErpRuntime(props.module) || (props.backendModules?.length ?? 0) > 0;
  if (needsRuntime && !runtimeMounted) {
    return <ErpRuntimeUnavailable feature={props.module.title} action={<BackHomeLink />} />;
  }
  return <AccessGuard {...props} />;
}

/** Tenant switch-off, Personal Mode workspace requirement, and permission walls share one look. */
export function AccessGuard({ module, page, permission, backendModules, children }: GuardProps) {
  const session = useErpSession();
  const bootstrap = useErpBootstrap();
  const can = useErpCan();
  const viewerAccess = useErpViewerAccess();
  const personalReady = isPersonalReady(module);

  if (session.status !== 'ready' && !personalReady && !viewerAccess.canViewModule(module)) {
    return (
      <div className="flex flex-1 items-center justify-center p-8">
        <EmptyState
          icon={<Building2 />}
          title={`Company ERP workspace required for ${module.title}`}
          hint="Switch to a company workspace or ask its owner to invite you."
          action={
            <ButtonLink to={ERP_PATHS.workspaces} variant="primary">
              View workspaces
            </ButtonLink>
          }
        />
      </div>
    );
  }
  if (page && !viewerAccess.canViewPage(module, page)) {
    return (
      <div className="flex flex-1 items-center justify-center p-8">
        <EmptyState
          icon={<Lock />}
          title={`${page.title} is unavailable`}
          hint="This screen is disabled or requires additional account permissions."
        />
      </div>
    );
  }
  if (!page && !viewerAccess.canViewModule(module)) {
    return (
      <div className="flex flex-1 items-center justify-center p-8">
        <EmptyState
          icon={<Lock />}
          title={`${module.title} is unavailable`}
          hint="This module is currently turned off or restricted."
        />
      </div>
    );
  }

  if (session.status !== 'ready' && personalReady) {
    return <>{children}</>;
  }

  if (!bootstrap.data && bootstrap.loading)
    return <ErpLoading label={`Loading ${module.title}…`} />;
  if (!bootstrap.data && bootstrap.error) {
    // Without the workspace's modules and permissions nothing can be gated:
    // say so instead of opening the page as if everything were allowed.
    return (
      <div className="flex flex-1 items-center justify-center p-8">
        <EmptyState
          icon={<PlugZap />}
          title="This workspace could not be loaded"
          hint={bootstrap.error}
          action={
            <Btn variant="ghost" onClick={bootstrap.reload}>
              Try again
            </Btn>
          }
        />
      </div>
    );
  }
  const enabled = bootstrap.data?.enabledModules;
  if (!isErpModuleEnabled(module, enabled) || !areBackendCodesEnabled(backendModules, enabled)) {
    return (
      <div className="flex flex-1 items-center justify-center p-8">
        <EmptyState
          icon={<PlugZap />}
          title={`${module.title} · App disabled`}
          hint={
            module.id === 'edge-functions'
              ? 'Only a platform administrator can enable Edge functions.'
              : 'A workspace owner can check which apps your plan includes in Settings → Apps.'
          }
          action={
            <ButtonLink to={ERP_PATHS.apps} variant="primary">
              Browse available apps
            </ButtonLink>
          }
        />
      </div>
    );
  }
  if (!can(permission)) {
    return (
      <div className="flex flex-1 items-center justify-center p-8">
        <EmptyState
          icon={<Lock />}
          title="You don't have access to this page"
          hint="Ask a workspace admin for the role that includes it."
        />
      </div>
    );
  }
  return <>{children}</>;
}

function patternScreenLabel(title: string, pathname: string): string {
  const segment = pathname.split('/').filter(Boolean).pop();
  if (!segment) return title;
  let decoded = segment;
  try {
    decoded = decodeURIComponent(segment);
  } catch {
    /* keep the raw segment */
  }
  const words = decoded.replace(/[-_]+/g, ' ').trim();
  if (!words) return title;
  return `${title} · ${words.charAt(0).toUpperCase()}${words.slice(1)}`;
}

/**
 * Hosts one screen: the module's hue and breadcrumb context, and a visit
 * recorded in the workspace's recent screens (the palette lists them).
 */
function ScreenFrame({
  module,
  path: routePath,
  title,
  children,
}: {
  readonly module: PlatformModule;
  readonly path: string;
  readonly title: string;
  readonly children: ReactNode;
}) {
  const session = useErpSession();
  const scopeKey = erpPrefsScopeKey(session.status === 'ready' ? session.selection.tenantId : null);
  const { pathname } = useLocation();
  // A pattern route (`room/:roomId`, `read/*`) is pinned and recorded by the URL it is showing.
  const isPattern = /[:*]/.test(routePath);
  const path = isPattern ? pathname : routePath;
  const label = isPattern ? patternScreenLabel(title, pathname) : title;
  useEffect(() => {
    updateErpPrefs((prefs) => withRecent(prefs, scopeKey, { path, label, moduleId: module.id }));
  }, [scopeKey, path, label, module.id]);
  const screen = useMemo<ModuleScreenInfo>(
    () => ({
      moduleId: module.id,
      moduleTitle: module.title,
      category: module.category,
      icon: module.icon,
      hue: hueForCategory(module.category),
      path,
      modulePath: erpModulePath(module.id),
    }),
    [module, path],
  );
  return (
    <ModuleScreenScope screen={screen}>
      <ScreenLayoutKeyProvider value={isPattern ? routePath : null}>
        {children}
      </ScreenLayoutKeyProvider>
    </ModuleScreenScope>
  );
}

function WorkspacesRoute() {
  const runtimeMounted = useErpRuntimeMounted();
  if (!runtimeMounted) {
    return <ErpRuntimeUnavailable feature="Company workspaces" action={<BackHomeLink />} />;
  }
  return <WorkspaceDirectory />;
}

function WorkspaceDirectory() {
  const account = usePadAccountId();
  const session = useErpSession();
  const directory = useErpWorkspaces();
  const navigate = useNavigate();
  const activeTenantId = session.status === 'ready' ? session.selection.tenantId : null;
  const activeCompanyId = session.status === 'ready' ? session.selection.companyId : undefined;
  return (
    <WorkspacePicker
      response={directory.data}
      error={directory.error}
      loading={directory.loading}
      activeTenantId={activeTenantId}
      activeCompanyId={activeCompanyId}
      onOpen={(selection) => {
        if (selection.tenantId !== activeTenantId || selection.companyId !== activeCompanyId) {
          directory.open(selection);
        }
        void navigate(ERP_PATHS.home);
      }}
      onCreated={(selection) => {
        directory.open(selection);
        void navigate(ERP_PATHS.gettingStarted);
      }}
      onEnterPersonal={() => {
        if (account.id) enterPersonalWorkspace(account.id);
        void navigate(ERP_PATHS.home);
      }}
      onRetry={directory.reload}
    />
  );
}

function PageSlot({
  module,
  page,
}: {
  readonly module: PlatformModule;
  readonly page: ModulePage;
}) {
  const Page = lazyPage(page);
  return (
    <Guard
      module={module}
      page={page}
      permission={page.permission}
      backendModules={page.backendModules}
    >
      <Suspense fallback={<ErpLoading label={`Loading ${page.title}…`} />}>
        <Page />
      </Suspense>
    </Guard>
  );
}

/** Pages with an external `href` or external `basePath` are owned by their vertical app. */
function moduleRoutes(module: PlatformModule) {
  if (module.basePath && !module.basePath.startsWith('/erp')) return [];
  const root = erpModulePath(module.id);
  const landing = module.pages?.find((p) => p.path === '');
  const routes: ReactElement[] = [];
  if (!landing?.href) {
    routes.push(
      <Route
        key={root}
        path={erpRelativePath(root)}
        element={
          <ScreenFrame module={module} path={root} title={landing?.title ?? module.title}>
            {landing ? (
              <PageSlot module={module} page={landing} />
            ) : (
              <Guard module={module}>
                <ModuleHub module={module} />
              </Guard>
            )}
          </ScreenFrame>
        }
      />,
    );
  }
  for (const page of module.pages ?? []) {
    if (page.path === '' || page.href) continue;
    const path = erpModulePath(module.id, page.path);
    routes.push(
      <Route
        key={path}
        path={erpRelativePath(path)}
        element={
          <ScreenFrame module={module} path={path} title={page.title}>
            <PageSlot module={module} page={page} />
          </ScreenFrame>
        }
      />,
    );
  }
  for (const surface of module.entities ?? []) {
    const path = erpModulePath(module.id, surface.id);
    routes.push(
      <Route
        key={path}
        path={erpRelativePath(path)}
        element={
          <ScreenFrame module={module} path={path} title={surface.title}>
            <Guard
              module={module}
              permission={`${surface.resource}:view`}
              backendModules={surface.backendModules}
            >
              <EntityTablePage
                key={path}
                surface={surface}
                moduleTitle={module.title}
                icon={module.icon}
              />
            </Guard>
          </ScreenFrame>
        }
      />,
    );
  }
  return routes;
}

function RouteError() {
  return (
    <div className="flex flex-1 items-center justify-center p-8">
      <EmptyState
        title="This page hit an error"
        hint="Reload to try again, or go back to your modules. The rest of the ERP keeps working."
        action={
          <span className="flex flex-wrap justify-center gap-2">
            <Btn variant="ghost" onClick={() => window.location.reload()}>
              Reload
            </Btn>
            <Link
              to={ERP_PATHS.home}
              className={cn(
                chromeText.sm,
                focusRing,
                'self-center text-ink underline underline-offset-2',
              )}
            >
              Back to modules
            </Link>
          </span>
        }
      />
    </div>
  );
}

function ExternalAppRedirect({
  fromPrefix,
  toPrefix,
}: {
  readonly fromPrefix: string;
  readonly toPrefix: string;
}) {
  const { pathname, search, hash } = useLocation();
  useEffect(() => {
    const tail = pathname.startsWith(fromPrefix) ? pathname.slice(fromPrefix.length) : '';
    navigateToAppUrl(`${toPrefix}${tail}${search}${hash}`, { replace: true });
  }, [fromPrefix, toPrefix, pathname, search, hash]);
  return <ErpLoading label="Opening Memory System…" />;
}

/** Route table mounted under `/erp/*`, built from the module manifests. */
export function ErpRoutes() {
  const session = useErpSession();
  useCompanyTimeZone();
  const { pathname } = useLocation();
  const routes = useMemo(
    () =>
      ERP_MODULES.flatMap((module) =>
        module.id === 'settings'
          ? [
              <Route key={module.id} element={<SettingsWorkspace />}>
                {moduleRoutes(module)}
              </Route>,
            ]
          : moduleRoutes(module),
      ),
    [],
  );
  // A company switch starts every screen afresh: no draft, selection, or record
  // read in one company stays on screen (or is saved) in the next.
  const workspaceKey =
    session.status === 'ready'
      ? `${session.selection.tenantId}:${session.selection.companyId ?? ''}`
      : 'idle';
  // A crash is scoped to one screen: moving to another clears it (and any crashed panel).
  const resetKey = `${workspaceKey}:${pathname}`;
  return (
    <ErrorBoundary label="erp" resetKey={resetKey} fallback={<RouteError />}>
      <PanelResetContext.Provider value={resetKey}>
        <Routes key={workspaceKey}>
          <Route index element={<ErpHome />} />
          <Route path="workspace" element={<ErpHome />} />
          <Route path={erpRelativePath(ERP_PATHS.apps)} element={<AppsPage />} />
          <Route path={erpRelativePath(ERP_PATHS.workspaces)} element={<WorkspacesRoute />} />
          <Route
            path="big-o-city/*"
            element={
              <ExternalAppRedirect fromPrefix="/erp/big-o-city" toPrefix="/learn/memory/city" />
            }
          />
          <Route
            path="palaces/*"
            element={
              <ExternalAppRedirect fromPrefix="/erp/palaces" toPrefix="/learn/memory/palaces" />
            }
          />
          {routes}
          <Route path="*" element={<NotFound />} />
        </Routes>
      </PanelResetContext.Provider>
    </ErrorBoundary>
  );
}
