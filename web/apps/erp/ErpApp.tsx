import { Suspense, lazy } from 'react';

const loadRouterShell = () => import('@erp/shell/ErpRouterShell');
const ErpRouterShell = lazy(() => loadRouterShell().then((m) => ({ default: m.ErpRouterShell })));

const PUBLIC_SITE_PATH =
  /^\/erp(?:\/(?:site|welcome|product|pricing|solutions|legal)(?:\/.*)?)?\/?$/;

/** Cold load: fetch the router, and the public pages it opens, side by side. */
export function preloadErpRoute(pathname: string): Promise<unknown> {
  return Promise.all([
    loadRouterShell(),
    PUBLIC_SITE_PATH.test(pathname)
      ? import('@erp/shell/public/PublicSitePages')
      : import('@erp/shell/ErpWorkspaceShell'),
  ]);
}

/**
 * The `/erp` route: Linear ERP, imported from linear-erp and rebuilt on
 * Learn's foundation. Delegates lazily to `ErpRouterShell` so the boot
 * router's preload table stays minimal.
 */
export function ErpApp() {
  return (
    <Suspense
      fallback={
        <div className="p-8 text-center text-sm text-ink3" role="status" data-route-skeleton="">
          Loading Linear ERP…
        </div>
      }
    >
      <ErpRouterShell />
    </Suspense>
  );
}
