import { Suspense, lazy, useEffect } from 'react';
import { Loader2Icon } from 'lucide-react';

const loadRouterShell = () => import('@erp/shell/ErpRouterShell');
const ErpRouterShell = lazy(() => loadRouterShell().then((m) => ({ default: m.ErpRouterShell })));

const PUBLIC_SITE_PATH =
  /^\/erp(?:\/(?:site|welcome|product|pricing|solutions|legal)(?:\/.*)?)?\/?$/;

const DEFAULT_LEARN_TITLE_PREFIX = 'LinearBits Learn';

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
  useEffect(() => {
    if (typeof document === 'undefined') return;
    if (!document.title || document.title.startsWith(DEFAULT_LEARN_TITLE_PREFIX)) {
      document.title = 'Linear ERP · LinearBits';
    }
  }, []);
  return (
    <Suspense
      fallback={
        <div
          className="flex min-h-dvh flex-1 flex-col items-center justify-center gap-2.5 bg-studio p-8 text-center text-sm text-ink3"
          role="status"
          data-route-skeleton=""
        >
          <Loader2Icon aria-hidden="true" className="size-5 animate-spin text-accent" />
          <span>Loading Linear ERP…</span>
        </div>
      }
    >
      <div className="erp-view contents">
        <ErpRouterShell />
      </div>
    </Suspense>
  );
}
